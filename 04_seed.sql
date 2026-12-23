-- ============================================================
-- 04_seed.sql:基础数据 + 模拟过车记录
-- 前置:00_reset → 01_schema → 02_partition → 03_index
-- 特点:可重复执行(开头会清空数据并重置自增序列)
-- 时间:全部为 2026 年,与 02_partition.sql 的分区范围一致
-- ============================================================

-- 防止连错库
DO $$
BEGIN
    IF current_database() <> 'traffic' THEN
        RAISE EXCEPTION '当前数据库是 %,不是 traffic,已拒绝执行 04_seed.sql', current_database();
    END IF;
END $$;

-- 清空旧数据(分区表会连带清空 12 个子分区)
TRUNCATE TABLE pass_record, congestion_event, sys_user, time_dim,
               weather, vehicle, checkpoint, road_segment, region
    RESTART IDENTITY CASCADE;

-- ------------------------------------------------------------
-- 1. 区域:1 个市 + 6 个区 + 114 个街道/乡镇(高德行政区划数据)
-- ------------------------------------------------------------
INSERT INTO region (region_id, region_name, parent_region_id, region_type) VALUES
(1, '哈尔滨市', NULL, '市'),
(2, '南岗区', 1, '区'),
(3, '道里区', 1, '区'),
(4, '香坊区', 1, '区'),
(5, '道外区', 1, '区'),
(6, '松北区', 1, '区'),
(7, '平房区', 1, '区'),
(101, '文化街道', 2, '街道'),
(102, '先锋路街道', 2, '街道'),
(103, '荣市街道', 2, '街道'),
(104, '花园街道', 2, '街道'),
(105, '跃进街道', 2, '街道'),
(106, '哈西街道', 2, '街道'),
(107, '大成街道', 2, '街道'),
(108, '革新街道', 2, '街道'),
(109, '和兴路街道', 2, '街道'),
(110, '芦家街道', 2, '街道'),
(111, '曲线街道', 2, '街道'),
(112, '七政街道', 2, '街道'),
(113, '燎原街道', 2, '街道'),
(114, '奋斗路街道', 2, '街道'),
(115, '新春街道', 2, '街道'),
(116, '红旗满族乡', 2, '乡镇'),
(117, '保健路街道', 2, '街道'),
(118, '王岗镇', 2, '乡镇'),
(119, '通达街道', 2, '街道'),
(120, '松花江街道', 2, '街道'),
(121, '建国街道', 3, '街道'),
(122, '新发镇', 3, '乡镇'),
(123, '工程街道', 3, '街道'),
(124, '闫家岗农场', 3, '乡镇'),
(125, '安和街道', 3, '街道'),
(126, '爱建街道', 3, '街道'),
(127, '尚志街道', 3, '街道'),
(128, '正阳河街道', 3, '街道'),
(129, '共乐街道', 3, '街道'),
(130, '太平镇', 3, '乡镇'),
(131, '安静街道', 3, '街道'),
(132, '榆树镇', 3, '乡镇'),
(133, '新华街道', 3, '街道'),
(134, '工农街道', 3, '街道'),
(135, '康安街道', 3, '街道'),
(136, '兆麟街道', 3, '街道'),
(137, '通江街道', 3, '街道'),
(138, '群力街道', 3, '街道'),
(139, '经纬街道', 3, '街道'),
(140, '抚顺街道', 3, '街道'),
(141, '新阳路街道', 3, '街道'),
(142, '新农镇', 3, '乡镇'),
(143, '城乡路街道', 3, '街道'),
(144, '斯大林街道', 3, '街道'),
(145, '铁东街道', 4, '街道'),
(146, '王兆街道', 4, '街道'),
(147, '通乡街道', 4, '街道'),
(148, '民生路街道', 4, '街道'),
(149, '大庆路街道', 4, '街道'),
(150, '安乐街道', 4, '街道'),
(151, '哈平路街道', 4, '街道'),
(152, '黎明街道', 4, '街道'),
(153, '香坊大街街道', 4, '街道'),
(154, '和平路街道', 4, '街道'),
(155, '六顺街道', 4, '街道'),
(156, '新成街道', 4, '街道'),
(157, '通天街道', 4, '街道'),
(158, '新香坊街道', 4, '街道'),
(159, '进乡街道', 4, '街道'),
(160, '安埠街道', 4, '街道'),
(161, '成高子镇', 4, '乡镇'),
(162, '文政街道', 4, '街道'),
(163, '幸福镇', 4, '乡镇'),
(164, '向阳镇', 4, '乡镇'),
(165, '朝阳镇', 4, '乡镇'),
(166, '健康路街道', 4, '街道'),
(167, '红旗街道', 4, '街道'),
(168, '建筑街道', 4, '街道'),
(169, '三棵树大街街道', 5, '街道'),
(170, '南直路街道', 5, '街道'),
(171, '胜利街道', 5, '街道'),
(172, '仁里街道', 5, '街道'),
(173, '民主镇', 5, '乡镇'),
(174, '黎华街道', 5, '街道'),
(175, '大兴街道', 5, '街道'),
(176, '水泥路街道', 5, '街道'),
(177, '振江街道', 5, '街道'),
(178, '东莱街道', 5, '街道'),
(179, '新乐街道', 5, '街道'),
(180, '民强街道', 5, '街道'),
(181, '太古街道', 5, '街道'),
(182, '东原街道', 5, '街道'),
(183, '巨源镇', 5, '乡镇'),
(184, '崇俭街道', 5, '街道'),
(185, '靖宇街道', 5, '街道'),
(186, '火车头街道', 5, '街道'),
(187, '大有坊街道', 5, '街道'),
(188, '南市街道', 5, '街道'),
(189, '化工街道', 5, '街道'),
(190, '滨江街道', 5, '街道'),
(191, '太平大街街道', 5, '街道'),
(192, '南马路街道', 5, '街道'),
(193, '永源镇', 5, '乡镇'),
(194, '团结镇', 5, '乡镇'),
(195, '新一街道', 5, '街道'),
(196, '万宝镇', 6, '乡镇'),
(197, '对青山镇', 6, '乡镇'),
(198, '乐业镇', 6, '乡镇'),
(199, '松北街道', 6, '街道'),
(200, '松祥街道', 6, '街道'),
(201, '松安街道', 6, '街道'),
(202, '船口街道', 6, '街道'),
(203, '太阳岛街道', 6, '街道'),
(204, '松浦街道', 6, '街道'),
(205, '平房镇', 7, '乡镇'),
(206, '联盟街道', 7, '街道'),
(207, '保国街道', 7, '街道'),
(208, '友协街道', 7, '街道'),
(209, '新疆街道', 7, '街道'),
(210, '兴建街道', 7, '街道'),
(211, '建安街道', 7, '街道'),
(212, '平新街道', 7, '街道'),
(213, '平盛街道', 7, '街道'),
(214, '新伟街道', 7, '街道');

