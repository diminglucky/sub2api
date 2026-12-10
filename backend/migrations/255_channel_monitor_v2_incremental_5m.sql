-- Channel Monitor V2 incremental refresh:
--   * discover new source rows by monotonic log ID;
--   * rewrite only touched minute/rollup buckets;
--   * run every five minutes;
--   * enable passive V2 aggregation now that the refresh is bounded.
ALTER TABLE channel_monitor_v2_watermarks
    ADD COLUMN IF NOT EXISTS usage_log_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE channel_monitor_v2_watermarks
    ADD COLUMN IF NOT EXISTS error_log_id BIGINT NOT NULL DEFAULT 0;

-- Seed source-ID watermarks at the last already-covered timestamp so enabling
-- incremental refresh does not replay the entire usage/error history.
UPDATE channel_monitor_v2_watermarks
SET usage_log_id = COALESCE((
        SELECT MAX(id) FROM usage_logs
        WHERE created_at < COALESCE(channel_monitor_v2_watermarks.data_through, NOW())
    ), 0),
    error_log_id = COALESCE((
        SELECT MAX(id) FROM ops_error_logs
        WHERE created_at < COALESCE(channel_monitor_v2_watermarks.data_through, NOW())
    ), 0),
    updated_at = NOW()
WHERE id = 1;

UPDATE channel_monitor_v2_config
SET refresh_interval_seconds = 300,
    version = version + 1,
    updated_at = NOW()
WHERE id = 1
  AND refresh_interval_seconds <> 300;

INSERT INTO settings (key, value, updated_at)
VALUES ('channel_monitor_enabled', 'true', NOW())
ON CONFLICT (key) DO UPDATE
SET value = 'true', updated_at = NOW();