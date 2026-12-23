# transport-api

城市交通流量分析与可视化系统 —— 后端 API。

## 技术栈

- Go 1.25 + Gin + pgx/v5
- PostgreSQL 19（`traffic` 库，数据由 `../04_seed.sql` 生成）

## 目录结构

```
backend/
├── cmd/
│   ├── server/main.go      入口：连库（含 NL2SQL 只读池）、采集器、路由与优雅停机
│   └── weather/main.go     Open-Meteo 真实天气导入工具
├── internal/
│   ├── api/                HTTP 路由、鉴权、限流、CSV 导出与安全单测
│   ├── auth/               内存会话管理与 bcrypt 密码校验
│   ├── collector/          高德/模拟实时路况采集器
│   ├── db/                 主库与 NL2SQL 只读连接池初始化
│   ├── nl2sql/             NL2SQL 提示词、SQL 提取与只读安全校验
│   └── store/              PostgreSQL 数据访问层
├── web/                    原生 HTML/CSS/JS 前端与 ECharts
└── go.mod / go.sum
```

## 运行

前置：PostgreSQL 已启动，且已按顺序执行：

```
00_reset → 01_schema → 02_partition → 03_index → 04_seed → 06_realtime → 07_views_triggers → 09_fix_segment_geo → 10_monitor → 11_security_hardening
```

（`05_analysis.sql` 是分析查询演示，不参与建库流程；旧库升级只需执行 `11_security_hardening.sql`。）

运行单元测试（无需连接数据库）：

```bat
cd backend
go test -v ./...
```

导入真实天气（可选，推荐）：

```bat
go run ./cmd/weather              # 拉取 2026-01-01 至今的真实天气,并按天气重算过车记录
go run ./cmd/weather -reseed=false  # 只更新天气,不动过车记录
```

启动服务：

```bat
cd backend
go run ./cmd/server
```

默认监听 `http://localhost:8081`，可用环境变量修改：

```bat
set PORT=8082
set DATABASE_URL=postgres://postgres@localhost:5432/traffic?sslmode=disable
go run ./cmd/server
```

## 前端

启动后端后直接访问 `http://localhost:8081/`，页面通过 `/api/*` 拉数据。

```
web/
├── index.html        页面结构（KPI + 9 张图表）
├── style.css         样式（浅色 / 暗色自动切换）
├── app.js            fetch 数据 + ECharts 配置
└── echarts.min.js    本地 ECharts 5.5.1
```

图表包含：小时流量、小时均速、月度趋势、工作日/周末对比、拥堵 Top 10、
拥堵原因、天气影响、各区排名、车型构成、卡口 Top 10。
每张图下方有「查看数据」表格。

## 接口

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/ping` | 连通性检查，返回数据库时间 |
| GET | `/api/hourly-flow` | 全天各小时过车量 |
| GET | `/api/hourly-speed` | 全天各小时平均车速 |
| GET | `/api/day-type-comparison` | 工作日 / 周末对比 |
| GET | `/api/monthly-trend` | 月度流量趋势 |
| GET | `/api/congestion-top` | 拥堵最严重路段 Top 10 |
| GET | `/api/congestion-causes` | 拥堵原因构成 |
| GET | `/api/weather-speed` | 天气对平均车速的影响 |
| GET | `/api/district-ranking` | 各行政区过车量排名 |
| GET | `/api/vehicle-types` | 车型构成 |
| GET | `/api/checkpoint-top` | 最繁忙卡口 Top 10 |

### 车辆查询

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/road-segments` | 路段下拉列表 |
| GET | `/api/vehicles/:plate/passes` | 过车记录分页，支持 `page` `size` `from` `to` |

### 拥堵事件管理

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/congestion-events` | 列表，支持 `status` `level` `page` `size` |
| POST | `/api/congestion-events` | 新增，body：`road_segment_id` `level` `cause` `start_time?` |
| PATCH | `/api/congestion-events/:id/close` | 结束事件（已结束返回 409） |
| DELETE | `/api/congestion-events/:id` | 删除事件 |

### 基础数据管理

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/regions` | 区域下拉列表 |
| GET | `/api/segments` | 路段列表 |
| POST | `/api/segments` | 新增路段 |
| PUT | `/api/segments/:id` | 修改路段 |
| DELETE | `/api/segments/:id` | 删除路段（被卡口/事件引用时返回 409） |
| GET | `/api/checkpoints` | 卡口列表 |
| POST | `/api/checkpoints` | 新增卡口（车道数受触发器校验） |
| PUT | `/api/checkpoints/:id` | 修改卡口 |
| DELETE | `/api/checkpoints/:id` | 删除卡口（被过车记录引用时返回 409） |

