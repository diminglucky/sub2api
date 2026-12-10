SET default_transaction_read_only = on;
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
\o '/tmp/sub2api-users-v2.jsonl'
SELECT row_to_json(t)::text FROM users t ORDER BY id;
\o
\o '/tmp/sub2api-groups-v2.jsonl'
SELECT row_to_json(t)::text FROM groups t ORDER BY id;
\o
\o '/tmp/sub2api-api_keys-v2.jsonl'
SELECT row_to_json(t)::text FROM api_keys t ORDER BY id;
\o
\o '/tmp/sub2api-user_allowed_groups-v2.jsonl'
SELECT row_to_json(t)::text FROM user_allowed_groups t ORDER BY user_id,group_id;
\o
\o '/tmp/sub2api-user_group_rate_multipliers-v2.jsonl'
SELECT row_to_json(t)::text FROM user_group_rate_multipliers t ORDER BY user_id,group_id;
\o
\o '/tmp/sub2api-usage_logs-v2.jsonl'
SELECT row_to_json(t)::text FROM usage_logs t ORDER BY id;
\o
\o '/tmp/sub2api-ops_error_logs-v2.jsonl'
SELECT row_to_json(t)::text FROM ops_error_logs t ORDER BY id;
\o
COMMIT;