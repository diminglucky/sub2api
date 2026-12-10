ALTER TABLE announcement_email_batches
    ADD COLUMN IF NOT EXISTS delivery_provider VARCHAR(20) NOT NULL DEFAULT 'smtp';

ALTER TABLE announcement_email_batches
    ADD COLUMN IF NOT EXISTS provider_batches JSONB NOT NULL DEFAULT '[]'::jsonb;

ALTER TABLE announcement_email_batches
    ADD COLUMN IF NOT EXISTS provider_status VARCHAR(40);

ALTER TABLE announcement_email_batches
    ADD COLUMN IF NOT EXISTS provider_local_skipped_count INTEGER NOT NULL DEFAULT 0;

ALTER TABLE announcement_email_batches
    ADD COLUMN IF NOT EXISTS provider_last_polled_at TIMESTAMPTZ;

ALTER TABLE announcement_email_batches
    DROP CONSTRAINT IF EXISTS announcement_email_batches_status_check;

ALTER TABLE announcement_email_batches
    ADD CONSTRAINT announcement_email_batches_status_check
    CHECK (status IN ('pending', 'processing', 'submitted', 'retrying', 'completed', 'failed'));

CREATE INDEX IF NOT EXISTS idx_announcement_email_batches_submitted_due
    ON announcement_email_batches (next_attempt_at, id)
    WHERE status = 'submitted';

CREATE TABLE IF NOT EXISTS announcement_email_rate_limits (
    limiter_key VARCHAR(160) PRIMARY KEY,
    next_allowed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

COMMENT ON COLUMN announcement_email_batches.delivery_provider IS '创建批次时冻结的投递通道：smtp 或 kg';
COMMENT ON COLUMN announcement_email_batches.provider_batches IS 'KG 分语言投递计划与聚合状态；包含内部收件人变量，禁止通过管理端 API 返回';
COMMENT ON COLUMN announcement_email_batches.provider_status IS 'KG 批次聚合状态，不包含用户信息';
COMMENT ON COLUMN announcement_email_batches.provider_local_skipped_count IS '发送前因退订等原因在本地跳过的数量';
COMMENT ON TABLE announcement_email_rate_limits IS '跨实例串行化的外部邮件 provider 请求节流表';