-- ------------------------------------------------------------
-- 2. 路段:20 条(归属真实街道,高德地理编码结果)
-- ------------------------------------------------------------
INSERT INTO road_segment
    (road_segment_id, region_id, road_segment_name, start_point, end_point, length_m, speed_limit, lane_count) VALUES
(1, 106, '哈西大街', '哈西大街与兴工大街交叉口', '哈西大街与哈尔滨大街交叉口', 2600.0, 60, 4),
(2, 119, '西大直街(哈西段)', '学府路与西大直街交叉口', '海关街与西大直街交叉口',           3200.5, 60, 6),
(3, 154, '中山路', '中山路与香坊大街交叉口', '中山路与风华街交叉口',           2400.0, 50, 4),
(4, 113, '东大直街', '东大直街与红博广场交叉口', '东大直街与美乐街交叉口',             2100.0, 50, 4),
(5, 144, '中央大街', '中央大街与西十五道街交叉口', '中央大街与防汛路交叉口',           1450.0, 40, 2),
(6, 123, '友谊路', '友谊路', '友谊路与江桥胡同交叉口',         3800.0, 60, 4),
(7, 134, '群力大道', '群力大道出口(三环路北向)', '康安路与群力大道交叉口',           4200.0, 60, 6),
(8, 134, '丽江路', '丽江路与城乡路交叉口', '丽江路与友谊西路交叉口',     2800.0, 50, 4),
(9, 146, '和兴路', '和兴路辅路', '和兴路',           3000.0, 60, 6),
(10, 166, '三大动力路', '三大动力路辅路', '安通街与三大动力路交叉口',           3500.0, 60, 4),
(11, 153, '香坊大街', '香坊大街与香恒路交叉口', '红旗大街与香坊大街交叉口',           2700.0, 50, 4),
(12, 160, '公滨路', '中山路与公滨路交叉口', '公滨路与G1001哈尔滨绕城高速出口交叉口',           3100.0, 50, 4),
(13, 181, '靖宇街', '南头道街与靖宇街交叉口', '靖宇大街与靖宇街交叉口',       1900.0, 40, 2),
(14, 192, '南极街', '南极街与西开原二道街交叉口', '南极街与滨江街交叉口',           1600.0, 40, 2),
(15, 181, '太古街', '承德街与太古街交叉口', '太古街辅路',         2200.0, 40, 2),
(16, 203, '太阳岛大道', '冰峰路与太阳岛大道交叉口', '太阳岛大道与科技梦想小镇路口',       2900.0, 60, 4),
(17, 203, '松北大道', '松北大道与雪景街交叉口', '利民大道与松北大道交叉口',         4100.0, 60, 6),
(18, 200, '世茂大道', '科技五街与世茂大道交叉口', '世茂大道',         3300.0, 50, 4),
(19, 207, '保国街', '保国街西段路口', '保国街派出所路口',         1800.0, 40, 2),
(20, 208, '新疆大街', '新疆大街与新疆西路交叉口', '会宾路与新疆大街交叉口',         2500.0, 50, 4);

