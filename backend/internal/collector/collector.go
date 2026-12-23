package collector

import (
	"context"
	"fmt"
	"log"
	"math"
	"os"
	"strings"
	"time"

	"transport-api/internal/store"
)

// Snapshot 是一次路径规划的结果。
type Snapshot struct {
	DistanceM int
	DurationS int
}

// Provider 负责查询一段路线的实际耗时(mock 或高德)。
type Provider interface {
	Name() string
	Drive(ctx context.Context, origin, dest string) (distanceM, durationS int, err error)
}

// GeoCoder 负责把地点名转成坐标(只有真实采集需要)。
type GeoCoder interface {
	Geocode(ctx context.Context, address, city string) (lng, lat float64, err error)
}

// Collector 定时采集路况并写入数据库。
type Collector struct {
	store    *store.Store
	provider Provider
	geocoder GeoCoder // 模拟模式下为 nil
	city     string
	interval time.Duration
}

func New(s *store.Store, provider Provider, geocoder GeoCoder, interval time.Duration) *Collector {
	if interval <= 0 {
		interval = 10 * time.Minute
	}
	city := strings.TrimSpace(os.Getenv("COLLECTOR_CITY"))
	if city == "" {
		city = "哈尔滨"
	}
	return &Collector{
		store:    s,
		provider: provider,
		geocoder: geocoder,
		city:     city,
		interval: interval,
	}
}

// Run 启动采集循环,直到 ctx 取消。
func (c *Collector) Run(ctx context.Context) {
	c.collectOnce(ctx)

	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()

	cleanup := time.NewTicker(6 * time.Hour)
	defer cleanup.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.collectOnce(ctx)
		case <-cleanup.C:
			if err := c.store.CleanupSegmentStatus(ctx, 30); err != nil {
				log.Printf("[collector] 清理历史路况失败: %v", err)
			}
		}
	}
}

const (
	// 高德个人 Web 服务 Key 默认上限为 3 QPS，400ms 间隔（约 2.5 QPS）可稳定采满 20 个路段。
	amapRequestInterval = 400 * time.Millisecond
	amapQPSRetryBackoff = 1100 * time.Millisecond
	amapQPSMaxRetries   = 2
)

func sleepCtx(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func isQPSError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "CUQPS_HAS_EXCEEDED_THE_LIMIT") || strings.Contains(msg, "(10021)")
}

func driveWithRetry(ctx context.Context, p Provider, origin, dest string, backoff time.Duration) (int, int, error) {
	var (
		dist, dur int
		err       error
	)
	for attempt := 0; attempt <= amapQPSMaxRetries; attempt++ {
		dist, dur, err = p.Drive(ctx, origin, dest)
		if err == nil || !isQPSError(err) || attempt == amapQPSMaxRetries {
			return dist, dur, err
		}
		if !sleepCtx(ctx, backoff) {
			return 0, 0, ctx.Err()
		}
	}
	return dist, dur, err
}

// ensureGeo 首次运行时给缺少坐标的路段做地理编码。
func (c *Collector) ensureGeo(ctx context.Context) {
	targets, err := c.store.SegmentsWithoutGeo(ctx)
	if err != nil {
		log.Printf("[collector] 读取待编码路段失败: %v", err)
		return
	}
	if len(targets) == 0 {
		return
	}
	log.Printf("[collector] 开始地理编码 %d 个路段", len(targets))

	for i, target := range targets {
		if i > 0 && !sleepCtx(ctx, amapRequestInterval) {
			return
		}
		if ctx.Err() != nil {
			return
		}

		startLng, startLat, err := c.geocode(ctx, target.StartName)
		if err != nil {
			log.Printf("[collector] 路段 %d 起点编码失败(%s): %v", target.SegmentID, target.StartName, err)
			continue
		}
		if !sleepCtx(ctx, amapRequestInterval) {
			return
		}

		endLng, endLat, err := c.geocode(ctx, target.EndName)
		if err != nil {
			log.Printf("[collector] 路段 %d 终点编码失败(%s): %v", target.SegmentID, target.EndName, err)
			continue
		}

		if err := c.store.SaveSegmentGeo(ctx, target.SegmentID, startLng, startLat, endLng, endLat); err != nil {
			log.Printf("[collector] 保存路段 %d 坐标失败: %v", target.SegmentID, err)
			continue
		}
		log.Printf("[collector] 路段 %d 坐标已保存", target.SegmentID)
	}
}

