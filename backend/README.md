# transport-api

城市交通流量分析与可视化系统 —— 后端 API。

## 技术栈

- Go 1.25 + Gin + pgx/v5
- PostgreSQL 19（`traffic` 库，数据由 `../04_seed.sql` 生成）

## 目录结构

```
backend/
├── cmd/server/main.go      入口：连库、注册路由、启动
├── internal/
│   ├── db/db.go            连接池初始化
│   ├── store/store.go      全部 SQL 与分析结果结构体
│   └── api/router.go       HTTP 路由
└── go.mod / go.sum
```

## 运行

前置：PostgreSQL 已启动，且已执行

```
00_reset → 01_schema → 02_partition → 03_index → 04_seed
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

所有接口均为只读查询，返回 JSON 数组（错误时返回 `{"error": "..."}` 与 500 状态码）。
