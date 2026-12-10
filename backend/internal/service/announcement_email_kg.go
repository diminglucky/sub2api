package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
)

const emailKGMaxSubmitAttempts = 5
const emailKGMaxPollFailures = 8

func (s *EmailQueueService) PrepareAnnouncementEmailDelivery(ctx context.Context, recipientCount int) (string, error) {
	if s == nil {
		return "", ErrEmailNotConfigured
	}
	provider, err := s.resolveEmailDeliveryProvider(ctx)
	if err != nil {
		return "", err
	}
	if provider == AnnouncementEmailDeliveryProviderSMTP {
		if _, err := s.GetSMTPConfig(ctx); err != nil {
			return "", err
		}
		return AnnouncementEmailDeliveryProviderSMTP, nil
	}
	if s.announcementBatchRepo == nil {
		return "", fmt.Errorf("announcement email batch repository is not configured")
	}
	_, kgConfig, err := s.resolveKGClient(ctx)
	if err != nil {
		return "", err
	}
	limit := kgConfig.DailyRecipientLimit
	if limit > 0 {
		now := time.Now().UTC()
		dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		used, err := s.announcementBatchRepo.SumProviderRecipientsSince(ctx, AnnouncementEmailDeliveryProviderKG, dayStart)
		if err != nil {
			return "", fmt.Errorf("check KG daily recipient quota: %w", err)
		}
		if recipientCount > limit-used {
			return "", ErrAnnouncementEmailDailyLimit
		}
	}
	return AnnouncementEmailDeliveryProviderKG, nil
}

func (s *EmailQueueService) AnnouncementEmailDailyRecipientLimit(ctx context.Context) int {
	if s == nil {
		return 0
	}
	_, cfg, err := s.resolveKGClient(ctx)
	if err != nil {
		return 0
	}
	return cfg.DailyRecipientLimit
}

func (s *EmailQueueService) resolveEmailDeliveryProvider(ctx context.Context) (string, error) {
	provider := AnnouncementEmailDeliveryProviderSMTP
	if s != nil && s.kgClient != nil {
		provider = AnnouncementEmailDeliveryProviderKG
	}
	settings, err := s.readEmailDeliverySettings(ctx)
	if err != nil {
		return "", err
	}
	if raw, ok := settings[SettingKeyEmailDeliveryProvider]; ok && strings.TrimSpace(raw) != "" {
		provider = strings.ToLower(strings.TrimSpace(raw))
	}
	if provider != AnnouncementEmailDeliveryProviderSMTP && provider != AnnouncementEmailDeliveryProviderKG {
		return "", fmt.Errorf("email_delivery_provider must be smtp or kg")
	}
	return provider, nil
}

func (s *EmailQueueService) resolveKGClient(ctx context.Context) (*EmailKGClient, EmailKGConfig, error) {
	cfg := EmailKGConfig{}
	if s != nil {
		cfg = s.kgConfig
	}
	settings, err := s.readEmailDeliverySettings(ctx)
	if err != nil {
		return nil, cfg, err
	}
	if raw, ok := settings[SettingKeyEmailKGBaseURL]; ok && strings.TrimSpace(raw) != "" {
		cfg.BaseURL = strings.TrimSpace(raw)
	}
	if raw, ok := settings[SettingKeyEmailKGAPIKey]; ok && strings.TrimSpace(raw) != "" {
		decrypted, decryptErr := decryptSettingSecret(s.secretEncryptor, raw)
		if decryptErr != nil {
			return nil, cfg, fmt.Errorf("decrypt KG API key: %w", decryptErr)
		}
		cfg.APIKey = decrypted
	}
	if raw, ok := settings[SettingKeyEmailKGFrom]; ok && strings.TrimSpace(raw) != "" {
		cfg.From = strings.TrimSpace(raw)
	}
	if raw, ok := settings[SettingKeyEmailKGFromName]; ok && strings.TrimSpace(raw) != "" {
		cfg.FromName = strings.TrimSpace(raw)
	}
	if raw, ok := settings[SettingKeyEmailKGRequestTimeoutSeconds]; ok {
		if seconds, parseErr := strconv.Atoi(strings.TrimSpace(raw)); parseErr == nil && seconds > 0 {
			cfg.RequestTimeout = time.Duration(seconds) * time.Second
		}
	}
	if raw, ok := settings[SettingKeyEmailKGPollIntervalSeconds]; ok {
		if seconds, parseErr := strconv.Atoi(strings.TrimSpace(raw)); parseErr == nil && seconds > 0 {
			cfg.PollInterval = time.Duration(seconds) * time.Second
		}
	}
	if raw, ok := settings[SettingKeyEmailKGDailyRecipientLimit]; ok {
		if limit, parseErr := strconv.Atoi(strings.TrimSpace(raw)); parseErr == nil && limit >= 0 {
			cfg.DailyRecipientLimit = limit
		}
	}
	client, err := NewEmailKGClient(cfg)
	if err != nil {
		return nil, cfg, err
	}
	client.SetRequestGate(s.reserveKGRequestSlotFor(client.baseURL))
	return client, cfg, nil
}

