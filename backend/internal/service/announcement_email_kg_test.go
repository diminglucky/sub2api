package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type kgBatchRepoStub struct {
	status       string
	snapshot     AnnouncementEmailProviderSnapshot
	processed    int
	skipped      int
	failed       int
	lastError    string
	nextAttempt  time.Time
	saveCalls    int
	providerUsed int
}

func (*kgBatchRepoStub) ClaimDue(context.Context, time.Duration) (*AnnouncementEmailBatch, error) {
	return nil, nil
}

func (*kgBatchRepoStub) RefreshLock(context.Context, int64) error { return nil }

func (*kgBatchRepoStub) MarkCompleted(context.Context, int64, int, int) error { return nil }

func (*kgBatchRepoStub) MarkRetry(context.Context, int64, int, int, int, string, time.Time) error {
	return nil
}

func (s *kgBatchRepoStub) SaveProviderState(_ context.Context, _ int64, status string, snapshot AnnouncementEmailProviderSnapshot, processed, skipped, failed int, lastError string, nextAttemptAt time.Time) error {
	s.status = status
	s.snapshot = snapshot
	s.processed = processed
	s.skipped = skipped
	s.failed = failed
	s.lastError = lastError
	s.nextAttempt = nextAttemptAt
	s.saveCalls++
	return nil
}

func (*kgBatchRepoStub) ReserveProviderRequestSlot(context.Context, string, time.Duration) (time.Duration, error) {
	return 0, nil
}

func (s *kgBatchRepoStub) SumProviderRecipientsSince(context.Context, string, time.Time) (int, error) {
	return s.providerUsed, nil
}

func (*kgBatchRepoStub) ListByAnnouncement(context.Context, int64) ([]AnnouncementEmailBatch, error) {
	return nil, nil
}

