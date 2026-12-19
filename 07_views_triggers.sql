-- ============================================================
-- 07_views_triggers.sql:视图与触发器
-- 前置:01_schema → 02_partition → 03_index → 04_seed → 06_realtime
-- 说明:视图封装复杂聚合/分区表查询,后端接口直接读视图;
--       触发器实现 CHECK 约束做不到的跨表校验与业务规则。
-- ============================================================

-- ============================================================
-- 一、视图
-- ============================================================

-- 1. 全天各小时过车量(屏蔽分区表,按小时聚合)
CREATE OR REPLACE VIEW v_hourly_flow AS
SELECT
    EXTRACT(HOUR FROM pass_time AT TIME ZONE 'Asia/Shanghai')::int AS hour_of_day,
    COUNT(*) AS pass_count
FROM pass_record
WHERE pass_time >= TIMESTAMPTZ '2026-01-01 00:00:00+08'
  AND pass_time <  TIMESTAMPTZ '2027-01-01 00:00:00+08'
GROUP BY 1
ORDER BY 1;

-- 2. 全天各小时平均车速
CREATE OR REPLACE VIEW v_hourly_speed AS
SELECT
    EXTRACT(HOUR FROM pass_time AT TIME ZONE 'Asia/Shanghai')::int AS hour_of_day,
    ROUND(AVG(speed), 1)::float8 AS avg_speed,
    COUNT(*) AS pass_count
FROM pass_record
WHERE pass_time >= TIMESTAMPTZ '2026-01-01 00:00:00+08'
  AND pass_time <  TIMESTAMPTZ '2027-01-01 00:00:00+08'
GROUP BY 1
ORDER BY 1;

-- 3. 工作日 vs 周末
CREATE OR REPLACE VIEW v_day_type_comparison AS
SELECT
    CASE
        WHEN EXTRACT(ISODOW FROM pass_time AT TIME ZONE 'Asia/Shanghai') IN (6, 7)
        THEN '周末' ELSE '工作日'
    END AS day_type,
    COUNT(*) AS pass_count,
    ROUND(AVG(speed), 1)::float8 AS avg_speed
FROM pass_record
WHERE pass_time >= TIMESTAMPTZ '2026-01-01 00:00:00+08'
  AND pass_time <  TIMESTAMPTZ '2027-01-01 00:00:00+08'
GROUP BY 1
ORDER BY 1 DESC;

