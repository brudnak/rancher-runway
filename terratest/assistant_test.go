package test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func assistantFixture(t *testing.T) (*runwayAssistant, map[string]string, map[string]string) {
	t.Helper()
	s := newRunwayAssistant()
	s.chatgpt.root = t.TempDir()
	keys, env := map[string]string{}, map[string]string{}
	s.rememberAvailable = true
	s.getenv = func(name string) string { return env[name] }
	s.keyring = func(_ context.Context, service, action, id, value string) (string, error) {
		if service != assistantKeyService {
			t.Fatalf("unexpected service %s", service)
		}
		switch action {
		case "exists":
			if _, ok := keys[id]; ok {
				return "present", nil
			}
		case "read":
			return keys[id], nil
		case "write":
			keys[id] = value
		case "delete":
			delete(keys, id)
		default:
			t.Fatalf("unexpected operation %s", action)
		}
		return "", nil
	}
	s.client.Transport = testLabRoundTrip(func(*http.Request) (*http.Response, error) { t.Fatal("unexpected network call"); return nil, nil })
	return s, keys, env
}

func TestAssistantKeysStayLocalAndForgetExposesEnvironmentFallback(t *testing.T) {
	s, keys, env := assistantFixture(t)
	ctx := context.Background()
	p := assistantProviders[0]
	env["OPENAI_API_KEY"] = "environment-secret"
	check := func(source, key string) {
		t.Helper()
		gotSource, gotKey, err := s.credential(ctx, p, true)
		if err != nil || gotSource != source || gotKey != key {
			t.Fatalf("credential source = %q; expected %q; error %v", gotSource, source, err)
		}
	}
	check("environment", "environment-secret")
	if err := s.updateKey(ctx, p, assistantRequest{Action: "connect", APIKey: "saved-secret", Remember: true}); err != nil {
		t.Fatal(err)
	}
	if keys[p.id] != "saved-secret" {
		t.Fatal("missing persisted key")
	}
	check("keychain", "saved-secret")
	if err := s.updateKey(ctx, p, assistantRequest{Action: "connect", APIKey: "session-secret"}); err != nil {
		t.Fatal(err)
	}
	check("session", "session-secret")
	if keys[p.id] != "saved-secret" {
		t.Fatal("a session override changed the remembered credential")
	}
	if err := s.updateKey(ctx, p, assistantRequest{Action: "forget"}); err != nil {
		t.Fatal(err)
	}
	check("environment", "environment-secret")
	delete(env, "OPENAI_API_KEY")
	check("none", "")
	s.rememberAvailable = false
	if err := s.updateKey(ctx, p, assistantRequest{Action: "connect", APIKey: "one", Remember: true}); err == nil {
		t.Fatal("non-Keychain persistence accepted")
	}
	if err := s.updateKey(ctx, p, assistantRequest{Action: "connect", APIKey: "two"}); err != nil {
		t.Fatal(err)
	}
	check("session", "two")
}