func TestEmailKGClientSubmitAndPoll(t *testing.T) {
	var submitted EmailKGBatchRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "Bearer ekapp_test", r.Header.Get("Authorization"))
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/batch-emails":
			require.Equal(t, "campaign-1-en", r.Header.Get("Idempotency-Key"))
			require.NoError(t, json.NewDecoder(r.Body).Decode(&submitted))
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"batchId":"batch-1","status":"submitted","provider":"ses","total":1,"replayed":false}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/batch-emails/batch-1":
			_, _ = w.Write([]byte(`{"batchId":"batch-1","total":1,"provider":"ses","channel":"announcement","status":"completed","counts":{"delivered":1}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewEmailKGClient(EmailKGConfig{
		BaseURL:        server.URL,
		APIKey:         "ekapp_test",
		From:           "sender@example.com",
		FromName:       "SuperAI",
		RequestTimeout: 5 * time.Second,
	})
	require.NoError(t, err)
	response, err := client.Submit(context.Background(), "campaign-1-en", EmailKGBatchRequest{
		Subject:    "Subject",
		Text:       "Text",
		HTML:       "<p>HTML</p>",
		Recipients: []EmailKGRecipient{{Email: "user@example.com", Variables: map[string]string{"unsubscribe_url": "https://example.com/u"}}},
	})
	require.NoError(t, err)
	require.Equal(t, "batch-1", response.BatchID)
	require.Equal(t, "announcement", submitted.Channel)
	require.Equal(t, "sub2api", submitted.Source)
	require.Equal(t, "sender@example.com", submitted.From)

	status, err := client.Get(context.Background(), response.BatchID)
	require.NoError(t, err)
	require.Equal(t, "completed", status.Status)
	require.Equal(t, 1, status.Counts.Delivered)
}

func TestProcessKGAnnouncementBatchCompletesAndKeepsSkippedSeparate(t *testing.T) {
	settings := newNotificationEmailMemorySettingRepo()
	settings.values[SettingKeySiteName] = "SuperAI"
	settings.values[SettingKeyFrontendURL] = "https://superai.example"
	settings.values[notificationEmailPreferenceKey(NotificationEmailEventAnnouncementPublished, "skip@example.com")] = "unsubscribed"
	emailSvc := NewEmailService(settings, nil)
	NewNotificationEmailService(settings, emailSvc)

	var submitCount int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			atomic.AddInt32(&submitCount, 1)
			var request EmailKGBatchRequest
			require.NoError(t, json.NewDecoder(r.Body).Decode(&request))
			require.Len(t, request.Recipients, 1)
			require.Equal(t, "send@example.com", request.Recipients[0].Email)
			require.NotEmpty(t, request.Recipients[0].Variables["unsubscribe_url"])
			require.Contains(t, request.HTML, "{{unsubscribe_url}}")
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"batchId":"batch-complete","status":"submitted","provider":"ses","total":1}`))
		case http.MethodGet:
			_, _ = w.Write([]byte(`{"batchId":"batch-complete","total":1,"provider":"ses","channel":"announcement","status":"completed","counts":{"delivered":1}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewEmailKGClient(EmailKGConfig{BaseURL: server.URL, APIKey: "ekapp_test", From: "sender@example.com", RequestTimeout: 5 * time.Second})
	require.NoError(t, err)
	repo := &kgBatchRepoStub{}
	queue := &EmailQueueService{emailService: emailSvc, announcementBatchRepo: repo, kgClient: client, kgConfig: EmailKGConfig{BaseURL: server.URL, APIKey: "ekapp_test", From: "sender@example.com", RequestTimeout: 5 * time.Second, PollInterval: 30 * time.Second}}
	batch := &AnnouncementEmailBatch{
		ID:               10,
		AnnouncementID:   20,
		CampaignID:       "campaign-complete",
		Title:            "New offer",
		Content:          "Offer details",
		Recipients:       []string{"send@example.com", "skip@example.com"},
		DeliveryProvider: AnnouncementEmailDeliveryProviderKG,
		TotalCount:       2,
	}
	queue.processKGAnnouncementBatch(batch)

	require.Equal(t, AnnouncementEmailBatchStatusCompleted, repo.status)
	require.Equal(t, 1, repo.processed)
	require.Equal(t, 1, repo.skipped)
	require.Zero(t, repo.failed)
	require.Equal(t, 1, repo.snapshot.LocalSkipped)
	require.Len(t, repo.snapshot.Batches, 1)
	require.Equal(t, "batch-complete", repo.snapshot.Batches[0].BatchID)
	require.GreaterOrEqual(t, repo.saveCalls, 2, "the frozen provider plan must be persisted before submission")
	require.Equal(t, int32(1), atomic.LoadInt32(&submitCount))

	batch.ProviderBatches = repo.snapshot.Batches
	batch.ProviderLocalSkippedCount = repo.snapshot.LocalSkipped
	queue.processKGAnnouncementBatch(batch)
	require.Equal(t, 1, repo.processed)
	require.Equal(t, 1, repo.skipped)
	require.Equal(t, int32(1), atomic.LoadInt32(&submitCount))
}

func TestProcessKGAnnouncementBatchDoesNotResubmitUnknownResult(t *testing.T) {
	settings := newNotificationEmailMemorySettingRepo()
	settings.values[SettingKeySiteName] = "SuperAI"
	emailSvc := NewEmailService(settings, nil)
	NewNotificationEmailService(settings, emailSvc)

	var submitCount int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			atomic.AddInt32(&submitCount, 1)
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"batchId":"batch-unknown","status":"submitted","provider":"ses","total":1}`))
		case http.MethodGet:
			_, _ = w.Write([]byte(`{"batchId":"batch-unknown","total":1,"provider":"ses","channel":"announcement","status":"completed_with_unknown","counts":{"unknown":1}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewEmailKGClient(EmailKGConfig{BaseURL: server.URL, APIKey: "ekapp_test", From: "sender@example.com", RequestTimeout: 5 * time.Second})
	require.NoError(t, err)
	repo := &kgBatchRepoStub{}
	queue := &EmailQueueService{emailService: emailSvc, announcementBatchRepo: repo, kgClient: client, kgConfig: EmailKGConfig{BaseURL: server.URL, APIKey: "ekapp_test", From: "sender@example.com", RequestTimeout: 5 * time.Second, PollInterval: 30 * time.Second}}
	batch := &AnnouncementEmailBatch{
		ID:               11,
		AnnouncementID:   21,
		CampaignID:       "campaign-unknown",
		Title:            "New offer",
		Content:          "Offer details",
		Recipients:       []string{"user@example.com"},
		DeliveryProvider: AnnouncementEmailDeliveryProviderKG,
		TotalCount:       1,
	}
	queue.processKGAnnouncementBatch(batch)
	require.Equal(t, AnnouncementEmailBatchStatusFailed, repo.status)
	require.Equal(t, 1, repo.failed)
	require.Contains(t, repo.lastError, "unknown")

	batch.ProviderBatches = repo.snapshot.Batches
	queue.processKGAnnouncementBatch(batch)
	require.Equal(t, int32(1), atomic.LoadInt32(&submitCount))
}

func TestPrepareAnnouncementEmailDeliveryEnforcesConfiguredDailyLimit(t *testing.T) {
	repo := &kgBatchRepoStub{providerUsed: 295}
	queue := &EmailQueueService{
		announcementBatchRepo: repo,
		kgClient:              &EmailKGClient{},
		kgConfig: EmailKGConfig{
			BaseURL:             "https://kg.example.com",
			APIKey:              "ekapp_test",
			From:                "sender@example.com",
			DailyRecipientLimit: 300,
		},
	}
	_, err := queue.PrepareAnnouncementEmailDelivery(context.Background(), 6)
	require.ErrorIs(t, err, ErrAnnouncementEmailDailyLimit)

	provider, err := queue.PrepareAnnouncementEmailDelivery(context.Background(), 5)
	require.NoError(t, err)
	require.Equal(t, AnnouncementEmailDeliveryProviderKG, provider)
}

func TestEmailKGAPIErrorClassification(t *testing.T) {
	err := &EmailKGAPIError{StatusCode: http.StatusTooManyRequests, Message: "Daily recipient quota exceeded (UTC)"}
	require.True(t, err.Retryable())
	require.True(t, err.QuotaExceeded())
	require.False(t, (&EmailKGAPIError{StatusCode: http.StatusBadRequest}).Retryable())
	require.True(t, strings.Contains(err.Error(), fmt.Sprint(http.StatusTooManyRequests)))
}

func TestEmailDeliverySettingsOverrideConfigAndHideAPIKey(t *testing.T) {
	settings := newNotificationEmailMemorySettingRepo()
	settings.values[SettingKeyEmailDeliveryProvider] = "kg"
	settings.values[SettingKeyEmailKGBaseURL] = "https://kg.example.com"
	settings.values[SettingKeyEmailKGAPIKey] = "ekapp_from_settings"
	settings.values[SettingKeyEmailKGFrom] = "sender@example.com"
	settings.values[SettingKeyEmailKGFromName] = "Settings Sender"
	settings.values[SettingKeyEmailKGRequestTimeoutSeconds] = "45"
	settings.values[SettingKeyEmailKGPollIntervalSeconds] = "60"
	settings.values[SettingKeyEmailKGDailyRecipientLimit] = "300"
	emailSvc := NewEmailService(settings, nil)
	queue := &EmailQueueService{emailService: emailSvc, kgConfig: EmailKGConfig{BaseURL: "https://fallback.example.com", APIKey: "ekapp_fallback", From: "fallback@example.com"}}

	provider, err := queue.resolveEmailDeliveryProvider(context.Background())
	require.NoError(t, err)
	require.Equal(t, AnnouncementEmailDeliveryProviderKG, provider)

	client, cfg, err := queue.resolveKGClient(context.Background())
	require.NoError(t, err)
	require.Equal(t, "https://kg.example.com", client.baseURL)
	require.Equal(t, "ekapp_from_settings", client.apiKey)
	require.Equal(t, "sender@example.com", client.from)
	require.Equal(t, "Settings Sender", client.fromName)
	require.Equal(t, 45*time.Second, cfg.RequestTimeout)
	require.Equal(t, 60*time.Second, cfg.PollInterval)
	require.Equal(t, 300, cfg.DailyRecipientLimit)
}

func TestFailKGAnnouncementBatchKeepsCountsWithinTotal(t *testing.T) {
	repo := &kgBatchRepoStub{}
	queue := &EmailQueueService{announcementBatchRepo: repo}
	batch := &AnnouncementEmailBatch{
		ID:                        30,
		TotalCount:                4,
		ProviderLocalSkippedCount: 1,
		ProviderBatches: []AnnouncementEmailProviderBatch{
			{
				BatchID:    "batch-partial",
				Status:     "completed",
				Recipients: make([]AnnouncementEmailProviderRecipient, 2),
				Counts:     AnnouncementEmailProviderCounts{Delivered: 1, Failed: 1},
			},
		},
	}
	queue.failKGAnnouncementBatch(context.Background(), batch, "configuration changed")

	require.Equal(t, AnnouncementEmailBatchStatusFailed, repo.status)
	require.Equal(t, 1, repo.processed)
	require.Equal(t, 1, repo.skipped)
	require.Equal(t, 2, repo.failed)
	require.LessOrEqual(t, repo.processed+repo.skipped+repo.failed, batch.TotalCount)
}

func TestProcessKGAnnouncementBatchSchedulesQuotaRetryForNextUTCDay(t *testing.T) {
	settings := newNotificationEmailMemorySettingRepo()
	emailSvc := NewEmailService(settings, nil)
	NewNotificationEmailService(settings, emailSvc)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":"Daily recipient quota exceeded (UTC)"}`))
	}))
	defer server.Close()

	client, err := NewEmailKGClient(EmailKGConfig{BaseURL: server.URL, APIKey: "ekapp_test", From: "sender@example.com", RequestTimeout: 5 * time.Second})
	require.NoError(t, err)
	repo := &kgBatchRepoStub{}
	queue := &EmailQueueService{
		emailService:          emailSvc,
		announcementBatchRepo: repo,
		kgClient:              client,
		kgConfig:              EmailKGConfig{BaseURL: server.URL, APIKey: "ekapp_test", From: "sender@example.com", RequestTimeout: 5 * time.Second, PollInterval: 30 * time.Second},
	}
	batch := &AnnouncementEmailBatch{
		ID:               31,
		AnnouncementID:   41,
		CampaignID:       "campaign-quota",
		Title:            "Quota",
		Content:          "Quota retry",
		Recipients:       []string{"quota@example.com"},
		DeliveryProvider: AnnouncementEmailDeliveryProviderKG,
		TotalCount:       1,
	}
	queue.processKGAnnouncementBatch(batch)

	require.Equal(t, AnnouncementEmailBatchStatusSubmitted, repo.status)
	require.Zero(t, repo.failed)
	require.Len(t, repo.snapshot.Batches, 1)
	require.False(t, repo.snapshot.Batches[0].Fatal)
	require.Zero(t, repo.snapshot.Batches[0].SubmitAttempts)
	require.NotNil(t, repo.snapshot.Batches[0].NextAttemptAt)
	now := time.Now().UTC()
	nextUTCDay := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 1, 0, 0, time.UTC)
	require.False(t, repo.snapshot.Batches[0].NextAttemptAt.Before(nextUTCDay.Add(-time.Second)))
}

