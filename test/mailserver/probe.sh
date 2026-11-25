#!/bin/sh
# 在服务器上的临时 host-network 工具容器内运行。
set -eu
for user in alice bob; do
  echo "--- openssl IMAPS: $user ---"
  printf 'a LOGIN %s@test.local testpass\r\nb SELECT INBOX\r\nc CAPABILITY\r\nd UID SEARCH ALL\r\ne LOGOUT\r\n' "$user" |
    timeout 15 openssl s_client -connect 127.0.0.1:3993 -servername localhost -quiet >"/tmp/$user.imap" 2>/dev/null
  cat "/tmp/$user.imap"
  grep -q 'a OK' "/tmp/$user.imap"
  grep -q '12 EXISTS' "/tmp/$user.imap"
  grep -q 'c OK' "/tmp/$user.imap"
  echo "--- curl IMAPS: $user ---"
  curl -skS --user "$user@test.local:testpass" 'imaps://127.0.0.1:3993/INBOX' -X 'UID SEARCH ALL' | tee "/tmp/$user.curl"
  grep -q 'SEARCH' "/tmp/$user.curl"
done
echo '--- IMAP STARTTLS 3143 ---'
printf 'a CAPABILITY\r\nb LOGOUT\r\n' | timeout 15 openssl s_client -starttls imap -connect 127.0.0.1:3143 -servername localhost -quiet > /tmp/imap-starttls 2>/dev/null
cat /tmp/imap-starttls
grep -q 'a OK' /tmp/imap-starttls
for mode in starttls implicit; do
  echo "--- SMTP TLS: $mode ---"
  if [ "$mode" = starttls ]; then
    { sleep 1; printf 'EHLO probe.smail.test\r\n'; sleep 1; printf 'QUIT\r\n'; } | timeout 15 openssl s_client -starttls smtp -connect 127.0.0.1:3587 -servername localhost -quiet > /tmp/smtp-starttls 2>/dev/null
    cat /tmp/smtp-starttls
    grep -q '250.*AUTH' /tmp/smtp-starttls
  else
    { sleep 1; printf 'EHLO probe.smail.test\r\n'; sleep 1; printf 'QUIT\r\n'; } | timeout 15 openssl s_client -connect 127.0.0.1:3465 -servername localhost -quiet > /tmp/smtp-implicit 2>/dev/null
    cat /tmp/smtp-implicit
    grep -q '250.*AUTH' /tmp/smtp-implicit
  fi
done