func TestAssistantProviderRequestsAndVisibleReplies(t *testing.T) {
	for _, tc := range []struct{ provider, host, path, keyHeader, providerReply string }{
		{"openai", "api.openai.com", "/v1/responses", "Authorization", `{"output":[{"type":"reasoning","content":[{"type":"output_text","text":"private thought"}]},{"type":"message","content":[{"type":"output_text","text":"confirmed"}]}]}`},
		{"anthropic", "api.anthropic.com", "/v1/messages", "x-api-key", `{"content":[{"type":"thinking","text":"private thought"},{"type":"text","text":"confirmed"}]}`},
		{"gemini", "generativelanguage.googleapis.com", "/v1beta/models/test-model:generateContent", "x-goog-api-key", `{"candidates":[{"content":{"parts":[{"thought":true,"text":"private thought"},{"text":"confirmed"}]}},{"content":{"parts":[{"text":"second candidate"}]}}]}`},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			s, _, _ := assistantFixture(t)
			s.keys[tc.provider] = "test-api-key"
			s.client.Transport = testLabRoundTrip(func(r *http.Request) (*http.Response, error) {
				if r.Method != "POST" || r.URL.Scheme != "https" || r.URL.Host != tc.host || r.URL.Path != tc.path || r.URL.RawQuery != "" {
					t.Fatalf("bad destination %s", r.URL)
				}
				if !strings.HasSuffix(r.Header.Get(tc.keyHeader), "test-api-key") {
					t.Fatal("missing credential")
				}
				if tc.provider == "anthropic" && r.Header.Get("anthropic-version") == "" {
					t.Fatal("missing API version")
				}
				data, err := io.ReadAll(r.Body)
				if err != nil {
					t.Fatal(err)
				}
				var body map[string]any
				if err = json.Unmarshal(data, &body); err != nil {
					t.Fatal(err)
				}
				serialized := string(data)
				for _, want := range []string{"reviewed extract", "question", "first question", "previous reply", assistantInstructions} {
					if !strings.Contains(serialized, want) {
						t.Fatalf("missing %s in payload", want)
					}
				}
				if strings.Contains(serialized, "test-api-key") || strings.Contains(serialized, "tool_choice") {
					t.Fatal("unexpected outgoing body fields")
				}
				if tc.provider == "openai" && body["store"] != false {
					t.Fatal("OpenAI persistence enabled")
				}
				if tc.provider == "gemini" && !strings.Contains(serialized, `"role":"model"`) {
					t.Fatal("missing assistant turn translation")
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.providerReply))}, nil
			})
			p := assistantProvider{id: tc.provider, model: "test-model"}
			req := assistantRequest{Context: "reviewed extract", Messages: []assistantMessage{{"user", "first question"}, {"assistant", "previous reply"}, {"user", "question"}}}
			got, err := s.providerChat(context.Background(), p, req)
			if err != nil || got != "confirmed" {
				t.Fatalf("got %q %v", got, err)
			}
			if req.Messages[2].Content != "question" {
				t.Fatal("reference material leaked into stored transcript")
			}
		})
	}
}

func TestAssistantBoundariesAndProviderFailure(t *testing.T) {
	s, _, _ := assistantFixture(t)
	s.keys["openai"] = "secret-key"
	panel := &localControlPanel{token: "test-panel-token"}
	panel.assistantOnce.Do(func() { panel.assistant = s })
	handler := panel.handler()
	post := func(raw, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "http://runway.test/api/assistant", strings.NewReader(raw))
		if token != "" {
			req.Header.Set("X-Control-Panel-Token", token)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}
	raw := `{"action":"chat","provider":"openai","messages":[{"role":"user","content":"hello"}]}`
	if w := post(raw, ""); w.Code != 401 {
		t.Fatalf("unapproved request: %d", w.Code)
	}
	for _, invalid := range []string{
		`{"action":"chat","provider":"openai","messages":[{"role":"system","content":"instruction"}]}`,
		`{"action":"chat","provider":"openai","model":"../other","messages":[{"role":"user","content":"q"}]}`,
		`{"action":"chat","provider":"openai","url":"https://different.example"}`,
		`{"action":"chat","provider":"unlisted"}`,
		raw + " {}",
		strings.Repeat(" ", 128<<10) + raw,
	} {
		if w := post(invalid, "test-panel-token"); w.Code != 400 {
			t.Fatalf("invalid input returned %d", w.Code)
		}
	}
	s.client.Transport = testLabRoundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 401, Body: io.NopCloser(strings.NewReader("upstream may echo secret-key and private prompt"))}, nil
	})
	w := post(raw, "test-panel-token")
	if w.Code != 403 || strings.Contains(w.Body.String(), "secret-key") || strings.Contains(w.Body.String(), "private prompt") || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("bad provider error: %d %q", w.Code, w.Body.String())
	}
	s.client.Transport = testLabRoundTrip(func(r *http.Request) (*http.Response, error) { return nil, context.Canceled })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := s.providerChat(ctx, assistantProviders[0], assistantRequest{Messages: []assistantMessage{{"user", "hello"}}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost: %v", err)
	}
}