func TestProcessKGAnnouncementBatchClassifiesSubmit400AsExplicitFailure(t *testing.T) {
	settings := newNotificationEmailMemorySettingRepo()
	emailSvc := NewEmailService(settings, nil)
	NewNotificationEmailService(settings, emailSvc)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"Invalid sender"}`))
	}))
	defer server.Close()

	client, err := NewEmailKGClient(EmailKGConfig{BaseURL: server.URL, APIKey: "ekapp_test", From: "sender@example.com", RequestTimeout: 5 * time.Second})
	require.NoError(t, err)
	repo := &kgBatchRepoStub{}
	queue := &EmailQueueService{
		emailService:          emailSvc,
		announcementBatchRepo: repo,
		kgClient:              client,
		kgConfig:              EmailKGConfig{BaseURL: server.URL, APIKey: "ekapp_test", From: "sender@example.com", RequestTimeout: 5 * time.Second, PollInterval: 30 * time.Second},
	}
	batch := &AnnouncementEmailBatch{
		ID:               32,
		AnnouncementID:   42,
		CampaignID:       "campaign-invalid-sender",
		Title:            "Invalid",
		Content:          "Invalid sender",
		Recipients:       []string{"user@example.com"},
		DeliveryProvider: AnnouncementEmailDeliveryProviderKG,
		TotalCount:       1,
	}
	queue.processKGAnnouncementBatch(batch)

	require.Equal(t, AnnouncementEmailBatchStatusFailed, repo.status)
	require.Equal(t, "completed_with_failures", repo.snapshot.Status)
	require.Equal(t, 1, repo.failed)
	require.Contains(t, repo.lastError, "HTTP 400")
	require.NotContains(t, repo.lastError, "unknown")
}

func TestSubmitKGProviderBatchUsesFrozenSender(t *testing.T) {
	var submitted EmailKGBatchRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, json.NewDecoder(r.Body).Decode(&submitted))
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"batchId":"batch-sender","status":"submitted","provider":"ses","total":1}`))
	}))
	defer server.Close()

	client, err := NewEmailKGClient(EmailKGConfig{BaseURL: server.URL, APIKey: "ekapp_test", From: "current@example.com", FromName: "Current"})
	require.NoError(t, err)
	queue := &EmailQueueService{}
	_, err = queue.submitKGProviderBatch(context.Background(), client, &AnnouncementEmailProviderBatch{
		IdempotencyKey: "campaign-frozen-sender",
		From:           "frozen@example.com",
		FromName:       "Frozen",
		Subject:        "Subject",
		Text:           "Text",
		HTML:           "<p>Text</p>",
		Recipients:     []AnnouncementEmailProviderRecipient{{Email: "user@example.com"}},
	})
	require.NoError(t, err)
	require.Equal(t, "frozen@example.com", submitted.From)
	require.Equal(t, "Frozen", submitted.FromName)
}
