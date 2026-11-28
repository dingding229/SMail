#!/usr/bin/env bash
set -euo pipefail
old=smail-t70-old:local; new=smail-t70-new:local; name=smail-t70-upgrade; volume=smail-t70-upgrade-data
for image in "$old" "$new"; do if docker image inspect "$image" >/dev/null 2>&1; then echo T70_UPGRADE_PREEXISTING; exit 1; fi; done
if [ -n "$(docker ps -aq --filter name=^/${name}$)" ] || docker volume inspect "$volume" >/dev/null 2>&1 || ss -H -ltn 'sport = :25035' | grep -q .; then echo T70_UPGRADE_RESOURCE_CONFLICT; exit 1; fi
run=$(mktemp -d /tmp/smail-t70-upgrade.XXXXXXXX)
cleanup() { docker rm -f "$name" >/dev/null 2>&1 || true; docker volume rm "$volume" >/dev/null 2>&1 || true; docker image rm "$old" "$new" >/dev/null 2>&1 || true; rm -rf "$run"; python3 -c 'from pathlib import Path; Path("test/t70-upgrade-source.tar").unlink(missing_ok=True)'; }
trap cleanup EXIT
mkdir "$run/old"; tar -xf test/t70-upgrade-source.tar -C "$run/old"
docker build -t "$old" "$run/old" >/dev/null 2>&1
docker build -t "$new" . >/dev/null 2>&1
docker volume create "$volume" >/dev/null
key=$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')
launch() { docker run -d --name "$name" -p 127.0.0.1:25035:8080 -v "$volume:/data" -e SMAIL_SECRET_KEY="$key" -e SMAIL_UPDATE_CHECK=false "$1" >/dev/null; }
launch "$old"
python3 - <<'PY'
import urllib.request,json,time,sys
base='http://127.0.0.1:25035/api/v1'
for _ in range(90):
 try:
  with urllib.request.urlopen(base+'/health',timeout=2) as r:
   if r.status==200: break
 except Exception: time.sleep(1)
else: print('OLD_START_FAILED'); sys.exit(1)
req=urllib.request.Request(base+'/setup',json.dumps({'password':'synthetic-upgrade-value-70'}).encode(),{'Content-Type':'application/json'},method='POST')
try:
 with urllib.request.urlopen(req,timeout=15) as r:
  if r.status!=200: raise ValueError()
except Exception: print('OLD_SETUP_FAILED'); sys.exit(1)
print('OLD_SETUP_OK')
PY
docker rm -f "$name" >/dev/null
launch "$new"
python3 - <<'PY'
import urllib.request,json,time,sys
base='http://127.0.0.1:25035/api/v1'
for _ in range(90):
 try:
  with urllib.request.urlopen(base+'/health',timeout=2) as r:
   if r.status==200: break
 except Exception: time.sleep(1)
else: print('NEW_START_FAILED'); sys.exit(1)
req=urllib.request.Request(base+'/auth/login',json.dumps({'username':'admin','password':'synthetic-upgrade-value-70'}).encode(),{'Content-Type':'application/json'},method='POST')
try:
 with urllib.request.urlopen(req,timeout=15) as r:
  if r.status!=200: raise ValueError()
except Exception: print('UPGRADE_LOGIN_FAILED'); sys.exit(1)
print('UPGRADE_LOGIN_OK')
PY
