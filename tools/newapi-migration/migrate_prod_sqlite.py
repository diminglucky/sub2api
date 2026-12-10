#!/usr/bin/env python3
"""Import exported Sub2API data into a copied New API SQLite database.

The source must be exported as JSONL files by export_source.ps1. The input
SQLite file is never modified; a sibling output file is created and verified.

This is intentionally conservative:
- the existing New API root user is preserved;
- source soft-deleted users and deleted API keys are not activated;
- source balances are treated as CNY;
- source password hashes are copied unchanged;
- changed API keys are random and are written to a restricted mapping file.
"""

from __future__ import annotations

import argparse
import csv
import gzip
import hashlib
import json
import os
import secrets
import shutil
import sqlite3
import string
from collections import defaultdict
from datetime import datetime, timezone
from decimal import Decimal, ROUND_HALF_UP
from pathlib import Path
from typing import Any

QUOTA_PER_UNIT = Decimal("500000")
LOG_TYPE_CONSUME = 2
LOG_TYPE_ERROR = 5
USER_STATUS_ENABLED = 1
USER_STATUS_DISABLED = 2
ROLE_COMMON = 1
ROLE_ADMIN = 10
TOKEN_STATUS_ENABLED = 1
TOKEN_STATUS_DISABLED = 2
TOKEN_STATUS_EXHAUSTED = 4
SAFE_KEY_ALPHABET = string.ascii_letters + string.digits


class MigrationError(RuntimeError):
    pass


def json_default(value: Any) -> Any:
    if isinstance(value, Decimal):
        return format(value, "f")
    return str(value)


def json_text(value: Any) -> str:
    return json.dumps(value, ensure_ascii=False, separators=(",", ":"), default=json_default)


def decimal_value(value: Any, default: Decimal = Decimal("0")) -> Decimal:
    if value is None or value == "":
        return default
    if isinstance(value, Decimal):
        return value
    return Decimal(str(value))


def quota_value(value: Any) -> int:
    return int((decimal_value(value) * QUOTA_PER_UNIT).quantize(Decimal("1"), rounding=ROUND_HALF_UP))


def unix_value(value: Any, default: int = 0) -> int:
    if value is None or value == "":
        return default
    if isinstance(value, (int, float)):
        return int(value)
    text = str(value).strip()
    if not text:
        return default
    if text.endswith("Z"):
        text = text[:-1] + "+00:00"
    try:
        parsed = datetime.fromisoformat(text)
    except ValueError:
        parsed = datetime.strptime(text, "%Y-%m-%dT%H:%M:%S.%f%z")
    if parsed.tzinfo is None:
        parsed = parsed.replace(tzinfo=timezone.utc)
    return int(parsed.timestamp())


def as_int(value: Any, default: int = 0) -> int:
    if value is None or value == "":
        return default
    return int(value)


def truncate(value: Any, limit: int) -> str:
    text = "" if value is None else str(value)
    return text[:limit]


def read_jsonl(path: Path) -> list[dict[str, Any]]:
    opener = gzip.open if path.suffix == ".gz" else open
    with opener(path, "rt", encoding="utf-8-sig") as handle:
        rows = []
        for line_no, line in enumerate(handle, 1):
            line = line.strip()
            if not line:
                continue
            try:
                rows.append(json.loads(line, parse_float=Decimal))
            except Exception as exc:
                raise MigrationError(f"invalid JSONL at {path}:{line_no}: {exc}") from exc
    return rows


def source_path(source_dir: Path, name: str) -> Path:
    for candidate in (source_dir / f"{name}.jsonl", source_dir / f"{name}.jsonl.gz"):
        if candidate.exists():
            return candidate
    raise MigrationError(f"missing source export: {name}.jsonl or {name}.jsonl.gz")


def choose_username(source_user: dict[str, Any], used: set[str]) -> str:
    source_id = int(source_user["id"])
    base = (source_user.get("username") or "").strip() or f"s2_{source_id}"
    base = truncate(base, 20)
    candidate = base
    if candidate in used:
        suffix = f"_{source_id}"
        candidate = truncate(base, 20 - len(suffix)) + suffix
    counter = 2
    while candidate in used:
        suffix = f"_{source_id}_{counter}"
        candidate = truncate(base, max(1, 20 - len(suffix))) + suffix
        counter += 1
    used.add(candidate)
    return candidate


