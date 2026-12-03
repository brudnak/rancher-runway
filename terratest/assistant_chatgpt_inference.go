package test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

// ChatGPT plan credentials use the public Responses API and an account-specific
// catalog. API-key model defaults do not apply to these connections.
func chatGPTPlanReply(ctx context.Context, client *http.Client, token string, req assistantRequest) (string, error) {
	resp, err := chatGPTAPI(ctx, client, token, "/v1/models", nil)
	if err != nil {
		return "", err
	}
	var catalog struct {
		Models []struct {
			Slug       string
			Visibility string
		}
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&catalog)
	resp.Body.Close()
	if err != nil {
		return "", errors.New("ChatGPT returned an unreadable model list. Try again")
	}
	model := ""
	for _, item := range catalog.Models {
		if item.Visibility == "list" && item.Slug != "" && (req.Model == "" || req.Model == item.Slug) {
			model = item.Slug
			break
		}
	}
	if model == "" {
		return "", assistantError(http.StatusBadRequest, "No matching chat model is available for this ChatGPT connection. Check your account and plan access")
	}
	body, err := json.Marshal(map[string]any{
		"model": model, "instructions": assistantInstructions, "input": req.groundedMessages(),
		"store": false, "stream": true,
	})
	if err != nil {
		return "", err
	}
	resp, err = chatGPTAPI(ctx, client, token, "/v1/responses", body)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	return readChatGPTStream(resp.Body)
}

func chatGPTAPI(ctx context.Context, client *http.Client, token, path string, payload []byte) (*http.Response, error) {
	method := http.MethodGet
	if payload != nil {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, "https://api.openai.com"+path, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "text/event-stream")
	}
	// The bearer credential belongs to this origin, even if a request is redirected.
	fixedOrigin := *client
	fixedOrigin.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := fixedOrigin.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("Could not reach the ChatGPT service. Check your connection and try again")
	}
	if resp.StatusCode == http.StatusOK {
		return resp, nil
	}
	resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return nil, assistantError(http.StatusUnauthorized, "Your ChatGPT connection expired. Reconnect your account")
	case http.StatusForbidden:
		return nil, assistantError(http.StatusForbidden, "ChatGPT plan usage is unavailable for this connection. Review your workspace permissions or reconnect")
	case http.StatusTooManyRequests:
		return nil, assistantError(http.StatusTooManyRequests, "ChatGPT usage limit reached. Open Manage usage to review your account limit")
	default:
		return nil, errors.New("ChatGPT could not complete this request. Try again")
	}
}

func readChatGPTStream(reader io.Reader) (string, error) {
	scanner := bufio.NewScanner(io.LimitReader(reader, 8<<20))
	scanner.Buffer(make([]byte, 4096), 2<<20)
	var eventData, reply strings.Builder
	consume := func() (bool, error) {
		data := strings.TrimSuffix(eventData.String(), "\n")
		eventData.Reset()
		if data == "" || data == "[DONE]" {
			return false, nil
		}
		var event struct {
			Type     string
			Delta    string
			Response struct {
				Status string
				Output []struct {
					Content []struct{ Type, Text, Refusal string }
				}
			}
		}
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			return false, errors.New("ChatGPT returned an unreadable response. Try again")
		}
		switch event.Type {
		case "response.output_text.delta", "response.refusal.delta":
			reply.WriteString(event.Delta)
		case "response.completed":
			if event.Response.Status != "" && event.Response.Status != "completed" {
				return false, errors.New("ChatGPT stopped before completing the response")
			}
			if reply.Len() == 0 {
				for _, item := range event.Response.Output {
					for _, content := range item.Content {
						switch content.Type {
						case "output_text":
							reply.WriteString(content.Text)
						case "refusal":
							reply.WriteString(content.Refusal)
						}
					}
				}
			}
			if strings.TrimSpace(reply.String()) == "" {
				return false, errors.New("ChatGPT completed without a text reply")
			}
			return true, nil
		case "response.failed", "response.incomplete", "error":
			return false, errors.New("ChatGPT could not complete the response. Try again")
		}
		return false, nil
	}
	for scanner.Scan() {
		line := scanner.Text()
		if data, ok := strings.CutPrefix(line, "data:"); ok {
			eventData.WriteString(strings.TrimPrefix(data, " "))
			eventData.WriteByte('\n')
		} else if line == "" {
			complete, err := consume()
			if err != nil || complete {
				if err != nil {
					return "", err
				}
				return reply.String(), nil
			}
		}
	}
	if scanner.Err() == nil {
		if complete, err := consume(); err != nil || complete {
			if err != nil {
				return "", err
			}
			return reply.String(), nil
		}
	}
	return "", errors.New("ChatGPT disconnected before completing the response. Try again")
}