-- ------------------------------------------------------------
-- 3. 卡口:40 个,每个路段进出各 1 个(K1 = 驶入方向,K2 = 驶出方向)
--    命名跟路段绑定;方向、安装日期随机
--    车道数直接取所在路段的车道数,保证 卡口车道数 ≤ 路段车道数
-- ------------------------------------------------------------
INSERT INTO checkpoint
    (checkpoint_id, road_segment_id, checkpoint_name, direction, lane_count, install_date)
SELECT
    g,
    s.road_segment_id,
    s.road_segment_name || '-K' || ((g - 1) / 20 + 1),
    (ARRAY['双向', '上行', '下行'])[1 + floor(random() * 3)::int],
    s.lane_count,
    DATE '2018-01-01' + floor(random() * 2557)::int   -- 2018~2024 年间随机
FROM generate_series(1, 40) AS g
JOIN road_segment s ON s.road_segment_id = 1 + (g - 1) % 20;

-- ------------------------------------------------------------
-- 4. 车辆:100 辆(类型按 70% 小型、20% 中型、10% 大型加权随机)
-- ------------------------------------------------------------
INSERT INTO vehicle (vehicle_id, plate_no, vehicle_type, usage_type)
SELECT
    g,
    '黑A' || lpad(g::text, 5, '0'),
    CASE WHEN r < 0.70 THEN '小型车'
         WHEN r < 0.90 THEN '中型车'
         ELSE '大型车' END,
    CASE WHEN random() < 0.12 THEN '营运' ELSE '非营运' END
FROM (
    SELECT g, random() AS r
    FROM generate_series(1, 100) AS g
) t;

