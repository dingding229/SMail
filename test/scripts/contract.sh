#!/bin/sh
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
exec "$ROOT/scripts/remote.sh" go 'cd /src/test/contract && go test -v -count=1 -timeout=8m ./...'
