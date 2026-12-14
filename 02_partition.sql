-- ============================================================
-- 02_partition.sql:pass_record 月分区
-- 分区范围必须覆盖模拟数据的时间跨度
-- 例如造 2026 年 1-12 月的数据,就建 12 个月分区
-- ============================================================

-- 2026 年 1-12 月分区
CREATE TABLE pass_record_2026_01
PARTITION OF pass_record 
FOR VALUES FROM ('2026-01-01 00:00:00+08') TO ('2026-02-01 00:00:00+08');
CREATE TABLE pass_record_2026_02 
PARTITION OF pass_record 
FOR VALUES FROM ('2026-02-01 00:00:00+08') TO ('2026-03-01 00:00:00+08');
CREATE TABLE pass_record_2026_03 
PARTITION OF pass_record 
FOR VALUES FROM ('2026-03-01 00:00:00+08') TO ('2026-04-01 00:00:00+08');
CREATE TABLE pass_record_2026_04 
PARTITION OF pass_record 
FOR VALUES FROM ('2026-04-01 00:00:00+08') TO ('2026-05-01 00:00:00+08');
CREATE TABLE pass_record_2026_05 
PARTITION OF pass_record 
FOR VALUES FROM ('2026-05-01 00:00:00+08') TO ('2026-06-01 00:00:00+08');
CREATE TABLE pass_record_2026_06 
PARTITION OF pass_record 
FOR VALUES FROM ('2026-06-01 00:00:00+08') TO ('2026-07-01 00:00:00+08');
CREATE TABLE pass_record_2026_07 
PARTITION OF pass_record 
FOR VALUES FROM ('2026-07-01 00:00:00+08') TO ('2026-08-01 00:00:00+08');
CREATE TABLE pass_record_2026_08 
PARTITION OF pass_record 
FOR VALUES FROM ('2026-08-01 00:00:00+08') TO ('2026-09-01 00:00:00+08');
CREATE TABLE pass_record_2026_09 
PARTITION OF pass_record 
FOR VALUES FROM ('2026-09-01 00:00:00+08') TO ('2026-10-01 00:00:00+08');
CREATE TABLE pass_record_2026_10 
PARTITION OF pass_record 
FOR VALUES FROM ('2026-10-01 00:00:00+08') TO ('2026-11-01 00:00:00+08');
CREATE TABLE pass_record_2026_11 
PARTITION OF pass_record 
FOR VALUES FROM ('2026-11-01 00:00:00+08') TO ('2026-12-01 00:00:00+08');
CREATE TABLE pass_record_2026_12 
PARTITION OF pass_record 
FOR VALUES FROM ('2026-12-01 00:00:00+08') TO ('2027-01-01 00:00:00+08');
