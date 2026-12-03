package test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

type assistantTextBlock struct {
	Type    string `json:"type,omitempty"`
	Text    string `json:"text"`
	Thought bool   `json:"thought,omitempty"`
}

type assistantGeminiTurn struct {
	Role  string               `json:"role"`
	Parts []assistantTextBlock `json:"parts"`
}

func (s *runwayAssistant) providerChat(ctx context.Context, provider assistantProvider, req assistantRequest) (string, error) {
	// Resolve the account and register the in-flight request under the same lock
	// as connect/forget. Another window may change the selected account mid-chat.
	ctx, cancel := context.WithCancelCause(ctx)
	req.Provider = provider.id
	s.mu.Lock()
	_, key, err := s.credentialLocked(ctx, provider, true)
	s.pending[&req] = cancel
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.pending, &req)
		s.mu.Unlock()
		cancel(nil)
	}()
	if err != nil {
		return "", err
	}
	if key == "" {
		return "", assistantError(http.StatusConflict, "Connect this provider before sending a message.")
	}
	model := req.Model
	if model == "" {
		model = provider.model
	}

	messages := req.groundedMessages()
	var endpoint, header, credential string
	var payload any
	switch provider.id {
	case "openai":
		endpoint, header, credential = "https://api.openai.com/v1/responses", "Authorization", "Bearer "+key
		payload = map[string]any{"model": model, "instructions": assistantInstructions, "input": messages, "max_output_tokens": 4096, "store": false}
	case "anthropic":
		endpoint, header, credential = "https://api.anthropic.com/v1/messages", "x-api-key", key
		payload = map[string]any{"model": model, "system": assistantInstructions, "messages": messages, "max_tokens": 3072}
	case "gemini":
		endpoint, header, credential = "https://generativelanguage.googleapis.com/v1beta/models/"+model+":generateContent", "x-goog-api-key", key
		turns := make([]assistantGeminiTurn, 0, len(messages))
		for _, message := range messages {
			role := message.Role
			if role == "assistant" {
				role = "model"
			}
			turns = append(turns, assistantGeminiTurn{Role: role, Parts: []assistantTextBlock{{Text: message.Content}}})
		}
		payload = map[string]any{"systemInstruction": map[string]any{"parts": []assistantTextBlock{{Text: assistantInstructions}}}, "contents": turns, "generationConfig": map[string]int{"maxOutputTokens": 4096}}
	default:
		return "", assistantError(400, "Unsupported provider.")
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	out, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", errors.New("Could not prepare the provider request.")
	}
	out.Header.Set("Content-Type", "application/json")
	out.Header.Set(header, credential)
	if provider.id == "anthropic" {
		out.Header.Set("anthropic-version", "2023-06-01")
	}
	resp, err := s.client.Do(out)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return "", context.DeadlineExceeded
		}
		if cause := context.Cause(ctx); cause != nil {
			return "", cause
		}
		return "", errors.New("Could not reach the AI provider. Check the connection and try again.")
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return "", assistantProviderError(resp.StatusCode)
	}

	const maxResponse = 2 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil || len(data) > maxResponse {
		return "", errors.New("The provider returned an unreadable or oversized reply.")
	}
	if cause := context.Cause(ctx); cause != nil {
		return "", cause
	}
	result, err := assistantReply(provider.id, data)
	if err != nil {
		return "", err
	}
	return strings.ReplaceAll(result, key, "[redacted]"), nil
}

func assistantProviderError(status int) error {
	switch status {
	case 400, 404, 422:
		return assistantError(400, "The provider rejected this request. Check that the model ID supports chat and is available to your account.")
	case 401, 403:
		return assistantError(403, "The provider denied the request. Check your API key and model access.")
	case 402:
		return assistantError(402, "The provider requires billing for this request. Check your API account.")
	case 429:
		return assistantError(429, "The provider reached its rate or usage limit. Check your API quota or try again later.")
	default:
		return errors.New("The provider could not complete the request. Try again later.")
	}
}

// Decode each provider's visible answer only. Gemini thought blocks and
// intermediate OpenAI response items are not part of the user-facing reply.
func assistantReply(provider string, data []byte) (string, error) {
	var response struct {
		Status     string               `json:"status"`
		StopReason string               `json:"stop_reason"`
		Content    []assistantTextBlock `json:"content"`
		Output     []struct {
			Type    string `json:"type"`
			Content []struct {
				Type    string `json:"type"`
				Text    string `json:"text"`
				Refusal string `json:"refusal"`
			} `json:"content"`
		} `json:"output"`
		Candidates []struct {
			FinishReason string `json:"finishReason"`
			Content      struct {
				Parts []assistantTextBlock `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return "", errors.New("The provider returned an unreadable reply.")
	}
	var parts []string
	var partial bool
	switch provider {
	case "openai":
		partial = response.Status == "incomplete"
		for _, item := range response.Output {
			if item.Type != "message" {
				continue
			}
			for _, part := range item.Content {
				switch part.Type {
				case "output_text":
					parts = append(parts, part.Text)
				case "refusal":
					parts = append(parts, part.Refusal)
				}
			}
		}
	case "anthropic":
		partial = response.StopReason == "max_tokens"
		for _, part := range response.Content {
			if part.Type == "text" {
				parts = append(parts, part.Text)
			}
		}
	case "gemini":
		if len(response.Candidates) > 0 {
			partial = response.Candidates[0].FinishReason == "MAX_TOKENS"
			for _, part := range response.Candidates[0].Content.Parts {
				if !part.Thought && part.Text != "" {
					parts = append(parts, part.Text)
				}
			}
		}
	}
	text := strings.TrimSpace(strings.Join(parts, "\n"))
	if text == "" {
		return "", errors.New("The provider returned no displayable text. Try rephrasing the question or choosing another model.")
	}
	if partial {
		text += "\n\n[The provider stopped before finishing this reply.]"
	}
	return text, nil
}
