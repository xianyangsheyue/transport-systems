package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Store 封装所有分析查询,只负责 SQL 和结果映射,不关心 HTTP。
type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Ping 返回数据库当前时间,用于连通性检查。
func (s *Store) Ping(ctx context.Context) (time.Time, error) {
	var now time.Time
	err := s.pool.QueryRow(ctx, "SELECT now()").Scan(&now)
	return now, err
}

// ------------------------------------------------------------
// 查询 1:全天各小时过车量
// ------------------------------------------------------------

type HourlyFlow struct {
	HourOfDay int   `json:"hour_of_day"`
	PassCount int64 `json:"pass_count"`
}

func (s *Store) HourlyFlow(ctx context.Context) ([]HourlyFlow, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT EXTRACT(HOUR FROM pass_time AT TIME ZONE 'Asia/Shanghai')::int AS hour_of_day,
		       COUNT(*) AS pass_count
		FROM pass_record
		WHERE pass_time >= TIMESTAMPTZ '2026-01-01 00:00:00+08'
		  AND pass_time <  TIMESTAMPTZ '2027-01-01 00:00:00+08'
		GROUP BY 1
		ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]HourlyFlow, 0, 24)
	for rows.Next() {
		var item HourlyFlow
		if err := rows.Scan(&item.HourOfDay, &item.PassCount); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ------------------------------------------------------------
// 查询 2:全天各小时平均车速
// ------------------------------------------------------------

type HourlySpeed struct {
	HourOfDay int     `json:"hour_of_day"`
	AvgSpeed  float64 `json:"avg_speed"`
	PassCount int64   `json:"pass_count"`
}

func (s *Store) HourlySpeed(ctx context.Context) ([]HourlySpeed, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT EXTRACT(HOUR FROM pass_time AT TIME ZONE 'Asia/Shanghai')::int AS hour_of_day,
		       ROUND(AVG(speed), 1)::float8 AS avg_speed,
		       COUNT(*) AS pass_count
		FROM pass_record
		WHERE pass_time >= TIMESTAMPTZ '2026-01-01 00:00:00+08'
		  AND pass_time <  TIMESTAMPTZ '2027-01-01 00:00:00+08'
		GROUP BY 1
		ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]HourlySpeed, 0, 24)
	for rows.Next() {
		var item HourlySpeed
		if err := rows.Scan(&item.HourOfDay, &item.AvgSpeed, &item.PassCount); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ------------------------------------------------------------
// 查询 3:工作日 vs 周末
// ------------------------------------------------------------

type DayTypeComparison struct {
	DayType   string  `json:"day_type"`
	PassCount int64   `json:"pass_count"`
	AvgSpeed  float64 `json:"avg_speed"`
}

func (s *Store) DayTypeComparison(ctx context.Context) ([]DayTypeComparison, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT CASE
		           WHEN EXTRACT(ISODOW FROM pass_time AT TIME ZONE 'Asia/Shanghai') IN (6, 7)
		           THEN '周末' ELSE '工作日' END AS day_type,
		       COUNT(*) AS pass_count,
		       ROUND(AVG(speed), 1)::float8 AS avg_speed
		FROM pass_record
		WHERE pass_time >= TIMESTAMPTZ '2026-01-01 00:00:00+08'
		  AND pass_time <  TIMESTAMPTZ '2027-01-01 00:00:00+08'
		GROUP BY 1
		ORDER BY 1 DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]DayTypeComparison, 0, 2)
	for rows.Next() {
		var item DayTypeComparison
		if err := rows.Scan(&item.DayType, &item.PassCount, &item.AvgSpeed); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ------------------------------------------------------------
// 查询 4:月度流量趋势
// ------------------------------------------------------------

type MonthlyTrend struct {
	Month     string `json:"month"` // 形如 2026-01,前端直接当坐标轴标签
	PassCount int64  `json:"pass_count"`
}

func (s *Store) MonthlyTrend(ctx context.Context) ([]MonthlyTrend, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT TO_CHAR(pass_time AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM') AS month,
		       COUNT(*) AS pass_count
		FROM pass_record
		WHERE pass_time >= TIMESTAMPTZ '2026-01-01 00:00:00+08'
		  AND pass_time <  TIMESTAMPTZ '2027-01-01 00:00:00+08'
		GROUP BY 1
		ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]MonthlyTrend, 0, 12)
	for rows.Next() {
		var item MonthlyTrend
		if err := rows.Scan(&item.Month, &item.PassCount); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ------------------------------------------------------------
// 查询 5:拥堵最严重的路段 Top 10
// ------------------------------------------------------------

type CongestionTop struct {
	RoadSegmentName string  `json:"road_segment_name"`
	EventCount      int64   `json:"event_count"`
	AvgLevel        float64 `json:"avg_level"`
	AvgDurationMin  float64 `json:"avg_duration_min"`
}

func (s *Store) CongestionTop(ctx context.Context) ([]CongestionTop, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT s.road_segment_name,
		       COUNT(*) AS event_count,
		       ROUND(AVG(c.level), 1)::float8 AS avg_level,
		       ROUND(AVG(EXTRACT(EPOCH FROM (c.end_time - c.start_time)) / 60), 1)::float8 AS avg_duration_min
		FROM congestion_event c
		JOIN road_segment s ON s.road_segment_id = c.road_segment_id
		WHERE c.start_time >= TIMESTAMPTZ '2026-01-01 00:00:00+08'
		  AND c.start_time <  TIMESTAMPTZ '2027-01-01 00:00:00+08'
		GROUP BY s.road_segment_id, s.road_segment_name
		ORDER BY event_count DESC, avg_level DESC
		LIMIT 10`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]CongestionTop, 0, 10)
	for rows.Next() {
		var item CongestionTop
		if err := rows.Scan(&item.RoadSegmentName, &item.EventCount, &item.AvgLevel, &item.AvgDurationMin); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ------------------------------------------------------------
// 查询 6:拥堵原因构成
// ------------------------------------------------------------

type CongestionCause struct {
	Cause      string  `json:"cause"`
	EventCount int64   `json:"event_count"`
	Pct        float64 `json:"pct"`
}

func (s *Store) CongestionCauses(ctx context.Context) ([]CongestionCause, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT COALESCE(cause, '未填写') AS cause,
		       COUNT(*) AS event_count,
		       ROUND(100.0 * COUNT(*) / SUM(COUNT(*)) OVER (), 1)::float8 AS pct
		FROM congestion_event
		WHERE start_time >= TIMESTAMPTZ '2026-01-01 00:00:00+08'
		  AND start_time <  TIMESTAMPTZ '2027-01-01 00:00:00+08'
		GROUP BY cause
		ORDER BY event_count DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]CongestionCause, 0, 5)
	for rows.Next() {
		var item CongestionCause
		if err := rows.Scan(&item.Cause, &item.EventCount, &item.Pct); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ------------------------------------------------------------
// 查询 7:天气对平均车速的影响
// ------------------------------------------------------------

type WeatherSpeed struct {
	Condition string  `json:"condition"`
	PassCount int64   `json:"pass_count"`
	AvgSpeed  float64 `json:"avg_speed"`
}

func (s *Store) WeatherSpeed(ctx context.Context) ([]WeatherSpeed, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT w.condition,
		       COUNT(*) AS pass_count,
		       ROUND(AVG(p.speed), 1)::float8 AS avg_speed
		FROM pass_record p
		JOIN weather w
		  ON w.weather_date = (p.pass_time AT TIME ZONE 'Asia/Shanghai')::date
		WHERE p.pass_time >= TIMESTAMPTZ '2026-01-01 00:00:00+08'
		  AND p.pass_time <  TIMESTAMPTZ '2027-01-01 00:00:00+08'
		GROUP BY w.condition
		ORDER BY avg_speed DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]WeatherSpeed, 0, 5)
	for rows.Next() {
		var item WeatherSpeed
		if err := rows.Scan(&item.Condition, &item.PassCount, &item.AvgSpeed); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ------------------------------------------------------------
// 查询 8:各行政区过车量排名
// ------------------------------------------------------------

type DistrictRanking struct {
	DistrictName string  `json:"district_name"`
	PassCount    int64   `json:"pass_count"`
	AvgSpeed     float64 `json:"avg_speed"`
}

func (s *Store) DistrictRanking(ctx context.Context) ([]DistrictRanking, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT district.region_name AS district_name,
		       COUNT(*) AS pass_count,
		       ROUND(AVG(p.speed), 1)::float8 AS avg_speed
		FROM pass_record p
		JOIN checkpoint c    ON c.checkpoint_id = p.checkpoint_id
		JOIN road_segment s  ON s.road_segment_id = c.road_segment_id
		JOIN region area     ON area.region_id = s.region_id
		JOIN region district ON district.region_id = area.parent_region_id
		WHERE p.pass_time >= TIMESTAMPTZ '2026-01-01 00:00:00+08'
		  AND p.pass_time <  TIMESTAMPTZ '2027-01-01 00:00:00+08'
		GROUP BY district.region_id, district.region_name
		ORDER BY pass_count DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]DistrictRanking, 0, 6)
	for rows.Next() {
		var item DistrictRanking
		if err := rows.Scan(&item.DistrictName, &item.PassCount, &item.AvgSpeed); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ------------------------------------------------------------
// 查询 9:车型构成
// ------------------------------------------------------------

type VehicleTypeShare struct {
	VehicleType string  `json:"vehicle_type"`
	PassCount   int64   `json:"pass_count"`
	Pct         float64 `json:"pct"`
}

func (s *Store) VehicleTypes(ctx context.Context) ([]VehicleTypeShare, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT v.vehicle_type,
		       COUNT(*) AS pass_count,
		       ROUND(100.0 * COUNT(*) / SUM(COUNT(*)) OVER (), 1)::float8 AS pct
		FROM pass_record p
		JOIN vehicle v ON v.vehicle_id = p.vehicle_id
		GROUP BY v.vehicle_type
		ORDER BY pass_count DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]VehicleTypeShare, 0, 3)
	for rows.Next() {
		var item VehicleTypeShare
		if err := rows.Scan(&item.VehicleType, &item.PassCount, &item.Pct); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ------------------------------------------------------------
// 查询 10:最繁忙的卡口 Top 10
// ------------------------------------------------------------

type CheckpointTop struct {
	CheckpointName  string `json:"checkpoint_name"`
	RoadSegmentName string `json:"road_segment_name"`
	PassCount       int64  `json:"pass_count"`
}

func (s *Store) CheckpointTop(ctx context.Context) ([]CheckpointTop, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT c.checkpoint_name,
		       s.road_segment_name,
		       COUNT(*) AS pass_count
		FROM pass_record p
		JOIN checkpoint c   ON c.checkpoint_id = p.checkpoint_id
		JOIN road_segment s ON s.road_segment_id = c.road_segment_id
		GROUP BY c.checkpoint_id, c.checkpoint_name, s.road_segment_name
		ORDER BY pass_count DESC
		LIMIT 10`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]CheckpointTop, 0, 10)
	for rows.Next() {
		var item CheckpointTop
		if err := rows.Scan(&item.CheckpointName, &item.RoadSegmentName, &item.PassCount); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
