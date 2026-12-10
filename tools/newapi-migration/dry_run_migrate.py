#!/usr/bin/env python3
"""Sub2API -> New API local migration dry run.

This script migrates only:
- users
- API keys -> tokens
- wallet balances -> New API quota
- successful usage logs -> New API consume logs
- error logs -> New API error logs

It intentionally does not migrate upstream accounts/channels, payments, active
subscriptions, OAuth bindings, concurrency limits or rate-window limits.

The source database is read-only. The target database must be an isolated local
New API database and is reset only when --reset is provided.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import sys
from collections import defaultdict
from datetime import datetime, timezone
from decimal import Decimal, ROUND_HALF_UP
from pathlib import Path

import psycopg
from psycopg.rows import dict_row

QUOTA_PER_UNIT = Decimal("500000")
LOG_TYPE_CONSUME = 2
LOG_TYPE_ERROR = 5
USER_STATUS_ENABLED = 1
TOKEN_STATUS_ENABLED = 1
ROLE_ROOT = 100
ROLE_COMMON = 1


def conninfo(host: str, port: int, user: str, password: str, dbname: str) -> str:
    return f"host={host} port={port} user={user} password={password} dbname={dbname}"


def unix(value: datetime | None, default: int = 0) -> int:
    if value is None:
        return default
    if value.tzinfo is None:
        value = value.replace(tzinfo=timezone.utc)
    return int(value.timestamp())


def quota(value: Decimal | int | float | None) -> int:
    if value is None:
        return 0
    return int((Decimal(value) * QUOTA_PER_UNIT).quantize(Decimal("1"), rounding=ROUND_HALF_UP))


def decimal_text(value: Decimal | None) -> str | None:
    return None if value is None else format(value, "f")


def stored_token_key(client_key: str) -> str:
    """Return a New API-safe stored key.

    New API strips ``sk-`` and then splits the remaining value on ``-`` for
    compatibility routing. Keys containing hyphens therefore cannot be
    preserved safely. Such keys are replaced with a deterministic 32-char key.
    """
    raw = client_key[3:] if client_key.lower().startswith("sk-") else client_key
    if "-" not in raw:
        return raw
    return "migrated" + hashlib.sha256(client_key.encode("utf-8")).hexdigest()[:32]


def client_token_key(client_key: str) -> str:
    return "sk-" + stored_token_key(client_key)


def write_atomic(path: Path, content: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    partial = path.with_suffix(path.suffix + ".partial")
    partial.write_text(content, encoding="utf-8")
    os.replace(partial, path)


def load_source(source) -> dict:
    with source.cursor(row_factory=dict_row) as cur:
        cur.execute("""
            SELECT id, email, username, password_hash, role, status, balance,
                   concurrency, created_at, last_login_at
            FROM users
            ORDER BY id
        """)
        users = cur.fetchall()

        cur.execute("SELECT id, name, platform, rate_multiplier FROM groups ORDER BY id")
        groups = cur.fetchall()

        cur.execute("""
            SELECT id, user_id, key, name, status, group_id, expires_at,
                   ip_whitelist, last_used_at, created_at
            FROM api_keys
            WHERE deleted_at IS NULL
            ORDER BY id
        """)
        api_keys = cur.fetchall()

        cur.execute("""
            SELECT id, user_id, api_key_id, account_id, group_id, channel_id,
                   request_id, upstream_request_id, model, requested_model,
                   input_tokens, output_tokens, cache_creation_tokens,
                   cache_read_tokens, actual_cost, total_cost, duration_ms,
                   first_token_ms, stream, created_at, ip_address,
                   billing_mode, request_type
            FROM usage_logs
            ORDER BY created_at, id
        """)
        usage_logs = cur.fetchall()

        cur.execute("""
            SELECT id, user_id, api_key_id, account_id, group_id, request_id,
                   platform, model, error_type, status_code, error_message,
                   duration_ms, created_at
            FROM ops_error_logs
            ORDER BY created_at, id
        """)
        error_logs = cur.fetchall()

    return {
        "users": users,
        "groups": groups,
        "api_keys": api_keys,
        "usage_logs": usage_logs,
        "error_logs": error_logs,
    }


def reset_target(target) -> None:
    with target.cursor() as cur:
        cur.execute("DELETE FROM logs")
        cur.execute("DELETE FROM tokens")
        cur.execute("DELETE FROM user_subscriptions")
        cur.execute("DELETE FROM subscription_orders")
        cur.execute("DELETE FROM users")
        cur.execute("DELETE FROM setups")
        cur.execute("DELETE FROM options WHERE key IN ('group_ratio_setting', 'group_ratio_setting.group_ratio', 'group_ratio_setting.group_group_ratio', 'group_ratio_setting.group_special_usable_group', 'general_setting.quota_display_type', 'general_setting.custom_currency_symbol', 'general_setting.custom_currency_exchange_rate', 'USDExchangeRate', 'SelfUseModeEnabled', 'DemoSiteEnabled')")


def migrate(source_data: dict, target, currency: str, usd_exchange_rate: float) -> dict:
    users = source_data["users"]
    groups = {row["id"]: row for row in source_data["groups"]}
    api_keys = source_data["api_keys"]
    usage_logs = source_data["usage_logs"]
    error_logs = source_data["error_logs"]

    user_group: dict[int, str] = {}
    for key in api_keys:
        uid = key["user_id"]
        if uid not in user_group and key["group_id"] in groups:
            user_group[uid] = groups[key["group_id"]]["name"]

    usage_by_user = defaultdict(lambda: {"quota": 0, "requests": 0})
    usage_by_token = defaultdict(int)
    for row in usage_logs:
        q = quota(row["actual_cost"])
        usage_by_user[row["user_id"]]["quota"] += q
        usage_by_user[row["user_id"]]["requests"] += 1
        usage_by_token[row["api_key_id"]] += q

    with target.cursor() as cur:
        for row in users:
            username = (row["username"] or row["email"].split("@")[0]).strip()
            target_group = "default" if row["role"] == "admin" else user_group.get(row["id"], "default")
            cur.execute("""
                INSERT INTO users (
                    id, username, password, display_name, role, status, email,
                    quota, used_quota, request_count, "group", setting, remark,
                    created_at, last_login_at, auth_version
                ) VALUES (
                    %(id)s, %(username)s, %(password)s, %(display_name)s, %(role)s,
                    %(status)s, %(email)s, %(quota)s, %(used_quota)s,
                    %(request_count)s, %(group)s, %(setting)s, %(remark)s,
                    %(created_at)s, %(last_login_at)s, 1
                )
            """, {
                "id": row["id"],
                "username": username,
                "password": row["password_hash"],
                "display_name": username,
                "role": ROLE_ROOT if row["role"] == "admin" else ROLE_COMMON,
                "status": USER_STATUS_ENABLED if row["status"] == "active" else 2,
                "email": row["email"],
                "quota": quota(row["balance"]),
                "used_quota": usage_by_user[row["id"]]["quota"],
                "request_count": usage_by_user[row["id"]]["requests"],
                "group": target_group,
                "setting": "{}",
                "remark": f"migrated-from-sub2api;old_user_id={row['id']};balance_usd={decimal_text(row['balance'])}",
                "created_at": unix(row["created_at"]),
                "last_login_at": unix(row["last_login_at"]),
            })

        for row in api_keys:
            group_name = groups.get(row["group_id"], {"name": "default"})["name"]
            ips = row["ip_whitelist"] or []
            if isinstance(ips, str):
                try:
                    ips = json.loads(ips)
                except json.JSONDecodeError:
                    ips = [ips]
            allow_ips = "\n".join(str(v) for v in ips if str(v).strip())
            cur.execute("""
                INSERT INTO tokens (
                    id, user_id, key, status, name, created_time, accessed_time,
                    expired_time, remain_quota, unlimited_quota,
                    model_limits_enabled, model_limits, allow_ips, used_quota,
                    "group", cross_group_retry, allow_user_quota_query
                ) VALUES (
                    %(id)s, %(user_id)s, %(key)s, %(status)s, %(name)s,
                    %(created_time)s, %(accessed_time)s, %(expired_time)s,
                    0, true, false, '', %(allow_ips)s, %(used_quota)s,
                    %(group)s, false, true
                )
            """, {
                "id": row["id"],
                "user_id": row["user_id"],
                "key": stored_token_key(row["key"]),
                "status": TOKEN_STATUS_ENABLED if row["status"] == "active" else 2,
                "name": row["name"],
                "created_time": unix(row["created_at"]),
                "accessed_time": unix(row["last_used_at"]),
                "expired_time": unix(row["expires_at"], -1),
                "allow_ips": allow_ips,
                "used_quota": usage_by_token[row["id"]],
                "group": group_name,
            })

        for row in usage_logs:
            uid = row["user_id"]
            key = next((k for k in api_keys if k["id"] == row["api_key_id"]), None)
            user = next((u for u in users if u["id"] == uid), None)
            group_name = groups.get(row["group_id"], {"name": "default"})["name"]
            token_name = key["name"] if key else ""
            username = (user["username"] or user["email"].split("@")[0]) if user else ""
            prompt_tokens = (row["input_tokens"] or 0) + (row["cache_creation_tokens"] or 0) + (row["cache_read_tokens"] or 0)
            other = {
                "migration": "sub2api",
                "source_table": "usage_logs",
                "source_id": row["id"],
                "source_group_id": row["group_id"],
                "source_account_id": row["account_id"],
                "source_channel_id": row["channel_id"],
                "platform": None,
                "input_tokens": row["input_tokens"],
                "output_tokens": row["output_tokens"],
                "cache_creation_tokens": row["cache_creation_tokens"],
                "cache_read_tokens": row["cache_read_tokens"],
                "actual_cost_usd": decimal_text(row["actual_cost"]),
                "total_cost_usd": decimal_text(row["total_cost"]),
                "first_token_ms": row["first_token_ms"],
                "duration_ms": row["duration_ms"],
                "billing_mode": row["billing_mode"],
                "request_type": row["request_type"],
            }
            cur.execute("""
                INSERT INTO logs (
                    user_id, created_at, type, content, username, token_name,
                    model_name, quota, prompt_tokens, completion_tokens,
                    use_time, is_stream, channel_id, channel_name, token_id,
                    "group", ip, request_id, upstream_request_id, other
                ) VALUES (
                    %(user_id)s, %(created_at)s, %(type)s, %(content)s,
                    %(username)s, %(token_name)s, %(model_name)s, %(quota)s,
                    %(prompt_tokens)s, %(completion_tokens)s, %(use_time)s,
                    %(is_stream)s, 0, 'migrated-sub2api', %(token_id)s,
                    %(group)s, %(ip)s, %(request_id)s, %(upstream_request_id)s,
                    %(other)s
                )
            """, {
                "user_id": row["user_id"],
                "created_at": unix(row["created_at"]),
                "type": LOG_TYPE_CONSUME,
                "content": "Migrated from Sub2API usage_logs",
                "username": username,
                "token_name": token_name,
                "model_name": row["model"],
                "quota": quota(row["actual_cost"]),
                "prompt_tokens": prompt_tokens,
                "completion_tokens": row["output_tokens"] or 0,
                "use_time": round((row["duration_ms"] or 0) / 1000),
                "is_stream": bool(row["stream"]),
                "token_id": row["api_key_id"],
                "group": group_name,
                "ip": row["ip_address"] or "",
                "request_id": row["request_id"] or "",
                "upstream_request_id": row["upstream_request_id"] or "",
                "other": json.dumps(other, ensure_ascii=False, separators=(",", ":")),
            })

        for row in error_logs:
            key = next((k for k in api_keys if k["id"] == row["api_key_id"]), None)
            user = next((u for u in users if u["id"] == row["user_id"]), None)
            group_name = groups.get(row["group_id"], {"name": "default"})["name"]
            token_name = key["name"] if key else ""
            username = (user["username"] or user["email"].split("@")[0]) if user else ""
            other = {
                "migration": "sub2api",
                "source_table": "ops_error_logs",
                "source_id": row["id"],
                "source_group_id": row["group_id"],
                "source_account_id": row["account_id"],
                "platform": row["platform"],
                "error_type": row["error_type"],
                "status_code": row["status_code"],
                "duration_ms": row["duration_ms"],
            }
            cur.execute("""
                INSERT INTO logs (
                    user_id, created_at, type, content, username, token_name,
                    model_name, quota, prompt_tokens, completion_tokens,
                    use_time, is_stream, channel_id, channel_name, token_id,
                    "group", ip, request_id, upstream_request_id, other
                ) VALUES (
                    %(user_id)s, %(created_at)s, 5, %(content)s,
                    %(username)s, %(token_name)s, %(model_name)s, 0, 0, 0,
                    %(use_time)s, false, 0, 'migrated-sub2api', %(token_id)s,
                    %(group)s, '', %(request_id)s, '', %(other)s
                )
            """, {
                "user_id": row["user_id"],
                "created_at": unix(row["created_at"]),
                "content": (row["error_message"] or row["error_type"] or "Sub2API error")[:1000],
                "username": username,
                "token_name": token_name,
                "model_name": row["model"] or "",
                "use_time": round((row["duration_ms"] or 0) / 1000),
                "token_id": row["api_key_id"] or 0,
                "group": group_name,
                "request_id": row["request_id"] or "",
                "other": json.dumps(other, ensure_ascii=False, separators=(",", ":")),
            })

        group_ratio = {g["name"]: float(g["rate_multiplier"]) for g in groups.values()}
        group_ratio["default"] = group_ratio.get("default", 1.0)
        option_values = {
            "group_ratio_setting.group_ratio": group_ratio,
            "group_ratio_setting.group_group_ratio": {},
            "group_ratio_setting.group_special_usable_group": {},
        }
        for option_key, option_value in option_values.items():
            cur.execute("""
                INSERT INTO options(key, value) VALUES (%s, %s)
                ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value
            """, (option_key, json.dumps(option_value, ensure_ascii=False, separators=(",", ":"))))
        cur.execute("""
            INSERT INTO options(key, value) VALUES ('general_setting.quota_display_type', %s)
            ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value
        """, (currency,))
        cur.execute("""
            INSERT INTO options(key, value) VALUES ('USDExchangeRate', %s)
            ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value
        """, (str(usd_exchange_rate),))
        cur.execute("""
            INSERT INTO options(key, value) VALUES ('SelfUseModeEnabled', 'false')
            ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value
        """)
        cur.execute("""
            INSERT INTO options(key, value) VALUES ('DemoSiteEnabled', 'false')
            ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value
        """)
        cur.execute("INSERT INTO setups(version, initialized_at) VALUES ('v1.0.0-rc.52-migration-dry-run', %s)", (int(datetime.now(tz=timezone.utc).timestamp()),))

        cur.execute("SELECT setval(pg_get_serial_sequence('users','id'), COALESCE((SELECT MAX(id) FROM users), 1), true)")
        cur.execute("SELECT setval(pg_get_serial_sequence('tokens','id'), COALESCE((SELECT MAX(id) FROM tokens), 1), true)")

    return {
        "source_user_ids": [u["id"] for u in users],
        "source_user_emails": sorted(u["email"] for u in users),
        "source_token_keys": sorted(k["key"] for k in api_keys),
        "target_stored_token_keys": sorted(stored_token_key(k["key"]) for k in api_keys),
        "token_key_mapping": [{"old_client_key": k["key"], "new_client_key": client_token_key(k["key"]), "key_changed": client_token_key(k["key"]) != k["key"]} for k in api_keys],
        "source_balance_amount": str(sum((u["balance"] for u in users), Decimal("0"))),
        "source_currency": currency,
        "target_display_currency": currency,
        "usd_exchange_rate": usd_exchange_rate,
        "source_usage_count": len(usage_logs),
        "source_error_count": len(error_logs),
        "source_usage_cost_usd": str(sum((r["actual_cost"] for r in usage_logs), Decimal("0"))),
        "quota_per_unit": str(QUOTA_PER_UNIT),
    }


def verify(source_data: dict, target, migration_summary: dict, currency: str, usd_exchange_rate: float) -> dict:
    with target.cursor(row_factory=dict_row) as cur:
        cur.execute("SELECT id, email, quota, used_quota, request_count FROM users ORDER BY id")
        target_users = cur.fetchall()
        cur.execute("SELECT id, user_id, key, used_quota, \"group\" FROM tokens ORDER BY id")
        target_tokens = cur.fetchall()
        cur.execute("SELECT type, COUNT(*) AS count, COALESCE(SUM(quota),0) AS quota FROM logs GROUP BY type ORDER BY type")
        target_log_stats = cur.fetchall()
        cur.execute("SELECT key, value FROM options WHERE key IN ('general_setting.quota_display_type','USDExchangeRate')")
        target_options = {row["key"]: row["value"] for row in cur.fetchall()}

    source_users = source_data["users"]
    source_keys = source_data["api_keys"]
    source_usage = source_data["usage_logs"]
    source_errors = source_data["error_logs"]

    target_by_email = {row["email"]: row for row in target_users}
    missing_users = [u["email"] for u in source_users if u["email"] not in target_by_email]
    target_keys = {row["key"] for row in target_tokens}
    missing_keys = [k["key"] for k in source_keys if stored_token_key(k["key"]) not in target_keys]
    regenerated_keys = [m for m in migration_summary["token_key_mapping"] if m["key_changed"]]

    source_balance_quota = sum(quota(u["balance"]) for u in source_users)
    target_balance_quota = sum(row["quota"] for row in target_users)
    source_usage_quota = sum(quota(r["actual_cost"]) for r in source_usage)
    target_usage_log = next((row for row in target_log_stats if row["type"] == LOG_TYPE_CONSUME), {"count": 0, "quota": 0})
    target_error_log = next((row for row in target_log_stats if row["type"] == LOG_TYPE_ERROR), {"count": 0, "quota": 0})

    checks = {
        "user_count": {"expected": len(source_users), "actual": len(target_users), "pass": len(source_users) == len(target_users)},
        "user_emails": {"expected": len(source_users), "actual": len(target_by_email), "missing": missing_users, "pass": not missing_users},
        "token_count": {"expected": len(source_keys), "actual": len(target_tokens), "pass": len(source_keys) == len(target_tokens)},
        "token_keys": {
            "expected": len(source_keys),
            "actual": len(target_keys),
            "missing": missing_keys,
            "regenerated": len(regenerated_keys),
            "pass": not missing_keys,
        },
        "balance_quota": {"expected": source_balance_quota, "actual": target_balance_quota, "delta": target_balance_quota - source_balance_quota, "pass": target_balance_quota == source_balance_quota},
        "consume_log_count": {"expected": len(source_usage), "actual": target_usage_log["count"], "pass": len(source_usage) == target_usage_log["count"]},
        "consume_log_quota": {"expected": source_usage_quota, "actual": target_usage_log["quota"], "delta": target_usage_log["quota"] - source_usage_quota, "pass": target_usage_log["quota"] == source_usage_quota},
        "error_log_count": {"expected": len(source_errors), "actual": target_error_log["count"], "pass": len(source_errors) == target_error_log["count"]},
        "currency_display": {"expected": currency, "actual": target_options.get("general_setting.quota_display_type"), "pass": target_options.get("general_setting.quota_display_type") == currency},
        "usd_exchange_rate": {"expected": usd_exchange_rate, "actual": float(target_options.get("USDExchangeRate", "nan")), "pass": abs(float(target_options.get("USDExchangeRate", "nan")) - usd_exchange_rate) < 1e-12},
    }
    return {
        "checks": checks,
        "target_user_stats": target_users,
        "target_token_count": len(target_tokens),
        "migration_summary": migration_summary,
    }


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--source-host", default="127.0.0.1")
    parser.add_argument("--source-port", type=int, default=15433)
    parser.add_argument("--source-user", default="sub2api")
    parser.add_argument("--source-password", default="sub2api")
    parser.add_argument("--source-db", default="sub2api")
    parser.add_argument("--target-host", default="127.0.0.1")
    parser.add_argument("--target-port", type=int, default=15434)
    parser.add_argument("--target-user", default="newapi")
    parser.add_argument("--target-password", default="newapi")
    parser.add_argument("--target-db", default="newapi")
    parser.add_argument("--currency", choices=("CNY", "USD"), default="CNY")
    parser.add_argument("--usd-exchange-rate", type=float, default=1.0)
    parser.add_argument("--reset", action="store_true")
    parser.add_argument("--report-dir", default="dataops/newapi-migration-dry-run")
    args = parser.parse_args()

    report_dir = Path(args.report_dir)
    with psycopg.connect(conninfo(args.source_host, args.source_port, args.source_user, args.source_password, args.source_db), autocommit=True) as source, \
         psycopg.connect(conninfo(args.target_host, args.target_port, args.target_user, args.target_password, args.target_db), autocommit=False) as target:
        source_data = load_source(source)
        with target.cursor() as cur:
            cur.execute("SELECT COUNT(*) FROM users")
            target_user_count = cur.fetchone()[0]
        if target_user_count and not args.reset:
            raise SystemExit("Target New API users table is not empty. Re-run with --reset for the isolated dry-run target.")
        if args.reset:
            reset_target(target)
        summary = migrate(source_data, target, args.currency, args.usd_exchange_rate)
        result = verify(source_data, target, summary, args.currency, args.usd_exchange_rate)
        target.commit()

    checks = result["checks"]
    failed = [name for name, check in checks.items() if not check["pass"]]
    verdict = "COMPLETE" if not failed else "FAILED"
    captured_at = datetime.now(timezone.utc).isoformat()
    ledger = {
        "task": "sub2api-to-newapi-dry-run",
        "captured_at": captured_at,
        "source_authority": {"type": "postgresql", "locator": f"{args.source_host}:{args.source_port}/{args.source_db}", "captured_at": captured_at},
        "target": {"type": "postgresql", "locator": f"{args.target_host}:{args.target_port}/{args.target_db}", "currency": args.currency, "usd_exchange_rate": args.usd_exchange_rate},
        "required": {
            "users": "required",
            "api_keys": "required",
            "wallet_balances": "required",
            "usage_logs": "required",
            "error_logs": "required",
        },
        "excluded": {
            "accounts": "User will recreate upstream accounts/channels",
            "channels": "User will recreate upstream accounts/channels",
            "user_subscriptions": "No active source subscriptions in this dry run",
            "payment_orders": "Out of scope for this dry run",
            "oauth_bindings": "Requires provider-specific reauthorization",
            "concurrency_and_rate_windows": "No direct New API equivalent",
        },
        "verdict": verdict,
    }
    report = {"ledger": ledger, "result": result, "failed_checks": failed}
    write_atomic(report_dir / "ledger.json", json.dumps(ledger, ensure_ascii=False, indent=2) + "\n")
    write_atomic(report_dir / "report.json", json.dumps(report, ensure_ascii=False, indent=2, default=str) + "\n")
    acceptance = [
        "# Sub2API -> New API Migration Dry Run",
        "",
        f"- Verdict: **{verdict}**",
        f"- Captured at: `{captured_at}`",
        f"- Source: `{args.source_host}:{args.source_port}/{args.source_db}`",
        f"- Target: `{args.target_host}:{args.target_port}/{args.target_db}`",
        f"- Display currency: `{args.currency}`",
        f"- USD exchange rate: `{args.usd_exchange_rate}`",
        "",
        "## Reconciliation",
        "",
        "| Check | Expected | Actual | Result |",
        "|---|---:|---:|---|",
    ]
    for name, check in checks.items():
        acceptance.append(f"| {name} | {check.get('expected', '')} | {check.get('actual', '')} | {'PASS' if check['pass'] else 'FAIL'} |")
    acceptance.extend([
        "",
        "## Excluded From This Dry Run",
        "",
        "- Upstream accounts and channels",
        "- OAuth provider reauthorization",
        "- Pending or historical payment operations",
        "- Concurrency and 5h/1d/7d rate windows",
        "",
    ])
    write_atomic(report_dir / "acceptance.md", "\n".join(acceptance))
    print(json.dumps(report, ensure_ascii=False, indent=2, default=str))
    return 0 if verdict == "COMPLETE" else 1


if __name__ == "__main__":
    raise SystemExit(main())
