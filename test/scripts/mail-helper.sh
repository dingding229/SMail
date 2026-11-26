#!/bin/sh
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
action=${1:-}; marker=${2:-}; folder=${3:-INBOX}; state=${4:-}
case "$action" in
 send|send-xss|send-otp-zh|send-otp-en|send-otp-g|send-order|send-long|send-tall-html) [ "$#" -eq 1 ] || exit 2; args="$action";;
 clean|assert)
   case "$marker" in smail-t12-*) hex=${marker#smail-t12-};; *) echo '标记格式错误' >&2; exit 2;; esac
   case "$hex" in *[!0-9a-f]*|'') echo '标记格式错误' >&2; exit 2;; esac
   [ "${#hex}" -eq 32 ] || exit 2
   case "$folder" in *[!a-zA-Z0-9_./\ -]*|'') echo '文件夹名含不安全字符' >&2; exit 2;; esac
   case "$action:$#:$state" in clean:2:|clean:3:) args="clean $marker '$folder'";; assert:4:seen|assert:4:unseen|assert:4:answered|assert:4:unanswered) args="assert $marker '$folder' $state";; *) echo '参数错误' >&2; exit 2;; esac;;
 *) echo '用法：send | clean 标记 [文件夹] | assert 标记 文件夹 seen|unseen' >&2; exit 2;;
esac
if [ "${SMAIL_MAIL_DIRECT:-}" = 1 ]; then
  exec python3 "${SMAIL_MAIL_HELPER:-/seed/mail_helper.py}" "$@"
fi
exec "$ROOT/scripts/remote.sh" sh "docker exec smail-test-mail python3 /test/seed/mail_helper.py $args"
