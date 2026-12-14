#!/usr/bin/env bash
# 每天备份 traffic 库,保留 14 天。
# 由 backup.service 以 postgres 用户执行(本地 peer 认证,不需要密码)。
set -euo pipefail

BACKUP_DIR=/var/backups/transport-api
KEEP_DAYS=14

mkdir -p "$BACKUP_DIR"
chmod 700 "$BACKUP_DIR"

STAMP=$(date +%Y%m%d_%H%M%S)
FILE="$BACKUP_DIR/traffic_${STAMP}.dump"

pg_dump -Fc --no-owner --no-privileges -d traffic -f "$FILE"
find "$BACKUP_DIR" -name 'traffic_*.dump' -type f -mtime +"$KEEP_DAYS" -delete

echo "$(date '+%F %T') backup ok: $FILE ($(du -h "$FILE" | cut -f1))"
