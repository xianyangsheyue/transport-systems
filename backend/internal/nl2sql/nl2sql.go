// Package nl2sql 负责：把自然语言问题发给大模型、取回 SQL、校验 SQL。
// SQL 的执行由 store.RunReadOnlyQuery 完成。
package nl2sql

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

type Config struct {
	APIKey  string
	BaseURL string
	Model   string
}

// ConfigFromEnv 读取大模型配置。
// 默认适配 DeepSeek(OpenAI 兼容接口),其他厂商改 LLM_BASE_URL / LLM_MODEL 即可。
func ConfigFromEnv() Config {
	key := os.Getenv("LLM_API_KEY")
	if key == "" {
		key = os.Getenv("DEEPSEEK_API_KEY")
	}
	base := os.Getenv("LLM_BASE_URL")
	if base == "" {
		base = "https://api.deepseek.com"
	}
	model := os.Getenv("LLM_MODEL")
	if model == "" {
		model = "deepseek-chat"
	}
	return Config{
		APIKey:  key,
		BaseURL: strings.TrimRight(base, "/"),
		Model:   model,
	}
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

const schemaDoc = `你是 PostgreSQL 查询助手。数据库库名 traffic,所有业务时间使用 Asia/Shanghai 时区。
今天是 {{TODAY}} (YYYY-MM-DD),昨天 = TODAY - 1 天。过车记录数据覆盖 2026 年全年。

表结构:
1. region(region_id, region_name, parent_region_id, region_type)
   层级: 市 -> 区 -> 街道/乡镇;街道的 parent_region_id = 所属区的 region_id
2. road_segment(road_segment_id, region_id -> region, road_segment_name, start_point, end_point, length_m, speed_limit, lane_count)
   注意: road_segment.region_id 指向的是"街道/乡镇",不是区
3. checkpoint(checkpoint_id, road_segment_id -> road_segment, checkpoint_name, direction, lane_count, install_date)
   direction 取值: 上行 / 下行 / 双向
4. vehicle(vehicle_id, plate_no, vehicle_type, usage_type)
   vehicle_type 取值: 小型车 / 中型车 / 大型车;usage_type: 营运 / 非营运
5. weather(weather_date, condition, temperature, rainfall, source)
   condition 取值: 晴 / 阴 / 雨 / 雪 / 雾
6. time_dim(full_date, hour, weekday, is_peak)
7. pass_record(record_id, checkpoint_id -> checkpoint, vehicle_id -> vehicle, pass_time timestamptz, speed, lane_no)
   过车记录,按 pass_time 月分区
8. congestion_event(event_id, road_segment_id -> road_segment, vehicle_id -> vehicle, reporter_id, start_time timestamptz, end_time timestamptz, level, cause, description)
   level 1~5;end_time 为 NULL 表示事件尚未结束
   cause 取值: 交通事故 / 车流过大 / 道路施工 / 恶劣天气 / 交通管制 / 实时路况自动生成
   只有 cause='交通事故' 的事件才有 vehicle_id(涉事车辆)
   reporter_id 非空 = 用户上报的真实事件;为空的是 seed 模拟历史或自动生成事件(可看 cause 区分)
9. segment_status(segment_id -> road_segment, ts timestamptz, status, speed, ratio, source)
   status 取值: 畅通 / 缓行 / 拥堵 / 严重拥堵;source: amap_driving(真实) / mock(模拟)
10. segment_geo(segment_id, start_lng, start_lat, end_lng, end_lat)
11. segment_watch(user_id, segment_id, created_at) 用户关注的路段
12. alert(alert_id, user_id, segment_id, alert_type, level, message, related_event_id, is_read, created_at) 告警通知

可直接查询的视图:
v_hourly_flow, v_hourly_speed, v_day_type_comparison, v_monthly_trend,
v_congestion_ranking, v_congestion_causes, v_weather_speed, v_district_ranking,
v_vehicle_type_share, v_checkpoint_top, v_realtime_latest, v_current_congestion

生成规则:
- 只输出一条 PostgreSQL SELECT 语句,不要任何解释、不要 markdown 代码块、不要分号结尾。
- 禁止任何写操作(INSERT/UPDATE/DELETE/DDL 等),禁止查询系统目录表或用户账户表。
- 从 timestamptz 提取日期/小时必须用 (时间列 AT TIME ZONE 'Asia/Shanghai')。
- 求平均或比例时把 numeric 转成 float8,例如 ROUND(AVG(speed), 1)::float8。
- 结果最多 100 行,需要时加 LIMIT。
- 查"某区"需要两级关联:road_segment -> region(街道/乡镇) -> region(区, parent_region_id)。
- 查过车经过某区的记录:pass_record -> checkpoint -> road_segment -> region(街道/乡镇) -> region(区)。
- 按自然语言中的时间词换算具体日期,例如"昨天下午5点后" = 昨天 17:00 之后。
- 查询"现在/实时/当前"路况时必须用 v_realtime_latest 或 v_current_congestion(每个路段最新一条)。
  不要对 segment_status 用全局 MAX(ts),同一轮采集各路段写入时间略有差异。
- v_congestion_ranking / v_congestion_causes 只统计 seed 模拟历史事件(不含用户上报与自动事件);
  查真实用户上报请直接查 congestion_event WHERE reporter_id IS NOT NULL。
- 找"现在最拥堵的路段"默认按拥堵比:从 v_current_congestion 按 severity_rank 升序、ratio 降序
  (ratio = 实际耗时 ÷ 畅通应耗时,越大越拥堵)取第一条。
`

func BuildMessages(question, today string) []Message {
	system := strings.ReplaceAll(schemaDoc, "{{TODAY}}", today)
	return []Message{
		{Role: "system", Content: system},
		{Role: "user", Content: question},
	}
}

type chatRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Temperature float64   `json:"temperature"`
	MaxTokens   int       `json:"max_tokens"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func CallLLM(ctx context.Context, cfg Config, messages []Message) (string, error) {
	payload, err := json.Marshal(chatRequest{
		Model:       cfg.Model,
		Messages:    messages,
		Temperature: 0,
		MaxTokens:   600,
	})
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.BaseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)

	client := &http.Client{Timeout: 45 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("大模型返回 HTTP %d: %s", res.StatusCode, snippet(raw))
	}

	var parsed chatResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", fmt.Errorf("解析大模型响应失败: %w", err)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return "", errors.New(parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return "", errors.New("大模型未返回内容")
	}
	return parsed.Choices[0].Message.Content, nil
}

func snippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 200 {
		return s[:200] + "..."
	}
	return s
}

// ExtractSQL 去除可能的 markdown 代码块和结尾分号。
func ExtractSQL(content string) string {
	s := strings.TrimSpace(content)
	if i := strings.Index(s, "```"); i >= 0 {
		rest := s[i+3:]
		if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
			rest = rest[nl+1:]
		}
		if j := strings.Index(rest, "```"); j >= 0 {
			rest = rest[:j]
		}
		s = strings.TrimSpace(rest)
	}
	s = strings.TrimRight(strings.TrimSpace(s), "; \n\t")
	return s
}

