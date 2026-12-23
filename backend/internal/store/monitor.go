package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ---------------- 关注路段 ----------------

type WatchItem struct {
	SegmentID   int        `json:"segment_id"`
	SegmentName string     `json:"segment_name"`
	Status      string     `json:"status"`
	Speed       float64    `json:"speed"`
	Ratio       float64    `json:"ratio"`
	TS          *time.Time `json:"ts"`
}

func (s *Store) ListWatch(ctx context.Context, userID int) ([]WatchItem, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT w.segment_id,
		       r.road_segment_name,
		       COALESCE(v.status, ''),
		       COALESCE(v.speed, 0)::float8,
		       COALESCE(v.ratio, 0)::float8,
		       v.ts
		FROM segment_watch w
		JOIN road_segment r ON r.road_segment_id = w.segment_id
		LEFT JOIN v_realtime_latest v ON v.segment_id = w.segment_id
		WHERE w.user_id = $1
		ORDER BY w.segment_id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]WatchItem, 0, 8)
	for rows.Next() {
		var (
			item WatchItem
			ts   sql.NullTime
		)
		if err := rows.Scan(&item.SegmentID, &item.SegmentName, &item.Status,
			&item.Speed, &item.Ratio, &ts); err != nil {
			return nil, err
		}
		if ts.Valid {
			t := ts.Time
			item.TS = &t
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) AddWatch(ctx context.Context, userID, segmentID int) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO segment_watch (user_id, segment_id)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING`, userID, segmentID)
	return err
}

func (s *Store) RemoveWatch(ctx context.Context, userID, segmentID int) error {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM segment_watch WHERE user_id = $1 AND segment_id = $2`, userID, segmentID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------- 告警通知 ----------------

type AlertItem struct {
	AlertID        int64     `json:"alert_id"`
	SegmentID      int       `json:"segment_id"`
	SegmentName    string    `json:"segment_name"`
	AlertType      string    `json:"alert_type"`
	Level          int       `json:"level"`
	Message        string    `json:"message"`
	RelatedEventID *int64    `json:"related_event_id"`
	IsRead         bool      `json:"is_read"`
	CreatedAt      time.Time `json:"created_at"`
}

func (s *Store) ListAlerts(ctx context.Context, userID, limit int) ([]AlertItem, int64, error) {
	var unread int64
	if err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM alert WHERE user_id = $1 AND NOT is_read`, userID).Scan(&unread); err != nil {
		return nil, 0, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT a.alert_id,
		       a.segment_id,
		       COALESCE(r.road_segment_name, ''),
		       a.alert_type,
		       COALESCE(a.level, 0),
		       a.message,
		       a.related_event_id,
		       a.is_read,
		       a.created_at
		FROM alert a
		JOIN road_segment r ON r.road_segment_id = a.segment_id
		WHERE a.user_id = $1
		ORDER BY a.created_at DESC
		LIMIT $2`, userID, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]AlertItem, 0, limit)
	for rows.Next() {
		var (
			item AlertItem
			eid  sql.NullInt64
		)
		if err := rows.Scan(&item.AlertID, &item.SegmentID, &item.SegmentName, &item.AlertType,
			&item.Level, &item.Message, &eid, &item.IsRead, &item.CreatedAt); err != nil {
			return nil, 0, err
		}
		if eid.Valid {
			v := eid.Int64
			item.RelatedEventID = &v
		}
		out = append(out, item)
	}
	return out, unread, rows.Err()
}

func (s *Store) MarkAlertRead(ctx context.Context, userID int, alertID int64) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE alert SET is_read = true WHERE alert_id = $1 AND user_id = $2`, alertID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) MarkAllAlertsRead(ctx context.Context, userID int) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE alert SET is_read = true WHERE user_id = $1 AND NOT is_read`, userID)
	return err
}

