-- ============================================================
-- 00_reset.sql:重建数据库对象(仅开发环境使用)
-- 执行顺序:00_reset → 01_schema → 02_partition → 03_index → 04_seed
-- 注意:会删除所有业务表和数据,不要在其他数据库执行
-- ============================================================

-- 防止连错库:当前数据库不是 traffic 时直接报错退出
DO $$
BEGIN
    IF current_database() <> 'traffic' THEN
        RAISE EXCEPTION '当前数据库是 %,不是 traffic,已拒绝执行 00_reset.sql', current_database();
    END IF;
END $$;

-- 先删视图(依赖表,必须先于表删除)
DROP VIEW IF EXISTS v_hourly_flow;
DROP VIEW IF EXISTS v_hourly_speed;
DROP VIEW IF EXISTS v_day_type_comparison;
DROP VIEW IF EXISTS v_monthly_trend;
DROP VIEW IF EXISTS v_congestion_ranking;
DROP VIEW IF EXISTS v_congestion_causes;
DROP VIEW IF EXISTS v_weather_speed;
DROP VIEW IF EXISTS v_district_ranking;
DROP VIEW IF EXISTS v_vehicle_type_share;
DROP VIEW IF EXISTS v_checkpoint_top;
DROP VIEW IF EXISTS v_current_congestion;
DROP VIEW IF EXISTS v_realtime_latest;

-- 触发器函数(触发器本身随表删除)
DROP FUNCTION IF EXISTS fn_checkpoint_lane_limit();
DROP FUNCTION IF EXISTS fn_congestion_single_open();
DROP FUNCTION IF EXISTS fn_segment_lane_floor();

-- 按依赖关系从子表删到父表
DROP TABLE IF EXISTS alert;
DROP TABLE IF EXISTS segment_watch;
DROP TABLE IF EXISTS segment_status;
DROP TABLE IF EXISTS segment_geo;
DROP TABLE IF EXISTS congestion_event;
DROP TABLE IF EXISTS pass_record;       -- 月分区会随父表一起删除
DROP TABLE IF EXISTS checkpoint;
DROP TABLE IF EXISTS road_segment;
DROP TABLE IF EXISTS region;
DROP TABLE IF EXISTS vehicle;
DROP TABLE IF EXISTS weather;
DROP TABLE IF EXISTS time_dim;
DROP TABLE IF EXISTS sys_user;