### 登录与权限

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/auth/login` | body `{"username","password"}`，成功后下发 HttpOnly Cookie（12 小时） |
| POST | `/api/auth/logout` | 退出登录 |
| GET | `/api/auth/me` | 当前登录用户 |

演示账号（`04_seed.sql` 已切换为 bcrypt 哈希，旧库若仍为 MD5 会在首次登录时自动升级，或执行 `11_security_hardening.sql` 批量升级）：

| 账号 | 密码 | 角色 | 权限 |
|---|---|---|---|
| admin | admin123 | admin | 全部功能（含管理、压测、车辆查询、CSV 导出与全部写操作） |
| analyst | analyst123 | analyst | 实时监测、关注路段/告警、NL2SQL 智能查询，以及在 `/congestion` 上报并管理自己提交的事件 |
| operator | operator123 | operator | 同普通用户权限 |

- 除 `/api/auth/login`、`/api/ping` 外所有 `/api/*` 需要登录，未登录返回 401
- 管理类、压测类（`/api/benchmark/partition`、`/api/hourly-*` 等）、车辆查询（`/api/vehicles/:plate/passes`）、基础数据（`/api/regions`、`/api/segments`、`/api/checkpoints`）以及全部 CSV 导出接口均在后端强制 `requireAdmin`，普通用户调用返回 403
- `/api/auth/login` 与 `/api/nl2sql` 均启用了基础限流（默认每分钟 10 次，超限返回 429）
- 在 HTTPS 或 `COOKIE_SECURE=true` 下自动为会话 Cookie 开启 `Secure` 标志
- 页面由前端 `auth.js` 调 `/api/auth/me` 决定跳转与导航显示
- 启用应用登录后，Caddy 的 Basic Auth 可以去掉（避免双重登录）

### 智能查询(NL2SQL)

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/nl2sql` | body `{"question":"..."}`,返回 `sql` / `columns` / `rows` |

流程:问题 + 表结构提示词（已移除 `sys_user`）发给大模型(OpenAI 兼容接口)→ 提取 SQL → 校验只允许单条 SELECT、禁止注释与 `sys_user`/`pg_catalog`/`pg_sleep` 等敏感对象 →
在只读事务中执行(3 秒超时、最多 100 行,失败时把报错回传模型修正一次)。

环境变量:

| 变量 | 说明 |
|---|---|
| `NL2SQL_DATABASE_URL` | **强烈推荐**：独立只读账号（`traffic_nl2sql`，已 `REVOKE sys_user`）连接串；未配置时回退主池并打印启动告警 |
| `LLM_API_KEY` | 大模型 Key(也兼容 `DEEPSEEK_API_KEY`) |
| `LLM_BASE_URL` | 默认 `https://api.deepseek.com` |
| `LLM_MODEL` | 默认 `deepseek-chat` |

### 导出

| 路径 | 说明 |
|---|---|
| `/api/export/monthly-trend.csv` | 月度流量 |
| `/api/export/congestion-events.csv` | 全部拥堵事件 |
| `/api/export/pass-records.csv?plate=...` | 某辆车的过车记录（`limit` 默认 10000，上限 50000） |

查询接口返回 JSON（错误时 `{"error": "..."}`）；导出为带 UTF-8 BOM 的 CSV，Excel 打开中文不乱码。

## 数据来源

| 数据 | 来源 | 说明 |
|---|---|---|
| `pass_record`、`vehicle`、历史 `congestion_event` | 模拟 | 04_seed 生成，课设演示用 |
| `weather`（2026-01-01 至今） | **Open-Meteo** | 真实历史天气，`source = open-meteo` |
| `weather`（未来日期） | 模拟 | `source = seed` |
| `segment_status` | **高德路径规划** | 真实路况推算，`source = amap_driving` |
| 自动拥堵事件 | 真实路况 | `cause = 实时路况自动生成` |
| `region`（6 区 + 114 街道/乡镇） | **高德行政区划** | 街道名来自 `/v3/config/district`,路段归属来自逆地理编码 `township` |

注意：重新执行 `04_seed.sql` 会把天气重置为模拟数据，之后需要再跑一次 `go run ./cmd/weather`。

## 视图与触发器（07_views_triggers.sql）

**11 个视图**封装复杂聚合与分区表查询，后端 `store` 层直接 `SELECT ... FROM v_xxx`：

| 视图 | 说明 |
|---|---|
| v_hourly_flow / v_hourly_speed | 全天各小时流量、均速 |
| v_day_type_comparison | 工作日 vs 周末 |
| v_monthly_trend | 月度流量 |
| v_congestion_ranking / v_congestion_causes | 拥堵排行、原因构成 |
| v_weather_speed | 天气对车速影响 |
| v_district_ranking | 各区流量排名 |
| v_vehicle_type_share | 车型构成 |
| v_checkpoint_top | 卡口排行 |
| v_realtime_latest / v_current_congestion | 每个路段最新路况 / 带拥堵程度排序权重 |

**2 个触发器 + 1 个部分唯一索引**实现 `CHECK` 做不到的跨表校验与并发安全规则：

1. `trg_checkpoint_lane_limit`：卡口车道数不能超过所在路段车道数
2. `trg_segment_lane_floor`：路段车道数不能改得比其卡口的最大车道数还小（与 1 互为正反）
3. `uq_congestion_single_open`（部分唯一索引 `WHERE end_time IS NULL`）：同一路段同时只能有一个未结束的拥堵事件（替代旧触发器，并发安全，冲突返回 HTTP 409）

## 实时路况（高德路径规划反推）

`06_realtime.sql` 建两张表：

- `segment_geo`：路段的起终点坐标，首次启动时用地理编码接口填充
- `segment_status`：每轮采集的状态、推算车速、拥堵比

采集逻辑（`internal/collector`）：

1. 每 `COLLECT_INTERVAL_MINUTES`（默认 10）分钟，对每个路段查询高德驾车路径规划
2. 拥堵比 = 实际耗时 / (距离 ÷ 限速)
3. 按比例分级：<1.2 畅通、<1.5 缓行、<2.0 拥堵、≥2.0 严重拥堵
4. 连续 3 轮拥堵/严重拥堵自动生成 `congestion_event`；连续 3 轮畅通自动结束

环境变量：

| 变量 | 说明 |
|---|---|
| `AMAP_KEY` | 高德 Web 服务 Key；不设置则使用模拟 Provider |
| `COLLECTOR` | `off` 关闭采集；`mock` 强制模拟；默认有 Key 用高德、无 Key 用模拟 |
| `COLLECT_INTERVAL_MINUTES` | 采集间隔，默认 10 分钟 |

接口：

- `GET /api/realtime-status`：每个路段最新一条路况
- `GET /api/realtime-hourly?days=7`：近 N 天按小时聚合的平均通行速度（从开始采集时累积）

注意：

- 首次真实采集需要对 20 个路段做 40 次地理编码；个别起点/终点名称可能编码失败，日志会打印路段 ID，可在 `segment_geo` 里手工修正坐标后重启
- `segment_status` 默认只保留 30 天，采集器每 6 小时清理一次
- 高德数据仅用于课设展示，页面需标注数据来源

## 页面

| 路径 | 内容 | 权限 |
|---|---|---|
| `/` | 实时监测：真实路况、告警通知、关注路段、近 7 天拥堵比/车速趋势、今日天气、最近用户上报 | 登录用户 |
| `/congestion` | 事故与拥堵上报（真实 UGC 增删改） | 登录用户（普通用户仅管理自己上报的） |
| `/benchmark` | 性能压测数据集（10 万条模拟过车记录，分区裁剪 EXPLAIN 演示） | 管理员 |
| `/vehicles` | 车辆查询（分页 + 导出） | 管理员 |
| `/manage` | 基础数据管理（路段、卡口的新增 / 修改 / 删除） | 管理员 |

### 监测工具接口（真实数据）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/monitor/summary` | 监测概览（路段状态统计、关注数、今日上报、未读告警、今日天气） |
| GET/POST/DELETE | `/api/watch`、`/api/watch/:segment_id` | 我的关注路段 |
| GET | `/api/alerts?limit=20` | 我的告警列表与未读数 |
| POST | `/api/alerts/:id/read`、`/api/alerts/read-all` | 标记已读 |
| GET | `/api/weather/today` | 今日天气与近 7 天真实天气 |
| GET | `/api/realtime-trend?days=7` | 真实采集路况按小时聚合（拥堵比、车速、拥堵样本数） |
| GET | `/api/reports/recent` | 最近用户上报（UGC） |
| PUT | `/api/congestion-events/:id` | 编辑上报（管理员或上报人本人） |
| GET | `/api/benchmark/partition?month=2026-03` | 分区裁剪 EXPLAIN ANALYZE 演示 |

说明：用户上报的事件 `reporter_id` 非空；实时自动事件 `cause='实时路况自动生成'`；模拟种子事件两者皆空。
基准/模拟视图（v_congestion_ranking、v_congestion_causes）只统计种子事件，与真实上报隔离。
