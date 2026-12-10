package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type announcementEmailBatchRepository struct {
	db *sql.DB
}

func NewAnnouncementEmailBatchRepository(db *sql.DB) service.AnnouncementEmailBatchRepository {
	return &announcementEmailBatchRepository{db: db}
}

func (r *announcementEmailBatchRepository) ClaimDue(ctx context.Context, staleAfter time.Duration) (*service.AnnouncementEmailBatch, error) {
	if staleAfter <= 0 {
		staleAfter = 10 * time.Minute
	}
	row := r.db.QueryRowContext(ctx, `
		WITH next AS (
			SELECT id,
				CASE WHEN status IN ('pending', 'retrying', 'processing') THEN TRUE ELSE FALSE END AS increment_attempt
			FROM announcement_email_batches
			WHERE (
				(status IN ('pending', 'retrying') AND attempt_count < max_attempts AND next_attempt_at <= NOW())
				OR (status = 'submitted' AND next_attempt_at <= NOW())
				OR (status = 'processing' AND attempt_count < max_attempts AND locked_at < NOW() - ($1 * interval '1 second'))
			)
			ORDER BY next_attempt_at ASC, id ASC
			LIMIT 1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE announcement_email_batches AS batches
		SET status = 'processing',
			attempt_count = batches.attempt_count + CASE WHEN next.increment_attempt THEN 1 ELSE 0 END,
			locked_at = NOW(),
			updated_at = NOW()
		FROM next
		WHERE batches.id = next.id
		RETURNING batches.id, batches.announcement_id, batches.campaign_id::text,
			batches.title, batches.content, batches.recipients, batches.delivery_provider, batches.status,
			batches.attempt_count, batches.max_attempts, batches.total_count,
			batches.processed_count, batches.skipped_count, batches.failed_count,
			COALESCE(batches.provider_status, ''), batches.provider_batches, batches.provider_local_skipped_count, batches.provider_last_polled_at,
			COALESCE(batches.last_error, ''), batches.next_attempt_at, batches.locked_at, batches.completed_at,
			batches.created_at, batches.updated_at
	`, int64(staleAfter/time.Second))

	batch, err := scanAnnouncementEmailBatch(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return batch, err
}

func (r *announcementEmailBatchRepository) MarkCompleted(ctx context.Context, id int64, processedCount, skippedCount int) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE announcement_email_batches
		SET status = 'completed', processed_count = $2, skipped_count = $3, failed_count = 0,
			last_error = NULL, locked_at = NULL, completed_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND status = 'processing'
	`, id, processedCount, skippedCount)
	return err
}

func (r *announcementEmailBatchRepository) RefreshLock(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE announcement_email_batches
		SET locked_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND status = 'processing'
	`, id)
	return err
}

func (r *announcementEmailBatchRepository) MarkRetry(
	ctx context.Context,
	id int64,
	processedCount, skippedCount, failedCount int,
	lastError string,
	nextAttemptAt time.Time,
) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE announcement_email_batches
		SET status = CASE WHEN attempt_count >= max_attempts THEN 'failed' ELSE 'retrying' END,
			processed_count = $2,
			skipped_count = $3,
			failed_count = $4,
			last_error = $5,
			next_attempt_at = $6,
			locked_at = NULL,
			completed_at = CASE WHEN attempt_count >= max_attempts THEN NOW() ELSE NULL END,
			updated_at = NOW()
		WHERE id = $1 AND status = 'processing'
	`, id, processedCount, skippedCount, failedCount, lastError, nextAttemptAt)
	return err
}

func (r *announcementEmailBatchRepository) SaveProviderState(
	ctx context.Context,
	id int64,
	status string,
	snapshot service.AnnouncementEmailProviderSnapshot,
	processedCount, skippedCount, failedCount int,
	lastError string,
	nextAttemptAt time.Time,
) error {
	batchesRaw, err := json.Marshal(snapshot.Batches)
	if err != nil {
		return fmt.Errorf("encode announcement email provider batches: %w", err)
	}
	_, err = r.db.ExecContext(ctx, `
		UPDATE announcement_email_batches
		SET status = $2,
			provider_batches = $3::jsonb,
			provider_status = $4,
			provider_local_skipped_count = $5,
			provider_last_polled_at = $6,
			processed_count = $7,
			skipped_count = $8,
			failed_count = $9,
			last_error = NULLIF($10, ''),
			next_attempt_at = $11,
			locked_at = NULL,
			completed_at = CASE WHEN $2 IN ('completed', 'failed') THEN NOW() ELSE NULL END,
			updated_at = NOW()
		WHERE id = $1 AND status = 'processing'
	`, id, status, batchesRaw, snapshot.Status, snapshot.LocalSkipped, snapshot.LastPolledAt,
		processedCount, skippedCount, failedCount, lastError, nextAttemptAt)
	return err
}

func (r *announcementEmailBatchRepository) ReserveProviderRequestSlot(ctx context.Context, key string, interval time.Duration) (time.Duration, error) {
	if interval < 0 {
		interval = 0
	}
	var delaySeconds float64
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO announcement_email_rate_limits (limiter_key, next_allowed_at)
		VALUES ($1, NOW())
		ON CONFLICT (limiter_key) DO UPDATE
		SET next_allowed_at = GREATEST(announcement_email_rate_limits.next_allowed_at, NOW()) + ($2 * interval '1 millisecond'),
			updated_at = NOW()
		RETURNING GREATEST(0, EXTRACT(EPOCH FROM next_allowed_at - NOW()))::double precision
	`, key, interval.Milliseconds()).Scan(&delaySeconds)
	if err != nil {
		return 0, err
	}
	return time.Duration(delaySeconds * float64(time.Second)), nil
}

