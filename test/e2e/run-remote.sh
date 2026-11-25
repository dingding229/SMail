#!/usr/bin/env bash
# 仅由 scripts/remote.sh 在测试服务器执行。
set -euo pipefail
ROOT="$PWD"
RUN=$(mktemp -d /tmp/smail-e2e.XXXXXXXX)
ID=${RUN##*.}
GO="smail-e2e-go-$ID"; NODE="smail-e2e-node-$ID"; PW="smail-e2e-browser-$ID"
cleanup() {
  for name in "$GO" "$NODE" "$PW"; do
    docker rm -f "$name" >/dev/null 2>&1 || true
  done
  rm -rf -- "$RUN"
}
trap cleanup EXIT INT TERM
mkdir -p "$ROOT/test/e2e/results" "$RUN/backend" "$RUN/web" "$RUN/e2e"
printf '%s\n' '=== 在 Go 容器构建后端（隔离快照） ==='
docker run --rm --name "$GO" -v "$ROOT:/src:ro" -v "$RUN:/work" \
  -v smail-gomod:/go/pkg/mod -v smail-gocache:/root/.cache/go-build \
  -e CGO_ENABLED=0 -e GOFLAGS=-buildvcs=false -e GOPROXY=https://proxy.golang.org,direct \
  golang:1.25-bookworm bash -c 'cp -a /src/cmd /src/internal /src/go.mod /src/go.sum /work/backend/; cd /work/backend; go build -mod=mod -o /work/smail ./cmd/smail'
printf '%s\n' '=== 在 Node 容器构建前端（隔离副本） ==='
docker run --rm --name "$NODE" -v "$ROOT:/src:ro" -v "$RUN:/work" \
  -v smail-npm-cache:/root/.npm node:22-bookworm-slim \
  bash -c 'cp -a /src/web/. /work/web/; cp -a /src/design /work/design; cd /work/web; npm ci --no-audit --no-fund; npm run build'
printf '%s\n' '=== 在 Playwright 容器执行 E2E ==='
docker run --rm --name "$PW" --network smail-test-net --ipc=private \
  -v "$ROOT/test/e2e:/src/e2e:ro" -v "$ROOT/test/seed:/seed:ro" -v "$ROOT/test/scripts:/tools:ro" -v "$RUN:/work" -v "$ROOT/test/e2e/results:/results" \
  -v smail-npm-cache:/root/.npm \
  -e SMAIL_BINARY=/work/smail -e SMAIL_WEB_DIR=/work/web/dist -e SMAIL_MAIL_DIRECT=1 -e SMAIL_MAIL_HOST=mail.smail.test \
  mcr.microsoft.com/playwright:v1.49.1-noble bash -c 'cp -a /src/e2e/. /work/e2e/; rm -rf /work/e2e/results; cd /work/e2e; npm ci --no-audit --no-fund; npm test'
