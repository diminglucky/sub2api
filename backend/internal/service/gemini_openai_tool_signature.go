package service

import (
	"encoding/base64"
	"strings"
)

// OpenAI clients round-trip opaque call IDs. Keep Gemini's function-call
// signature in that ID so continuations work across requests and replicas,
// without relying on process-local state. Legacy IDs retain their fallback.
func geminiOpenAIToolCallID(part map[string]any) string {
	id := "toolu_" + randomHex(8)
	signature, _ := part["thoughtSignature"].(string)
	if signature != "" {
		id += "_gts_" + base64.RawURLEncoding.EncodeToString([]byte(signature))
	}
	return id
}

func geminiOpenAIToolSignature(id string) string {
	_, encoded, ok := strings.Cut(id, "_gts_")
	if !ok {
		return ""
	}
	signature, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return ""
	}
	return string(signature)
}