func (s *EmailQueueService) readEmailDeliverySettings(ctx context.Context) (map[string]string, error) {
	if s == nil || s.emailService == nil || s.emailService.settingRepo == nil {
		return map[string]string{}, nil
	}
	keys := []string{
		SettingKeyEmailDeliveryProvider,
		SettingKeyEmailKGBaseURL,
		SettingKeyEmailKGAPIKey,
		SettingKeyEmailKGFrom,
		SettingKeyEmailKGFromName,
		SettingKeyEmailKGRequestTimeoutSeconds,
		SettingKeyEmailKGPollIntervalSeconds,
		SettingKeyEmailKGDailyRecipientLimit,
	}
	return s.emailService.settingRepo.GetMultiple(ctx, keys)
}

func (s *EmailQueueService) reserveKGRequestSlotFor(baseURL string) func(context.Context) error {
	return func(ctx context.Context) error {
		if s == nil || s.announcementBatchRepo == nil {
			return nil
		}
		digest := sha256.Sum256([]byte(strings.TrimRight(strings.TrimSpace(baseURL), "/")))
		key := "email_kg:" + hex.EncodeToString(digest[:8])
		delay, err := s.announcementBatchRepo.ReserveProviderRequestSlot(ctx, key, emailKGRequestInterval)
		if err != nil {
			return err
		}
		if delay <= 0 {
			return nil
		}
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (s *EmailQueueService) processKGAnnouncementBatch(batch *AnnouncementEmailBatch) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	if s == nil || s.announcementBatchRepo == nil {
		s.failKGAnnouncementBatch(ctx, batch, "KG email delivery is not configured")
		return
	}
	if s.emailService == nil {
		s.failKGAnnouncementBatch(ctx, batch, "email service is not configured")
		return
	}
	kgClient, _, err := s.resolveKGClient(ctx)
	if err != nil {
		s.failKGAnnouncementBatch(ctx, batch, sanitizeAnnouncementEmailError(err))
		return
	}
	notifier := s.emailService.notificationEmailService
	if notifier == nil {
		s.failKGAnnouncementBatch(ctx, batch, "notification email service is not configured")
		return
	}

	localSkipped := batch.ProviderLocalSkippedCount
	if len(batch.ProviderBatches) == 0 {
		prepared, skipped, err := s.prepareKGProviderBatches(ctx, notifier, kgClient, batch)
		if err != nil {
			s.saveKGRetryState(ctx, batch, batch.ProviderStatus, batch.ProviderBatches, 0, localSkipped, 0, err)
			return
		}
		batch.ProviderBatches = prepared
		localSkipped = skipped
		batch.ProviderLocalSkippedCount = skipped
		if len(prepared) == 0 {
			now := time.Now().UTC()
			snapshot := AnnouncementEmailProviderSnapshot{Status: "completed", Batches: prepared, LocalSkipped: skipped, LastPolledAt: &now}
			if err := s.announcementBatchRepo.SaveProviderState(ctx, batch.ID, AnnouncementEmailBatchStatusCompleted, snapshot, 0, skipped, 0, "", now); err != nil {
				logKGStateSaveFailure(batch.ID, err)
			}
			return
		}
		now := time.Now().UTC()
		snapshot := AnnouncementEmailProviderSnapshot{Status: "planned", Batches: prepared, LocalSkipped: skipped, LastPolledAt: &now}
		if err := s.announcementBatchRepo.SaveProviderState(ctx, batch.ID, AnnouncementEmailBatchStatusSubmitted, snapshot, 0, skipped, 0, "", now.Add(emailKGRequestInterval)); err != nil {
			logKGStateSaveFailure(batch.ID, err)
			return
		}
	}

	var firstRetryError error
	for i := range batch.ProviderBatches {
		providerBatch := &batch.ProviderBatches[i]
		now := time.Now().UTC()
		if providerBatch.NextAttemptAt != nil && providerBatch.NextAttemptAt.After(now) {
			continue
		}
		if providerBatch.BatchID != "" || providerBatch.Fatal || providerBatch.SubmitAttempts >= emailKGMaxSubmitAttempts {
			continue
		}
		response, err := s.submitKGProviderBatch(ctx, kgClient, providerBatch)
		providerBatch.SubmitAttempts++
		if err != nil {
			providerBatch.LastError = sanitizeAnnouncementEmailError(err)
			if firstRetryError == nil {
				firstRetryError = err
			}
			var apiErr *EmailKGAPIError
			errors.As(err, &apiErr)
			if apiErr != nil && apiErr.QuotaExceeded() {
				if providerBatch.SubmitAttempts > 0 {
					providerBatch.SubmitAttempts--
				}
				nextAttemptAt := nextKGQuotaRetryAt(time.Now().UTC(), apiErr.RetryAfter)
				providerBatch.NextAttemptAt = &nextAttemptAt
				providerBatch.Fatal = false
				break
			}
			if apiErr != nil && !apiErr.Retryable() {
				providerBatch.Fatal = true
			}
			if providerBatch.SubmitAttempts >= emailKGMaxSubmitAttempts {
				providerBatch.Fatal = true
			}
			retryAfter := 15 * time.Second
			if apiErr != nil && apiErr.RetryAfter > 0 {
				retryAfter = apiErr.RetryAfter
			}
			nextAttemptAt := time.Now().UTC().Add(emailKGRetryDelay(providerBatch.SubmitAttempts, retryAfter))
			providerBatch.NextAttemptAt = &nextAttemptAt
			continue
		}
		now = time.Now().UTC()
		providerBatch.BatchID = response.BatchID
		providerBatch.Provider = response.Provider
		providerBatch.Status = response.Status
		providerBatch.SubmittedAt = &now
		providerBatch.LastError = ""
		providerBatch.Fatal = false
		providerBatch.NextAttemptAt = nil
	}

	for i := range batch.ProviderBatches {
		providerBatch := &batch.ProviderBatches[i]
		now := time.Now().UTC()
		if providerBatch.NextAttemptAt != nil && providerBatch.NextAttemptAt.After(now) {
			continue
		}
		if providerBatch.BatchID == "" || providerBatch.Fatal || emailKGStatusTerminal(providerBatch.Status) {
			continue
		}
		status, err := s.pollKGProviderBatch(ctx, kgClient, providerBatch)
		providerBatch.LastPolledAt = &now
		if err != nil {
			providerBatch.PollFailures++
			providerBatch.LastError = sanitizeAnnouncementEmailError(err)
			if firstRetryError == nil {
				firstRetryError = err
			}
			var apiErr *EmailKGAPIError
			if errors.As(err, &apiErr) && !apiErr.Retryable() {
				providerBatch.Fatal = true
			}
			if providerBatch.PollFailures >= emailKGMaxPollFailures {
				providerBatch.Fatal = true
			}
			retryAfter := 30 * time.Second
			if apiErr != nil && apiErr.RetryAfter > 0 {
				retryAfter = apiErr.RetryAfter
			}
			nextAttemptAt := time.Now().UTC().Add(emailKGRetryDelay(providerBatch.PollFailures, retryAfter))
			providerBatch.NextAttemptAt = &nextAttemptAt
			continue
		}
		providerBatch.PollFailures = 0
		providerBatch.Status = status.Status
		providerBatch.Provider = status.Provider
		providerBatch.Counts = status.Counts
		providerBatch.LastError = ""
		providerBatch.NextAttemptAt = nil
	}

	processed, skipped, failed, providerStatus, terminal := aggregateKGProviderBatches(batch.ProviderBatches, localSkipped)
	now := time.Now().UTC()
	snapshot := AnnouncementEmailProviderSnapshot{Status: providerStatus, Batches: batch.ProviderBatches, LocalSkipped: localSkipped, LastPolledAt: &now}
	if terminal {
		status := AnnouncementEmailBatchStatusCompleted
		lastError := ""
		providerError := ""
		if firstRetryError != nil {
			providerError = sanitizeAnnouncementEmailError(firstRetryError)
		}
		switch providerStatus {
		case "completed_with_unknown":
			status = AnnouncementEmailBatchStatusFailed
			lastError = "KG completed with unknown delivery status; automatic resubmission is disabled"
		case "completed_with_failures":
			status = AnnouncementEmailBatchStatusFailed
			lastError = fmt.Sprintf("%d announcement email recipients failed at the provider", failed)
		}
		if providerError != "" && lastError != "" {
			lastError += ": " + providerError
		}
		if err := s.announcementBatchRepo.SaveProviderState(ctx, batch.ID, status, snapshot, processed, skipped, failed, lastError, now); err != nil {
			logKGStateSaveFailure(batch.ID, err)
		}
		return
	}

	lastError := ""
	if firstRetryError != nil {
		lastError = sanitizeAnnouncementEmailError(firstRetryError)
	}
	nextAttemptAt := nextKGProviderWorkTime(batch.ProviderBatches, now, s.kgPollInterval())
	if err := s.announcementBatchRepo.SaveProviderState(ctx, batch.ID, AnnouncementEmailBatchStatusSubmitted, snapshot, processed, skipped, failed, lastError, nextAttemptAt); err != nil {
		logKGStateSaveFailure(batch.ID, err)
	}
}

func (s *EmailQueueService) prepareKGProviderBatches(ctx context.Context, notifier *NotificationEmailService, kgClient *EmailKGClient, batch *AnnouncementEmailBatch) ([]AnnouncementEmailProviderBatch, int, error) {
	type localeGroup struct {
		locale     string
		recipients []AnnouncementEmailProviderRecipient
	}
	groups := make(map[string]*localeGroup)
	skipped := 0
	for _, rawRecipient := range batch.Recipients {
		recipient := strings.TrimSpace(rawRecipient)
		eligible, err := notifier.AnnouncementRecipientEligible(ctx, recipient)
		if err != nil {
			return nil, skipped, err
		}
		if !eligible {
			skipped++
			continue
		}
		variables, err := notifier.AnnouncementRecipientVariables(ctx, recipient)
		if err != nil {
			return nil, skipped, err
		}
		locale := notifier.ResolveRecipientLocale(ctx, 0, recipient)
		group := groups[locale]
		if group == nil {
			group = &localeGroup{locale: locale}
			groups[locale] = group
		}
		group.recipients = append(group.recipients, AnnouncementEmailProviderRecipient{Email: recipient, Variables: variables})
	}

	locales := make([]string, 0, len(groups))
	for locale := range groups {
		locales = append(locales, locale)
	}
	sort.Strings(locales)
	result := make([]AnnouncementEmailProviderBatch, 0, len(locales))
	for _, locale := range locales {
		group := groups[locale]
		rendered, err := notifier.PrepareAnnouncementBatchTemplate(ctx, batch.Title, batch.Content, locale)
		if err != nil {
			return nil, skipped, err
		}
		result = append(result, AnnouncementEmailProviderBatch{
			Locale:         locale,
			IdempotencyKey: batch.CampaignID + "-" + shortEmailKGHash(locale),
			From:           kgClient.From(),
			FromName:       kgClient.FromName(),
			Subject:        rendered.Subject,
			Text:           rendered.Text,
			HTML:           rendered.HTML,
			Recipients:     group.recipients,
		})
	}
	return result, skipped, nil
}

func (s *EmailQueueService) submitKGProviderBatch(ctx context.Context, client *EmailKGClient, batch *AnnouncementEmailProviderBatch) (*EmailKGBatchSubmitResponse, error) {
	recipients := make([]EmailKGRecipient, 0, len(batch.Recipients))
	for _, recipient := range batch.Recipients {
		recipients = append(recipients, EmailKGRecipient{Email: recipient.Email, Variables: recipient.Variables})
	}
	return client.Submit(ctx, batch.IdempotencyKey, EmailKGBatchRequest{
		From:       batch.From,
		FromName:   batch.FromName,
		Subject:    batch.Subject,
		Text:       batch.Text,
		HTML:       batch.HTML,
		Recipients: recipients,
	})
}

func (s *EmailQueueService) pollKGProviderBatch(ctx context.Context, client *EmailKGClient, batch *AnnouncementEmailProviderBatch) (*EmailKGBatchStatusResponse, error) {
	return client.Get(ctx, batch.BatchID)
}

func (s *EmailQueueService) failKGAnnouncementBatch(ctx context.Context, batch *AnnouncementEmailBatch, message string) {
	processed, skipped, failed, _, _ := aggregateKGProviderBatches(batch.ProviderBatches, batch.ProviderLocalSkippedCount)
	if len(batch.ProviderBatches) == 0 {
		skipped = batch.ProviderLocalSkippedCount
	}
	accounted := processed + skipped + failed
	if remaining := batch.TotalCount - accounted; remaining > 0 {
		failed += remaining
	}
	if accounted = processed + skipped + failed; accounted > batch.TotalCount {
		failed = max(0, batch.TotalCount-processed-skipped)
	}
	now := time.Now().UTC()
	snapshot := AnnouncementEmailProviderSnapshot{Status: "failed", Batches: batch.ProviderBatches, LocalSkipped: batch.ProviderLocalSkippedCount, LastPolledAt: &now}
	if batch.ID > 0 && s != nil && s.announcementBatchRepo != nil {
		if err := s.announcementBatchRepo.SaveProviderState(ctx, batch.ID, AnnouncementEmailBatchStatusFailed, snapshot, processed, skipped, failed, message, now); err != nil {
			logKGStateSaveFailure(batch.ID, err)
		}
	}
}

func (s *EmailQueueService) saveKGRetryState(ctx context.Context, batch *AnnouncementEmailBatch, providerStatus string, providerBatches []AnnouncementEmailProviderBatch, processed, skipped, failed int, err error) {
	lastError := sanitizeAnnouncementEmailError(err)
	now := time.Now().UTC()
	nextAttemptAt := now.Add(announcementEmailRetryDelay(batch.AttemptCount))
	snapshot := AnnouncementEmailProviderSnapshot{Status: providerStatus, Batches: providerBatches, LocalSkipped: skipped, LastPolledAt: &now}
	if saveErr := s.announcementBatchRepo.SaveProviderState(ctx, batch.ID, AnnouncementEmailBatchStatusRetrying, snapshot, processed, skipped, failed, lastError, nextAttemptAt); saveErr != nil {
		logKGStateSaveFailure(batch.ID, saveErr)
	}
}

func nextKGQuotaRetryAt(now time.Time, retryAfter time.Duration) time.Time {
	now = now.UTC()
	next := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 1, 0, 0, time.UTC)
	if retryAfter > 0 {
		candidate := now.Add(retryAfter)
		if candidate.After(next) {
			next = candidate
		}
	}
	return next
}

