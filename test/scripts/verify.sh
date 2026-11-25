#!/bin/sh
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
if [ "${SMAIL_REMOTE_EXEC:-}" != 1 ]; then
  exec "$ROOT/scripts/remote.sh" sh 'SMAIL_REMOTE_EXEC=1 test/scripts/verify.sh'
fi
exec docker run --rm --name smail-test-probe --network host -v "$ROOT/test/mailserver/probe.sh:/probe.sh:ro" --entrypoint sh smail-test-mail /probe.sh
