-- ============================================================
-- 11_security_hardening.sql:安全加固与并发唯一约束升级脚本
-- 内容:
--   1. 用部分唯一索引 uq_congestion_single_open 替代 trg_congestion_single_open 触发器
--   2. 将仍停留在旧版 MD5 的 3 个演示账号平滑升级为 bcrypt（不覆盖已修改的自定义密码）
--   3. 若存在 NL2SQL 专用只读账号 traffic_nl2sql，刷新最小权限（显式排除 sys_user）
-- 可重复执行。
-- ============================================================

BEGIN;

-- 1. 部分唯一索引替代并发存在竞态的触发器
DROP TRIGGER IF EXISTS trg_congestion_single_open ON congestion_event;
DROP FUNCTION IF EXISTS fn_congestion_single_open();
CREATE UNIQUE INDEX IF NOT EXISTS uq_congestion_single_open
    ON congestion_event (road_segment_id)
    WHERE end_time IS NULL;

-- 2. 升级旧版 MD5 演示账号为 bcrypt（仅匹配默认 MD5 时更新）
UPDATE sys_user
SET password_hash = '$2a$10$3RqoVB7wg6u5GKIJe0zftugZyb4/ya/zK28710pROjr2mU/9l7w5.'
WHERE username = 'admin' AND password_hash = md5('admin123');

UPDATE sys_user
SET password_hash = '$2a$10$.3F7uxZxN8p8MgrkRm/jPOISiMFRZTp0WPvIdeS4RctCj6SsGTZsm'
WHERE username = 'analyst' AND password_hash = md5('analyst123');

UPDATE sys_user
SET password_hash = '$2a$10$vf1pDBB/ssMNN7/MgdOUxeaN./yqdMHYDKGnCKVbk1pyEKr9L8Qdy'
WHERE username = 'operator' AND password_hash = md5('operator123');

-- 3. 若已创建 NL2SQL 专用只读账号 traffic_nl2sql，配置最小只读权限并显式收回 sys_user
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'traffic_nl2sql') THEN
        REVOKE ALL ON ALL TABLES IN SCHEMA public FROM traffic_nl2sql;
        GRANT USAGE ON SCHEMA public TO traffic_nl2sql;
        GRANT SELECT ON TABLE
            region,
            road_segment,
            checkpoint,
            vehicle,
            weather,
            time_dim,
            pass_record,
            congestion_event,
            segment_status,
            segment_geo,
            segment_watch,
            alert,
            v_hourly_flow,
            v_hourly_speed,
            v_day_type_comparison,
            v_monthly_trend,
            v_congestion_ranking,
            v_congestion_causes,
            v_weather_speed,
            v_district_ranking,
            v_vehicle_type_share,
            v_checkpoint_top,
            v_realtime_latest,
            v_current_congestion
        TO traffic_nl2sql;
        REVOKE ALL ON TABLE sys_user FROM traffic_nl2sql;
    END IF;
END $$;

COMMIT;