def make_safe_key(old_client_key: str, used: set[str]) -> tuple[str, str, bool]:
    raw = old_client_key[3:] if old_client_key.lower().startswith("sk-") else old_client_key
    changed = "-" in raw
    if changed:
        while True:
            raw = "".join(secrets.choice(SAFE_KEY_ALPHABET) for _ in range(48))
            if raw not in used:
                break
    elif raw in used:
        raise MigrationError("duplicate safe API key in source")
    used.add(raw)
    new_client_key = ("sk-" + raw) if old_client_key.lower().startswith("sk-") else raw
    return raw, new_client_key, changed


def load_source(source_dir: Path) -> dict[str, Any]:
    users_all = read_jsonl(source_path(source_dir, "users"))
    groups = read_jsonl(source_path(source_dir, "groups"))
    keys_all = read_jsonl(source_path(source_dir, "api_keys"))
    allowed_groups = read_jsonl(source_path(source_dir, "user_allowed_groups"))
    rate_overrides = read_jsonl(source_path(source_dir, "user_group_rate_multipliers"))
    usage_logs = read_jsonl(source_path(source_dir, "usage_logs"))
    error_logs = read_jsonl(source_path(source_dir, "ops_error_logs"))
    users = [row for row in users_all if row.get("deleted_at") is None]
    user_ids = {int(row["id"]) for row in users}
    live_keys = [row for row in keys_all if row.get("deleted_at") is None and int(row["user_id"]) in user_ids]
    return {
        "users_all": users_all,
        "users": users,
        "groups": groups,
        "keys_all": keys_all,
        "live_keys": live_keys,
        "allowed_groups": allowed_groups,
        "rate_overrides": rate_overrides,
        "usage_logs": usage_logs,
        "error_logs": error_logs,
    }


def row_dict(row: sqlite3.Row | None) -> dict[str, Any] | None:
    return dict(row) if row is not None else None


