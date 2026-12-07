package service

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGeminiOpenAIResponsesNativeForward(t *testing.T) {
	for _, stream := range []bool{false, true} {
		t.Run(map[bool]string{false: "json", true: "sse"}[stream], func(t *testing.T) {
			payload := `{"candidates":[{"content":{"parts":[{"text":"hello"},{"functionCall":{"name":"lookup","args":{"city":"Paris"}}}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":7,"candidatesTokenCount":4}}`
			if stream {
				payload = "data: " + payload + "\n\n"
			}
			stub := &geminiCompatHTTPUpstreamStub{response: &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(payload))}}
			svc := &GeminiMessagesCompatService{cfg: &config.Config{}, httpUpstream: stub}
			account := &Account{ID: 12, Platform: PlatformGemini, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "test-key"}}
			body := []byte(`{"model":"gemini-2.5-flash","input":[{"role":"user","content":"lookup Paris"}],"tools":[{"type":"function","name":"lookup","parameters":{"type":"object","properties":{"city":{"type":"string"}}}}],"tool_choice":"required","stream":` + map[bool]string{true: "true", false: "false"}[stream] + `}`)
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest("POST", "/v1/responses", bytes.NewReader(body))
			result, err := svc.ForwardAsResponses(context.Background(), c, account, body)
			require.NoError(t, err)
			require.Equal(t, 200, rec.Code)
			require.Equal(t, 7, result.Usage.InputTokens)
			require.Equal(t, 4, result.Usage.OutputTokens)
			require.Contains(t, stub.lastReq.URL.Path, "models/gemini-2.5-flash:")
			require.Empty(t, stub.lastReq.Header.Get("anthropic-version"))
			sent, err := io.ReadAll(stub.lastReq.Body)
			require.NoError(t, err)
			require.Equal(t, "ANY", gjson.GetBytes(sent, "toolConfig.functionCallingConfig.mode").String())
			if stream {
				require.Contains(t, rec.Body.String(), "event: response.created")
				require.Contains(t, rec.Body.String(), "event: response.completed")
				require.Contains(t, rec.Body.String(), "function_call")
				require.NotContains(t, rec.Body.String(), "chat.completion.chunk")
			} else {
				require.Equal(t, "response", gjson.GetBytes(rec.Body.Bytes(), "object").String())
				require.Contains(t, rec.Body.String(), "function_call")
			}
		})
	}
}

func TestGeminiResponsesRejectsUnavailableState(t *testing.T) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
	svc := &GeminiMessagesCompatService{}
	_, err := svc.ForwardAsResponses(context.Background(), c, nil, []byte(`{"model":"gemini-test","input":"hi","previous_response_id":"resp_old"}`))
	require.Error(t, err)
	require.Equal(t, 400, rec.Code)
}

