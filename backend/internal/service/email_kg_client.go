package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	emailKGMaxResponseBytes = 2 << 20
	emailKGRequestInterval  = 2 * time.Second
)

type EmailKGConfig struct {
	BaseURL             string
	APIKey              string
	From                string
	FromName            string
	RequestTimeout      time.Duration
	PollInterval        time.Duration
	DailyRecipientLimit int
}

type EmailKGClient struct {
	baseURL     string
	apiKey      string
	from        string
	fromName    string
	httpClient  *http.Client
	requestGate func(context.Context) error
}

type EmailKGRecipient struct {
	Email     string            `json:"email"`
	Variables map[string]string `json:"variables,omitempty"`
}

type EmailKGBatchRequest struct {
	Channel    string             `json:"channel"`
	From       string             `json:"from"`
	FromName   string             `json:"fromName,omitempty"`
	Subject    string             `json:"subject"`
	Text       string             `json:"text"`
	HTML       string             `json:"html"`
	Source     string             `json:"source"`
	Recipients []EmailKGRecipient `json:"recipients"`
}

type EmailKGBatchSubmitResponse struct {
	BatchID  string `json:"batchId"`
	Status   string `json:"status"`
	Provider string `json:"provider"`
	Total    int    `json:"total"`
	Replayed bool   `json:"replayed"`
}

type EmailKGBatchStatusResponse struct {
	BatchID  string                          `json:"batchId"`
	Total    int                             `json:"total"`
	Provider string                          `json:"provider"`
	Channel  string                          `json:"channel"`
	Status   string                          `json:"status"`
	Counts   AnnouncementEmailProviderCounts `json:"counts"`
}

type EmailKGAPIError struct {
	StatusCode int
	Message    string
	RetryAfter time.Duration
}

func (e *EmailKGAPIError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message == "" {
		return fmt.Sprintf("KG API returned HTTP %d", e.StatusCode)
	}
	return fmt.Sprintf("KG API returned HTTP %d: %s", e.StatusCode, e.Message)
}

func (e *EmailKGAPIError) Retryable() bool {
	if e == nil {
		return false
	}
	return e.StatusCode == http.StatusRequestTimeout ||
		e.StatusCode == http.StatusTooEarly ||
		e.StatusCode == http.StatusTooManyRequests ||
		e.StatusCode >= 500
}

func (e *EmailKGAPIError) QuotaExceeded() bool {
	if e == nil || e.StatusCode != http.StatusTooManyRequests {
		return false
	}
	message := strings.ToLower(e.Message)
	return strings.Contains(message, "quota") || strings.Contains(message, "daily recipient")
}

func NewEmailKGClient(cfg EmailKGConfig) (*EmailKGClient, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return nil, fmt.Errorf("invalid KG base URL")
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, fmt.Errorf("KG base URL must not contain credentials, a query, or a fragment")
	}
	if parsed.Scheme == "http" && parsed.Hostname() != "localhost" && parsed.Hostname() != "127.0.0.1" && parsed.Hostname() != "::1" {
		return nil, fmt.Errorf("KG base URL must use HTTPS outside localhost")
	}
	apiKey := strings.TrimSpace(cfg.APIKey)
	if !strings.HasPrefix(apiKey, "ekapp_") {
		return nil, fmt.Errorf("KG API key must begin with ekapp_")
	}
	from := strings.TrimSpace(cfg.From)
	if from == "" {
		return nil, fmt.Errorf("KG from address is required")
	}
	timeout := cfg.RequestTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &EmailKGClient{
		baseURL:  baseURL,
		apiKey:   apiKey,
		from:     from,
		fromName: strings.TrimSpace(cfg.FromName),
		httpClient: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func (c *EmailKGClient) SetRequestGate(gate func(context.Context) error) {
	if c != nil {
		c.requestGate = gate
	}
}

func (c *EmailKGClient) From() string {
	if c == nil {
		return ""
	}
	return c.from
}

func (c *EmailKGClient) FromName() string {
	if c == nil {
		return ""
	}
	return c.fromName
}

func (c *EmailKGClient) Submit(ctx context.Context, idempotencyKey string, input EmailKGBatchRequest) (*EmailKGBatchSubmitResponse, error) {
	if c == nil {
		return nil, errors.New("KG client is not configured")
	}
	input.Channel = "announcement"
	if strings.TrimSpace(input.From) == "" {
		input.From = c.from
	}
	if strings.TrimSpace(input.FromName) == "" {
		input.FromName = c.fromName
	}
	input.Source = "sub2api"
	var response EmailKGBatchSubmitResponse
	if err := c.doJSON(ctx, http.MethodPost, c.batchEndpoint(""), idempotencyKey, input, &response); err != nil {
		return nil, err
	}
	if strings.TrimSpace(response.BatchID) == "" {
		return nil, errors.New("KG submit response did not include a batch ID")
	}
	return &response, nil
}

func (c *EmailKGClient) Get(ctx context.Context, batchID string) (*EmailKGBatchStatusResponse, error) {
	if c == nil {
		return nil, errors.New("KG client is not configured")
	}
	batchID = strings.TrimSpace(batchID)
	if batchID == "" {
		return nil, errors.New("KG batch ID is empty")
	}
	var response EmailKGBatchStatusResponse
	if err := c.doJSON(ctx, http.MethodGet, c.batchEndpoint("/"+url.PathEscape(batchID)), "", nil, &response); err != nil {
		return nil, err
	}
	return &response, nil
}

func (c *EmailKGClient) batchEndpoint(suffix string) string {
	base := c.baseURL
	if strings.HasSuffix(base, "/api/v1") {
		return base + "/batch-emails" + suffix
	}
	return base + "/api/v1/batch-emails" + suffix
}

func (c *EmailKGClient) doJSON(ctx context.Context, method, endpoint, idempotencyKey string, body any, out any) error {
	if c.requestGate != nil {
		if err := c.requestGate(ctx); err != nil {
			return fmt.Errorf("KG request throttle: %w", err)
		}
	}
	var payload io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode KG request: %w", err)
		}
		payload = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, payload)
	if err != nil {
		return fmt.Errorf("create KG request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "sub2api-email-provider/1")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("send KG request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, emailKGMaxResponseBytes))
	if err != nil {
		return fmt.Errorf("read KG response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		message := ""
		var errorBody struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(raw, &errorBody) == nil {
			message = strings.TrimSpace(errorBody.Error)
		}
		if message == "" {
			message = strings.TrimSpace(string(raw))
		}
		message = announcementEmailAddressPattern.ReplaceAllString(message, "[redacted-email]")
		if len(message) > 1000 {
			message = message[:1000]
		}
		return &EmailKGAPIError{StatusCode: resp.StatusCode, Message: message, RetryAfter: parseEmailKGRetryAfter(resp.Header.Get("Retry-After"))}
	}
	if out == nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("decode KG response: %w", err)
	}
	return nil
}

func parseEmailKGRetryAfter(value string) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	if when, err := http.ParseTime(value); err == nil {
		if delay := time.Until(when); delay > 0 {
			return delay
		}
	}
	return 0
}
