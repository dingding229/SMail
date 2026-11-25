#!/bin/sh
set -eu
mkdir -p /var/mail/vhosts /run/dovecot
chown smailbox:smailbox /var/mail/vhosts
dovecot
postfix start
trap 'postfix stop; dovecot stop; exit 0' TERM INT
while :; do
  if ! kill -0 "$(cat /run/dovecot/master.pid)" 2>/dev/null || ! postfix status >/dev/null 2>&1; then
    echo '邮件服务已停止' >&2
    exit 1
  fi
  sleep 2 & wait $! || true
done
