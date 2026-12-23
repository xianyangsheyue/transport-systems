-- ============================================================
-- 03_index.sql:索引
-- 分区表上建索引后,新分区会自动继承
-- ============================================================

-- 过车记录(卡口 + 时间)组合索引
CREATE INDEX idx_pass_checkpoint_time ON pass_record (checkpoint_id, pass_time DESC);
-- 过车记录 pass_time 的 BRIN 索引
CREATE INDEX idx_pass_time_brin ON pass_record USING brin (pass_time);
-- checkpoint(road_segment_id) 索引
CREATE INDEX idx_pass_vehicle_time ON pass_record (vehicle_id, pass_time DESC);
-- congestion_event(road_segment_id, start_time) 索引
CREATE INDEX idx_road_segment_region ON road_segment (region_id);
CREATE INDEX idx_checkpoint_segment ON checkpoint (road_segment_id);
CREATE INDEX idx_congestion_segment_time ON congestion_event (road_segment_id, start_time);
-- 同一路段同时只允许一条未结束的拥堵事件（部分唯一索引，天然并发安全）
CREATE UNIQUE INDEX uq_congestion_single_open ON congestion_event (road_segment_id) WHERE end_time IS NULL;
