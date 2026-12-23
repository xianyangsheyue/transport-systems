package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Store 封装所有分析查询,只负责 SQL 和结果映射,不关心 HTTP。
type Store struct {
	pool       *pgxpool.Pool
	nl2sqlPool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// SetNL2SQLPool 为 NL2SQL 绑定独立的只读最小权限连接池（未设置时回退主连接池）。
func (s *Store) SetNL2SQLPool(pool *pgxpool.Pool) {
	s.nl2sqlPool = pool
}

func (s *Store) nl2sqlDB() *pgxpool.Pool {
	if s.nl2sqlPool != nil {
		return s.nl2sqlPool
	}
	return s.pool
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
		SELECT hour_of_day, pass_count
		FROM v_hourly_flow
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
		SELECT hour_of_day, avg_speed, pass_count
		FROM v_hourly_speed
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
		SELECT day_type, pass_count, avg_speed
		FROM v_day_type_comparison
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
		SELECT month, pass_count
		FROM v_monthly_trend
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
		SELECT road_segment_name, event_count, avg_level, avg_duration_min
		FROM v_congestion_ranking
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
		SELECT cause, event_count, pct
		FROM v_congestion_causes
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
		SELECT condition, pass_count, avg_speed
		FROM v_weather_speed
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
		SELECT district_name, pass_count, avg_speed
		FROM v_district_ranking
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
		SELECT vehicle_type, pass_count, pct
		FROM v_vehicle_type_share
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
		SELECT checkpoint_name, road_segment_name, pass_count
		FROM v_checkpoint_top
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