-- ------------------------------------------------------------
-- 5. 天气:2026 全年 365 天
--    温度按哈尔滨的季节变化近似;只有雨/雪天才记降水
-- ------------------------------------------------------------
INSERT INTO weather (weather_date, condition, temperature, rainfall)
SELECT
    d,
    CASE
        WHEN EXTRACT(MONTH FROM d) IN (12, 1, 2) AND r < 0.30 THEN '雪'
        WHEN r < 0.55 THEN '晴'
        WHEN r < 0.75 THEN '阴'
        WHEN r < 0.92 THEN '雨'
        WHEN r < 0.97 THEN '雾'
        ELSE '晴'
    END,
    round((-2 + 24 * sin(2 * pi() * (EXTRACT(DOY FROM d) - 81) / 365))::numeric, 1),
    CASE
        WHEN r >= 0.75 AND r < 0.92
            THEN round((0.5 + random() * 14.5)::numeric, 1)
        WHEN EXTRACT(MONTH FROM d) IN (12, 1, 2) AND r < 0.30
            THEN round((0.1 + random() * 2.9)::numeric, 1)
        ELSE 0
    END
FROM (
    SELECT DATE '2026-01-01' + g AS d, random() AS r
    FROM generate_series(0, 364) AS g
) t;

-- ------------------------------------------------------------
-- 6. 时间维:2026 全年 × 24 小时 = 8760 行
--    工作日 7-9 点、17-19 点标记为高峰
-- ------------------------------------------------------------
INSERT INTO time_dim (full_date, hour, weekday, is_peak)
SELECT
    d::date,
    h,
    EXTRACT(ISODOW FROM d)::smallint,
    (h IN (7, 8, 9, 17, 18, 19) AND EXTRACT(ISODOW FROM d) < 6)
FROM generate_series(DATE '2026-01-01', DATE '2026-12-31', interval '1 day') AS d,
     generate_series(0, 23) AS h;

-- ------------------------------------------------------------
-- 7. 用户:3 个(使用 bcrypt 哈希;演示密码分别为 admin123 / analyst123 / operator123)
-- ------------------------------------------------------------
INSERT INTO sys_user (username, password_hash, role) VALUES
('admin',    '$2a$10$3RqoVB7wg6u5GKIJe0zftugZyb4/ya/zK28710pROjr2mU/9l7w5.', 'admin'),
('analyst',  '$2a$10$.3F7uxZxN8p8MgrkRm/jPOISiMFRZTp0WPvIdeS4RctCj6SsGTZsm', 'analyst'),
('operator', '$2a$10$vf1pDBB/ssMNN7/MgdOUxeaN./yqdMHYDKGnCKVbk1pyEKr9L8Qdy', 'operator');

-- ------------------------------------------------------------
-- 8. 拥堵事件:200 条
--    cause='交通事故' 的事件随机关联一辆涉事车辆(vehicle_id),其余为空
-- ------------------------------------------------------------
INSERT INTO congestion_event (road_segment_id, vehicle_id, start_time, end_time, level, cause)
SELECT
    t.road_segment_id,
    CASE WHEN t.cause = '交通事故' THEN 1 + floor(random() * 100)::int ELSE NULL END,
    t.ts,
    t.ts + make_interval(mins => 10 + floor(random() * 110)::int),
    t.level,
    t.cause
FROM (
    SELECT
        1 + floor(random() * 20)::int AS road_segment_id,
        1 + floor(random() * 5)::int  AS level,
        (ARRAY['交通事故', '车流过大', '道路施工', '恶劣天气', '交通管制'])[1 + floor(random() * 5)::int] AS cause,
        ((DATE '2026-01-01' + floor(random() * 365)::int)::timestamp
         + make_interval(hours => floor(random() * 24)::int,
                         mins  => floor(random() * 60)::int))
            AT TIME ZONE 'Asia/Shanghai' AS ts
    FROM generate_series(1, 200)
) t;

