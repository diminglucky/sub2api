# Sub2API -> New API Migration

This directory contains two related tools:

## Local dry run

`dry_run_migrate.py` runs against isolated PostgreSQL source/target databases.
It is useful for schema and conversion experiments but must not be pointed at
production New API.

## Production SQLite import

The production-safe path is:

1. Export all source tables from one repeatable-read PostgreSQL snapshot.
2. Take a SQLite backup snapshot of the target New API database.
3. Run `migrate_prod_sqlite.py` against a copy of the target snapshot.
4. Start a temporary New API container against the copied database.
5. Verify email login, user balance, history logs and token authentication.
6. Use `apply_prod_cutover.sh` only after the isolated copy passes.

Example:

```bash
python3 migrate_prod_sqlite.py \
  --source-dir /opt/sub2api/backup/migration-export-YYYYMMDD-HHMM \
  --target-snapshot /opt/superai/backup/one-api.db.migration-YYYYMMDD-HHMMSS \
  --output /opt/superai/migration-stage/one-api.final.db \
  --report-dir /opt/superai/migration-stage/evidence-final \
  --currency CNY \
  --usd-exchange-rate 1
```

The importer preserves the existing New API root user and inserts source users
with new target IDs. It writes `user-mapping.csv` and `key-mapping.csv`.

## Key compatibility

New API stores API keys without the client-facing `sk-` prefix and truncates
the remainder at the first hyphen. The production source keys all have a
hyphen-free remainder, so the 191 live client keys can be preserved unchanged.
The key inventory is still written for audit and recovery.

## Currency

Source amounts are already CNY. The target must use:

- general_setting.quota_display_type = CNY
- USDExchangeRate = 1

Using the default USDExchangeRate=7.3 would multiply displayed balances by 7.3.

## Excluded data

- upstream accounts/channels
- payment orders
- OAuth provider bindings
- active subscriptions
- concurrency limits and 5h/1d/7d rate windows
