#!/usr/bin/env bash
set -euo pipefail
DATA_DIR=/opt/superai/data
FINAL_DB=/opt/superai/migration-stage/one-api.final.db
BACKUP_ROOT=/opt/superai/backup/pre-import-$(date +%Y%m%d-%H%M%S)
DATA_DB="$DATA_DIR/one-api.db"
BACKUP_DB="$BACKUP_ROOT/one-api.db"
CASE_CHECK=$(realpath "$DATA_DIR")
cleanup_on_error() {
  code=$?
  if [ "$code" -ne 0 ]; then
    echo "cutover failed; restoring previous New API database" >&2
    if [ -f "$BACKUP_DB" ]; then
      rm -f "$DATA_DB" "$DATA_DB-wal" "$DATA_DB-shm"
      cp -a "$BACKUP_DB" "$DATA_DB"
      for suffix in -wal -shm; do
        if [ -f "$BACKUP_DB$suffix" ]; then cp -a "$BACKUP_DB$suffix" "$DATA_DB$suffix"; fi
      done
    fi
    docker start superai >/dev/null 2>&1 || true
  fi
}
trap cleanup_on_error EXIT
if [ "$CASE_CHECK" != "/opt/superai/data" ]; then
  echo "unexpected data dir: $CASE_CHECK" >&2
  exit 1
fi
if [ ! -f "$FINAL_DB" ]; then
  echo "final migration database missing: $FINAL_DB" >&2
  exit 1
fi

python3 - "$DATA_DB" "$FINAL_DB" <<'PY'
import sqlite3, sys
prod, final = sys.argv[1], sys.argv[2]
def snapshot(path):
    con = sqlite3.connect(f'file:{path}?mode=ro', uri=True)
    con.row_factory = sqlite3.Row
    root = dict(con.execute('select * from users where id=1').fetchone())
    counts = {t: con.execute(f'select count(*) from {t}').fetchone()[0] for t in ('users','tokens','logs')}
    con.close()
    return root, counts
p, pc = snapshot(prod)
f, fc = snapshot(final)
if pc != {'users': 1, 'tokens': 0, 'logs': 0}:
    raise SystemExit(f'production target is not pristine: {pc}')
if p != f:
    raise SystemExit('root user differs between production and final migration snapshot')
print('preflight_ok', fc)
PY

docker stop --time 20 superai >/dev/null
mkdir -p "$BACKUP_ROOT"
python3 - "$DATA_DB" "$BACKUP_ROOT/one-api.db" <<'PY'
import sqlite3, sys
src, dst = sys.argv[1], sys.argv[2]
s = sqlite3.connect(f'file:{src}?mode=ro', uri=True, timeout=30)
d = sqlite3.connect(dst)
try:
    s.backup(d)
finally:
    d.close(); s.close()
PY
for suffix in -wal -shm; do
  if [ -f "$DATA_DB$suffix" ]; then cp -a "$DATA_DB$suffix" "$BACKUP_ROOT/one-api.db$suffix"; fi
done
cp -a "$FINAL_DB" "$DATA_DIR/one-api.db.new"
chown root:root "$DATA_DIR/one-api.db.new"
chmod 600 "$DATA_DIR/one-api.db.new"
rm -f "$DATA_DB" "$DATA_DB-wal" "$DATA_DB-shm"
mv "$DATA_DIR/one-api.db.new" "$DATA_DB"
chmod 600 "$DATA_DB"
docker start superai >/dev/null

for i in $(seq 1 30); do
  if curl -fsS http://127.0.0.1:3000/api/status >/tmp/newapi-cutover-status.json 2>/dev/null; then break; fi
  sleep 1
done
curl -fsS http://127.0.0.1:3000/api/status >/tmp/newapi-cutover-status.json
python3 -c "import json; d=json.load(open('/tmp/newapi-cutover-status.json'))['data']; assert d.get('quota_display_type')=='CNY', d.get('quota_display_type'); assert d.get('usd_exchange_rate')==1, d.get('usd_exchange_rate'); print('newapi_status_ok')"

python3 - "$DATA_DB" <<'PY'
import sqlite3, sys
con=sqlite3.connect(sys.argv[1])
print('post_import_counts', con.execute('select (select count(*) from users),(select count(*) from tokens),(select count(*) from logs)').fetchone())
print('root', con.execute('select id,username,role,status,quota,email from users where id=1').fetchone())
con.close()
PY
printf 'backup=%s\n' "$BACKUP_ROOT"