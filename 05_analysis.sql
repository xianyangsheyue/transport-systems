-- ============================================================
-- 05_analysis.sql:交通流量分析查询
-- 前置:00_reset → 01_schema → 02_partition → 03_index → 04_seed
-- 用途:课设的分析部分;Go 后端的 REST 接口直接复用这些 SQL
-- 说明:时间是 2026 年整年;时区统一按 Asia/Shanghai 换算
-- ============================================================

-- ------------------------------------------------------------
-- 查询 1:全天各小时过车量(高峰识别)
-- 接口建议:GET /api/hourly-flow
-- ------------------------------------------------------------
SELECT
    EXTRACT(HOUR FROM pass_time AT TIME ZONE 'Asia/Shanghai')::int AS hour_of_day,
    COUNT(*)                                                        AS pass_count
FROM pass_record
WHERE pass_time >= TIMESTAMPTZ '2026-01-01 00:00:00+08'
  AND pass_time <  TIMESTAMPTZ '2027-01-01 00:00:00+08'
GROUP BY 1
ORDER BY 1;

-- ------------------------------------------------------------
-- 查询 2:全天各小时平均车速(高峰时段速度下降)
-- 接口建议:GET /api/hourly-speed
-- ------------------------------------------------------------
SELECT
    EXTRACT(HOUR FROM pass_time AT TIME ZONE 'Asia/Shanghai')::int AS hour_of_day,
    ROUND(AVG(speed), 1)                                            AS avg_speed,
    COUNT(*)                                                        AS pass_count
FROM pass_record
WHERE pass_time >= TIMESTAMPTZ '2026-01-01 00:00:00+08'
  AND pass_time <  TIMESTAMPTZ '2027-01-01 00:00:00+08'
GROUP BY 1
ORDER BY 1;

-- ------------------------------------------------------------
-- 查询 3:工作日 vs 周末的流量与车速对比
-- 接口建议:GET /api/day-type-comparison
-- ------------------------------------------------------------
SELECT
    CASE
        WHEN EXTRACT(ISODOW FROM pass_time AT TIME ZONE 'Asia/Shanghai') IN (6, 7) THEN '周末'
        ELSE '工作日'
    END               AS day_type,
    COUNT(*)          AS pass_count,
    ROUND(AVG(speed), 1) AS avg_speed
FROM pass_record
WHERE pass_time >= TIMESTAMPTZ '2026-01-01 00:00:00+08'
  AND pass_time <  TIMESTAMPTZ '2027-01-01 00:00:00+08'
GROUP BY 1
ORDER BY 1 DESC;

-- ------------------------------------------------------------
-- 查询 4:全年月度流量趋势(折线图数据)
-- 接口建议:GET /api/monthly-trend
-- ------------------------------------------------------------
SELECT
    DATE_TRUNC('month', pass_time AT TIME ZONE 'Asia/Shanghai')::date AS month,
    COUNT(*)                                                          AS pass_count
FROM pass_record
WHERE pass_time >= TIMESTAMPTZ '2026-01-01 00:00:00+08'
  AND pass_time <  TIMESTAMPTZ '2027-01-01 00:00:00+08'
GROUP BY 1
ORDER BY 1;

-- ------------------------------------------------------------
-- 查询 5:拥堵最严重的路段 Top 10
-- 接口建议:GET /api/congestion-top
-- ------------------------------------------------------------
SELECT
    s.road_segment_name,
    COUNT(*)                                                          AS event_count,
    ROUND(AVG(c.level), 1)                                            AS avg_level,
    ROUND(AVG(EXTRACT(EPOCH FROM (c.end_time - c.start_time)) / 60), 1) AS avg_duration_min
FROM congestion_event c
JOIN road_segment s ON s.road_segment_id = c.road_segment_id
WHERE c.start_time >= TIMESTAMPTZ '2026-01-01 00:00:00+08'
  AND c.start_time <  TIMESTAMPTZ '2027-01-01 00:00:00+08'
GROUP BY s.road_segment_id, s.road_segment_name
ORDER BY event_count DESC, avg_level DESC
LIMIT 10;