func (r *announcementEmailBatchRepository) SumProviderRecipientsSince(ctx context.Context, provider string, since time.Time) (int, error) {
	var total int
	if err := r.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(total_count), 0)::bigint
		FROM announcement_email_batches
		WHERE delivery_provider = $1 AND created_at >= $2
	`, provider, since).Scan(&total); err != nil {
		return 0, err
	}
	return total, nil
}

func (r *announcementEmailBatchRepository) ListByAnnouncement(ctx context.Context, announcementID int64) ([]service.AnnouncementEmailBatch, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, announcement_id, campaign_id::text, title, content, recipients, delivery_provider, status,
			attempt_count, max_attempts, total_count, processed_count, skipped_count, failed_count,
			COALESCE(provider_status, ''), provider_batches, provider_local_skipped_count, provider_last_polled_at,
			COALESCE(last_error, ''), next_attempt_at, locked_at, completed_at, created_at, updated_at
		FROM announcement_email_batches
		WHERE announcement_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT 100
	`, announcementID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	items := make([]service.AnnouncementEmailBatch, 0)
	for rows.Next() {
		batch, err := scanAnnouncementEmailBatch(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *batch)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

type announcementEmailBatchRowScanner interface {
	Scan(dest ...any) error
}

func scanAnnouncementEmailBatch(row announcementEmailBatchRowScanner) (*service.AnnouncementEmailBatch, error) {
	var (
		batch                service.AnnouncementEmailBatch
		recipientsRaw        []byte
		providerBatchesRaw   []byte
		providerLastPolledAt sql.NullTime
		lockedAt             sql.NullTime
		completedAt          sql.NullTime
	)
	if err := row.Scan(
		&batch.ID, &batch.AnnouncementID, &batch.CampaignID,
		&batch.Title, &batch.Content, &recipientsRaw, &batch.DeliveryProvider, &batch.Status,
		&batch.AttemptCount, &batch.MaxAttempts, &batch.TotalCount,
		&batch.ProcessedCount, &batch.SkippedCount, &batch.FailedCount,
		&batch.ProviderStatus, &providerBatchesRaw, &batch.ProviderLocalSkippedCount, &providerLastPolledAt,
		&batch.LastError, &batch.NextAttemptAt, &lockedAt, &completedAt,
		&batch.CreatedAt, &batch.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(recipientsRaw, &batch.Recipients); err != nil {
		return nil, fmt.Errorf("decode announcement email recipients: %w", err)
	}
	if len(providerBatchesRaw) == 0 {
		providerBatchesRaw = []byte("[]")
	}
	if err := json.Unmarshal(providerBatchesRaw, &batch.ProviderBatches); err != nil {
		return nil, fmt.Errorf("decode announcement email provider batches: %w", err)
	}
	if providerLastPolledAt.Valid {
		batch.ProviderLastPolledAt = &providerLastPolledAt.Time
	}
	if lockedAt.Valid {
		batch.LockedAt = &lockedAt.Time
	}
	if completedAt.Valid {
		batch.CompletedAt = &completedAt.Time
	}
	return &batch, nil
}
