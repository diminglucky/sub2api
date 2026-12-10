package service

import (
	"context"
	"time"
)

const (
	AnnouncementEmailBatchStatusPending    = "pending"
	AnnouncementEmailBatchStatusProcessing = "processing"
	AnnouncementEmailBatchStatusSubmitted  = "submitted"
	AnnouncementEmailBatchStatusRetrying   = "retrying"
	AnnouncementEmailBatchStatusCompleted  = "completed"
	AnnouncementEmailBatchStatusFailed     = "failed"
)

const (
	AnnouncementEmailDeliveryProviderSMTP = "smtp"
	AnnouncementEmailDeliveryProviderKG   = "kg"
)

// AnnouncementEmailProviderCounts is the aggregate recipient state reported by
// the delivery provider. It intentionally contains counts only: no recipient
// addresses or provider message identifiers are exposed by the API.
type AnnouncementEmailProviderCounts struct {
	Pending    int `json:"pending"`
	Processing int `json:"processing"`
	Queued     int `json:"queued"`
	Accepted   int `json:"accepted"`
	Delivered  int `json:"delivered"`
	Bounced    int `json:"bounced"`
	Complained int `json:"complained"`
	Delayed    int `json:"delayed"`
	Rejected   int `json:"rejected"`
	Simulated  int `json:"simulated"`
	Failed     int `json:"failed"`
	Suppressed int `json:"suppressed"`
	Unknown    int `json:"unknown"`
}

// AnnouncementEmailProviderRecipient freezes the rendering variables for one
// recipient. The whole provider batch is persisted before submission so a
// retry uses byte-for-byte identical content with the same idempotency key.
type AnnouncementEmailProviderRecipient struct {
	Email     string            `json:"email"`
	Variables map[string]string `json:"variables"`
}

// AnnouncementEmailProviderBatch tracks one provider request. A local
// announcement_email_batches row can contain more than one provider request
// when recipients use different locales.
type AnnouncementEmailProviderBatch struct {
	Locale         string                               `json:"locale"`
	IdempotencyKey string                               `json:"idempotency_key"`
	BatchID        string                               `json:"batch_id,omitempty"`
	Provider       string                               `json:"provider,omitempty"`
	Status         string                               `json:"status,omitempty"`
	From           string                               `json:"from"`
	FromName       string                               `json:"from_name,omitempty"`
	Subject        string                               `json:"subject"`
	Text           string                               `json:"text"`
	HTML           string                               `json:"html"`
	Recipients     []AnnouncementEmailProviderRecipient `json:"recipients"`
	Counts         AnnouncementEmailProviderCounts      `json:"counts"`
	SubmitAttempts int                                  `json:"submit_attempts"`
	PollFailures   int                                  `json:"poll_failures"`
	Fatal          bool                                 `json:"fatal,omitempty"`
	LastError      string                               `json:"last_error,omitempty"`
	NextAttemptAt  *time.Time                           `json:"next_attempt_at,omitempty"`
	SubmittedAt    *time.Time                           `json:"submitted_at,omitempty"`
	LastPolledAt   *time.Time                           `json:"last_polled_at,omitempty"`
}

type AnnouncementEmailProviderSnapshot struct {
	Status       string                           `json:"status"`
	Batches      []AnnouncementEmailProviderBatch `json:"batches"`
	LocalSkipped int                              `json:"local_skipped"`
	LastPolledAt *time.Time                       `json:"last_polled_at,omitempty"`
}

type AnnouncementEmailBatch struct {
	ID                        int64                            `json:"id"`
	AnnouncementID            int64                            `json:"announcement_id"`
	CampaignID                string                           `json:"campaign_id"`
	Title                     string                           `json:"title"`
	Content                   string                           `json:"-"`
	Recipients                []string                         `json:"-"`
	DeliveryProvider          string                           `json:"delivery_provider"`
	DailyRecipientLimit       int                              `json:"-"`
	Status                    string                           `json:"status"`
	AttemptCount              int                              `json:"attempt_count"`
	MaxAttempts               int                              `json:"max_attempts"`
	TotalCount                int                              `json:"total_count"`
	ProcessedCount            int                              `json:"processed_count"`
	SkippedCount              int                              `json:"skipped_count"`
	FailedCount               int                              `json:"failed_count"`
	ProviderStatus            string                           `json:"provider_status,omitempty"`
	ProviderLocalSkippedCount int                              `json:"-"`
	ProviderBatches           []AnnouncementEmailProviderBatch `json:"-"`
	ProviderLastPolledAt      *time.Time                       `json:"provider_last_polled_at,omitempty"`
	LastError                 string                           `json:"last_error,omitempty"`
	NextAttemptAt             time.Time                        `json:"next_attempt_at"`
	LockedAt                  *time.Time                       `json:"locked_at,omitempty"`
	CompletedAt               *time.Time                       `json:"completed_at,omitempty"`
	CreatedAt                 time.Time                        `json:"created_at"`
	UpdatedAt                 time.Time                        `json:"updated_at"`
}

type AnnouncementEmailBatchRepository interface {
	ClaimDue(ctx context.Context, staleAfter time.Duration) (*AnnouncementEmailBatch, error)
	RefreshLock(ctx context.Context, id int64) error
	MarkCompleted(ctx context.Context, id int64, processedCount, skippedCount int) error
	MarkRetry(ctx context.Context, id int64, processedCount, skippedCount, failedCount int, lastError string, nextAttemptAt time.Time) error
	SaveProviderState(ctx context.Context, id int64, status string, snapshot AnnouncementEmailProviderSnapshot, processedCount, skippedCount, failedCount int, lastError string, nextAttemptAt time.Time) error
	ReserveProviderRequestSlot(ctx context.Context, key string, interval time.Duration) (time.Duration, error)
	SumProviderRecipientsSince(ctx context.Context, provider string, since time.Time) (int, error)
	ListByAnnouncement(ctx context.Context, announcementID int64) ([]AnnouncementEmailBatch, error)
}
