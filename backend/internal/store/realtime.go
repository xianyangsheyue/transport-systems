package store

import (
	"context"
	"fmt"
	"time"
)

// AutoCongestionCause 标记由实时路况自动生成的拥堵事件。
const AutoCongestionCause = "实时路况自动生成"

type SegmentGeoTarget struct {
	SegmentID int
	StartName string
	EndName   string
}

// SegmentsWithoutGeo 返回还没有坐标的路段(用于首次地理编码)。
func (s *Store) SegmentsWithoutGeo(ctx context.Context) ([]SegmentGeoTarget, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT r.road_segment_id, COALESCE(r.start_point, ''), COALESCE(r.end_point, '')
		FROM road_segment r
		LEFT JOIN segment_geo g ON g.segment_id = r.road_segment_id
		WHERE g.segment_id IS NULL
		  AND COALESCE(r.start_point, '') <> ''
		  AND COALESCE(r.end_point, '') <> ''
		ORDER BY r.road_segment_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]SegmentGeoTarget, 0, 20)
	for rows.Next() {
		var item SegmentGeoTarget
		if err := rows.Scan(&item.SegmentID, &item.StartName, &item.EndName); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// SaveSegmentGeo 保存路段的起终点坐标。
func (s *Store) SaveSegmentGeo(ctx context.Context, segmentID int, startLng, startLat, endLng, endLat float64) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO segment_geo (segment_id, start_lng, start_lat, end_lng, end_lat, updated_at)
		VALUES ($1, $2, $3, $4, $5, now())
		ON CONFLICT (segment_id) DO UPDATE SET
			start_lng = EXCLUDED.start_lng,
			start_lat = EXCLUDED.start_lat,
			end_lng   = EXCLUDED.end_lng,
			end_lat   = EXCLUDED.end_lat,
			updated_at = now()`,
		segmentID, startLng, startLat, endLng, endLat)
	return err
}

type SegmentBasic struct {
	SegmentID  int
	Name       string
	SpeedLimit int
}

// ListSegmentsBasic 返回所有路段(模拟采集时不依赖坐标)。
func (s *Store) ListSegmentsBasic(ctx context.Context) ([]SegmentBasic, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT road_segment_id, road_segment_name, speed_limit
		FROM road_segment
		ORDER BY road_segment_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]SegmentBasic, 0, 20)
	for rows.Next() {
		var item SegmentBasic
		if err := rows.Scan(&item.SegmentID, &item.Name, &item.SpeedLimit); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

type SegmentWithGeo struct {
	SegmentID  int
	Name       string
	SpeedLimit int
	StartLng   float64
	StartLat   float64
	EndLng     float64
	EndLat     float64
}

// SegmentsWithGeo 返回已配置坐标的路段。
func (s *Store) SegmentsWithGeo(ctx context.Context) ([]SegmentWithGeo, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT r.road_segment_id,
		       r.road_segment_name,
		       r.speed_limit,
		       g.start_lng::float8,
		       g.start_lat::float8,
		       g.end_lng::float8,
		       g.end_lat::float8
		FROM segment_geo g
		JOIN road_segment r ON r.road_segment_id = g.segment_id
		ORDER BY r.road_segment_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]SegmentWithGeo, 0, 20)
	for rows.Next() {
		var item SegmentWithGeo
		if err := rows.Scan(&item.SegmentID, &item.Name, &item.SpeedLimit,
			&item.StartLng, &item.StartLat, &item.EndLng, &item.EndLat); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// InsertSegmentStatus 写入一次采集结果。
func (s *Store) InsertSegmentStatus(ctx context.Context, segmentID int, ts time.Time, status string,
	speed, ratio float64, durationS, distanceM int, source string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO segment_status
		    (segment_id, ts, status, speed, ratio, duration_s, distance_m, source)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		segmentID, ts, status, speed, ratio, durationS, distanceM, source)
	return err
}

type RealtimeStatus struct {
	SegmentID   int       `json:"segment_id"`
	SegmentName string    `json:"segment_name"`
	TS          time.Time `json:"ts"`
	Status      string    `json:"status"`
	Speed       float64   `json:"speed"`
	Ratio       float64   `json:"ratio"`
	Source      string    `json:"source"`
}

// LatestSegmentStatus 返回每个路段最新一条路况。
func (s *Store) LatestSegmentStatus(ctx context.Context) ([]RealtimeStatus, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT segment_id, segment_name, ts, status, speed, ratio, source
		FROM v_realtime_latest
		ORDER BY segment_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]RealtimeStatus, 0, 20)
	for rows.Next() {
		var item RealtimeStatus
		if err := rows.Scan(&item.SegmentID, &item.SegmentName, &item.TS,
			&item.Status, &item.Speed, &item.Ratio, &item.Source); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

type RealtimeHourlyItem struct {
	Hour     int     `json:"hour"`
	AvgSpeed float64 `json:"avg_speed"`
	Samples  int64   `json:"samples"`
}

type RealtimeHourly struct {
	Days    int                  `json:"days"`
	Sources []string             `json:"sources"`
	Items   []RealtimeHourlyItem `json:"items"`
}

// RealtimeHourlySpeed 按小时聚合最近 N 天的实时采集速度(数据从开始采集时累积)。
func (s *Store) RealtimeHourlySpeed(ctx context.Context, days int) (*RealtimeHourly, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT EXTRACT(HOUR FROM ts AT TIME ZONE 'Asia/Shanghai')::int AS hour,
		       ROUND(AVG(speed), 1)::float8 AS avg_speed,
		       COUNT(*) AS samples,
		       array_agg(DISTINCT source) AS sources
		FROM segment_status
		WHERE ts >= now() - make_interval(days => $1)
		GROUP BY 1
		ORDER BY 1`, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := &RealtimeHourly{Days: days, Sources: []string{}, Items: []RealtimeHourlyItem{}}
	seen := map[string]bool{}
	for rows.Next() {
		var (
			item    RealtimeHourlyItem
			sources []string
		)
		if err := rows.Scan(&item.Hour, &item.AvgSpeed, &item.Samples, &sources); err != nil {
			return nil, err
		}
		out.Items = append(out.Items, item)
		for _, src := range sources {
			if !seen[src] {
				seen[src] = true
				out.Sources = append(out.Sources, src)
			}
		}
	}
	return out, rows.Err()
}

