#!/bin/sh
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
if [ "${SMAIL_REMOTE_EXEC:-}" != 1 ]; then
  exec "$ROOT/scripts/remote.sh" sh 'SMAIL_REMOTE_EXEC=1 test/scripts/mail-up.sh'
fi
MAIL="$ROOT/test/mailserver"
mkdir -p "$MAIL/certs"
docker compose -p smail-test -f "$MAIL/docker-compose.yml" build mail
if [ ! -s "$MAIL/certs/server.crt" ] || [ ! -s "$MAIL/certs/server.key" ]; then
  docker run --rm --name smail-test-cert -v "$MAIL/certs:/certs" --entrypoint sh smail-test-mail -c '
    umask 077
    openssl req -x509 -newkey rsa:2048 -sha256 -nodes -days 3650 \
      -keyout /certs/server.key -out /certs/server.crt \
      -subj /CN=localhost -addext subjectAltName=DNS:localhost,DNS:mail.smail.test,IP:127.0.0.1 >/dev/null 2>&1
  '
fi
docker compose -p smail-test -f "$MAIL/docker-compose.yml" up -d --no-build
attempt=0
while [ "$attempt" -lt 60 ]; do
  if docker exec smail-test-mail python3 -c 'import imaplib,smtplib,ssl; ctx=ssl._create_unverified_context(); c=imaplib.IMAP4_SSL("127.0.0.1",993,ssl_context=ctx,timeout=2); c.login("alice@test.local","testpass"); c.logout(); s=smtplib.SMTP_SSL("127.0.0.1",465,context=ctx,timeout=2); s.login("alice@test.local","testpass"); s.quit()' >/dev/null 2>&1; then
    echo '测试邮局已就绪'
    exit 0
  fi
  attempt=$((attempt+1))
  sleep 1
done
echo '测试邮局未就绪；请检查 smail-test-mail 日志' >&2
exit 1