-- ------------------------------------------------------------
-- 9. 过车记录:10 万条
--    工作日:30% 早高峰 7-9 点 + 30% 晚高峰 17-19 点,其余平峰
--    周末:早晚高峰各只占 10%,整体更平缓
--    车速受天气影响:雨 ×0.75、雪 ×0.60、雾 ×0.65
--    车道号按所在卡口的车道数生成(最多 3),保证 lane_no ≤ 卡口车道数
-- ------------------------------------------------------------
INSERT INTO pass_record (checkpoint_id, vehicle_id, pass_time, speed, lane_no)
SELECT
    y.cid,
    1 + floor(random() * 100)::int,
    (y.d::timestamp
     + make_interval(hours => y.h,
                     mins  => floor(random() * 60)::int,
                     secs  => floor(random() * 60)::int))
        AT TIME ZONE 'Asia/Shanghai',
    round((CASE WHEN y.h BETWEEN 7 AND 9 OR y.h BETWEEN 17 AND 19
                THEN 15 + random() * 45
                ELSE 40 + random() * 70 END
           * CASE w.condition
                 WHEN '雨' THEN 0.75
                 WHEN '雪' THEN 0.60
                 WHEN '雾' THEN 0.65
                 ELSE 1.0
             END)::numeric, 1),
    1 + floor(random() * least(c.lane_count, 3))::int
FROM (
    SELECT
        1 + floor(random() * 40)::int AS cid,
        d,
        CASE
            WHEN EXTRACT(ISODOW FROM d) >= 6 THEN          -- 周末:高峰期概率低
                CASE
                    WHEN r1 < 0.10 THEN 7 + floor(r2 * 3)::int    -- 早高峰 7-9 点
                    WHEN r1 < 0.20 THEN 17 + floor(r2 * 3)::int   -- 晚高峰 17-19 点
                    ELSE floor(r2 * 24)::int                      -- 平峰 0-23 点
                END
            ELSE                                           -- 工作日:正常双高峰
                CASE
                    WHEN r1 < 0.30 THEN 7 + floor(r2 * 3)::int
                    WHEN r1 < 0.60 THEN 17 + floor(r2 * 3)::int
                    ELSE floor(r2 * 24)::int
                END
        END AS h
    FROM (
        SELECT
            DATE '2026-01-01' + floor(random() * 365)::int AS d,
            random() AS r1,
            random() AS r2
        FROM generate_series(1, 100000)
    ) x
) y
JOIN checkpoint c ON c.checkpoint_id = y.cid
JOIN weather w    ON w.weather_date = y.d;

-- ------------------------------------------------------------
-- 10. 重置自增序列(前面显式指定了 ID,序列本身还停在 1)
-- ------------------------------------------------------------
SELECT setval(pg_get_serial_sequence('region', 'region_id'),       (SELECT max(region_id)       FROM region));
SELECT setval(pg_get_serial_sequence('road_segment', 'road_segment_id'), (SELECT max(road_segment_id) FROM road_segment));
SELECT setval(pg_get_serial_sequence('checkpoint', 'checkpoint_id'), (SELECT max(checkpoint_id)   FROM checkpoint));
SELECT setval(pg_get_serial_sequence('vehicle', 'vehicle_id'),     (SELECT max(vehicle_id)      FROM vehicle));

-- ------------------------------------------------------------
-- 11. 核对各表行数(应分别为 121/20/40/100/365/8760/3/200/100000)
-- ------------------------------------------------------------
SELECT 'region'           AS table_name, count(*) AS row_count FROM region
UNION ALL SELECT 'road_segment',     count(*) FROM road_segment
UNION ALL SELECT 'checkpoint',       count(*) FROM checkpoint
UNION ALL SELECT 'vehicle',          count(*) FROM vehicle
UNION ALL SELECT 'weather',          count(*) FROM weather
UNION ALL SELECT 'time_dim',         count(*) FROM time_dim
UNION ALL SELECT 'sys_user',         count(*) FROM sys_user
UNION ALL SELECT 'congestion_event', count(*) FROM congestion_event
UNION ALL SELECT 'pass_record',      count(*) FROM pass_record
ORDER BY table_name;