var forbiddenWords = regexp.MustCompile(`(?i)\b(insert|update|delete|drop|alter|truncate|create|grant|revoke|copy|call|do|vacuum|analyze|set|reset|comment|merge|lock|execute|prepare|deallocate|explain)\b`)

var forbiddenIdentifiers = regexp.MustCompile(`(?i)\b(sys_user|pg_catalog|information_schema|pg_authid|pg_shadow|pg_roles|pg_user|pg_stat_[a-z0-9_]*|pg_sleep|pg_read_file|pg_read_binary_file|pg_ls_dir|lo_import|lo_export|dblink|current_setting|set_config)\b`)

// ValidateSQL 只放行单条 SELECT/WITH 只读业务查询,禁止写操作、注释与敏感系统对象。
func ValidateSQL(sql string) error {
	if sql == "" {
		return errors.New("模型未返回 SQL")
	}
	if strings.Contains(sql, "--") || strings.Contains(sql, "/*") || strings.Contains(sql, "*/") {
		return errors.New("不允许包含 SQL 注释")
	}
	upper := strings.ToUpper(strings.TrimSpace(sql))
	if !strings.HasPrefix(upper, "SELECT") && !strings.HasPrefix(upper, "WITH") {
		return errors.New("只允许 SELECT 查询")
	}
	if strings.Contains(sql, ";") {
		return errors.New("不允许多条语句")
	}
	if m := forbiddenWords.FindString(sql); m != "" {
		return fmt.Errorf("包含禁止的关键字 %s", m)
	}
	if m := forbiddenIdentifiers.FindString(sql); m != "" {
		return fmt.Errorf("禁止访问受限对象或函数 %s", m)
	}
	return nil
}
