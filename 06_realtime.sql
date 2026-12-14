-- ============================================================
-- 06_realtime.sql:实时路况(高德路径规划反推)
-- 执行:在 traffic 库执行本文件
-- 说明:segment_geo 保存路段起终点坐标;segment_status 保存每次采集结果
-- ============================================================

-- 路段起终点坐标(由地理编码接口一次性填充)
CREATE TABLE IF NOT EXISTS segment_geo (
    segment_id integer PRIMARY KEY REFERENCES road_segment(road_segment_id) ON DELETE CASCADE,
    start_lng  numeric(10,6) NOT NULL,
    start_lat  numeric(10,6) NOT NULL,
    end_lng    numeric(10,6) NOT NULL,
    end_lat    numeric(10,6) NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- 每次采集的实时路况
CREATE TABLE IF NOT EXISTS segment_status (
    segment_id integer NOT NULL REFERENCES road_segment(road_segment_id) ON DELETE CASCADE,
    ts         timestamptz NOT NULL,
    status     varchar(10) NOT NULL,   -- 畅通 / 缓行 / 拥堵 / 严重拥堵
    speed      numeric(5,1),           -- 推算车速 km/h
    ratio      numeric(5,2),           -- 实际耗时 / 畅通耗时
    duration_s integer,                -- 路径规划耗时(秒)
    distance_m integer,                -- 路径规划距离(米)
    source     varchar(20) NOT NULL DEFAULT 'amap_driving',
    PRIMARY KEY (segment_id, ts)
);

CREATE INDEX IF NOT EXISTS idx_segment_status_ts ON segment_status (ts DESC);
