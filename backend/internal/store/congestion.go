package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

var (
	ErrNotFound      = errors.New("记录不存在")
	ErrAlreadyClosed = errors.New("该事件已经结束")
)

type CongestionEvent struct {
	EventID         int64      `json:"event_id"`
	RoadSegmentID   int        `json:"road_segment_id"`
	RoadSegmentName string     `json:"road_segment_name"`
	StartTime       time.Time  `json:"start_time"`
	EndTime         *time.Time `json:"end_time"`
	Level           int        `json:"level"`
	Cause           string     `json:"cause"`
	Status          string     `json:"status"` // open / closed
}

type CreateCongestionInput struct {
	RoadSegmentID int
	StartTime     *time.Time
	Level         int
	Cause         string
}

const congestionSelect = `
	SELECT c.event_id,
	       c.road_segment_id,
	       s.road_segment_name,
	       c.start_time,
	       c.end_time,
	       c.level,
	       COALESCE(c.cause, ''),
	       CASE WHEN c.end_time IS NULL THEN 'open' ELSE 'closed' END
	FROM congestion_event c
	JOIN road_segment s ON s.road_segment_id = c.road_segment_id`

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

// GetCongestion 按 ID 查询单条事件。
func (s *Store) GetCongestion(ctx context.Context, id int64) (*CongestionEvent, error) {
	row := s.pool.QueryRow(ctx, congestionSelect+` WHERE c.event_id = $1`, id)
	item, err := scanCongestion(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &item, nil
}

// CreateCongestion 新增一条拥堵事件,start_time 为空时用数据库当前时间。
func (s *Store) CreateCongestion(ctx context.Context, in CreateCongestionInput) (*CongestionEvent, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO congestion_event (road_segment_id, start_time, level, cause)
		VALUES ($1, COALESCE($2, now()), $3, NULLIF($4, ''))
		RETURNING event_id`,
		in.RoadSegmentID, in.StartTime, in.Level, in.Cause).Scan(&id)
	if err != nil {
		return nil, err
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
		item    CongestionEvent
		endTime sql.NullTime
	)
	err := row.Scan(
		&item.EventID,
		&item.RoadSegmentID,
		&item.RoadSegmentName,
		&item.StartTime,
		&endTime,
		&item.Level,
		&item.Cause,
		&item.Status,
	)
	if err != nil {
		return item, err
	}
	if endTime.Valid {
		item.EndTime = &endTime.Time
	}
	return item, nil
}