-- 4. 月度流量趋势
CREATE OR REPLACE VIEW v_monthly_trend AS
SELECT
    TO_CHAR(pass_time AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM') AS month,
    COUNT(*) AS pass_count
FROM pass_record
WHERE pass_time >= TIMESTAMPTZ '2026-01-01 00:00:00+08'
  AND pass_time <  TIMESTAMPTZ '2027-01-01 00:00:00+08'
GROUP BY 1
ORDER BY 1;

-- 5. 拥堵最严重的路段排行
CREATE OR REPLACE VIEW v_congestion_ranking AS
SELECT
    s.road_segment_name,
    COUNT(*) AS event_count,
    ROUND(AVG(c.level), 1)::float8 AS avg_level,
    ROUND(AVG(EXTRACT(EPOCH FROM (c.end_time - c.start_time)) / 60), 1)::float8 AS avg_duration_min
FROM congestion_event c
JOIN road_segment s ON s.road_segment_id = c.road_segment_id
WHERE c.start_time >= TIMESTAMPTZ '2026-01-01 00:00:00+08'
  AND c.start_time <  TIMESTAMPTZ '2027-01-01 00:00:00+08'
  AND c.reporter_id IS NULL
  AND c.cause IS DISTINCT FROM '实时路况自动生成'
GROUP BY s.road_segment_id, s.road_segment_name
ORDER BY event_count DESC, avg_level DESC;

-- 6. 拥堵原因构成
CREATE OR REPLACE VIEW v_congestion_causes AS
SELECT
    COALESCE(cause, '未填写') AS cause,
    COUNT(*) AS event_count,
    ROUND(100.0 * COUNT(*) / SUM(COUNT(*)) OVER (), 1)::float8 AS pct
FROM congestion_event
WHERE start_time >= TIMESTAMPTZ '2026-01-01 00:00:00+08'
  AND start_time <  TIMESTAMPTZ '2027-01-01 00:00:00+08'
  AND reporter_id IS NULL
  AND cause IS DISTINCT FROM '实时路况自动生成'
GROUP BY 1
ORDER BY event_count DESC;

-- 7. 天气对平均车速的影响
CREATE OR REPLACE VIEW v_weather_speed AS
SELECT
    w.condition,
    COUNT(*) AS pass_count,
    ROUND(AVG(p.speed), 1)::float8 AS avg_speed
FROM pass_record p
JOIN weather w ON w.weather_date = (p.pass_time AT TIME ZONE 'Asia/Shanghai')::date
WHERE p.pass_time >= TIMESTAMPTZ '2026-01-01 00:00:00+08'
  AND p.pass_time <  TIMESTAMPTZ '2027-01-01 00:00:00+08'
GROUP BY w.condition
ORDER BY avg_speed DESC;

-- 8. 各行政区过车量排名(逐级关联:记录→卡口→路段→街道→区)
CREATE OR REPLACE VIEW v_district_ranking AS
SELECT
    district.region_name AS district_name,
    COUNT(*) AS pass_count,
    ROUND(AVG(p.speed), 1)::float8 AS avg_speed
FROM pass_record p
JOIN checkpoint c    ON c.checkpoint_id = p.checkpoint_id
JOIN road_segment s  ON s.road_segment_id = c.road_segment_id
JOIN region area     ON area.region_id = s.region_id
JOIN region district ON district.region_id = area.parent_region_id
WHERE p.pass_time >= TIMESTAMPTZ '2026-01-01 00:00:00+08'
  AND p.pass_time <  TIMESTAMPTZ '2027-01-01 00:00:00+08'
GROUP BY district.region_id, district.region_name
ORDER BY pass_count DESC;

-- 9. 车型构成
CREATE OR REPLACE VIEW v_vehicle_type_share AS
SELECT
    v.vehicle_type,
    COUNT(*) AS pass_count,
    ROUND(100.0 * COUNT(*) / SUM(COUNT(*)) OVER (), 1)::float8 AS pct
FROM pass_record p
JOIN vehicle v ON v.vehicle_id = p.vehicle_id
GROUP BY v.vehicle_type
ORDER BY pass_count DESC;

-- 10. 最繁忙卡口排行
CREATE OR REPLACE VIEW v_checkpoint_top AS
SELECT
    c.checkpoint_name,
    s.road_segment_name,
    COUNT(*) AS pass_count
FROM pass_record p
JOIN checkpoint c   ON c.checkpoint_id = p.checkpoint_id
JOIN road_segment s ON s.road_segment_id = c.road_segment_id
GROUP BY c.checkpoint_id, c.checkpoint_name, s.road_segment_name
ORDER BY pass_count DESC;

-- 11. 每个路段最新一条实时路况
CREATE OR REPLACE VIEW v_realtime_latest AS
SELECT DISTINCT ON (r.road_segment_id)
    r.road_segment_id AS segment_id,
    r.road_segment_name AS segment_name,
    st.ts,
    st.status,
    COALESCE(st.speed, 0)::float8 AS speed,
    COALESCE(st.ratio, 0)::float8 AS ratio,
    st.source
FROM segment_status st
JOIN road_segment r ON r.road_segment_id = st.segment_id
ORDER BY r.road_segment_id, st.ts DESC;

-- 12. 当前路况(每个路段最新一条,带拥堵程度排序权重)
--    查询"现在最拥堵的路段"直接 ORDER BY severity_rank, ratio DESC(拥堵比越大越拥堵)
CREATE OR REPLACE VIEW v_current_congestion AS
SELECT
    segment_id,
    segment_name,
    ts,
    status,
    speed,
    ratio,
    source,
    CASE status
        WHEN '严重拥堵' THEN 1
        WHEN '拥堵'     THEN 2
        WHEN '缓行'     THEN 3
        ELSE 4
    END AS severity_rank
FROM v_realtime_latest;

-- ============================================================
-- 二、触发器
-- ============================================================

-- 1. 卡口车道数不能超过所在路段车道数
--    跨表约束,CHECK 无法表达,只能用触发器。
CREATE OR REPLACE FUNCTION fn_checkpoint_lane_limit() RETURNS trigger AS $$
DECLARE
    seg_lanes smallint;
BEGIN
    SELECT lane_count INTO seg_lanes
    FROM road_segment
    WHERE road_segment_id = NEW.road_segment_id;

    IF seg_lanes IS NOT NULL AND NEW.lane_count > seg_lanes THEN
        RAISE EXCEPTION '卡口车道数(%)不能超过路段车道数(%)', NEW.lane_count, seg_lanes
            USING ERRCODE = '23514';
    END IF;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_checkpoint_lane_limit ON checkpoint;
CREATE TRIGGER trg_checkpoint_lane_limit
    BEFORE INSERT OR UPDATE ON checkpoint
    FOR EACH ROW EXECUTE FUNCTION fn_checkpoint_lane_limit();

-- 2. 同一路段同时只能有一个未结束的拥堵事件
--    由实时采集自动生成或人工录入的事件都受此规则约束。
CREATE OR REPLACE FUNCTION fn_congestion_single_open() RETURNS trigger AS $$
BEGIN
    IF NEW.end_time IS NULL THEN
        IF EXISTS (
            SELECT 1 FROM congestion_event
            WHERE road_segment_id = NEW.road_segment_id
              AND end_time IS NULL
              AND event_id <> NEW.event_id
        ) THEN
            RAISE EXCEPTION '路段 % 已有未结束的拥堵事件', NEW.road_segment_id
                USING ERRCODE = '23514';
        END IF;
    END IF;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_congestion_single_open ON congestion_event;
CREATE TRIGGER trg_congestion_single_open
    BEFORE INSERT OR UPDATE ON congestion_event
    FOR EACH ROW EXECUTE FUNCTION fn_congestion_single_open();

-- 3. 路段车道数不能改得比其卡口的最大车道数还小
--    与触发器 1 互为正反方向,保证 路段车道数 >= 卡口车道数 始终成立。
CREATE OR REPLACE FUNCTION fn_segment_lane_floor() RETURNS trigger AS $$
DECLARE
    max_cp smallint;
BEGIN
    SELECT MAX(lane_count) INTO max_cp
    FROM checkpoint
    WHERE road_segment_id = NEW.road_segment_id;

    IF max_cp IS NOT NULL AND NEW.lane_count < max_cp THEN
        RAISE EXCEPTION '路段车道数(%)不能小于其卡口的最大车道数(%)', NEW.lane_count, max_cp
            USING ERRCODE = '23514';
    END IF;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_segment_lane_floor ON road_segment;
CREATE TRIGGER trg_segment_lane_floor
    BEFORE UPDATE ON road_segment
    FOR EACH ROW EXECUTE FUNCTION fn_segment_lane_floor();
