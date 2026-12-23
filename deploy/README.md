# 部署文档

从一台全新的 Ubuntu 服务器到系统跑起来，按顺序执行即可。

## 0. 准备

- 服务器：2 核 2G 以上，Ubuntu 22.04 / 24.04
- 安全组 / 防火墙放行：`22`、`80`、`443`
- 本机已安装 Go（打包用），服务器不需要装 Go

> 大陆地域绑定域名需要 ICP 备案；没有域名可以直接用 `http://IP/` 访问（Caddy 监听 80）。

## 1. 本机打包

在仓库根目录执行：

```powershell
powershell -ExecutionPolicy Bypass -File deploy\build.ps1
```

会生成 `deploy\release\`，包含：

```
release/
├── server                   Linux 二进制
├── weather                  天气导入工具
├── web/                     前端静态文件
├── sql/                     00~11 初始化与升级 SQL
├── install.sh
├── transport-api.service
├── weather.service / .timer
├── backup.service / .timer
├── backup.sh
└── Caddyfile
```

## 2. 上传

```bash
scp -r deploy/release root@服务器IP:/root/transport-release
```

## 3. 一键安装

SSH 登录服务器：

```bash
ssh root@服务器IP
cd /root/transport-release
sudo bash install.sh
```

脚本会完成：

1. 安装 PostgreSQL、curl、ufw
2. 创建系统用户 `traffic`
3. 安装程序到 `/opt/transport-api`
4. 创建数据库 `traffic`、主业务账号 `traffic_app` 与 NL2SQL 专用只读账号 `traffic_nl2sql`（均使用随机密码，后者显式排除 `sys_user`）
5. 按顺序执行 `01~11` 建库与加固脚本（不含 `00_reset` / `05_analysis`）
6. 生成 `/etc/transport-api.env`（含 `DATABASE_URL` 与 `NL2SQL_DATABASE_URL`）
7. 安装并启动 `transport-api`、天气定时任务、备份定时任务
8. 配置 ufw
9. 导入真实天气并按天气重算过车记录

完成后检查：

```bash
systemctl status transport-api --no-pager
curl -s http://127.0.0.1:8081/api/ping
```

看到 `{"status":"ok",...}` 就说明后端正常。

## 4. 配置高德 Key

```bash
sudo nano /etc/transport-api.env
# 填入 AMAP_KEY=你的Key
sudo systemctl restart transport-api
# 看日志确认走了真实通道
journalctl -u transport-api -n 30 --no-pager
```

日志出现 `collector: 使用高德路径规划推算路况` 即成功；首次启动会做地理编码，
之后每 10 分钟采集一轮。

## 5. 配置 Caddy（反向代理 + 访问密码）

安装 Caddy（官方源）：

```bash
sudo apt install -y debian-keyring debian-archive-keyring apt-transport-https curl
curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/gpg.key' \
  | sudo gpg --dearmor -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt' \
  | sudo tee /etc/apt/sources.list.d/caddy-stable.list
sudo apt update
sudo apt install -y caddy
```

生成密码哈希：

```bash
caddy hash-password --plaintext '你的访问密码'
```

编辑 `/etc/caddy/Caddyfile`，参考 release 目录里的 `Caddyfile`：

```
:80 {
    basic_auth {
        admin $2a$14$...生成的哈希...
    }
    reverse_proxy 127.0.0.1:8081
}
```

有域名时把 `:80` 换成域名，Caddy 会自动申请 HTTPS 证书。

```bash
sudo systemctl reload caddy
```

浏览器访问 `http://服务器IP/`，输入用户名 `admin` 和刚才的密码。

## 6. 验证清单

| 检查 | 命令 / 位置 | 期望 |
|---|---|---|
| 服务运行 | `systemctl status transport-api` | active (running) |
| 后端连通 | `curl 127.0.0.1:8081/api/ping` | status ok |
| 定时器 | `systemctl list-timers \| grep -E 'weather\|backup'` | 两个已启用 |
| 实时路况 | 页面「实时路况」卡片 | 标签显示「真实」 |
| 数据增长 | `sudo -u postgres psql -d traffic -c "select count(*) from segment_status;"` | 每 10 分钟增加约 20 |

## 7. 备份与恢复

定时任务每天 03:30 备份到 `/var/backups/transport-api/`，保留 14 天。

手动备份：

```bash
sudo systemctl start backup.service
ls -lh /var/backups/transport-api/
```

恢复：

```bash
sudo systemctl stop transport-api
sudo -u postgres pg_restore --clean --if-exists -d traffic /var/backups/transport-api/traffic_XXXX.dump
sudo systemctl start transport-api
```

**重要**：试用机到期会回收，记得定期把 dump 下载到本地：

```bash
scp root@服务器IP:/var/backups/transport-api/*.dump ./
```

## 8. 更新程序

本机重新 `build.ps1`，上传后：

```bash
sudo systemctl stop transport-api
sudo install -m 0755 server /opt/transport-api/server
sudo install -m 0755 weather /opt/transport-api/weather
sudo cp -r web/. /opt/transport-api/web/
sudo chown -R traffic:traffic /opt/transport-api
sudo systemctl start transport-api
```

SQL 结构有变化时再按需执行对应的 `sql/` 脚本。

## 9. 常见问题

**实时路况标签一直是「模拟」**
- `/etc/transport-api.env` 里 `AMAP_KEY` 没填或没重启服务
- Key 没有路径规划权限
- 看 `journalctl -u transport-api` 里的采集日志

**地理编码失败**
- 日志会打印路段 ID 和地名
- 启动时对缺失坐标的路段会自动用「哈尔滨市+地名」重试
- 仍失败就查高德地理编码，手工写入 `segment_geo`

**页面打不开**
- 确认 Caddy 在运行：`systemctl status caddy`
- 确认安全组/防火墙开了 80
- Go 服务只监听 127.0.0.1，必须通过 Caddy 访问

**数据库连不上**
- `systemctl status postgresql`
- `sudo -u postgres psql -d traffic -c '\dt'`
- 检查 `/etc/transport-api.env` 里的密码和 `traffic_app` 角色是否一致
