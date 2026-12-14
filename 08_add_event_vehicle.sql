-- ============================================================
-- 08_add_event_vehicle.sql:拥堵事件增加涉事车辆字段(已有库升级用)
-- 新库由 01_schema.sql + 04_seed.sql 直接包含该字段;本脚本可安全重复执行。
-- ============================================================

ALTER TABLE congestion_event
    ADD COLUMN IF NOT EXISTS vehicle_id integer
        REFERENCES vehicle(vehicle_id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_congestion_vehicle ON congestion_event (vehicle_id);

-- 让已有的"交通事故"事件随机关联一辆车,支持"事故车牌号"类查询
UPDATE congestion_event
SET vehicle_id = 1 + floor(random() * 100)::int
WHERE cause = '交通事故'
  AND vehicle_id IS NULL;
