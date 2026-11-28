#!/usr/bin/env bash
set -euo pipefail
# A dedicated test project and image only; never inspect or touch smoke resources.
project=smail-t70
image=smail-t70-acceptance:local
if [ -n "$(docker ps -aq --filter label=com.docker.compose.project=$project)" ] || [ -n "$(docker volume ls -q --filter label=com.docker.compose.project=$project)" ] || docker image inspect "$image" >/dev/null 2>&1; then echo 'T70_PREEXISTING_RESOURCE'; exit 1; fi
if ss -H -ltn 'sport = :25033' | grep -q .; then echo 'T70_PORT_IN_USE'; exit 1; fi
run=$(mktemp -d /tmp/smail-t70-compose.XXXXXXXX)
cp docker-compose.yml "$run/docker-compose.yml"
cleanup() {
  (cd "$run" && SMAIL_IMAGE="$image" SMAIL_HOST_PORT=25033 docker compose -p "$project" down --volumes --remove-orphans >/dev/null 2>&1) || true
  docker image rm "$image" >/dev/null 2>&1 || true
  rm -rf "$run"
}
trap cleanup EXIT
docker build -t "$image" . >/dev/null 2>&1
(cd "$run" && SMAIL_IMAGE="$image" SMAIL_HOST_PORT=25033 docker compose -p "$project" up -d --no-build >/dev/null 2>&1)
id=$(docker ps -q --filter label=com.docker.compose.project=$project --filter label=com.docker.compose.service=smail)
[ -n "$id" ] || { echo T70_CONTAINER_MISSING; exit 1; }
healthy=0
for i in $(seq 1 120); do if [ "$(docker inspect -f '{{.State.Health.Status}}' "$id")" = healthy ]; then healthy=1; break; fi; sleep 2; done
[ "$healthy" = 1 ] || { echo T70_HEALTH_FAIL; exit 1; }
bind=$(docker inspect -f '{{(index (index .NetworkSettings.Ports "8080/tcp") 0).HostIp}}' "$id")
[ "$bind" = 0.0.0.0 ] || { echo T70_BIND_FAIL; exit 1; }
echo 'T70_COMPOSE_HEALTH_AND_BIND_OK'
# Inspect only this freshly-created test container; never print its installation credential.
python3 - "$id" <<'PY'
import json, subprocess, sys, urllib.request, urllib.error
cid=sys.argv[1]
logs=subprocess.run(['docker','logs',cid],capture_output=True,text=True,check=True).stdout
logs+=subprocess.run(['docker','logs',cid],capture_output=True,text=True,check=True).stderr
key=None
for line in logs.splitlines():
 try:
  record=json.loads(line)
  if record.get('安装 Key'): key=record['安装 Key']
 except (ValueError,TypeError): pass
if not key:
 print('T70_INSTALL_LOG_KEY_MISSING'); sys.exit(1)
payload=json.dumps({'installKey':key,'username':'T70Owner','email':'owner@example.invalid','password':'synthetic-acceptance-value-2026'}).encode()
request=urllib.request.Request('http://127.0.0.1:25033/api/v1/setup',payload,{'Content-Type':'application/json'},method='POST')
try:
 with urllib.request.urlopen(request,timeout=15) as result:
  if result.status!=200: raise RuntimeError('setup status')
except Exception:
 print('T70_SETUP_FAILED'); sys.exit(1)
cp=subprocess.run(['docker','cp',cid+':/data/install-key.txt','/dev/null'],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
print('T70_INSTALL_FILE_REMOVED' if cp.returncode else 'T70_INSTALL_FILE_REMAINS')
before=subprocess.run(['docker','logs',cid],capture_output=True,text=True,check=True)
subprocess.run(['docker','restart',cid],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL,check=True)
import time
for _ in range(90):
 try:
  with urllib.request.urlopen('http://127.0.0.1:25033/api/v1/health',timeout=2) as resp:
   if resp.status==200: break
 except Exception: time.sleep(1)
else:
 print('T70_RESTART_NOT_READY'); sys.exit(1)
after=subprocess.run(['docker','logs',cid],capture_output=True,text=True,check=True)
if key in after.stdout[len(before.stdout):] or key in after.stderr[len(before.stderr):]:
 print('T70_RESTART_LOG_REPEATED_KEY'); sys.exit(1)
try:
 urllib.request.urlopen(request,timeout=10)
 print('T70_OLD_INSTALL_KEY_ACCEPTED'); sys.exit(1)
except urllib.error.HTTPError as err:
 if err.code != 409:
  print('T70_OLD_INSTALL_KEY_UNEXPECTED_STATUS'); sys.exit(1)
print('T70_RESTART_NO_KEY_AND_SETUP_REJECTED')
PY
