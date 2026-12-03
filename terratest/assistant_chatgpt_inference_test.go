package test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestAssistantChatGPTPlanSelectsEligibleModelAndCompletesStream(t *testing.T) {
	var calls []string
	client := &http.Client{Transport: testLabRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		if r.URL.Host != "api.openai.com" || r.Header.Get("Authorization") != "Bearer fixture-token" {
			t.Fatal("unexpected inference destination or authorization")
		}
		body := `{"models":[{"slug":"hidden","visibility":"hide"},{"slug":"available","visibility":"list"}]}`
		if r.URL.Path == "/v1/responses" {
			var payload struct {
				Model        string
				Store        *bool
				Stream       bool
				Input        []assistantMessage
				Instructions string
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if payload.Store == nil || *payload.Store || !payload.Stream || payload.Model != "available" || len(payload.Input) != 1 || !strings.Contains(payload.Input[0].Content, "Selected excerpt") || payload.Instructions == "" {
				t.Fatalf("unexpected Responses payload: %+v", payload)
			}
			body = ": heartbeat\r\n\r\nevent: response.output_text.delta\r\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"One\"}\r\n\r\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\" answer\"}\n\ndata: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\"}}\n\n"
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	req := assistantRequest{Context: "Selected excerpt", Messages: []assistantMessage{{Role: "user", Content: "What is this?"}}}
	got, err := chatGPTPlanReply(context.Background(), client, "fixture-token", req)
	if err != nil || got != "One answer" || strings.Join(calls, ",") != "GET /v1/models,POST /v1/responses" || req.Messages[0].Content != "What is this?" {
		t.Fatalf("reply=%q err=%v calls=%v", got, err, calls)
	}
	calls = nil
	req.Model = "missing"
	if _, err = chatGPTPlanReply(context.Background(), client, "fixture-token", req); err == nil || len(calls) != 1 {
		t.Fatalf("unavailable model prompted inference: %v %v", err, calls)
	}
}

func TestAssistantChatGPTStreamRequiresCompletion(t *testing.T) {
	for name, tc := range map[string]struct{ data, want string }{
		"truncated":        {`data: {"type":"response.output_text.delta","delta":"partial"}` + "\n\n", ""},
		"failed":           {`data: {"type":"response.failed"}` + "\n\n", ""},
		"done marker only": {"data: [DONE]\n\n", ""},
		"broken event":     {"data: {\n\n", ""},
		"refusal":          {`data: {"type":"response.completed","response":{"output":[{"content":[{"type":"refusal","refusal":"Unavailable"}]}]}}`, "Unavailable"},
		"multiline event": {`data: {"type":"response.completed",
data: "response":{"output":[{"content":[{"type":"output_text","text":"Final text"}]}]}}
`, "Final text"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := readChatGPTStream(strings.NewReader(tc.data))
			if got != tc.want || (err == nil) != (tc.want != "") {
				t.Fatalf("reply=%q, err=%v", got, err)
			}
		})
	}
}
