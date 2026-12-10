ALTER TABLE announcement_email_batches
    ADD COLUMN IF NOT EXISTS skipped_count INTEGER NOT NULL DEFAULT 0;

ALTER TABLE announcement_email_batches
    DROP CONSTRAINT IF EXISTS announcement_email_batches_counts_check;

ALTER TABLE announcement_email_batches
    ADD CONSTRAINT announcement_email_batches_counts_check
    CHECK (
        total_count >= 0
        AND processed_count >= 0
        AND skipped_count >= 0
        AND failed_count >= 0
        AND processed_count + skipped_count + failed_count <= total_count
    );

COMMENT ON COLUMN announcement_email_batches.processed_count IS '本次批次成功发送数量';
COMMENT ON COLUMN announcement_email_batches.skipped_count IS '因退订、重复投递等原因跳过的数量';