func TestGeminiOpenAIMultiTurnAndStructuredOutput(t *testing.T) {
	for _, responses := range []bool{false, true} {
		stub := &geminiCompatHTTPUpstreamStub{response: &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"candidates":[{"content":{"parts":[{"text":"{\"ok\":true}"}]},"finishReason":"STOP"}]}`))}}
		svc := &GeminiMessagesCompatService{cfg: &config.Config{}, httpUpstream: stub}
		account := &Account{ID: 13, Platform: PlatformGemini, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "test-key"}}
		body := `{"model":"gemini-2.5-flash","messages":[{"role":"user","content":[{"type":"text","text":"look"},{"type":"image_url","image_url":{"url":"data:image/png;base64,aW1hZ2U="}}]},{"role":"assistant","tool_calls":[{"id":"call_lookup","type":"function","function":{"name":"lookup","arguments":"{\"city\":\"Paris\"}"}}]},{"role":"tool","tool_call_id":"call_lookup","content":"sunny"}],"response_format":{"type":"json_schema","json_schema":{"name":"answer","schema":{"type":"object","properties":{"ok":{"type":"boolean"}}}}}}`
		if responses {
			body = `{"model":"gemini-2.5-flash","input":[{"role":"user","content":[{"type":"input_text","text":"look"},{"type":"input_image","image_url":"data:image/png;base64,aW1hZ2U="}]},{"type":"function_call","call_id":"call_lookup","name":"lookup","arguments":"{\"city\":\"Paris\"}"},{"type":"function_call_output","call_id":"call_lookup","output":"sunny"}],"text":{"format":{"type":"json_schema","name":"answer","schema":{"type":"object","properties":{"ok":{"type":"boolean"}}}}}}`
		}
		callID := geminiOpenAIToolCallID(map[string]any{"thoughtSignature": "signed-gemini-context"})
		body = strings.ReplaceAll(body, "call_lookup", callID)
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest("POST", "/v1/responses", strings.NewReader(body))
		var err error
		if responses {
			_, err = svc.ForwardAsResponses(context.Background(), c, account, []byte(body))
		} else {
			_, err = svc.ForwardAsChatCompletions(context.Background(), c, account, []byte(body))
		}
		require.NoError(t, err)
		sent, err := io.ReadAll(stub.lastReq.Body)
		require.NoError(t, err)
		require.Equal(t, "application/json", gjson.GetBytes(sent, "generationConfig.responseMimeType").String())
		require.Equal(t, "object", gjson.GetBytes(sent, "generationConfig.responseJsonSchema.type").String())
		require.Contains(t, string(sent), `"functionResponse"`)
		require.Contains(t, string(sent), `"name":"lookup"`)
		require.Contains(t, string(sent), "sunny")
		require.Contains(t, string(sent), `"inlineData"`)
		require.Contains(t, string(sent), `"thoughtSignature":"signed-gemini-context"`)
	}
}

func TestGeminiResponsesOAuthUsesCodeAssist(t *testing.T) {
	payload := "data: " + `{"response":{"candidates":[{"content":{"parts":[{"text":"hello"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":5,"candidatesTokenCount":2}}}` + "\n\n"
	stub := &geminiCompatHTTPUpstreamStub{response: &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(payload))}}
	svc := &GeminiMessagesCompatService{cfg: &config.Config{}, httpUpstream: stub, tokenProvider: &GeminiTokenProvider{}}
	account := &Account{ID: 14, Platform: PlatformGemini, Type: AccountTypeOAuth, Credentials: map[string]any{"access_token": "test-token", "project_id": "project-test"}}
	body := []byte(`{"model":"gemini-2.5-flash","input":"hi"}`)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest("POST", "/v1/responses", bytes.NewReader(body))
	result, err := svc.ForwardAsResponses(context.Background(), c, account, body)
	require.NoError(t, err)
	require.Equal(t, 5, result.Usage.InputTokens)
	require.Contains(t, stub.lastReq.URL.Path, "v1internal:streamGenerateContent")
	require.Equal(t, "Bearer test-token", stub.lastReq.Header.Get("Authorization"))
	require.Equal(t, "response", gjson.GetBytes(rec.Body.Bytes(), "object").String())
}

func TestGeminiOpenAIStreamParallelSameNameAndImage(t *testing.T) {
	for _, responses := range []bool{false, true} {
		payload := "data: " + `{"candidates":[{"content":{"parts":[{"functionCall":{"name":"lookup","args":{"city":"Paris"}},"thoughtSignature":"signature-one"},{"functionCall":{"name":"lookup","args":{"city":"London"}}},{"inlineData":{"mimeType":"image/png","data":"aW1hZ2U="}}]},"finishReason":"STOP"}]}` + "\n\n"
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
		svc := &GeminiMessagesCompatService{cfg: &config.Config{}}
		resp := &http.Response{Header: http.Header{}, Body: io.NopCloser(strings.NewReader(payload))}
		result, err := svc.handleOpenAIStreamingResponseFromGemini(context.Background(), c, resp, time.Now(), "gemini-test", false, geminiOpenAIForwardOptions{protocol: geminiOpenAIProtocol(map[bool]int{false: 0, true: 1}[responses]), includeUsage: true})
		require.NoError(t, err)
		require.True(t, result.finished)
		require.Contains(t, rec.Body.String(), "aW1hZ2U=")
		calls := map[string]bool{}
		for _, line := range strings.Split(rec.Body.String(), "\n") {
			if !strings.HasPrefix(line, "data: {") {
				continue
			}
			data := gjson.Parse(strings.TrimPrefix(line, "data: "))
			if responses && data.Get("type").String() == "response.output_item.done" && data.Get("item.type").String() == "function_call" {
				calls[data.Get("item.call_id").String()] = true
			}
			if !responses {
				for _, tool := range data.Get("choices.0.delta.tool_calls").Array() {
					if id := tool.Get("id").String(); id != "" {
						calls[id] = true
					}
				}
			}
		}
		require.Len(t, calls, 2, "same-name parallel calls must keep separate IDs")
		for id := range calls {
			if strings.Contains(id, "_gts_") {
				require.Equal(t, "signature-one", geminiOpenAIToolSignature(id))
			}
		}
	}
}

func TestGeminiResponsesUpstreamFailureRemainsFailover(t *testing.T) {
	stub := &geminiCompatHTTPUpstreamStub{response: &http.Response{StatusCode: 503, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"unavailable"}}`))}}
	svc := &GeminiMessagesCompatService{cfg: &config.Config{}, httpUpstream: stub}
	account := &Account{ID: 15, Platform: PlatformGemini, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "test-key"}}
	body := []byte(`{"model":"gemini-2.5-flash","input":"hi"}`)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest("POST", "/v1/responses", bytes.NewReader(body))
	_, err := svc.ForwardAsResponses(context.Background(), c, account, body)
	var failover *UpstreamFailoverError
	require.ErrorAs(t, err, &failover)
	require.Equal(t, 503, failover.StatusCode)
	require.Empty(t, rec.Body.String(), "failover must not commit a success response")
}

func TestGeminiOpenAIStreamDoesNotInventSuccess(t *testing.T) {
	for _, responses := range []bool{false, true} {
		for _, payload := range []string{"", "data: {invalid}\n\n", "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"partial\"}]}}]}\n\n", "data: {\"error\":{\"code\":429,\"message\":\"quota exhausted\"}}\n\n", "data: {\"promptFeedback\":{\"blockReason\":\"SAFETY\"}}\n\n"} {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
			svc := &GeminiMessagesCompatService{cfg: &config.Config{}}
			resp := &http.Response{Header: http.Header{}, Body: io.NopCloser(strings.NewReader(payload))}
			_, err := svc.handleOpenAIStreamingResponseFromGemini(context.Background(), c, resp, time.Now(), "gemini-test", false, geminiOpenAIForwardOptions{protocol: geminiOpenAIProtocol(map[bool]int{false: 0, true: 1}[responses]), includeUsage: true})
			require.NoError(t, err)
			require.NotContains(t, rec.Body.String(), `"type":"response.completed"`)
			if responses {
				require.Regexp(t, `response\.(failed|incomplete)`, rec.Body.String())
			} else {
				require.Contains(t, rec.Body.String(), `data: {"error":`)
				require.Contains(t, rec.Body.String(), "data: [DONE]")
			}
		}
	}
}