def verify_and_report(
    target: sqlite3.Connection,
    source: dict[str, Any],
    user_id_map: dict[int, int],
    token_id_map: dict[int, int],
    stored_key_by_source_id: dict[int, str],
    new_client_key_by_source_id: dict[int, str],
    group_ratio: dict[str, float],
    group_special: dict[str, dict[str, str]],
    root_before: dict[str, Any],
    report_dir: Path,
    key_mapping_path: Path,
    user_mapping_path: Path,
    source_stats: dict[str, Any],
) -> dict[str, Any]:
    users = source["users"]
    live_keys = source["live_keys"]
    usage_logs = source["usage_logs"]
    error_logs = source["error_logs"]
    target_user_ids = list(user_id_map.values())
    target_token_ids = list(token_id_map.values())

    checks: dict[str, dict[str, Any]] = {}
    def check(name: str, expected: Any, actual: Any, **extra: Any) -> None:
        checks[name] = {"expected": expected, "actual": actual, "pass": expected == actual, **extra}

    root_after = row_dict(target.execute("SELECT * FROM users WHERE id = 1").fetchone())
    check("root_user_preserved", root_before, root_after)

    user_placeholders = ",".join("?" for _ in target_user_ids)
    target_users = {
        int(row["id"]): dict(row)
        for row in target.execute(f"SELECT * FROM users WHERE id IN ({user_placeholders})", target_user_ids)
    }
    check("user_count", len(users), len(target_users))
    expected_emails = sorted(str(u["email"]) for u in users)
    actual_emails = sorted(str(target_users[user_id_map[int(u["id"])]]["email"]) for u in users if int(u["id"]) in user_id_map)
    check("user_emails", expected_emails, actual_emails)

    expected_balance = sum((decimal_value(u.get("balance")) for u in users), Decimal("0"))
    expected_balance_quota = sum(quota_value(u.get("balance")) for u in users)
    actual_balance_quota = sum(int(target_users[user_id_map[int(u["id"])]]["quota"]) for u in users)
    check("balance_quota", expected_balance_quota, actual_balance_quota, delta=actual_balance_quota - expected_balance_quota)

    token_placeholders = ",".join("?" for _ in target_token_ids)
    target_tokens = {
        int(row["id"]): dict(row)
        for row in target.execute(f"SELECT * FROM tokens WHERE id IN ({token_placeholders})", target_token_ids)
    }
    check("token_count", len(live_keys), len(target_tokens))
    expected_stored = sorted(stored_key_by_source_id[int(k["id"])] for k in live_keys)
    actual_stored = sorted(str(target_tokens[token_id_map[int(k["id"])]]["key"]) for k in live_keys)
    check("token_keys", expected_stored, actual_stored)
    bad_keys = [key for key in actual_stored if "-" in key]
    checks["token_keys_safe"] = {"expected": 0, "actual": len(bad_keys), "pass": not bad_keys}
    client_key_identity = all(
        new_client_key_by_source_id[int(k["id"])] == str(k["key"])
        for k in live_keys
    )
    checks["client_key_identity"] = {
        "expected": "all source client keys unchanged",
        "actual": "all source client keys unchanged" if client_key_identity else "changed",
        "pass": client_key_identity,
    }

    expected_log_quota = sum(quota_value(row.get("actual_cost")) for row in usage_logs)
    actual_log_quota = int(target.execute("SELECT COALESCE(SUM(quota), 0) FROM logs WHERE type = ?", (LOG_TYPE_CONSUME,)).fetchone()[0])
    check("consume_log_count", len(usage_logs), int(target.execute("SELECT count(*) FROM logs WHERE type = ?", (LOG_TYPE_CONSUME,)).fetchone()[0]))
    check("consume_log_quota", expected_log_quota, actual_log_quota, delta=actual_log_quota - expected_log_quota)
    check("error_log_count", len(error_logs), int(target.execute("SELECT count(*) FROM logs WHERE type = ?", (LOG_TYPE_ERROR,)).fetchone()[0]))

    expected_used = defaultdict(int)
    expected_requests = defaultdict(int)
    for row in usage_logs:
        uid = int(row.get("user_id") or 0)
        expected_used[uid] += quota_value(row.get("actual_cost"))
        expected_requests[uid] += 1
    actual_used = {int(row["id"]): int(row["used_quota"]) for row in target.execute(f"SELECT id, used_quota FROM users WHERE id IN ({user_placeholders})", target_user_ids)}
    actual_requests = {int(row["id"]): int(row["request_count"]) for row in target.execute(f"SELECT id, request_count FROM users WHERE id IN ({user_placeholders})", target_user_ids)}
    used_ok = all(actual_used.get(user_id_map[uid], 0) == amount for uid, amount in expected_used.items())
    requests_ok = all(actual_requests.get(user_id_map[uid], 0) == count for uid, count in expected_requests.items())
    checks["user_used_quota"] = {"expected": "all mapped users", "actual": "all mapped users" if used_ok else "mismatch", "pass": used_ok}
    checks["user_request_count"] = {"expected": "all mapped users", "actual": "all mapped users" if requests_ok else "mismatch", "pass": requests_ok}

    options = {str(row[0]): str(row[1]) for row in target.execute("SELECT key, value FROM options")}
    check("currency_display", "CNY", options.get("general_setting.quota_display_type"))
    check("usd_exchange_rate", "1", options.get("USDExchangeRate"))
    try:
        target_group_ratio = json.loads(options.get("GroupRatio", "{}"))
    except json.JSONDecodeError:
        target_group_ratio = {}
    group_ratio_ok = all(Decimal(str(target_group_ratio.get(name, "nan"))) == Decimal(str(rate)) for name, rate in group_ratio.items())
    checks["group_ratio"] = {"expected": "all source groups", "actual": "all source groups" if group_ratio_ok else "mismatch", "pass": group_ratio_ok}
    try:
        target_special = json.loads(options.get("group_ratio_setting.group_special_usable_group", "{}"))
    except json.JSONDecodeError:
        target_special = {}
    checks["group_access"] = {"expected": "all migrated users", "actual": "all migrated users" if target_special == group_special else "mismatch", "pass": target_special == group_special}

    failed = [name for name, value in checks.items() if not value["pass"]]
    verdict = "COMPLETE" if not failed else "FAILED"
    report_dir.mkdir(parents=True, exist_ok=True)
    report = {
        "verdict": verdict,
        "failed_checks": failed,
        "checks": checks,
        "source": source_stats,
        "target": {
            "root_user_id": 1,
            "migrated_user_count": len(users),
            "migrated_token_count": len(live_keys),
            "migrated_consume_log_count": len(usage_logs),
            "migrated_error_log_count": len(error_logs),
            "expected_balance_quota": expected_balance_quota,
            "expected_balance_amount_cny": format(expected_balance, "f"),
        },
        "mappings": {
            "key_mapping_file": str(key_mapping_path),
            "user_mapping_file": str(user_mapping_path),
            "key_changed_count": sum(1 for k in live_keys if new_client_key_by_source_id[int(k["id"])] != str(k["key"])),
        },
    }
    (report_dir / "report.json").write_text(json.dumps(report, ensure_ascii=False, indent=2, default=json_default) + "\n", encoding="utf-8")
    acceptance = [
        "# Sub2API -> New API production import",
        "",
        f"- Verdict: **{verdict}**",
        f"- Source users: {len(users)} non-deleted",
        f"- Source API keys: {len(live_keys)} non-deleted",
        f"- Source usage logs: {len(usage_logs)}",
        f"- Source error logs: {len(error_logs)}",
        f"- Source balance: CNY {format(expected_balance, 'f')}",
        f"- New API root user preserved: {'PASS' if checks['root_user_preserved']['pass'] else 'FAIL'}",
        f"- Client API keys preserved unchanged: {len(live_keys)}",
        "- Currency: CNY, USDExchangeRate=1",
        "",
        "## Checks",
        "",
        "| Check | Result |",
        "|---|---|",
    ]
    for name, value in checks.items():
        acceptance.append(f"| {name} | {'PASS' if value['pass'] else 'FAIL'} |")
    acceptance.extend([
        "",
        "## Important",
        "",
        "Source client keys are preserved unchanged. The sk- prefix is not part of the stored New API key, and every source key remainder is hyphen-free, so existing client key strings remain valid.",
        "",
        "Upstream accounts/channels, payment orders, OAuth provider bindings, active subscriptions, concurrency limits and 5h/1d/7d rate windows were not migrated.",
        "",
    ])
    (report_dir / "acceptance.md").write_text("\n".join(acceptance), encoding="utf-8")
    return report


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--source-dir", required=True, type=Path)
    parser.add_argument("--target-snapshot", required=True, type=Path)
    parser.add_argument("--output", required=True, type=Path)
    parser.add_argument("--report-dir", required=True, type=Path)
    parser.add_argument("--currency", default="CNY", choices=("CNY", "USD"))
    parser.add_argument("--usd-exchange-rate", default="1")
    args = parser.parse_args()

    if not args.target_snapshot.is_file():
        raise MigrationError(f"target snapshot not found: {args.target_snapshot}")
    if args.output.exists():
        raise MigrationError(f"output already exists: {args.output}")
    args.output.parent.mkdir(parents=True, exist_ok=True)
    shutil.copy2(args.target_snapshot, args.output)

    source = load_source(args.source_dir)
    users: list[dict[str, Any]] = source["users"]
    groups: list[dict[str, Any]] = source["groups"]
    live_keys: list[dict[str, Any]] = source["live_keys"]
    usage_logs: list[dict[str, Any]] = source["usage_logs"]
    error_logs: list[dict[str, Any]] = source["error_logs"]

    con = sqlite3.connect(args.output)
    con.row_factory = sqlite3.Row
    con.execute("PRAGMA foreign_keys = ON")
    con.execute("BEGIN IMMEDIATE")
    try:
        root_before = row_dict(con.execute("SELECT * FROM users WHERE id = 1").fetchone())
        if not root_before or int(root_before.get("role") or 0) != 100:
            raise MigrationError("target snapshot does not contain the expected root user at id=1")
        existing_users = con.execute("SELECT id, username FROM users").fetchall()
        if len(existing_users) != 1:
            raise MigrationError(f"target snapshot must contain only the existing root user; found {len(existing_users)} users")

        groups_by_id = {int(row["id"]): row for row in groups}
        group_ratio: dict[str, float] = {}
        group_choice: dict[str, dict[str, Any]] = {}
        for row in sorted(groups, key=lambda item: int(item["id"])):
            name = str(row["name"])
            if name not in group_choice or (group_choice[name].get("deleted_at") is not None and row.get("deleted_at") is None):
                group_choice[name] = row
            if row.get("deleted_at") is None or name not in group_ratio:
                group_ratio[name] = float(decimal_value(row.get("rate_multiplier"), Decimal("1")))
        group_ratio.setdefault("default", 1.0)
        group_ratio.setdefault("vip", 1.0)

        user_id_map: dict[int, int] = {}
        next_user_id = max(int(row["id"]) for row in existing_users) + 1
        for row in sorted(users, key=lambda item: int(item["id"])):
            user_id_map[int(row["id"])] = next_user_id
            next_user_id += 1

        used_usernames = {str(row["username"]) for row in existing_users if row["username"]}
        target_username_by_source: dict[int, str] = {}
        user_rows: list[tuple[Any, ...]] = []
        usage_by_user = defaultdict(int)
        requests_by_user = defaultdict(int)
        usage_by_key = defaultdict(int)
        for row in usage_logs:
            uid = int(row.get("user_id") or 0)
            amount = quota_value(row.get("actual_cost"))
            usage_by_user[uid] += amount
            requests_by_user[uid] += 1
            kid = row.get("api_key_id")
            if kid is not None:
                usage_by_key[int(kid)] += amount

        for source_user in sorted(users, key=lambda item: int(item["id"])):
            source_id = int(source_user["id"])
            target_id = user_id_map[source_id]
            username = choose_username(source_user, used_usernames)
            target_username_by_source[source_id] = username
            email = str(source_user.get("email") or "")
            display_name = (source_user.get("username") or email.split("@", 1)[0] or username).strip()
            display_name = truncate(display_name, 20)
            balance = decimal_value(source_user.get("balance"))
            source_note = (source_user.get("notes") or "").strip()
            remark = truncate(
                f"migrated-from-sub2api;source_user_id={source_id};source_balance_cny={format(balance, 'f')}"
                + (f";notes={source_note}" if source_note else ""),
                255,
            )
            status = USER_STATUS_ENABLED if str(source_user.get("status")) == "active" else USER_STATUS_DISABLED
            role = ROLE_ADMIN if str(source_user.get("role")) == "admin" else ROLE_COMMON
            user_group = f"sub2api_u{source_id}"
            user_rows.append((
                target_id, username, str(source_user.get("password_hash") or ""),
                display_name, role, status, email, "", "", "", "", "",
                None, None, quota_value(balance), usage_by_user[source_id],
                requests_by_user[source_id], user_group, None, 0, 0, 0, 0,
                None, "", "", remark, None, unix_value(source_user.get("created_at")),
                unix_value(source_user.get("last_login_at")), 1,
            ))

        con.executemany(
            """
            INSERT INTO users (
                id,username,password,display_name,role,status,email,github_id,
                discord_id,oidc_id,wechat_id,telegram_id,access_token,
                access_token_created_at,quota,used_quota,request_count,"group",
                aff_code,aff_count,aff_quota,aff_history,inviter_id,deleted_at,
                linux_do_id,setting,remark,stripe_customer,created_at,
                last_login_at,auth_version
            ) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
            """,
            user_rows,
        )

        source_user_ids = {int(row["id"]) for row in users}
        allowed_user_groups: dict[int, set[str]] = defaultdict(set)
        for row in source["allowed_groups"]:
            uid = int(row.get("user_id") or 0)
            gid = row.get("group_id")
            if uid in source_user_ids and gid is not None and int(gid) in groups_by_id:
                allowed_user_groups[uid].add(str(groups_by_id[int(gid)]["name"]))
        for key in live_keys:
            uid = int(key.get("user_id") or 0)
            gid = key.get("group_id")
            if uid in source_user_ids and gid is not None and int(gid) in groups_by_id:
                allowed_user_groups[uid].add(str(groups_by_id[int(gid)]["name"]))
        for row in source["rate_overrides"]:
            uid = int(row.get("user_id") or 0)
            gid = row.get("group_id")
            if uid in source_user_ids and gid is not None and int(gid) in groups_by_id:
                allowed_user_groups[uid].add(str(groups_by_id[int(gid)]["name"]))
        all_group_names = sorted(group_ratio.keys())
        for source_user in users:
            source_id = int(source_user["id"])
            if str(source_user.get("role")) == "admin":
                allowed_user_groups[source_id].update(all_group_names)
            allowed_user_groups[source_id].add("default")

        group_special: dict[str, dict[str, str]] = {}
        for source_user in users:
            source_id = int(source_user["id"])
            user_group = f"sub2api_u{source_id}"
            allowed = sorted(allowed_user_groups[source_id])
            special: dict[str, str] = {}
            if "vip" not in allowed:
                special["-:vip"] = ""
            for name in allowed:
                special[name] = str(group_choice.get(name, {}).get("description") or name)
            group_special[user_group] = special

        group_group_ratio: dict[str, dict[str, float]] = {}
        for row in source["rate_overrides"]:
            uid = int(row.get("user_id") or 0)
            gid = row.get("group_id")
            rate = row.get("rate_multiplier")
            if uid in source_user_ids and gid is not None and int(gid) in groups_by_id and rate is not None:
                group_group_ratio.setdefault(f"sub2api_u{uid}", {})[str(groups_by_id[int(gid)]["name"])] = float(decimal_value(rate))

        used_stored_keys: set[str] = set()
        token_id_map: dict[int, int] = {}
        stored_key_by_source_id: dict[int, str] = {}
        new_client_key_by_source_id: dict[int, str] = {}
        token_rows: list[tuple[Any, ...]] = []
        next_token_id = int(con.execute("SELECT COALESCE(MAX(id), 0) FROM tokens").fetchone()[0]) + 1
        for key in sorted(live_keys, key=lambda item: int(item["id"])):
            source_key_id = int(key["id"])
            source_user_id = int(key["user_id"])
            target_id = next_token_id
            next_token_id += 1
            token_id_map[source_key_id] = target_id
            old_client_key = str(key.get("key") or "")
            stored_key, new_client_key, _changed = make_safe_key(old_client_key, used_stored_keys)
            stored_key_by_source_id[source_key_id] = stored_key
            new_client_key_by_source_id[source_key_id] = new_client_key
            gid = key.get("group_id")
            group_name = str(groups_by_id[int(gid)]["name"]) if gid is not None and int(gid) in groups_by_id else "default"
            group_ratio.setdefault(group_name, 1.0)
            source_quota = decimal_value(key.get("quota"))
            source_quota_used = decimal_value(key.get("quota_used"))
            limited = source_quota > 0
            if limited:
                remain_quota = quota_value(max(Decimal("0"), source_quota - source_quota_used))
                token_used_quota = quota_value(source_quota_used)
            else:
                remain_quota = 0
                token_used_quota = usage_by_key[source_key_id]
            status_text = str(key.get("status") or "active")
            status = TOKEN_STATUS_EXHAUSTED if status_text == "quota_exhausted" else (TOKEN_STATUS_DISABLED if status_text != "active" else TOKEN_STATUS_ENABLED)
            ips = key.get("ip_whitelist") or []
            if isinstance(ips, str):
                try:
                    parsed_ips = json.loads(ips)
                    ips = parsed_ips if isinstance(parsed_ips, list) else [parsed_ips]
                except json.JSONDecodeError:
                    ips = [ips]
            allow_ips = "\n".join(str(item).strip() for item in ips if str(item).strip())
            token_rows.append((
                target_id, user_id_map[source_user_id], stored_key, status,
                str(key.get("name") or f"migrated-{source_key_id}"),
                unix_value(key.get("created_at")), unix_value(key.get("last_used_at")),
                unix_value(key.get("expires_at"), -1), remain_quota,
                0 if limited else 1, 0, "", allow_ips, token_used_quota,
                group_name, 0, None, 1,
            ))

        con.executemany(
            """
            INSERT INTO tokens (
                id,user_id,key,status,name,created_time,accessed_time,expired_time,
                remain_quota,unlimited_quota,model_limits_enabled,model_limits,
                allow_ips,used_quota,"group",cross_group_retry,auto_groups,
                allow_user_quota_query
            ) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
            """,
            token_rows,
        )

        key_by_source_id = {int(row["id"]): row for row in source["keys_all"]}
        log_rows: list[tuple[Any, ...]] = []
        for row in usage_logs:
            source_user_id = int(row.get("user_id") or 0)
            key_id = row.get("api_key_id")
            key = key_by_source_id.get(int(key_id)) if key_id is not None else None
            gid = row.get("group_id")
            group_name = str(groups_by_id[int(gid)]["name"]) if gid is not None and int(gid) in groups_by_id else "default"
            prompt_tokens = as_int(row.get("input_tokens")) + as_int(row.get("cache_creation_tokens")) + as_int(row.get("cache_read_tokens"))
            duration_ms = as_int(row.get("duration_ms"))
            other = {
                "migration": "sub2api", "source_table": "usage_logs",
                "source_id": row.get("id"), "source_user_id": source_user_id,
                "source_api_key_id": key_id, "source_account_id": row.get("account_id"),
                "source_channel_id": row.get("channel_id"), "source_group_id": gid,
                "platform": row.get("platform"), "requested_model": row.get("requested_model"),
                "input_tokens": row.get("input_tokens"), "output_tokens": row.get("output_tokens"),
                "cache_creation_tokens": row.get("cache_creation_tokens"),
                "cache_read_tokens": row.get("cache_read_tokens"),
                "actual_cost_cny": format(decimal_value(row.get("actual_cost")), "f"),
                "total_cost_cny": format(decimal_value(row.get("total_cost")), "f"),
                "first_token_ms": row.get("first_token_ms"), "duration_ms": duration_ms,
                "billing_mode": row.get("billing_mode"), "request_type": row.get("request_type"),
            }
            log_rows.append((
                user_id_map.get(source_user_id, 0), unix_value(row.get("created_at")),
                LOG_TYPE_CONSUME, "Migrated from Sub2API usage_logs",
                target_username_by_source.get(source_user_id, f"deleted-user-{source_user_id}"),
                truncate(key.get("name") if key else "", 255),
                truncate(row.get("model") or "", 255), quota_value(row.get("actual_cost")),
                prompt_tokens, as_int(row.get("output_tokens")),
                max(0, (duration_ms + 500) // 1000), 1 if row.get("stream") else 0,
                0, "migrated-sub2api", token_id_map.get(int(key_id), 0) if key_id is not None else 0,
                group_name, truncate(row.get("ip_address") or "", 255),
                truncate(row.get("request_id") or "", 64),
                truncate(row.get("upstream_request_id") or "", 128), json_text(other),
            ))

        for row in error_logs:
            source_user_id = int(row.get("user_id") or 0)
            key_id = row.get("api_key_id")
            key = key_by_source_id.get(int(key_id)) if key_id is not None else None
            gid = row.get("group_id")
            group_name = str(groups_by_id[int(gid)]["name"]) if gid is not None and int(gid) in groups_by_id else "default"
            other = {
                "migration": "sub2api", "source_table": "ops_error_logs",
                "source_id": row.get("id"), "source_user_id": source_user_id,
                "source_api_key_id": key_id, "source_account_id": row.get("account_id"),
                "source_group_id": gid, "platform": row.get("platform"),
                "error_type": row.get("error_type"), "status_code": row.get("status_code"),
                "duration_ms": row.get("duration_ms"),
            }
            log_rows.append((
                user_id_map.get(source_user_id, 0), unix_value(row.get("created_at")),
                LOG_TYPE_ERROR, truncate(row.get("error_message") or row.get("error_type") or "Sub2API error", 2000),
                target_username_by_source.get(source_user_id, f"deleted-user-{source_user_id}"),
                truncate(key.get("name") if key else "", 255), truncate(row.get("model") or "", 255),
                0, 0, 0, max(0, (as_int(row.get("duration_ms")) + 500) // 1000), 0,
                0, "migrated-sub2api", token_id_map.get(int(key_id), 0) if key_id is not None else 0,
                group_name, "", truncate(row.get("request_id") or "", 64), "", json_text(other),
            ))

        con.executemany(
            """
            INSERT INTO logs (
                user_id,created_at,type,content,username,token_name,model_name,
                quota,prompt_tokens,completion_tokens,use_time,is_stream,
                channel_id,channel_name,token_id,"group",ip,request_id,
                upstream_request_id,other
            ) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
            """,
            log_rows,
        )

        option_values = {
            "GroupRatio": json_text({name: float(rate) for name, rate in sorted(group_ratio.items())}),
            "GroupGroupRatio": json_text(group_group_ratio),
            "UserUsableGroups": json_text({"default": "Default group", "vip": "VIP group"}),
            "group_ratio_setting.group_ratio": json_text({name: float(rate) for name, rate in sorted(group_ratio.items())}),
            "group_ratio_setting.group_group_ratio": json_text(group_group_ratio),
            "group_ratio_setting.group_special_usable_group": json_text(group_special),
            "general_setting.quota_display_type": args.currency,
            "general_setting.custom_currency_symbol": "¥" if args.currency == "CNY" else "$",
            "general_setting.custom_currency_exchange_rate": "1",
            "USDExchangeRate": str(args.usd_exchange_rate),
            "DisplayInCurrencyEnabled": "true",
            "DisplayTokenStatEnabled": "true",
            "SelfUseModeEnabled": "false",
            "DemoSiteEnabled": "false",
        }
        con.executemany(
            "INSERT INTO options(key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
            sorted(option_values.items()),
        )

        for table in ("users", "tokens", "logs"):
            max_id = int(con.execute(f"SELECT COALESCE(MAX(id), 0) FROM {table}").fetchone()[0])
            con.execute("DELETE FROM sqlite_sequence WHERE name = ?", (table,))
            con.execute("INSERT INTO sqlite_sequence(name, seq) VALUES (?, ?)", (table, max_id))

        con.commit()
        integrity = con.execute("PRAGMA integrity_check").fetchone()[0]
        if integrity != "ok":
            raise MigrationError(f"SQLite integrity_check failed: {integrity}")

        source_balance = sum((decimal_value(row.get("balance")) for row in users), Decimal("0"))
        source_cost = sum((decimal_value(row.get("actual_cost")) for row in usage_logs), Decimal("0"))
        source_stats = {
            "users_all": len(source["users_all"]),
            "users_deleted_excluded": len(source["users_all"]) - len(users),
            "users_migrated": len(users),
            "api_keys_all": len(source["keys_all"]),
            "api_keys_deleted_excluded": len(source["keys_all"]) - len(live_keys),
            "api_keys_migrated": len(live_keys),
            "usage_logs": len(usage_logs),
            "ops_error_logs": len(error_logs),
            "balance_amount_cny": format(source_balance, "f"),
            "usage_actual_cost_cny": format(source_cost, "f"),
            "groups": len(groups_by_id),
        }
        report_dir = args.report_dir
        report_dir.mkdir(parents=True, exist_ok=True)
        key_mapping_path = report_dir / "key-mapping.csv"
        user_mapping_path = report_dir / "user-mapping.csv"
        with key_mapping_path.open("w", encoding="utf-8", newline="") as handle:
            writer = csv.writer(handle)
            writer.writerow(["source_api_key_id", "source_user_id", "target_user_id", "target_token_id", "old_client_key", "new_client_key", "key_changed"])
            for key in sorted(live_keys, key=lambda item: int(item["id"])):
                sid = int(key["id"])
                old_key = str(key.get("key") or "")
                new_key = new_client_key_by_source_id[sid]
                writer.writerow([sid, int(key["user_id"]), user_id_map[int(key["user_id"])], token_id_map[sid], old_key, new_key, "yes" if new_key != old_key else "no"])
        os.chmod(key_mapping_path, 0o600)
        with user_mapping_path.open("w", encoding="utf-8", newline="") as handle:
            writer = csv.writer(handle)
            writer.writerow(["source_user_id", "target_user_id", "source_email", "target_username", "source_status", "source_balance_cny", "target_quota"])
            for user in sorted(users, key=lambda item: int(item["id"])):
                sid = int(user["id"])
                tid = user_id_map[sid]
                writer.writerow([sid, tid, user.get("email") or "", target_username_by_source[sid], user.get("status") or "", format(decimal_value(user.get("balance")), "f"), quota_value(user.get("balance"))])
        os.chmod(user_mapping_path, 0o600)

        report = verify_and_report(
            con, source, user_id_map, token_id_map, stored_key_by_source_id,
            new_client_key_by_source_id, group_ratio, group_special, root_before,
            report_dir, key_mapping_path, user_mapping_path, source_stats,
        )
        if report["verdict"] != "COMPLETE":
            raise MigrationError("verification failed: " + ", ".join(report["failed_checks"]))
        con.execute("PRAGMA journal_mode = DELETE")
        con.execute("VACUUM")
        con.commit()
        con.close()
        digest = hashlib.sha256(args.output.read_bytes()).hexdigest()
        report["output"] = {"path": str(args.output), "sha256": digest, "bytes": args.output.stat().st_size}
        (report_dir / "report.json").write_text(json.dumps(report, ensure_ascii=False, indent=2, default=json_default) + "\n", encoding="utf-8")
        (report_dir / "acceptance.md").write_text(
            (report_dir / "acceptance.md").read_text(encoding="utf-8")
            + f"\n- Output SHA256: {digest}\n- Output size: {args.output.stat().st_size} bytes\n",
            encoding="utf-8",
        )
        print(json.dumps({
            "verdict": report["verdict"], "failed_checks": report["failed_checks"],
            "output": str(args.output), "sha256": digest,
            "report": str(report_dir / "report.json"),
            "key_mapping": str(key_mapping_path),
            "source": source_stats, "target": report["target"],
        }, ensure_ascii=False, indent=2, default=json_default))
        return 0
    except Exception:
        con.rollback()
        con.close()
        raise


if __name__ == "__main__":
    raise SystemExit(main())
