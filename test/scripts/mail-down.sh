#!/bin/sh
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
if [ "${SMAIL_REMOTE_EXEC:-}" != 1 ]; then
  exec "$ROOT/scripts/remote.sh" sh 'SMAIL_REMOTE_EXEC=1 test/scripts/mail-down.sh'
fi
# 仅清理本 Compose 项目及其数据卷；证书保留。
exec docker compose -p smail-test -f "$ROOT/test/mailserver/docker-compose.yml" down --volumes --remove-orphans