// AddAlertsForSegment 给关注了该路段的所有用户生成一条告警(没有关注者则不生成)。
func (s *Store) AddAlertsForSegment(ctx context.Context, segmentID int, alertType string, level int,
	detail string, eventID *int64) error {
	var name string
	err := s.pool.QueryRow(ctx, `
		SELECT road_segment_name FROM road_segment WHERE road_segment_id = $1`, segmentID).Scan(&name)
	if err != nil {
		return err
	}

	msg := fmt.Sprintf("%s：%s", name, detail)
	if r := []rune(msg); len(r) > 200 {
		msg = string(r[:200])
	}

	var ev any
	if eventID != nil {
		ev = *eventID
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO alert (user_id, segment_id, alert_type, level, message, related_event_id)
		SELECT user_id, $1, $2, $3, $4, $5
		FROM segment_watch
		WHERE segment_id = $1`, segmentID, alertType, level, msg, ev)
	return err
}

// ---------------- 真实天气 ----------------

type WeatherDay struct {
	Date        string  `json:"date"`
	Condition   string  `json:"condition"`
	Temperature float64 `json:"temperature"`
	Rainfall    float64 `json:"rainfall"`
	Source      string  `json:"source"`
}

func scanWeatherRows(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
}) ([]WeatherDay, error) {
	out := make([]WeatherDay, 0, 8)
	for rows.Next() {
		var (
			item WeatherDay
			d    time.Time
		)
		if err := rows.Scan(&d, &item.Condition, &item.Temperature, &item.Rainfall, &item.Source); err != nil {
			return nil, err
		}
		item.Date = d.Format("2006-01-02")
		out = append(out, item)
	}
	return out, rows.Err()
}

// TodayWeather 今天(或最近一天)的真实天气。
func (s *Store) TodayWeather(ctx context.Context) (*WeatherDay, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT weather_date, condition, COALESCE(temperature, 0)::float8, rainfall::float8, source
		FROM weather
		WHERE weather_date <= (now() AT TIME ZONE 'Asia/Shanghai')::date
		ORDER BY weather_date DESC
		LIMIT 1`)
	var (
		item WeatherDay
		d    time.Time
	)
	if err := row.Scan(&d, &item.Condition, &item.Temperature, &item.Rainfall, &item.Source); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	item.Date = d.Format("2006-01-02")
	return &item, nil
}

// RecentWeather 最近 N 天的天气(按日期倒序)。
func (s *Store) RecentWeather(ctx context.Context, days int) ([]WeatherDay, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT weather_date, condition, COALESCE(temperature, 0)::float8, rainfall::float8, source
		FROM weather
		WHERE weather_date <= (now() AT TIME ZONE 'Asia/Shanghai')::date
		ORDER BY weather_date DESC
		LIMIT $1`, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanWeatherRows(rows)
}

// ---------------- 真实路况历史趋势 ----------------

type TrendPoint struct {
	Hour      int     `json:"hour"`
	AvgSpeed  float64 `json:"avg_speed"`
	AvgRatio  float64 `json:"avg_ratio"`
	Samples   int64   `json:"samples"`
	Congested int64   `json:"congested"` // 拥堵 + 严重拥堵
	Severe    int64   `json:"severe"`
}

func (s *Store) RealtimeTrend(ctx context.Context, days int) ([]TrendPoint, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT EXTRACT(HOUR FROM ts AT TIME ZONE 'Asia/Shanghai')::int AS hour,
		       ROUND(AVG(speed), 1)::float8 AS avg_speed,
		       ROUND(AVG(ratio), 2)::float8 AS avg_ratio,
		       COUNT(*) AS samples,
		       COUNT(*) FILTER (WHERE status IN ('拥堵', '严重拥堵')) AS congested,
		       COUNT(*) FILTER (WHERE status = '严重拥堵') AS severe
		FROM segment_status
		WHERE source = 'amap_driving'
		  AND ts >= now() - make_interval(days => $1)
		GROUP BY 1
		ORDER BY 1`, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]TrendPoint, 0, 24)
	for rows.Next() {
		var item TrendPoint
		if err := rows.Scan(&item.Hour, &item.AvgSpeed, &item.AvgRatio,
			&item.Samples, &item.Congested, &item.Severe); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ---------------- 性能压测:分区裁剪 ----------------

func (s *Store) BenchmarkPartition(ctx context.Context, month string) (string, error) {
	start, err := time.ParseInLocation("2006-01", month, shanghaiLoc)
	if err != nil {
		return "", fmt.Errorf("月份格式应为 YYYY-MM")
	}
	end := start.AddDate(0, 1, 0)

	rows, err := s.pool.Query(ctx, `
		EXPLAIN (ANALYZE, BUFFERS, FORMAT TEXT)
		SELECT COUNT(*) FROM pass_record
		WHERE pass_time >= $1 AND pass_time < $2`, start, end)
	if err != nil {
		return "", err
	}
	defer rows.Close()

	lines := make([]string, 0, 16)
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return "", err
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	return strings.Join(lines, "\n"), nil
}
