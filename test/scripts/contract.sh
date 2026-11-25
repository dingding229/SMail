#!/bin/sh
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
# 不映射宿主机端口，不启动、停止或改变共享邮局。
exec "$ROOT/scripts/remote.sh" sh 'docker run --rm --name "smail-test-contract-$$" --network smail-test-net -v "$PWD:/src" -w /src -v smail-gomod:/go/pkg/mod -v smail-gocache:/root/.cache/go-build -e CGO_ENABLED=0 -e GOFLAGS="-buildvcs=false" -e GOPROXY="https://proxy.golang.org,direct" golang:1.25-bookworm bash -c "cd /src/test/contract && go test -v -count=1 -timeout=8m ./..."'