// geocode 先按原始名称编码,失败时加上“哈尔滨市”前缀重试,
// 解决“省政府”“博物馆”这类通用地名的歧义问题。
func (c *Collector) geocode(ctx context.Context, name string) (float64, float64, error) {
	lng, lat, err := c.geocoder.Geocode(ctx, name, c.city)
	if err == nil {
		return lng, lat, nil
	}
	if !sleepCtx(ctx, amapRequestInterval) {
		return 0, 0, ctx.Err()
	}
	return c.geocoder.Geocode(ctx, c.city+"市"+name, c.city)
}

type target struct {
	segmentID  int
	speedLimit int
	origin     string
	dest       string
}

func (c *Collector) collectOnce(ctx context.Context) {
	// 每轮采集前先为新增且缺少坐标的路段补齐地理编码（无缺口时极快返回）
	if c.geocoder != nil {
		c.ensureGeo(ctx)
	}

	targets, err := c.loadTargets(ctx)
	if err != nil {
		log.Printf("[collector] 读取路段失败: %v", err)
		return
	}
	if len(targets) == 0 {
		log.Printf("[collector] 没有可用坐标,跳过本轮(检查地理编码结果)")
		return
	}

	ok := 0
	// 同一轮采集共用同一个时间戳,便于按轮次筛选
	roundTS := time.Now()
	for i, t := range targets {
		if i > 0 && c.geocoder != nil {
			if !sleepCtx(ctx, amapRequestInterval) {
				return
			}
		}
		if ctx.Err() != nil {
			return
		}

		distance, duration, err := driveWithRetry(ctx, c.provider, t.origin, t.dest, amapQPSRetryBackoff)
		if err != nil {
			log.Printf("[collector] 路段 %d 查询失败: %v", t.segmentID, err)
			continue
		}
		if distance <= 0 || duration <= 0 {
			continue
		}

		// 畅通应耗时 = 距离 / 限速;拥堵比 = 实际耗时 / 畅通耗时
		expected := float64(distance) / (float64(t.speedLimit) / 3.6)
		ratio := float64(duration) / expected
		speed := float64(distance) / float64(duration) * 3.6
		status := classify(ratio)

		if err := c.store.InsertSegmentStatus(ctx, t.segmentID, roundTS,
			status, round1(speed), round2(ratio), duration, distance, c.provider.Name()); err != nil {
			log.Printf("[collector] 路段 %d 写入失败: %v", t.segmentID, err)
			continue
		}
		if err := c.store.EvaluateAutoEvent(ctx, t.segmentID, status); err != nil {
			log.Printf("[collector] 路段 %d 自动事件评估失败: %v", t.segmentID, err)
		}
		ok++
	}

	log.Printf("[collector] 本轮采集完成: %d/%d 个路段", ok, len(targets))
}

func (c *Collector) loadTargets(ctx context.Context) ([]target, error) {
	segments, err := c.store.SegmentsWithGeo(ctx)
	if err != nil {
		return nil, err
	}
	if len(segments) > 0 {
		out := make([]target, 0, len(segments))
		for _, seg := range segments {
			out = append(out, target{
				segmentID:  seg.SegmentID,
				speedLimit: seg.SpeedLimit,
				origin:     fmt.Sprintf("%.6f,%.6f", seg.StartLng, seg.StartLat),
				dest:       fmt.Sprintf("%.6f,%.6f", seg.EndLng, seg.EndLat),
			})
		}
		return out, nil
	}

	// 只有模拟模式(没有地理编码器)才退化为所有路段;
	// 真实模式缺少坐标时不能拿 "0,0" 去调高德,直接跳过本轮。
	if c.geocoder != nil {
		return nil, nil
	}

	basics, err := c.store.ListSegmentsBasic(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]target, 0, len(basics))
	for _, seg := range basics {
		out = append(out, target{
			segmentID:  seg.SegmentID,
			speedLimit: seg.SpeedLimit,
			origin:     "0,0",
			dest:       "0,0",
		})
	}
	return out, nil
}

func classify(ratio float64) string {
	switch {
	case ratio < 1.2:
		return "畅通"
	case ratio < 1.5:
		return "缓行"
	case ratio < 2.0:
		return "拥堵"
	default:
		return "严重拥堵"
	}
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round2(v float64) float64 { return math.Round(v*100) / 100 }
