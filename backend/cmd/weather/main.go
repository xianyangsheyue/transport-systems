// 导入真实天气(Open-Meteo),并按真实天气重算模拟过车数据。
//
// 用法:
//
//	go run ./cmd/weather                 # 默认:哈尔滨 2026-01-01 至今,导入后重算 pass_record
//	go run ./cmd/weather -reseed=false   # 只导入天气,不动过车记录
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/url"
	"time"

	"transport-api/internal/db"
)

const upsertWeather = `
	INSERT INTO weather (weather_date, condition, temperature, rainfall, source)
	VALUES ($1, $2, $3, $4, 'open-meteo')
	ON CONFLICT (weather_date) DO UPDATE SET
		condition   = EXCLUDED.condition,
		temperature = EXCLUDED.temperature,
		rainfall    = EXCLUDED.rainfall,
		source      = EXCLUDED.source`

// 注意:不要加 RESTART IDENTITY——那要求序列所有权,
// 普通应用账号做不到;record_id 继续递增没有影响。
const truncatePassRecords = `TRUNCATE TABLE pass_record`

// 与 04_seed.sql 的过车记录生成逻辑一致,速度受 weather.condition 影响。
const reseedPassRecords = `
INSERT INTO pass_record (checkpoint_id, vehicle_id, pass_time, speed, lane_no)
SELECT
    y.cid,
    1 + floor(random() * 100)::int,
    (y.d::timestamp
     + make_interval(hours => y.h,
                     mins  => floor(random() * 60)::int,
                     secs  => floor(random() * 60)::int))
        AT TIME ZONE 'Asia/Shanghai',
    round((CASE WHEN y.h BETWEEN 7 AND 9 OR y.h BETWEEN 17 AND 19
                THEN 15 + random() * 45
                ELSE 40 + random() * 70 END
           * CASE w.condition
                 WHEN '雨' THEN 0.75
                 WHEN '雪' THEN 0.60
                 WHEN '雾' THEN 0.65
                 ELSE 1.0
             END)::numeric, 1),
    1 + floor(random() * least(c.lane_count, 3))::int
FROM (
    SELECT
        1 + floor(random() * 40)::int AS cid,
        d,
        CASE
            WHEN EXTRACT(ISODOW FROM d) >= 6 THEN
                CASE
                    WHEN r1 < 0.10 THEN 7 + floor(r2 * 3)::int
                    WHEN r1 < 0.20 THEN 17 + floor(r2 * 3)::int
                    ELSE floor(r2 * 24)::int
                END
            ELSE
                CASE
                    WHEN r1 < 0.30 THEN 7 + floor(r2 * 3)::int
                    WHEN r1 < 0.60 THEN 17 + floor(r2 * 3)::int
                    ELSE floor(r2 * 24)::int
                END
        END AS h
    FROM (
        SELECT
            DATE '2026-01-01' + floor(random() * 365)::int AS d,
            random() AS r1,
            random() AS r2
        FROM generate_series(1, 100000)
    ) x
) y
JOIN checkpoint c ON c.checkpoint_id = y.cid
JOIN weather w    ON w.weather_date = y.d`

type dailyWeather struct {
	Date      string
	Condition string
	Temp      float64
	Rain      float64
}

func main() {
	lat := flag.Float64("lat", 45.75, "纬度(默认哈尔滨)")
	lon := flag.Float64("lon", 126.65, "经度(默认哈尔滨)")
	from := flag.String("from", "2026-01-01", "开始日期 YYYY-MM-DD")
	to := flag.String("to", time.Now().Format("2006-01-02"), "结束日期 YYYY-MM-DD")
	reseed := flag.Bool("reseed", true, "导入后重算 pass_record(使速度与真实天气关联)")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	pool, err := db.New(ctx)
	if err != nil {
		log.Fatalf("数据库连接失败: %v", err)
	}
	defer pool.Close()

	days, err := fetchWeather(ctx, *lat, *lon, *from, *to)
	if err != nil {
		log.Fatalf("获取天气失败: %v", err)
	}
	if len(days) == 0 {
		log.Fatal("没有取到任何天气数据")
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		log.Fatalf("开启事务失败: %v", err)
	}
	defer tx.Rollback(ctx)

	for _, day := range days {
		if _, err := tx.Exec(ctx, upsertWeather, day.Date, day.Condition, day.Temp, day.Rain); err != nil {
			log.Fatalf("写入 %s 天气失败: %v", day.Date, err)
		}
	}
	log.Printf("已导入 %d 天真实天气(%s ~ %s)", len(days), *from, *to)

	if *reseed {
		if _, err := tx.Exec(ctx, truncatePassRecords); err != nil {
			log.Fatalf("清空过车记录失败: %v", err)
		}
		tag, err := tx.Exec(ctx, reseedPassRecords)
		if err != nil {
			log.Fatalf("重算过车记录失败: %v", err)
		}
		log.Printf("已按真实天气重算过车记录: %d 条", tag.RowsAffected())
	}

	if err := tx.Commit(ctx); err != nil {
		log.Fatalf("提交失败: %v", err)
	}
	log.Println("完成")
}

func fetchWeather(ctx context.Context, lat, lon float64, from, to string) ([]dailyWeather, error) {
	query := url.Values{}
	query.Set("latitude", fmt.Sprintf("%.4f", lat))
	query.Set("longitude", fmt.Sprintf("%.4f", lon))
	query.Set("start_date", from)
	query.Set("end_date", to)
	query.Set("daily", "weather_code,temperature_2m_max,temperature_2m_min,precipitation_sum")
	query.Set("timezone", "Asia/Shanghai")

	rawURL := "https://historical-forecast-api.open-meteo.com/v1/forecast?" + query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}

	client := &http.Client{Timeout: 30 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Open-Meteo 返回 HTTP %d", res.StatusCode)
	}

	var payload struct {
		Daily struct {
			Time        []string  `json:"time"`
			WeatherCode []int     `json:"weather_code"`
			TempMax     []float64 `json:"temperature_2m_max"`
			TempMin     []float64 `json:"temperature_2m_min"`
			Precip      []float64 `json:"precipitation_sum"`
		} `json:"daily"`
	}
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		return nil, err
	}

	n := len(payload.Daily.Time)
	out := make([]dailyWeather, 0, n)
	for i := 0; i < n; i++ {
		if i >= len(payload.Daily.WeatherCode) || i >= len(payload.Daily.TempMax) ||
			i >= len(payload.Daily.TempMin) || i >= len(payload.Daily.Precip) {
			break
		}
		out = append(out, dailyWeather{
			Date:      payload.Daily.Time[i],
			Condition: mapWeatherCode(payload.Daily.WeatherCode[i]),
			Temp:      round1((payload.Daily.TempMax[i] + payload.Daily.TempMin[i]) / 2),
			Rain:      round1(payload.Daily.Precip[i]),
		})
	}
	return out, nil
}

// mapWeatherCode 把 WMO 天气代码映射到表里的五种取值。
func mapWeatherCode(code int) string {
	switch {
	case code == 0 || code == 1:
		return "晴"
	case code == 2 || code == 3:
		return "阴"
	case code == 45 || code == 48:
		return "雾"
	case (code >= 71 && code <= 77) || code == 85 || code == 86:
		return "雪"
	case (code >= 51 && code <= 67) || (code >= 80 && code <= 82) || code >= 95:
		return "雨"
	default:
		return "阴"
	}
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