func emailKGRetryDelay(attempt int, base time.Duration) time.Duration {
	if base <= 0 {
		base = 30 * time.Second
	}
	if attempt < 1 {
		attempt = 1
	}
	factor := 1 << min(attempt-1, 5)
	delay := time.Duration(factor) * base
	if delay > 30*time.Minute {
		return 30 * time.Minute
	}
	return delay
}

func nextKGProviderWorkTime(batches []AnnouncementEmailProviderBatch, now time.Time, pollInterval time.Duration) time.Time {
	if pollInterval <= 0 {
		pollInterval = 30 * time.Second
	}
	var next time.Time
	for i := range batches {
		batch := &batches[i]
		if batch.Fatal || emailKGStatusTerminal(batch.Status) {
			continue
		}
		candidate := now
		if batch.NextAttemptAt != nil {
			candidate = *batch.NextAttemptAt
		} else if batch.BatchID != "" {
			candidate = now.Add(pollInterval)
		}
		if next.IsZero() || candidate.Before(next) {
			next = candidate
		}
	}
	if next.IsZero() {
		next = now.Add(pollInterval)
	}
	if next.Before(now) {
		next = now
	}
	return next
}

func (s *EmailQueueService) kgPollInterval() time.Duration {
	if s != nil && s.kgConfig.PollInterval > 0 {
		return s.kgConfig.PollInterval
	}
	return 30 * time.Second
}

