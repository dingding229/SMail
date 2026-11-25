#!/bin/sh
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
if [ "${SMAIL_REMOTE_EXEC:-}" != 1 ]; then
  exec "$ROOT/scripts/remote.sh" sh 'SMAIL_REMOTE_EXEC=1 test/scripts/seed.sh'
fi
exec docker exec smail-test-mail python3 /test/seed/seed.py "$@"
