package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type Vehicle struct {
	VehicleID   int    `json:"vehicle_id"`
	PlateNo     string `json:"plate_no"`
	VehicleType string `json:"vehicle_type"`
	UsageType   string `json:"usage_type"`
}

type PassRecordItem struct {
	PassTime        time.Time `json:"pass_time"`
	CheckpointName  string    `json:"checkpoint_name"`
	RoadSegmentName string    `json:"road_segment_name"`
	Speed           float64   `json:"speed"`
	LaneNo          int       `json:"lane_no"`
}

type VehiclePassPage struct {
	Vehicle *Vehicle         `json:"vehicle"`
	Total   int64            `json:"total"`
	Page    int              `json:"page"`
	Size    int              `json:"size"`
	Items   []PassRecordItem `json:"items"`
}

// FindVehicle 按车牌精确查找车辆(忽略大小写);不存在时返回 (nil, nil)。
func (s *Store) FindVehicle(ctx context.Context, plate string) (*Vehicle, error) {
	var v Vehicle
	err := s.pool.QueryRow(ctx, `
		SELECT vehicle_id, plate_no, vehicle_type, COALESCE(usage_type, '')
		FROM vehicle
		WHERE upper(plate_no) = upper($1)`, plate).
		Scan(&v.VehicleID, &v.PlateNo, &v.VehicleType, &v.UsageType)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &v, nil
}

// VehiclePasses 分页查询某辆车的过车记录,可选时间范围。
func (s *Store) VehiclePasses(ctx context.Context, plate string, page, size int, from, to *time.Time) (*VehiclePassPage, error) {
	vehicle, err := s.FindVehicle(ctx, plate)
	if err != nil {
		return nil, err
	}

	out := &VehiclePassPage{
		Vehicle: vehicle,
		Page:    page,
		Size:    size,
		Items:   []PassRecordItem{},
	}
	if vehicle == nil {
		return out, nil
	}

	if err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM pass_record p
		WHERE p.vehicle_id = $1
		  AND ($2::timestamptz IS NULL OR p.pass_time >= $2)
		  AND ($3::timestamptz IS NULL OR p.pass_time <  $3)`,
		vehicle.VehicleID, from, to).Scan(&out.Total); err != nil {
		return nil, err
	}

	offset := (page - 1) * size
	rows, err := s.pool.Query(ctx, `
		SELECT p.pass_time, c.checkpoint_name, rs.road_segment_name, p.speed::float8, p.lane_no
		FROM pass_record p
		JOIN checkpoint c   ON c.checkpoint_id = p.checkpoint_id
		JOIN road_segment rs ON rs.road_segment_id = c.road_segment_id
		WHERE p.vehicle_id = $1
		  AND ($2::timestamptz IS NULL OR p.pass_time >= $2)
		  AND ($3::timestamptz IS NULL OR p.pass_time <  $3)
		ORDER BY p.pass_time DESC
		LIMIT $4 OFFSET $5`,
		vehicle.VehicleID, from, to, size, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var item PassRecordItem
		if err := rows.Scan(&item.PassTime, &item.CheckpointName, &item.RoadSegmentName, &item.Speed, &item.LaneNo); err != nil {
			return nil, err
		}
		out.Items = append(out.Items, item)
	}
	return out, rows.Err()
}

type RoadSegmentOption struct {
	ID   int    `json:"road_segment_id"`
	Name string `json:"road_segment_name"`
}

// RoadSegments 返回路段列表,供表单下拉使用。
func (s *Store) RoadSegments(ctx context.Context) ([]RoadSegmentOption, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT road_segment_id, road_segment_name
		FROM road_segment
		ORDER BY road_segment_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]RoadSegmentOption, 0, 20)
	for rows.Next() {
		var item RoadSegmentOption
		if err := rows.Scan(&item.ID, &item.Name); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
