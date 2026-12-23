package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5"
)

// ---------------- 区域下拉 ----------------

type RegionOption struct {
	ID       int    `json:"region_id"`
	Name     string `json:"region_name"`
	Type     string `json:"region_type"`
	ParentID *int   `json:"parent_region_id"`
}

func (s *Store) Regions(ctx context.Context) ([]RegionOption, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT region_id, region_name, region_type, parent_region_id
		FROM region
		ORDER BY region_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]RegionOption, 0, 20)
	for rows.Next() {
		var (
			item   RegionOption
			parent sql.NullInt64
		)
		if err := rows.Scan(&item.ID, &item.Name, &item.Type, &parent); err != nil {
			return nil, err
		}
		if parent.Valid {
			v := int(parent.Int64)
			item.ParentID = &v
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ---------------- 路段管理 ----------------

type SegmentRow struct {
	ID         int     `json:"road_segment_id"`
	RegionID   int     `json:"region_id"`
	RegionName string  `json:"region_name"`
	Name       string  `json:"road_segment_name"`
	StartPoint string  `json:"start_point"`
	EndPoint   string  `json:"end_point"`
	LengthM    float64 `json:"length_m"`
	SpeedLimit int     `json:"speed_limit"`
	LaneCount  int     `json:"lane_count"`
}

type SegmentInput struct {
	RegionID   int     `json:"region_id"`
	Name       string  `json:"road_segment_name"`
	StartPoint string  `json:"start_point"`
	EndPoint   string  `json:"end_point"`
	LengthM    float64 `json:"length_m"`
	SpeedLimit int     `json:"speed_limit"`
	LaneCount  int     `json:"lane_count"`
}

const segmentSelect = `
	SELECT s.road_segment_id,
	       s.region_id,
	       COALESCE(r.region_name, ''),
	       s.road_segment_name,
	       COALESCE(s.start_point, ''),
	       COALESCE(s.end_point, ''),
	       COALESCE(s.length_m, 0)::float8,
	       s.speed_limit,
	       s.lane_count
	FROM road_segment s
	LEFT JOIN region r ON r.region_id = s.region_id`

func (s *Store) ListSegmentsAdmin(ctx context.Context) ([]SegmentRow, error) {
	rows, err := s.pool.Query(ctx, segmentSelect+` ORDER BY s.road_segment_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]SegmentRow, 0, 20)
	for rows.Next() {
		var item SegmentRow
		if err := rows.Scan(&item.ID, &item.RegionID, &item.RegionName, &item.Name,
			&item.StartPoint, &item.EndPoint, &item.LengthM, &item.SpeedLimit, &item.LaneCount); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) GetSegment(ctx context.Context, id int) (*SegmentRow, error) {
	var item SegmentRow
	err := s.pool.QueryRow(ctx, segmentSelect+` WHERE s.road_segment_id = $1`, id).
		Scan(&item.ID, &item.RegionID, &item.RegionName, &item.Name,
			&item.StartPoint, &item.EndPoint, &item.LengthM, &item.SpeedLimit, &item.LaneCount)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &item, nil
}

func (s *Store) CreateSegment(ctx context.Context, in SegmentInput) (*SegmentRow, error) {
	var id int
	err := s.pool.QueryRow(ctx, `
		INSERT INTO road_segment
		    (region_id, road_segment_name, start_point, end_point, length_m, speed_limit, lane_count)
		VALUES ($1, $2, NULLIF($3, ''), NULLIF($4, ''), $5, $6, $7)
		RETURNING road_segment_id`,
		in.RegionID, in.Name, in.StartPoint, in.EndPoint, in.LengthM, in.SpeedLimit, in.LaneCount).Scan(&id)
	if err != nil {
		return nil, err
	}
	return s.GetSegment(ctx, id)
}

func (s *Store) UpdateSegment(ctx context.Context, id int, in SegmentInput) (*SegmentRow, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE road_segment
		SET region_id = $1,
		    road_segment_name = $2,
		    start_point = NULLIF($3, ''),
		    end_point = NULLIF($4, ''),
		    length_m = $5,
		    speed_limit = $6,
		    lane_count = $7
		WHERE road_segment_id = $8`,
		in.RegionID, in.Name, in.StartPoint, in.EndPoint, in.LengthM, in.SpeedLimit, in.LaneCount, id)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return s.GetSegment(ctx, id)
}

func (s *Store) DeleteSegment(ctx context.Context, id int) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM road_segment WHERE road_segment_id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------- 卡口管理 ----------------

type CheckpointRow struct {
	ID          int    `json:"checkpoint_id"`
	SegmentID   int    `json:"road_segment_id"`
	SegmentName string `json:"road_segment_name"`
	Name        string `json:"checkpoint_name"`
	Direction   string `json:"direction"`
	LaneCount   int    `json:"lane_count"`
	InstallDate string `json:"install_date"`
}

type CheckpointInput struct {
	SegmentID   int    `json:"road_segment_id"`
	Name        string `json:"checkpoint_name"`
	Direction   string `json:"direction"`
	LaneCount   int    `json:"lane_count"`
	InstallDate string `json:"install_date"` // YYYY-MM-DD 或空
}

const checkpointAdminSelect = `
	SELECT c.checkpoint_id,
	       c.road_segment_id,
	       COALESCE(s.road_segment_name, ''),
	       c.checkpoint_name,
	       c.direction,
	       c.lane_count,
	       c.install_date
	FROM checkpoint c
	LEFT JOIN road_segment s ON s.road_segment_id = c.road_segment_id`

func scanCheckpointAdmin(scanner interface{ Scan(...any) error }) (CheckpointRow, error) {
	var (
		item CheckpointRow
		date sql.NullTime
	)
	err := scanner.Scan(&item.ID, &item.SegmentID, &item.SegmentName, &item.Name,
		&item.Direction, &item.LaneCount, &date)
	if err != nil {
		return item, err
	}
	if date.Valid {
		item.InstallDate = date.Time.Format("2006-01-02")
	}
	return item, nil
}

func (s *Store) ListCheckpointsAdmin(ctx context.Context) ([]CheckpointRow, error) {
	rows, err := s.pool.Query(ctx, checkpointAdminSelect+` ORDER BY c.checkpoint_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]CheckpointRow, 0, 40)
	for rows.Next() {
		item, err := scanCheckpointAdmin(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) GetCheckpoint(ctx context.Context, id int) (*CheckpointRow, error) {
	row := s.pool.QueryRow(ctx, checkpointAdminSelect+` WHERE c.checkpoint_id = $1`, id)
	item, err := scanCheckpointAdmin(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &item, nil
}

func (s *Store) CreateCheckpoint(ctx context.Context, in CheckpointInput) (*CheckpointRow, error) {
	var id int
	err := s.pool.QueryRow(ctx, `
		INSERT INTO checkpoint
		    (road_segment_id, checkpoint_name, direction, lane_count, install_date)
		VALUES ($1, $2, $3, $4, NULLIF($5, '')::date)
		RETURNING checkpoint_id`,
		in.SegmentID, in.Name, in.Direction, in.LaneCount, in.InstallDate).Scan(&id)
	if err != nil {
		return nil, err
	}
	return s.GetCheckpoint(ctx, id)
}

func (s *Store) UpdateCheckpoint(ctx context.Context, id int, in CheckpointInput) (*CheckpointRow, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE checkpoint
		SET road_segment_id = $1,
		    checkpoint_name = $2,
		    direction = $3,
		    lane_count = $4,
		    install_date = NULLIF($5, '')::date
		WHERE checkpoint_id = $6`,
		in.SegmentID, in.Name, in.Direction, in.LaneCount, in.InstallDate, id)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return s.GetCheckpoint(ctx, id)
}

func (s *Store) DeleteCheckpoint(ctx context.Context, id int) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM checkpoint WHERE checkpoint_id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
