package test

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type chatGPTAccountFixture struct {
	*assistantChatGPT
	t                                 *testing.T
	handler                           http.Handler
	key                               *rsa.PrivateKey
	credential                        map[string]string
	modify                            func(map[string]any)
	sub, scope, refreshScope          string
	refreshes, revocations, exchanges int
	revokeCode                        int
	lastExchange                      url.Values
}

func chatGPTFixture(t *testing.T) *chatGPTAccountFixture {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &chatGPTAccountFixture{assistantChatGPT: &assistantChatGPT{root: t.TempDir()}, t: t, key: key, credential: map[string]string{}, scope: chatGPTPlanScope, sub: "user-one", revokeCode: 200}
	f.listen = func(h http.Handler) (string, func(), error) {
		f.handler = h
		return "http://127.0.0.1:54321/auth/callback", func() {}, nil
	}
	var keyringMu sync.Mutex
	f.keyring = func(ctx context.Context, service, action, id, value string) (string, error) {
		keyringMu.Lock()
		defer keyringMu.Unlock()
		if service != chatGPTKeychainService {
			t.Fatal("unexpected credential service")
		}
		switch action {
		case "exists":
			if _, ok := f.credential[id]; ok {
				return "present", nil
			}
		case "read":
			return f.credential[id], nil
		case "write":
			f.credential[id] = value
		case "delete":
			delete(f.credential, id)
		default:
			t.Fatal(action)
		}
		return "", nil
	}
	f.client = &http.Client{Transport: testLabRoundTrip(f.transport)}
	t.Cleanup(func() { f.mu.Lock(); defer f.mu.Unlock(); f.stopAttempt() })
	return f
}
func (f *chatGPTAccountFixture) identity(aud, nonce string) string {
	claims := map[string]any{"aud": aud, "nonce": nonce, "iss": chatGPTIssuer, "sub": f.sub, "email": "qa@example.test", "exp": time.Now().Add(time.Hour).Unix()}
	if f.modify != nil {
		f.modify(claims)
	}
	header, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "fixture"})
	b, _ := json.Marshal(claims)
	payload := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(b)
	hash := sha256.Sum256([]byte(payload))
	sig, err := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, hash[:])
	if err != nil {
		f.t.Fatal(err)
	}
	return payload + "." + base64.RawURLEncoding.EncodeToString(sig)
}
func (f *chatGPTAccountFixture) transport(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" || r.URL.Host != "auth.openai.com" {
		return nil, errors.New("unexpected OAuth service")
	}
	code := 200
	var result any
	switch r.URL.Path {
	case "/api/accounts/oauth/token":
		if err := r.ParseForm(); err != nil {
			return nil, err
		}
		f.lastExchange = r.PostForm
		body := map[string]any{"access_token": "secret-access", "refresh_token": "secret-renewable", "token_type": "Bearer", "expires_in": 3600, "scope": f.scope}
		if r.Form.Get("grant_type") == "refresh_token" {
			f.refreshes++
			body["scope"] = f.refreshScope
			body["access_token"] = "rotated-access"
			body["refresh_token"] = "rotated-refresh"
		} else {
			f.exchanges++
			body["id_token"] = f.identity(r.Form.Get("client_id"), f.pending.nonce)
		}
		result = body
	case "/.well-known/jwks.json":
		result = map[string]any{"keys": []any{map[string]string{"kty": "RSA", "kid": "fixture", "alg": "RS256", "n": base64.RawURLEncoding.EncodeToString(f.key.N.Bytes()), "e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(f.key.E)).Bytes())}}}
	case "/api/accounts/oauth/revoke":
		_ = r.ParseForm()
		f.revocations++
		code = f.revokeCode
		f.lastExchange = r.PostForm
	default:
		return nil, errors.New("unexpected endpoint")
	}
	data, _ := json.Marshal(result)
	return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(data)))}, nil
}
func (f *chatGPTAccountFixture) begin(account string) url.Values {
	f.t.Helper()
	location, err := f.start(context.Background(), account)
	if err != nil {
		f.t.Fatal(err)
	}
	u, err := url.Parse(location)
	if err != nil || u.Host != "auth.openai.com" || u.Path != "/api/accounts/authorize" {
		f.t.Fatalf("invalid sign-in URL: %v", err)
	}
	return u.Query()
}
func (f *chatGPTAccountFixture) finish(args url.Values) int {
	f.t.Helper()
	req := httptest.NewRequest("GET", "http://127.0.0.1:54321/auth/callback?"+args.Encode(), nil)
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, req)
	return w.Code
}
func (f *chatGPTAccountFixture) connected(clientID string, account string) url.Values {
	f.t.Helper()
	query := f.begin(account)
	if f.finish(url.Values{"state": {query.Get("state")}, "code": {"fixture"}, "client_id": {clientID}}) != 200 {
		f.t.Fatalf("did not connect: %#v", f.status(context.Background()))
	}
	return query
}
func TestAssistantChatGPTAccountRegistrationReconnectAndConsent(t *testing.T) {
	f := chatGPTFixture(t)
	q := f.connected("oaiapp_fixture", "")
	state := f.status(t.Context())
	if q.Get("client_id") != "dynamic_agent_client" || q.Get("agent_name_hint") != "Rancher Runway" || q.Get("redirect_uri") != f.lastExchange.Get("redirect_uri") || !strings.HasPrefix(q.Get("ext_agent_host_id"), "urn:uuid:") {
		t.Fatal("incorrect first-time authorization")
	}
	hash := sha256.Sum256([]byte(f.lastExchange.Get("code_verifier")))
	if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") != base64.RawURLEncoding.EncodeToString(hash[:]) || f.lastExchange.Get("client_id") != "oaiapp_fixture" {
		t.Fatal("failed PKCE or used incorrect client for exchange")
	}
	if state.State != "connected" || len(state.Accounts) != 1 || !strings.Contains(state.Account, "qa@example.test") {
		t.Fatal(state)
	}
	raw, err := os.ReadFile(filepath.Join(f.root, "accounts.json"))
	if err != nil || strings.Contains(string(raw), "secret-") {
		t.Fatal("credentials entered the local account list")
	}
	if err = f.forget(t.Context()); err != nil || f.revocations != 1 || f.lastExchange.Get("token") != "secret-renewable" || f.lastExchange.Get("client_id") != "oaiapp_fixture" {
		t.Fatal("renewable session did not end")
	}
	next := f.begin("")
	if next.Get("client_id") != "oaiapp_fixture" || next.Has("agent_name_hint") || next.Get("ext_agent_host_id") != q.Get("ext_agent_host_id") || next.Get("nonce") == q.Get("nonce") || next.Get("state") == q.Get("state") {
		t.Fatal("returning account or attempt identity lost")
	}
	f.scope = "openid email"
	if f.finish(url.Values{"state": {next.Get("state")}, "code": {"again"}}) != 200 || !f.status(t.Context()).PlanDisabled || f.provider(t.Context()).Configured {
		t.Fatal("identity-only registration could chat")
	}
	if _, err := f.accessToken(t.Context()); err == nil {
		t.Fatal("missing scope authorized inference")
	}
	if consent := f.begin(""); consent.Get("prompt") != "consent" || consent.Get("client_id") != "oaiapp_fixture" {
		t.Fatal("identity-only consent recovery lost registration")
	}
}
func TestAssistantChatGPTRejectedAndReplacedCallbacks(t *testing.T) {
	f := chatGPTFixture(t)
	old := f.begin("")
	oldHandler := f.handler
	newer := f.begin("")
	if old.Get("state") == newer.Get("state") {
		t.Fatal("state reused")
	}
	req := httptest.NewRequest("GET", old.Get("redirect_uri")+"?state="+old.Get("state")+"&code=old", nil)
	w := httptest.NewRecorder()
	oldHandler.ServeHTTP(w, req)
	if w.Code != 400 || f.status(t.Context()).State != "pending" {
		t.Fatal("old callback displaced current attempt")
	}
	if f.finish(url.Values{"code": {"invalid"}, "state": {"wrong"}}) != 400 || f.exchanges != 0 {
		t.Fatal("invalid state was consumed")
	}
	if f.finish(url.Values{"error": {"access_denied"}, "state": {newer.Get("state")}}) != 400 || f.exchanges != 0 || f.pending != nil {
		t.Fatal("declined consent triggered exchange")
	}
	q := f.begin("")
	if f.finish(url.Values{"code": {"1"}, "state": {q.Get("state")}}) != 400 || f.exchanges != 0 {
		t.Fatal("missing client ID exchanged")
	}
}
func TestAssistantChatGPTOIDCIdentityBindings(t *testing.T) {
	f := chatGPTFixture(t)
	f.connected("oaiapp_original", "")
	before := f.credential[chatGPTProfileID("oaiapp_original")]
	for name, change := range map[string]func(map[string]any){
		"subject":          func(c map[string]any) { c["sub"] = "other-user" },
		"audience":         func(c map[string]any) { c["aud"] = "another-app" },
		"nonce":            func(c map[string]any) { c["nonce"] = "stale" },
		"issuer":           func(c map[string]any) { c["iss"] = "https://elsewhere.test" },
		"expiration":       func(c map[string]any) { c["exp"] = time.Now().Add(-time.Minute).Unix() },
		"authorized party": func(c map[string]any) { c["aud"] = []string{"oaiapp_original", "other"}; c["azp"] = "other" },
	} {
		t.Run(name, func(t *testing.T) {
			f.modify = change
			q := f.begin("")
			code := f.finish(url.Values{"state": {q.Get("state")}, "code": {"x"}})
			if code != 400 || f.credential[chatGPTProfileID("oaiapp_original")] != before {
				t.Fatal("incorrect identity was accepted")
			}
		})
	}
	f.modify = nil
	id := f.identity("oaiapp_original", "expected")
	parts := strings.Split(id, ".")
	parts[2] = base64.RawURLEncoding.EncodeToString([]byte("invalid"))
	if _, err := verifyChatGPTIdentity(t.Context(), f.httpClient(), strings.Join(parts, "."), "oaiapp_original", "expected"); err == nil {
		t.Fatal("unsigned identity accepted")
	}
	q := f.begin("")
	if f.finish(url.Values{"state": {q.Get("state")}, "code": {"x"}, "client_id": {"different-client"}}) != 400 {
		t.Fatal("returning account replaced its client ID")
	}
}
func TestAssistantChatGPTTwoRegistrationsAndRotatingSession(t *testing.T) {
	f := chatGPTFixture(t)
	f.connected("oaiapp_first", "")
	first := f.status(t.Context()).AccountID
	f.connected("oaiapp_second", "new")
	status := f.status(t.Context())
	if status.AccountID == first || len(status.Accounts) != 2 || status.Accounts[0].Label == status.Accounts[1].Label {
		t.Fatal("separate workspaces merged")
	}
	if err := f.forget(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.credential[first]; !ok {
		t.Fatal("signing out one workspace removed the other")
	}
	f.connected("oaiapp_first", first)
	stale := chatGPTTokenSet{AccessToken: "old", RefreshToken: "original", Scope: chatGPTPlanScope, Expires: time.Now().Add(-time.Minute)}
	if _, _, err := f.credentials(t.Context(), "write", first, stale); err != nil {
		t.Fatal(err)
	}
	another := &assistantChatGPT{root: f.root, keyring: f.keyring, client: f.client}
	var wg sync.WaitGroup
	for _, s := range []*assistantChatGPT{f.assistantChatGPT, another} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tok, err := s.accessToken(t.Context())
			if err != nil || tok != "rotated-access" {
				t.Errorf("refresh result %v", err)
			}
		}()
	}
	wg.Wait()
	if f.refreshes != 1 || f.lastExchange.Get("client_id") != "oaiapp_first" {
		t.Fatal("concurrent refresh lost its registration or ran twice")
	}
	f.revokeCode = 500
	if err := f.forget(t.Context()); err != nil || strings.Contains(f.credential[first], "rotated-access") || !strings.Contains(f.status(t.Context()).Detail, "not confirmed") {
		t.Fatal("offline revocation did not clear the local connection")
	}
}
