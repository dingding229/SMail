#!/usr/bin/env bash
# SMail 远程测试服务器工具。禁止在本地编译/测试，一律通过本脚本在测试服务器上执行。
# 前提：~/.ssh/config 中已配置 Host smail-test（由规划者配置，密钥不入库）。
#
# 用法：
#   scripts/remote.sh sync [--clean]       # 把本地工作区同步到服务器 /root/docker/SMail
#   scripts/remote.sh go  '<命令>'          # 同步后在 golang 容器内执行，如: scripts/remote.sh go 'go test ./...'
#   scripts/remote.sh node '<命令>'         # 同步后在 node 容器内执行（工作目录 /src/web）
#   scripts/remote.sh sh  '<命令>'          # 同步后在服务器 /root/docker/SMail 下直接执行（docker compose 等）
#   scripts/remote.sh fetch <路径>...       # 把服务器上的文件拉回本地同名路径（如 go mod tidy 后的 go.sum、测试报告）
# 可选：SMAIL_REMOTE_NAMESPACE=smail-<唯一运行名> 使用独立目录和缓存卷，
# 调用方应选择未使用的名称，并在验收后通过 sh 清理自己的资源。
set -euo pipefail

HOST="${SMAIL_REMOTE_HOST:-smail-test}"
RDIR="/root/docker/SMail"
CACHE_PREFIX=smail
if [[ -n "${SMAIL_REMOTE_NAMESPACE:-}" ]]; then
  if [[ ! "$SMAIL_REMOTE_NAMESPACE" =~ ^smail-[a-z0-9]+(-[a-z0-9]+)*$ ]]; then
    echo '无效的远程运行命名空间' >&2
    exit 2
  fi
  CACHE_PREFIX="$SMAIL_REMOTE_NAMESPACE"
  RDIR="/tmp/$SMAIL_REMOTE_NAMESPACE"
fi
GO_IMAGE="golang:1.27.5-bookworm"
NODE_IMAGE="node:22-bookworm-slim"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"

sync() {
  # 远端没有 rsync，用 tar 流覆盖解包（不删除远端多余文件，避免多个执行者并发时互相清掉产物）。
  # 需要彻底一致时用: scripts/remote.sh sync --clean
  tar -C "$ROOT" \
    --exclude=.git --exclude=node_modules --exclude=web/dist --exclude=tmp \
    --exclude=.code-review-graph --exclude=.env --exclude=./test/mailserver/certs \
    --exclude=./test/e2e/results --exclude=.remote-data --exclude='*.db' --exclude='*.db-*' --exclude=.DS_Store \
    -czf - . | ssh "$HOST" "set -e; mkdir -p $RDIR; cd $RDIR; if [ '${1:-}' = --clean ]; then find . -mindepth 1 -maxdepth 1 ! -name .remote-data -exec rm -rf {} +; fi; tar -xzf - 2>/dev/null"
}

go_run() {
  sync
  ssh "$HOST" "docker run --rm --name $CACHE_PREFIX-build-go-\$\$ \
    -v $RDIR:/src -w /src \
    -v $CACHE_PREFIX-gomod:/go/pkg/mod -v $CACHE_PREFIX-gocache:/root/.cache/go-build \
    -e CGO_ENABLED=0 -e GOFLAGS=-buildvcs=false -e GOPROXY=https://proxy.golang.org,direct \
    $GO_IMAGE bash -c $(printf %q "$1")"
}

node_run() {
  sync
  ssh "$HOST" "docker run --rm --name $CACHE_PREFIX-build-node-\$\$ \
    -v $RDIR:/src -w /src/web \
    -v $CACHE_PREFIX-node-modules:/src/web/node_modules -v $CACHE_PREFIX-npm-cache:/root/.npm \
    $NODE_IMAGE bash -c $(printf %q "$1")"
}

sh_run() {
  sync
  ssh "$HOST" "cd $RDIR && SMAIL_TEST_CACHE_PREFIX=$CACHE_PREFIX bash -lc $(printf %q "$1")"
}

fetch() {
  # 把服务器上的文件拉回本地同名路径，如: scripts/remote.sh fetch go.mod go.sum
  local q=""; for p in "$@"; do q+=" $(printf %q "$p")"; done
  ssh "$HOST" "tar -C $RDIR -czf - $q" | tar -C "$ROOT" -xzf -
}

cmd="${1:-}"; shift || true
case "$cmd" in
  sync) sync "${1:-}" ;;
  go) go_run "$*" ;;
  node) node_run "$*" ;;
  sh) sh_run "$*" ;;
  fetch) fetch "$@" ;;
  *) sed -n '2,12p' "$0"; exit 1 ;;
esac
