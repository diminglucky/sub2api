//go:build unit

package admin

import (
	"bytes"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func bindSMTPRequest[T any](t *testing.T, body string) T {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = req

	var payload T
	require.NoError(t, c.ShouldBindJSON(&payload))
	return payload
}

func TestTestSMTPRequestUseTLSOmissionFallsBackToSavedSetting(t *testing.T) {
	req := bindSMTPRequest[TestSMTPRequest](t, `{}`)

	require.Nil(t, req.SMTPUseTLS)
	require.True(t, resolveSMTPUseTLS(req.SMTPUseTLS, &service.SMTPConfig{UseTLS: true}))
}

func TestTestSMTPRequestExplicitFalseOverridesSavedUseTLS(t *testing.T) {
	req := bindSMTPRequest[TestSMTPRequest](t, `{"smtp_use_tls":false}`)

	require.NotNil(t, req.SMTPUseTLS)
	require.False(t, resolveSMTPUseTLS(req.SMTPUseTLS, &service.SMTPConfig{UseTLS: true}))
}

func TestTestSMTPRequestExplicitTrueOverridesMissingSavedUseTLS(t *testing.T) {
	req := bindSMTPRequest[TestSMTPRequest](t, `{"smtp_use_tls":true}`)

	require.NotNil(t, req.SMTPUseTLS)
	require.True(t, resolveSMTPUseTLS(req.SMTPUseTLS, nil))
}

func TestSendTestEmailRequestPreservesUseTLSOmissionSemantics(t *testing.T) {
	omitted := bindSMTPRequest[SendTestEmailRequest](t, `{"email":"admin@example.com"}`)
	explicitFalse := bindSMTPRequest[SendTestEmailRequest](t, `{"email":"admin@example.com","smtp_use_tls":false}`)
	saved := &service.SMTPConfig{UseTLS: true}

	require.True(t, resolveSMTPUseTLS(omitted.SMTPUseTLS, saved))
	require.False(t, resolveSMTPUseTLS(explicitFalse.SMTPUseTLS, saved))
}

type handlerSettingEncryptor struct{}

func (handlerSettingEncryptor) Encrypt(plaintext string) (string, error) {
	return base64.StdEncoding.EncodeToString([]byte(plaintext)), nil
}

func (handlerSettingEncryptor) Decrypt(ciphertext string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", errors.New("not encrypted")
	}
	return string(raw), nil
}

func TestUpdateSettingsPersistsKGDeliveryConfigWithoutReturningAPIKey(t *testing.T) {
	h, repo := newStepUpSwitchTestHandler(t, map[string]string{})
	h.settingService.SetSecretEncryptor(handlerSettingEncryptor{})
	rec := doUpdateSettings(t, h, map[string]any{
		"registration_enabled":             true,
		"email_delivery_provider":          "kg",
		"email_kg_base_url":                "https://kg.example.com",
		"email_kg_api_key":                 "ekapp_test_secret",
		"email_kg_from":                    "sender@example.com",
		"email_kg_from_name":               "SuperAI",
		"email_kg_request_timeout_seconds": 45,
		"email_kg_poll_interval_seconds":   60,
		"email_kg_daily_recipient_limit":   300,
	}, nil)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "kg", repo.values[service.SettingKeyEmailDeliveryProvider])
	require.Equal(t, "https://kg.example.com", repo.values[service.SettingKeyEmailKGBaseURL])
	require.True(t, strings.HasPrefix(repo.values[service.SettingKeyEmailKGAPIKey], "enc:v1:"))
	require.NotContains(t, repo.values[service.SettingKeyEmailKGAPIKey], "ekapp_test_secret")
	require.NotContains(t, rec.Body.String(), "ekapp_test_secret")
	require.Contains(t, rec.Body.String(), `"email_kg_api_key_configured":true`)
}