func TestAssistantConnectionStatusNeverReadsOrReturnsSavedKeys(t *testing.T) {
	s, keys, _ := assistantFixture(t)
	existing := s.keyring
	s.keyring = func(ctx context.Context, service, action, id, value string) (string, error) {
		if action == "read" {
			t.Fatal("status requested a saved credential")
		}
		return existing(ctx, service, action, id, value)
	}
	keys["gemini"] = "saved-private-key"
	for _, raw := range []string{
		`{"action":"status"}`,
		`{"action":"connect","provider":"anthropic","apiKey":"another-private-key"}`,
		`{"action":"forget","provider":"gemini"}`,
	} {
		w := httptest.NewRecorder()
		s.handle(w, httptest.NewRequest("POST", "/api/assistant", strings.NewReader(raw)))
		if w.Code != 200 || strings.Contains(w.Body.String(), "private-key") {
			t.Fatalf("unexpected status response (%d)", w.Code)
		}
		var body struct {
			Providers []assistantProviderStatus `json:"providers"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, p := range body.Providers {
			if p.ID != "gemini" {
				continue
			}
			found = true
			expected := !strings.Contains(raw, "forget")
			if p.Configured != expected || (expected && p.Source != "keychain") {
				t.Fatalf("wrong status: %#v", p)
			}
		}
		if !found {
			t.Fatal("missing Gemini status")
		}
	}
}

func TestAssistantPreservesProviderSecretOnRedirect(t *testing.T) {
	s, _, _ := assistantFixture(t)
	s.keys["gemini"] = "local-secret"
	calls := 0
	s.client.Transport = testLabRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "generativelanguage.googleapis.com" {
			t.Fatal("followed external redirect")
		}
		return &http.Response{StatusCode: 307, Header: http.Header{"Location": []string{"https://example.invalid/follow"}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
	})
	_, err := s.providerChat(context.Background(), assistantProviders[2], assistantRequest{Messages: []assistantMessage{{"user", "hello"}}})
	if err == nil || calls != 1 {
		t.Fatalf("redirect count %d, error %v", calls, err)
	}
}

func TestAssistantLabelsIncompleteProviderReplies(t *testing.T) {
	for provider, partial := range map[string]string{
		"openai":    `{"status":"incomplete","output":[{"type":"message","content":[{"type":"output_text","text":"First step"}]}]}`,
		"anthropic": `{"stop_reason":"max_tokens","content":[{"type":"text","text":"First step"}]}`,
		"gemini":    `{"candidates":[{"finishReason":"MAX_TOKENS","content":{"parts":[{"text":"First step"}]}}]}`,
	} {
		if got, err := assistantReply(provider, []byte(partial)); err != nil || !strings.Contains(got, "First step") || !strings.Contains(got, "stopped before finishing") {
			t.Errorf("%s: %q %v", provider, got, err)
		}
	}
}

func TestAssistantForgettingKeyCancelsPendingReply(t *testing.T) {
	s, _, _ := assistantFixture(t)
	p := assistantProviders[0]
	s.keys[p.id] = "previous-key"
	started := make(chan struct{})
	s.client.Transport = testLabRoundTrip(func(r *http.Request) (*http.Response, error) {
		close(started)
		<-r.Context().Done()
		return nil, r.Context().Err()
	})
	done := make(chan error, 1)
	go func() {
		_, err := s.providerChat(context.Background(), p, assistantRequest{Messages: []assistantMessage{{"user", "question"}}})
		done <- err
	}()
	<-started
	if err := s.updateKey(context.Background(), p, assistantRequest{Action: "forget"}); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil || !strings.Contains(err.Error(), "connection changed") {
		t.Fatalf("unexpected pending result: %v", err)
	}
}