func (s *Store) LastStatuses(ctx context.Context, segmentID, n int) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT status
		FROM segment_status
		WHERE segment_id = $1
		ORDER BY ts DESC
		LIMIT $2`, segmentID, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]string, 0, n)
	for rows.Next() {
		var status string
		if err := rows.Scan(&status); err != nil {
			return nil, err
		}
		out = append(out, status)
	}
	return out, rows.Err()
}

// OpenEventExists 判断路段是否存在任何未结束的拥堵事件(人工录入或自动生成)。
func (s *Store) OpenEventExists(ctx context.Context, segmentID int) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM congestion_event
			WHERE road_segment_id = $1
			  AND end_time IS NULL)`, segmentID).Scan(&exists)
	return exists, err
}

// EvaluateAutoEvent 根据最近 3 次路况自动开启/结束拥堵事件。
func (s *Store) EvaluateAutoEvent(ctx context.Context, segmentID int, latestStatus string) error {
	statuses, err := s.LastStatuses(ctx, segmentID, 3)
	if err != nil {
		return err
	}

	// 状态刚变为"严重拥堵"时,给关注该路段的用户发告警(只在跃迁时发一次)
	if latestStatus == "严重拥堵" && (len(statuses) < 2 || statuses[1] != "严重拥堵") {
		_ = s.AddAlertsForSegment(ctx, segmentID, "严重拥堵", 5, "实时路况变为严重拥堵，请关注通行", nil)
	}

	if len(statuses) < 3 {
		return nil
	}

	allIn := func(want ...string) bool {
		for _, st := range statuses {
			matched := false
			for _, w := range want {
				if st == w {
					matched = true
					break
				}
			}
			if !matched {
				return false
			}
		}
		return true
	}

	open, err := s.OpenEventExists(ctx, segmentID)
	if err != nil {
		return err
	}

	if !open && allIn("拥堵", "严重拥堵") {
		level := 4
		if latestStatus == "严重拥堵" {
			level = 5
		}
		var eventID int64
		err := s.pool.QueryRow(ctx, `
			INSERT INTO congestion_event (road_segment_id, start_time, level, cause)
			VALUES ($1, now(), $2, $3)
			RETURNING event_id`, segmentID, level, AutoCongestionCause).Scan(&eventID)
		if err != nil {
			return err
		}
		_ = s.AddAlertsForSegment(ctx, segmentID, "自动拥堵", level,
			fmt.Sprintf("连续 3 轮拥堵，自动生成拥堵事件（等级 %d）", level), &eventID)
		return nil
	}

	if open && allIn("畅通") {
		_, err := s.pool.Exec(ctx, `
			UPDATE congestion_event
			SET end_time = now()
			WHERE road_segment_id = $1
			  AND end_time IS NULL
			  AND cause = $2`, segmentID, AutoCongestionCause)
		return err
	}

	return nil
}

// CleanupSegmentStatus 删除超过保留期的历史路况。
func (s *Store) CleanupSegmentStatus(ctx context.Context, days int) error {
	_, err := s.pool.Exec(ctx, `
		DELETE FROM segment_status
		WHERE ts < now() - make_interval(days => $1)`, days)
	return err
}
