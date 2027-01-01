# 城市交通流量分析与实时拥堵监测系统 (`transport-systems`)

[![Go CI](https://github.com/xianyangsheyue/transport-systems/actions/workflows/ci.yml/badge.svg)](https://github.com/xianyangsheyue/transport-systems/actions/workflows/ci.yml)
![Go 1.25](https://img.shields.io/badge/Go-1.25-00ADD8?style=flat&logo=go&logoColor=white)
![PostgreSQL 19](https://img.shields.io/badge/PostgreSQL-19-4169E1?style=flat&logo=postgresql&logoColor=white)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

> 基于 **Go 1.25 (Gin + pgx/v5) + PostgreSQL 19 + 原生前端 / ECharts 5.5 + DeepSeek NL2SQL** 构建的全栈交通监测与分析系统，涵盖高德实时路况采集、通勤路段告警与事故上报、10 万级分区表性能基准、纵深防御 NL2SQL 智能问数以及 Linux 生产级自动化运维。

---

## 系统架构

```mermaid
flowchart TB
    subgraph Client["前端可视化 (原生 HTML/CSS/JS + ECharts 5.5)"]
        UI1["/ 实时监测仪表盘（路况 / 告警 / 关注 / 天气 / 趋势）"]
        UI2["/congestion 事故与拥堵上报 (UGC)"]
        UI3["/benchmark 分区裁剪 EXPLAIN 压测页 · /vehicles · /manage"]
        UI4["NL2SQL 智能问数对话框"]
    end

    subgraph Edge["接入层"]
        CADDY["Caddy 反向代理 (HTTPS / 转发至 127.0.0.1:8081)"]
    end

    subgraph GoAPI["Go 1.25 后端服务 (Gin + pgx/v5)"]
        AUTH["认证与安全：RBAC / bcrypt 平滑升级 / HttpOnly Cookie / 限流 (429)"]
        API["REST API & UTF-8 BOM CSV 导出"]
        NL2["NL2SQL 引擎：Prompt 裁剪 → 正则校验 → 只读事务执行 → 报错自修正"]
        COL["后台实时采集器：context 优雅停机 + 400ms 节流 + 10021 退避重试"]
    end

    subgraph Ext["外部真实数据源"]
        AMAP["高德 Web 服务 (地理编码 / 驾车路径规划 / 行政区划)"]
        METEO["Open-Meteo 真实历史天气 (cmd/weather)"]
        LLM["OpenAI 兼容大模型 (默认 DeepSeek)"]
    end

    subgraph PG["PostgreSQL 19 (双连接池隔离)"]
        APP["主业务池 traffic_app\n12 张核心表 · 12 个月 RANGE 分区 · BRIN/部分唯一索引 · 12 视图 · 2 触发器"]
        RO["NL2SQL 独立只读池 traffic_nl2sql\n最小权限只读 · REVOKE sys_user · 3s 超时 / 100 行上限"]
    end

    Client --> CADDY --> AUTH --> API
    UI4 --> CADDY --> AUTH --> NL2
    NL2 --> LLM
    NL2 -->|"只读事务"| RO
    API --> APP
    COL --> AMAP
    COL -->|"连续 3 轮拥堵/畅通自动事件闭环"| APP
    METEO -->|"systemd 定时同步"| APP
```

---

## 核心工程亮点

### 1. PostgreSQL 深度建模、分区裁剪与并发约束重构
- **12 张核心业务与监测表**：覆盖 `市 → 区 → 街道/乡镇` 三级行政区划自关联（6 区 + 114 个高德真实街道/乡镇、20 条真实路口坐标路段）、卡口、车辆、天气、过车记录、拥堵/事故事件、关注路段（`segment_watch`）与告警通知（`alert`）。
- **12 个月 RANGE 分区 + BRIN 索引**：对 `pass_record` 过车事实表按 `pass_time` 实施 12 个月分区（`02_partition.sql`），结合时间列 **BRIN 索引**与业务复合索引（`03_index.sql`）；提供 `/benchmark` 与 `GET /api/benchmark/partition` 在 10 万条数据集上可视化演示 `EXPLAIN ANALYZE` 分区裁剪。
- **视图与跨表双向触发器**：封装 **12 个数据库视图**（`07_views_triggers.sql`）统一复杂聚合与实时路况查询口径；使用 2 个 PL/pgSQL 双向触发器（`trg_checkpoint_lane_limit` / `trg_segment_lane_floor`）强制 `路段车道数 ≥ 卡口车道数`。
- **部分唯一索引根治并发竞态**：将原在 PostgreSQL 默认 `READ COMMITTED` 下存在“先查后插”并发竞态的 `BEFORE INSERT` 触发器，重构为**部分唯一索引** `uq_congestion_single_open (road_segment_id) WHERE end_time IS NULL`（`03_index.sql` / `11_security_hardening.sql`），数据库层原子保障同路段单活事件安全，后端捕获 `pgx` SQLSTATE `23505` 返回 HTTP `409 Conflict`。

### 2. 高德实时路况采集、QPS 限流治理与自动事件闭环
- 后台定时采集器（`backend/internal/collector`）对接高德地理编码与驾车路径规划 API，按 `拥堵比 = 实际耗时 / (距离 ÷ 限速)` 实时反推车速并分级（畅通 / 缓行 / 拥堵 / 严重拥堵）；无 Key 时可自动降级模拟通道。
- 针对高德个人 Key 3 QPS 上限实现 **400ms 统一节流（≈ 2.5 QPS）+ `10021 (CUQPS_HAS_EXCEEDED_THE_LIMIT)` 退避重试**，配合响应 `context` 取消的 `sleepCtx`，保障单轮 20 路段稳定采满。
- 实现**连续 3 轮拥堵/严重拥堵自动生成事件、连续 3 轮畅通自动结单**，并联动用户关注路段触发站内告警；`cmd/weather` 对接 Open-Meteo 同步真实历史天气。

### 3. 纵深防御的 NL2SQL 智能问数
- 流程：中文自然语言 + 业务 Schema Prompt（已隐藏 `sys_user`）→ 大模型生成 SQL → 提取与安全校验 → 只读事务执行（执行报错时自动回传错误信息给模型修正 1 次）。
- **三层安全防线**：
  1. **应用层校验**（`backend/internal/nl2sql`）：只放行单条 `SELECT`/`WITH`，禁止多语句 `;`、SQL 注释（`--`/`/*`）、写操作关键字及 `sys_user` / `pg_catalog` / `information_schema` / `pg_sleep` / `pg_read_file` / `dblink` 等受限对象；
  2. **数据库层物理隔离**（`11_security_hardening.sql`）：配置独立最小权限只读账号 `traffic_nl2sql` 与专属连接池，显式 `REVOKE ALL ON TABLE sys_user`；
  3. **资源边界**：强制在只读事务中执行，限定 **3 秒超时 + 最多返回 100 行**，接口叠加每分钟 10 次限流（HTTP `429`）。

### 4. 安全加固、工程测试与生产级 Linux 部署
- **认证与权限**：RBAC 权限分级（`admin` / `analyst` / `operator`）、`bcrypt` 密码哈希（支持旧版 MD5 账号首次登录无感升级）、`HttpOnly`/`Secure` Cookie 会话、登录/NL2SQL 固定窗口限流、带 UTF-8 BOM 的大表 CSV 导出。
- **优雅停机与单元测试**：`signal.NotifyContext` 捕获 `SIGINT`/`SIGTERM` 执行 HTTP `Shutdown` 与采集器 `WaitGroup` 优雅退出；覆盖安全鉴权/RBAC/限流、密码校验、NL2SQL 拦截、采集 QPS 重试的自动化单元测试（无需外部数据库即可运行）。
- **自动化运维**：提供 `deploy/build.ps1` 跨平台打包与 `deploy/install.sh` 一键安装脚本，配合 `systemd` 守护服务、Caddy 反向代理以及每日 `pg_dump`（14 天滚动保留）与天气同步 `systemd timer`。

---

## 目录结构

```text
transport-systems/
├── 00_reset.sql ~ 11_security_hardening.sql   # 数据库建表、月分区、索引、种子数据、视图触发器与安全加固脚本
├── backend/
│   ├── cmd/
│   │   ├── server/main.go                     # HTTP 服务入口：双连接池、采集器、路由与优雅停机
│   │   └── weather/main.go                    # Open-Meteo 真实天气同步工具
│   ├── internal/
│   │   ├── api/                               # Gin 路由、RBAC 鉴权、限流、CSV 导出与安全单测
│   │   ├── auth/                              # 会话管理、bcrypt 校验与单测
│   │   ├── collector/                         # 高德/模拟路况采集、400ms 节流与 10021 重试单测
│   │   ├── db/                                # 主业务池与 NL2SQL 只读连接池初始化
│   │   ├── nl2sql/                            # Schema 提示词、SQL 提取、安全校验与单测
│   │   └── store/                             # PostgreSQL 数据访问层
│   ├── web/                                   # 原生 HTML/CSS/JS 前端页面与 ECharts 5.5
│   └── README.md                              # 后端 API 接口、视图与环境变量详单
└── deploy/
    ├── build.ps1 / install.sh                 # 一键交叉编译打包与 Ubuntu 服务器自动化部署
    ├── Caddyfile                              # Caddy 反向代理配置模板
    ├── transport-api.service                  # 后端 systemd 服务单元
    ├── backup.sh / backup.{service,timer}     # 每日自动 pg_dump 备份（保留 14 天）
    ├── weather.{service,timer}                # 每日真实天气同步定时任务
    └── README.md                              # Linux 生产部署与运维手册
```

---

## 快速开始

### 1. 运行单元测试（无需数据库）

```bash
cd backend
go test -v ./...
```

### 2. 初始化 PostgreSQL 数据库

创建数据库 `traffic` 后按顺序执行以下 SQL 脚本（不包含演示脚本 `05_analysis.sql`）：

```text
01_schema.sql → 02_partition.sql → 03_index.sql → 04_seed.sql → 06_realtime.sql → 07_views_triggers.sql → 09_fix_segment_geo.sql → 10_monitor.sql → 11_security_hardening.sql
```

### 3. 启动后端服务

```bash
cd backend
# Windows PowerShell 示例
$env:DATABASE_URL = "postgres://postgres@localhost:5432/traffic?sslmode=disable"
# 可选：配置独立只读池、高德 Key 与大模型 Key（未配置 AMAP_KEY 时自动走模拟采集）
# $env:NL2SQL_DATABASE_URL = "postgres://traffic_nl2sql:...@localhost:5432/traffic?sslmode=disable"
# $env:AMAP_KEY = "your_amap_key"
# $env:LLM_API_KEY = "your_deepseek_api_key"

go run ./cmd/server
```

启动后访问 `http://localhost:8081/`（演示账号：`admin / admin123`、`analyst / analyst123`）。

---

## 详细文档

- 后端接口、数据来源、视图/触发器与环境变量说明：[backend/README.md](backend/README.md)
- Ubuntu 服务器一键部署、Caddy 配置与备份恢复手册：[deploy/README.md](deploy/README.md)
- 开源协议：[MIT License](LICENSE)
