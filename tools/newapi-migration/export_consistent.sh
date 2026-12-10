#!/usr/bin/env bash
set -euo pipefail
OUT=${1:?usage: export_consistent.sh /absolute/output/dir}
CONTAINER=${CONTAINER:-sub2api-postgres}
DB_USER=${DB_USER:-sub2api}
DB_NAME=${DB_NAME:-sub2api}
SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$OUT"

docker exec -i "$CONTAINER" psql -U "$DB_USER" -d "$DB_NAME" -X -q -A -t < "$SCRIPT_DIR/export_consistent.sql"

for pair in \
  "users:users" \
  "groups:groups" \
  "api_keys:api_keys" \
  "user_allowed_groups:user_allowed_groups" \
  "user_group_rate_multipliers:user_group_rate_multipliers" \
  "usage_logs:usage_logs" \
  "ops_error_logs:ops_error_logs"; do
  src=${pair%%:*}
  dst=${pair##*:}
  docker cp "$CONTAINER:/tmp/sub2api-${src}-v2.jsonl" "$OUT/$dst.jsonl"
done

for file in "$OUT"/*.jsonl; do
  printf "%s " "$(basename "$file")"
  wc -l < "$file"
done