-- ------------------------------------------------------------
-- 查询 6:拥堵原因构成(饼图数据)
-- 接口建议:GET /api/congestion-causes
-- ------------------------------------------------------------
SELECT
    COALESCE(cause, '未填写') AS cause,
    COUNT(*) AS event_count,
    ROUND(100.0 * COUNT(*) / SUM(COUNT(*)) OVER (), 1) AS pct
FROM congestion_event
WHERE start_time >= TIMESTAMPTZ '2026-01-01 00:00:00+08'
  AND start_time <  TIMESTAMPTZ '2027-01-01 00:00:00+08'
GROUP BY cause
ORDER BY event_count DESC;

-- ------------------------------------------------------------
-- 查询 7:天气对平均车速的影响
-- 接口建议:GET /api/weather-speed
-- ------------------------------------------------------------
SELECT
    w.condition,
    COUNT(*)             AS pass_count,
    ROUND(AVG(p.speed), 1) AS avg_speed
FROM pass_record p
JOIN weather w
  ON w.weather_date = (p.pass_time AT TIME ZONE 'Asia/Shanghai')::date
WHERE p.pass_time >= TIMESTAMPTZ '2026-01-01 00:00:00+08'
  AND p.pass_time <  TIMESTAMPTZ '2027-01-01 00:00:00+08'
GROUP BY w.condition
ORDER BY avg_speed DESC;

-- ------------------------------------------------------------
-- 查询 8:各行政区过车量排名
-- 层次:pass_record → checkpoint → road_segment → 街道 → 区
-- 接口建议:GET /api/district-ranking
-- ------------------------------------------------------------
SELECT
    district.region_name AS district_name,
    COUNT(*)             AS pass_count,
    ROUND(AVG(p.speed), 1) AS avg_speed
FROM pass_record p
JOIN checkpoint c     ON c.checkpoint_id = p.checkpoint_id
JOIN road_segment s   ON s.road_segment_id = c.road_segment_id
JOIN region area      ON area.region_id = s.region_id          -- 街道
JOIN region district  ON district.region_id = area.parent_region_id  -- 区
WHERE p.pass_time >= TIMESTAMPTZ '2026-01-01 00:00:00+08'
  AND p.pass_time <  TIMESTAMPTZ '2027-01-01 00:00:00+08'
GROUP BY district.region_id, district.region_name
ORDER BY pass_count DESC;

-- ------------------------------------------------------------
-- 查询 9:车型构成(饼图数据)
-- 接口建议:GET /api/vehicle-types
-- ------------------------------------------------------------
SELECT
    v.vehicle_type,
    COUNT(*)                                            AS pass_count,
    ROUND(100.0 * COUNT(*) / SUM(COUNT(*)) OVER (), 1)  AS pct
FROM pass_record p
JOIN vehicle v ON v.vehicle_id = p.vehicle_id
GROUP BY v.vehicle_type
ORDER BY pass_count DESC;

-- ------------------------------------------------------------
-- 查询 10:最繁忙的卡口 Top 10
-- 接口建议:GET /api/checkpoint-top
-- ------------------------------------------------------------
SELECT
    c.checkpoint_name,
    s.road_segment_name,
    COUNT(*) AS pass_count
FROM pass_record p
JOIN checkpoint c   ON c.checkpoint_id = p.checkpoint_id
JOIN road_segment s ON s.road_segment_id = c.road_segment_id
GROUP BY c.checkpoint_id, c.checkpoint_name, s.road_segment_name
ORDER BY pass_count DESC
LIMIT 10;

-- ------------------------------------------------------------
-- 查询 11:分区裁剪验证(答辩演示用)
-- 看执行计划里只扫描 pass_record_2026_03 一个分区
-- ------------------------------------------------------------
EXPLAIN (ANALYZE, BUFFERS)
SELECT COUNT(*)
FROM pass_record
WHERE pass_time >= TIMESTAMPTZ '2026-03-01 00:00:00+08'
  AND pass_time <  TIMESTAMPTZ '2026-04-01 00:00:00+08';
