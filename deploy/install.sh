#!/usr/bin/env bash
# 在服务器上、release 目录内执行:
#   sudo bash install.sh
# 作用:安装依赖、建库、导入初始化 SQL、安装 systemd 服务与定时任务、配置防火墙。
set -euo pipefail

SRC_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APP_DIR=/opt/transport-api
ENV_FILE=/etc/transport-api.env

if [[ $EUID -ne 0 ]]; then
  echo "请用 root 运行: sudo bash install.sh"
  exit 1
fi

for f in server weather; do
  if [[ ! -f "$SRC_DIR/$f" ]]; then
    echo "缺少 $SRC_DIR/$f。请先在本机执行 deploy/build.ps1 并把 release 目录上传。"
    exit 1
  fi
done

# Windows 上传的文件通常没有执行位,这里统一补上
chmod +x "$SRC_DIR/server" "$SRC_DIR/weather" "$SRC_DIR/backup.sh" 2>/dev/null || true

echo "[1/8] 安装系统依赖"
apt-get update -qq
apt-get install -y -qq postgresql postgresql-contrib curl ufw openssl

echo "[2/8] 创建运行用户"
id -u traffic >/dev/null 2>&1 || useradd --system --home "$APP_DIR" --shell /usr/sbin/nologin traffic

echo "[3/8] 安装程序文件"
mkdir -p "$APP_DIR/sql" "$APP_DIR/web"
install -m 0755 "$SRC_DIR/server" "$APP_DIR/server"
install -m 0755 "$SRC_DIR/weather" "$APP_DIR/weather"
cp -r "$SRC_DIR/web/." "$APP_DIR/web/"
cp "$SRC_DIR"/sql/*.sql "$APP_DIR/sql/"

echo "[4/8] 初始化数据库"
DB_PASS=""
NL2SQL_PASS=""
if [[ -f "$ENV_FILE" ]]; then
  DB_PASS=$(sed -n 's#.*traffic_app:\([^@]*\)@.*#\1#p' "$ENV_FILE" | head -n1 || true)
  NL2SQL_PASS=$(sed -n 's#.*traffic_nl2sql:\([^@]*\)@.*#\1#p' "$ENV_FILE" | head -n1 || true)
fi
if [[ -z "$DB_PASS" ]]; then
  DB_PASS=$(openssl rand -hex 16)
fi
if [[ -z "$NL2SQL_PASS" ]]; then
  NL2SQL_PASS=$(openssl rand -hex 16)
fi

sudo -u postgres psql -tAc "SELECT 1 FROM pg_roles WHERE rolname='traffic_app'" | grep -q 1 \
  || sudo -u postgres psql -q -c "CREATE ROLE traffic_app LOGIN PASSWORD '$DB_PASS'"
sudo -u postgres psql -q -c "ALTER ROLE traffic_app PASSWORD '$DB_PASS'"

sudo -u postgres psql -tAc "SELECT 1 FROM pg_roles WHERE rolname='traffic_nl2sql'" | grep -q 1 \
  || sudo -u postgres psql -q -c "CREATE ROLE traffic_nl2sql LOGIN PASSWORD '$NL2SQL_PASS'"
sudo -u postgres psql -q -c "ALTER ROLE traffic_nl2sql PASSWORD '$NL2SQL_PASS'"
sudo -u postgres psql -q -c "ALTER ROLE traffic_nl2sql SET default_transaction_read_only = on"
sudo -u postgres psql -q -c "ALTER ROLE traffic_nl2sql SET statement_timeout = '3000'"

sudo -u postgres psql -tAc "SELECT 1 FROM pg_database WHERE datname='traffic'" | grep -q 1 \
  || sudo -u postgres createdb traffic

for f in "$APP_DIR"/sql/01_*.sql "$APP_DIR"/sql/02_*.sql "$APP_DIR"/sql/03_*.sql "$APP_DIR"/sql/04_*.sql "$APP_DIR"/sql/06_*.sql "$APP_DIR"/sql/07_*.sql "$APP_DIR"/sql/09_*.sql "$APP_DIR"/sql/10_*.sql "$APP_DIR"/sql/11_*.sql; do
  echo "  执行 $(basename "$f")"
  sudo -u postgres psql -d traffic -v ON_ERROR_STOP=1 -q -f "$f"
done

sudo -u postgres psql -d traffic -q <<'SQL'
GRANT CONNECT ON DATABASE traffic TO traffic_app;
GRANT USAGE ON SCHEMA public TO traffic_app;
GRANT SELECT, INSERT, UPDATE, DELETE, TRUNCATE ON ALL TABLES IN SCHEMA public TO traffic_app;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO traffic_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE, TRUNCATE ON TABLES TO traffic_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO traffic_app;

GRANT CONNECT ON DATABASE traffic TO traffic_nl2sql;
SQL

echo "[5/8] 写入环境变量"
if [[ ! -f "$ENV_FILE" ]]; then
  cat > "$ENV_FILE" <<EOF
DATABASE_URL=postgres://traffic_app:${DB_PASS}@127.0.0.1:5432/traffic?sslmode=disable
NL2SQL_DATABASE_URL=postgres://traffic_nl2sql:${NL2SQL_PASS}@127.0.0.1:5432/traffic?sslmode=disable
LISTEN_ADDR=127.0.0.1:8081
AMAP_KEY=
COLLECT_INTERVAL_MINUTES=10
EOF
  chmod 600 "$ENV_FILE"
else
  echo "  $ENV_FILE 已存在,保留原配置(同步数据库密码)"
  sed -i "s#traffic_app:[^@]*@#traffic_app:${DB_PASS}@#" "$ENV_FILE"
  if grep -q '^NL2SQL_DATABASE_URL=' "$ENV_FILE"; then
    sed -i "s#traffic_nl2sql:[^@]*@#traffic_nl2sql:${NL2SQL_PASS}@#" "$ENV_FILE"
  else
    echo "NL2SQL_DATABASE_URL=postgres://traffic_nl2sql:${NL2SQL_PASS}@127.0.0.1:5432/traffic?sslmode=disable" >> "$ENV_FILE"
  fi
fi

echo "[6/8] 安装 systemd 服务"
chown -R traffic:traffic "$APP_DIR"
chmod 755 "$APP_DIR"
install -d -m 0700 -o postgres -g postgres /var/backups/transport-api
install -m 0644 "$SRC_DIR/transport-api.service" /etc/systemd/system/
install -m 0644 "$SRC_DIR/weather.service" "$SRC_DIR/weather.timer" \
                   "$SRC_DIR/backup.service" "$SRC_DIR/backup.timer" /etc/systemd/system/
install -m 0755 "$SRC_DIR/backup.sh" /usr/local/bin/transport-backup.sh
systemctl daemon-reload
systemctl enable --now transport-api.service
systemctl enable --now weather.timer
systemctl enable --now backup.timer

echo "[7/8] 配置防火墙"
ufw allow 22/tcp >/dev/null
ufw allow 80/tcp >/dev/null
ufw allow 443/tcp >/dev/null
ufw --force enable >/dev/null

echo "[8/8] 导入真实天气(可选)"
export DATABASE_URL="postgres://traffic_app:${DB_PASS}@127.0.0.1:5432/traffic?sslmode=disable"
if sudo -u traffic env DATABASE_URL="$DATABASE_URL" "$APP_DIR/weather" >>/var/log/transport-weather.log 2>&1; then
  echo "  真实天气导入完成(过车记录已按真实天气重算)"
else
  echo "  天气导入失败,可稍后手动执行:"
  echo "    sudo -u traffic env DATABASE_URL='$DATABASE_URL' $APP_DIR/weather"
fi

echo
echo "部署完成"
echo "  服务状态: systemctl status transport-api --no-pager"
echo "  本地测试: curl -s http://127.0.0.1:8081/api/ping"
echo "  下一步:"
echo "    1. 编辑 /etc/transport-api.env 填入 AMAP_KEY,然后 systemctl restart transport-api"
echo "    2. 安装 Caddy 并配置 /etc/caddy/Caddyfile(见部署文档)"
