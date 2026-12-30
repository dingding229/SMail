#!/usr/bin/env bash
# 测试服务器执行；专用邮局不映射主机端口、不使用持久卷。
set -euo pipefail
ROOT="$PWD"
CACHE_PREFIX=${SMAIL_TEST_CACHE_PREFIX:-smail}
MAIL_IMAGE="$CACHE_PREFIX-test-mail"
LABEL="smail.test.namespace=$CACHE_PREFIX"
RUN=$(mktemp -d /tmp/smail-contract.XXXXXXXX)
ID=${RUN##*.}
MAIL="smail-t54-mail-$ID"
TEST="smail-test-contract-$ID"
cleanup() {
  docker rm -f "$TEST" "$MAIL" >/dev/null 2>&1 || true
  rm -rf -- "$RUN"
}
trap cleanup EXIT INT TERM
echo '=== 启动隔离临时测试邮局 ==='
docker run -d --label "$LABEL" --name "$MAIL" --network smail-test-net \
  -v "$ROOT/test/mailserver/certs:/certs:ro" \
  -v "$ROOT/test/seed:/test/seed:ro" -v "$ROOT/test/fixtures:/test/fixtures:ro" \
  --tmpfs /var/mail/vhosts:rw,mode=0755 "$MAIL_IMAGE" >/dev/null
ready=0
for _ in $(seq 1 60); do
  if docker exec "$MAIL" python3 -c 'import imaplib,ssl,smtplib; c=ssl._create_unverified_context(); i=imaplib.IMAP4_SSL("127.0.0.1",993,ssl_context=c,timeout=2); i.login("alice@test.local","testpass"); i.logout(); s=smtplib.SMTP_SSL("127.0.0.1",465,context=c,timeout=2); s.login("alice@test.local","testpass"); s.quit()' >/dev/null 2>&1; then ready=1; break; fi
  sleep 1
done
[ "$ready" = 1 ] || { echo '临时邮局未就绪' >&2; exit 1; }
# 仅在专用临时邮局创建回收站，不更改共享测试邮局。
docker exec "$MAIL" python3 -c 'import imaplib,ssl; c=imaplib.IMAP4_SSL("127.0.0.1",993,ssl_context=ssl._create_unverified_context()); c.login("alice@test.local","testpass"); exec("for name in (\"Trash\", \"Drafts\", \"Sent\"):\n status,_=c.create(name)\n assert status==\"OK\", name"); c.logout()'
docker exec "$MAIL" python3 -c 'import imaplib,ssl; c=imaplib.IMAP4_SSL("127.0.0.1",993,ssl_context=ssl._create_unverified_context()); c.login("bob@test.local","testpass"); exec("for name in (\"Sent\", \"Drafts\"):\n status,_=c.create(name)\n assert status==\"OK\", name"); c.logout()'
docker exec "$MAIL" python3 /test/seed/seed.py
echo '=== 执行契约测试 ==='
docker run --rm --label "$LABEL" --name "$TEST" --network smail-test-net \
  -v "$ROOT:/src" -w /src -v "$CACHE_PREFIX-gomod:/go/pkg/mod" -v "$CACHE_PREFIX-gocache:/root/.cache/go-build" \
  -e CGO_ENABLED=0 -e GOFLAGS=-buildvcs=false -e GOPROXY=https://proxy.golang.org,direct \
  -e SMAIL_T54_MAIL_HOST="$MAIL" golang:1.27.5-bookworm \
  bash -c 'cd /src/test/contract; set +e; go test -v -count=1 -timeout=8m ./...; status=$?; echo "=== 隔离邮局清理后计数 ==="; python3 /src/test/contract/mail_counts.py || status=1; exit $status'
