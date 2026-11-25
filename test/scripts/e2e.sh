#!/bin/sh
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
case "${1:-}" in
  '') [ "$#" -eq 0 ] || exit 2; exec "$ROOT/scripts/remote.sh" sh 'bash test/e2e/run-remote.sh' ;;
  --image) [ "$#" -eq 1 ] || exit 2; exec "$ROOT/scripts/remote.sh" sh 'bash test/e2e/run-remote.sh --image' ;;
  *) echo '用法：test/scripts/e2e.sh [--image]' >&2; exit 2 ;;
esac