func aggregateKGProviderBatches(batches []AnnouncementEmailProviderBatch, localSkipped int) (processed, skipped, failed int, providerStatus string, terminal bool) {
	terminal = true
	hadUnknown := false
	hadFailures := false
	for i := range batches {
		batch := &batches[i]
		expected := len(batch.Recipients)
		counts := batch.Counts
		success := counts.Accepted + counts.Delivered + counts.Delayed + counts.Simulated
		groupFailed := counts.Bounced + counts.Complained + counts.Rejected + counts.Failed + counts.Unknown
		processed += success
		failed += groupFailed
		skipped += counts.Suppressed
		if counts.Unknown > 0 {
			hadUnknown = true
		}

		groupTerminal := batch.Fatal || batch.SubmitAttempts >= emailKGMaxSubmitAttempts || (batch.BatchID != "" && emailKGStatusTerminal(batch.Status))
		if !groupTerminal {
			terminal = false
			continue
		}
		if batch.BatchID == "" {
			failed += expected
			continue
		}
		assigned := counts.Pending + counts.Processing + counts.Queued + success + groupFailed + counts.Suppressed
		if assigned < expected {
			missing := expected - assigned
			failed += missing
			hadUnknown = true
		}
	}
	skipped += localSkipped
	if failed > 0 {
		hadFailures = true
	}
	if !terminal {
		return processed, skipped, failed, "processing", false
	}
	switch {
	case hadUnknown:
		return processed, skipped, failed, "completed_with_unknown", true
	case hadFailures:
		return processed, skipped, failed, "completed_with_failures", true
	case skipped > localSkipped:
		return processed, skipped, failed, "completed_with_skips", true
	default:
		return processed, skipped, failed, "completed", true
	}
}

func emailKGStatusTerminal(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "", "submitted", "pending", "processing", "queued":
		return false
	default:
		return true
	}
}

func shortEmailKGHash(value string) string {
	digest := sha256.Sum256([]byte(strings.TrimSpace(value)))
	return hex.EncodeToString(digest[:6])
}

func logKGStateSaveFailure(batchID int64, err error) {
	logger.LegacyPrintf("service.email_queue", "[EmailQueue] Failed to save KG announcement email state for batch %d: %v", batchID, err)
}
