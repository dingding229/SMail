#!/usr/bin/env bash
# 仅由 scripts/remote.sh 在测试服务器执行，所有资源使用本次随机前缀。
set -euo pipefail
ROOT="$PWD"
CACHE_PREFIX=${SMAIL_TEST_CACHE_PREFIX:-smail}
MAIL_IMAGE="$CACHE_PREFIX-test-mail"
MODE=${1:-fast}
[ "$MODE" = fast ] || [ "$MODE" = --image ] || exit 2
RUN=$(mktemp -d /tmp/smail-e2e.XXXXXXXX); ID=${RUN##*.}
GO="smail-e2e-go-$ID"; NODE="smail-e2e-node-$ID"; PW="smail-e2e-browser-$ID"; MAIL="smail-e2e-mail-$ID"
IMAGE="smail-e2e-image:$ID"
LABEL="smail.test.namespace=$CACHE_PREFIX"
BACKENDS=(); VOLUMES=()
cleanup() {
  docker rm -f "$GO" "$NODE" "$PW" "$MAIL" "${BACKENDS[@]}" >/dev/null 2>&1 || true
  if [ ${#VOLUMES[@]} -gt 0 ]; then docker volume rm "${VOLUMES[@]}" >/dev/null 2>&1 || true; fi
  if [ "$MODE" = --image ]; then docker image rm "$IMAGE" >/dev/null 2>&1 || true; fi
  rm -rf -- "$RUN"
}
trap cleanup EXIT INT TERM
mkdir -p "$ROOT/test/e2e/results" "$RUN/backend" "$RUN/web" "$RUN/e2e" "$RUN/keys" "$RUN/install-keys"
echo '=== 启动隔离临时邮局 ==='
docker run -d --label "$LABEL" --name "$MAIL" --network smail-test-net --tmpfs /var/mail/vhosts:rw,mode=0755 \
  -v "$ROOT/test/mailserver/certs:/certs:ro" -v "$ROOT/test/seed:/test/seed:ro" \
  -v "$ROOT/test/fixtures:/test/fixtures:ro" "$MAIL_IMAGE" >/dev/null
ready=0
for _ in $(seq 1 60); do
  if docker exec "$MAIL" python3 -c 'import imaplib,ssl,smtplib; c=ssl._create_unverified_context(); i=imaplib.IMAP4_SSL("127.0.0.1",993,ssl_context=c,timeout=2); i.login("alice@test.local","testpass"); i.logout(); s=smtplib.SMTP_SSL("127.0.0.1",465,context=c,timeout=2); s.login("alice@test.local","testpass"); s.quit()' >/dev/null 2>&1; then ready=1; break; fi; sleep 1
done
[ "$ready" = 1 ] || { echo '临时邮局未就绪' >&2; exit 1; }
docker exec "$MAIL" python3 -c 'import imaplib,ssl; c=imaplib.IMAP4_SSL("127.0.0.1",993,ssl_context=ssl._create_unverified_context()); c.login("alice@test.local","testpass"); exec("for name in (\"Trash\", \"Archive\", \"Drafts\", \"Sent\"):\n status,_=c.create(name)\n assert status==\"OK\", name"); c.logout()'
docker exec "$MAIL" python3 /test/seed/seed.py >/dev/null
if [ "$MODE" = --image ]; then
  echo '=== 构建正式镜像 ==='
  docker build --label "$LABEL" -t "$IMAGE" .
else
  echo '=== 在 Go 容器构建后端（隔离快照） ==='
  docker run --rm --label "$LABEL" --name "$GO" -v "$ROOT:/src:ro" -v "$RUN:/work" \
    -v "$CACHE_PREFIX-gomod:/go/pkg/mod" -v "$CACHE_PREFIX-gocache:/root/.cache/go-build" \
    -e CGO_ENABLED=0 -e GOFLAGS=-buildvcs=false -e GOPROXY=https://proxy.golang.org,direct \
    golang:1.27.5-bookworm bash -c 'cp -a /src/cmd /src/internal /src/go.mod /src/go.sum /work/backend/; cd /work/backend; go build -mod=mod -o /work/smail ./cmd/smail'
fi
echo '=== 在 Node 容器构建前端与 SW 更新夹具（隔离副本） ==='
docker run --rm --label "$LABEL" --name "$NODE" -v "$ROOT:/src:ro" -v "$RUN:/work" -v "$CACHE_PREFIX-npm-cache:/root/.npm" node:22-bookworm-slim \
    bash -ec 'cp -a /src/web/. /work/web/; cp -a /src/design /work/design; cd /work/web; npm ci --no-audit --no-fund; npm run build; mv dist /work/sw-original; printf "%s\n" "<svg xmlns=\"http://www.w3.org/2000/svg\"/>" > public/t46-version.svg; npm run build; cp dist/sw.js /work/sw-update.js; cp public/t46-version.svg /work/t46-version.svg; rm public/t46-version.svg; mv dist /work/sw-update; mv /work/sw-original dist' sh "$MODE"
run_browser() {
 local project="$1"
 local -a visual=()
 if [ "${SMAIL_E2E_VISUAL:-}" = 1 ]; then
   visual=(-e SMAIL_E2E_VISUAL=1 -v "$ROOT/.t46-baseline-dist:/baseline:ro")
 fi
 docker run "${visual[@]}" --rm --label "$LABEL" --name "$PW" --network smail-test-net --ipc=private \
  -v "$ROOT/test/e2e:/src/e2e:ro" -v "$ROOT/test/seed:/seed:ro" -v "$ROOT/test/scripts:/tools:ro" -v "$RUN:/work" -v "$ROOT/test/e2e/results:/results" \
  -v "$CACHE_PREFIX-npm-cache:/root/.npm" -e SMAIL_BINARY=/work/smail -e SMAIL_WEB_DIR=/work/web/dist \
  -e SMAIL_E2E_SLOTS="${slots:-40}" -e SMAIL_E2E_RUN_ID="$ID" -e SMAIL_E2E_SMTP_HOST="$PW" -e SMAIL_MAIL_DIRECT=1 -e SMAIL_MAIL_HOST="$MAIL" -e SMAIL_IMAGE_PREFIX="${PREFIX:-}" -e SMAIL_PROJECT_NAME="$project" -e SMAIL_E2E_GREP="${SMAIL_E2E_GREP:-}" \
  mcr.microsoft.com/playwright:v1.49.1-noble bash -c 'cp -a /src/e2e/. /work/e2e/; rm -rf /work/e2e/results; cd /work/e2e; npm ci --no-audit --no-fund; args=(); if [ -n "$SMAIL_PROJECT_NAME" ]; then args+=("--project=$SMAIL_PROJECT_NAME"); fi; if [ -n "$SMAIL_E2E_GREP" ]; then args+=("--grep=$SMAIL_E2E_GREP"); fi; npm test -- "${args[@]}"'
}
if [ "$MODE" = --image ]; then
  # 单 worker、每条启用用例分配独立只读后端和具名临时卷；每个视口结束即清理。
  result=0
  for project in desktop tablet mobile webkit-mobile; do
    PREFIX="smail-e2e-image-$ID-$project"; BACKENDS=(); VOLUMES=(); printf '0' > "$RUN/slot"
    case "$project" in
      desktop|mobile) slots=48 ;;
      webkit-mobile) slots=4 ;;
      *) slots=40 ;;
    esac
    for i in $(seq 0 "$((slots-1))"); do
      name="$PREFIX-$i"; volume="smail-e2e-data-$ID-$project-$i"; key=$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')
      printf '%s' "$key" > "$RUN/keys/$i"; VOLUMES+=("$volume"); BACKENDS+=("$name")
      docker volume create --label "$LABEL" "$volume" >/dev/null
      docker run -d --label "$LABEL" --name "$name" --network smail-test-net --restart=always --read-only --user 65532:65532 \
        --cap-drop ALL --security-opt no-new-privileges:true --tmpfs /tmp:rw,nosuid,nodev,noexec,size=64m,mode=1777 \
        -v "$volume:/data" -e SMAIL_SECRET_KEY="$key" -e SMAIL_ALLOW_LOOPBACK_MAIL=true \
        -e SMAIL_UPDATE_CHECK=false -e SMAIL_BASE_URL="http://$name:8080" "$IMAGE" >/dev/null
      copied=0; for attempt in $(seq 1 60); do if docker cp "$name:/data/install-key.txt" "$RUN/install-keys/$i" >/dev/null 2>&1; then copied=1; break; fi; sleep 1; done
      [ "$copied" = 1 ] || { echo "测试实例初始化文件未生成" >&2; exit 1; }
    done
    echo "=== 正式镜像：$project ==="
    if ! run_browser "$project"; then result=1; fi
    docker rm -f "${BACKENDS[@]}" >/dev/null; docker volume rm "${VOLUMES[@]}" >/dev/null; BACKENDS=(); VOLUMES=()
  done
  exit "$result"
else
  echo '=== 快速模式 Playwright ==='
  run_browser "${SMAIL_E2E_PROJECT:-}"
fi
