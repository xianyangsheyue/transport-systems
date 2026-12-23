package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	ErrNotFound      = errors.New("记录不存在")
	ErrAlreadyClosed = errors.New("该事件已经结束")
)

type CongestionEvent struct {
	EventID         int64      `json:"event_id"`
	RoadSegmentID   int        `json:"road_segment_id"`
	RoadSegmentName string     `json:"road_segment_name"`
	ReporterID      *int       `json:"reporter_id"`
	ReporterName    string     `json:"reporter_name"`
	StartTime       time.Time  `json:"start_time"`
	EndTime         *time.Time `json:"end_time"`
	Level           int        `json:"level"`
	Cause           string     `json:"cause"`
	Description     string     `json:"description"`
	Status          string     `json:"status"` // open / closed
}

type CreateCongestionInput struct {
	RoadSegmentID int
	StartTime     *time.Time
	Level         int
	Cause         string
	Description   string
	ReporterID    *int
}

type UpdateCongestionInput struct {
	RoadSegmentID int
	Level         int
	Cause         string
	Description   string
}

const congestionSelect = `
	SELECT c.event_id,
	       c.road_segment_id,
	       s.road_segment_name,
	       c.reporter_id,
	       COALESCE(u.username, ''),
	       c.start_time,
	       c.end_time,
	       c.level,
	       COALESCE(c.cause, ''),
	       COALESCE(c.description, ''),
	       CASE WHEN c.end_time IS NULL THEN 'open' ELSE 'closed' END
	FROM congestion_event c
	JOIN road_segment s ON s.road_segment_id = c.road_segment_id
	LEFT JOIN sys_user u ON u.user_id = c.reporter_id`

// ListCongestion 分页查询拥堵事件。status 可为 "" / "open" / "closed",level 为 0 表示不限。
func (s *Store) ListCongestion(ctx context.Context, status string, level, page, size int) ([]CongestionEvent, int64, error) {
	var total int64
	if err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM congestion_event c
		WHERE ($1 = '' OR ($1 = 'open' AND c.end_time IS NULL) OR ($1 = 'closed' AND c.end_time IS NOT NULL))
		  AND ($2 = 0 OR c.level = $2)`, status, level).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * size
	rows, err := s.pool.Query(ctx, congestionSelect+`
		WHERE ($1 = '' OR ($1 = 'open' AND c.end_time IS NULL) OR ($1 = 'closed' AND c.end_time IS NOT NULL))
		  AND ($2 = 0 OR c.level = $2)
		ORDER BY c.start_time DESC
		LIMIT $3 OFFSET $4`, status, level, size, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]CongestionEvent, 0, size)
	for rows.Next() {
		item, err := scanCongestion(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, item)
	}
	return out, total, rows.Err()
}

// RecentReports 用户上报的最新事件。
func (s *Store) RecentReports(ctx context.Context, limit int) ([]CongestionEvent, error) {
	rows, err := s.pool.Query(ctx, congestionSelect+`
		WHERE c.reporter_id IS NOT NULL
		ORDER BY c.start_time DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]CongestionEvent, 0, limit)
	for rows.Next() {
		item, err := scanCongestion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// TodayReportCount 今日用户上报数量。
func (s *Store) TodayReportCount(ctx context.Context) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM congestion_event
		WHERE reporter_id IS NOT NULL
		  AND (start_time AT TIME ZONE 'Asia/Shanghai')::date
		      = (now() AT TIME ZONE 'Asia/Shanghai')::date`).Scan(&n)
	return n, err
}

// GetCongestion 按 ID 查询单条事件。
func (s *Store) GetCongestion(ctx context.Context, id int64) (*CongestionEvent, error) {
	row := s.pool.QueryRow(ctx, congestionSelect+` WHERE c.event_id = $1`, id)
	item, err := scanCongestion(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &item, nil
}

// CreateCongestion 新增一条拥堵/事故事件,start_time 为空时用数据库当前时间。
func (s *Store) CreateCongestion(ctx context.Context, in CreateCongestionInput) (*CongestionEvent, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO congestion_event (road_segment_id, start_time, level, cause, description, reporter_id)
		VALUES ($1, COALESCE($2, now()), $3, NULLIF($4, ''), NULLIF($5, ''), $6)
		RETURNING event_id`,
		in.RoadSegmentID, in.StartTime, in.Level, in.Cause, in.Description, in.ReporterID).Scan(&id)
	if err != nil {
		return nil, err
	}
	return s.GetCongestion(ctx, id)
}

// UpdateCongestion 修改事件内容(路段、等级、原因、描述)。
func (s *Store) UpdateCongestion(ctx context.Context, id int64, in UpdateCongestionInput) (*CongestionEvent, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE congestion_event
		SET road_segment_id = $1,
		    level = $2,
		    cause = NULLIF($3, ''),
		    description = NULLIF($4, '')
		WHERE event_id = $5`,
		in.RoadSegmentID, in.Level, in.Cause, in.Description, id)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return s.GetCongestion(ctx, id)
}

// CloseCongestion 结束事件。已经结束时返回 ErrAlreadyClosed,不存在返回 ErrNotFound。
func (s *Store) CloseCongestion(ctx context.Context, id int64) (*CongestionEvent, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE congestion_event
		SET end_time = now()
		WHERE event_id = $1 AND end_time IS NULL`, id)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM congestion_event WHERE event_id = $1)`, id).Scan(&exists); err != nil {
			return nil, err
		}
		if !exists {
			return nil, ErrNotFound
		}
		return nil, ErrAlreadyClosed
	}
	return s.GetCongestion(ctx, id)
}

// DeleteCongestion 删除事件。
func (s *Store) DeleteCongestion(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM congestion_event WHERE event_id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

type congestionScanner interface {
	Scan(dest ...any) error
}

func scanCongestion(row congestionScanner) (CongestionEvent, error) {
	var (
		item       CongestionEvent
		endTime    sql.NullTime
		reporterID sql.NullInt64
	)
	err := row.Scan(
		&item.EventID,
		&item.RoadSegmentID,
		&item.RoadSegmentName,
		&reporterID,
		&item.ReporterName,
		&item.StartTime,
		&endTime,
		&item.Level,
		&item.Cause,
		&item.Description,
		&item.Status,
	)
	if err != nil {
		return item, err
	}
	if endTime.Valid {
		item.EndTime = &endTime.Time
	}
	if reporterID.Valid {
		v := int(reporterID.Int64)
		item.ReporterID = &v
	}
	return item, nil
}
