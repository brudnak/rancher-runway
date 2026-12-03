package test

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

type chatGPTAttempt struct {
	state, nonce, verifier, redirect string
	clientID, subject                string
	busy                             bool
	stop                             func()
	timer                            *time.Timer
	cancel                           context.CancelFunc
}
type chatGPTAccountOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}
type chatGPTStatus struct {
	PlanDisabled bool                   `json:"planDisabled,omitempty"`
	State        string                 `json:"state"`
	Detail       string                 `json:"detail,omitempty"`
	Account      string                 `json:"account,omitempty"`
	AccountID    string                 `json:"accountId,omitempty"`
	Accounts     []chatGPTAccountOption `json:"accounts,omitempty"`
}
type assistantChatGPT struct {
	mu          sync.Mutex
	client      *http.Client
	root        string
	keyring     func(context.Context, string, string, string, string) (string, error)
	listen      func(http.Handler) (string, func(), error)
	volatile    map[string]chatGPTTokenSet
	pending     *chatGPTAttempt
	detail      string
	failed      bool
	retryClient string
	nextChat    uint64
	activeChats map[uint64]context.CancelFunc
}

func (s *assistantChatGPT) httpClient() *http.Client {
	client := http.Client{Timeout: 90 * time.Second}
	if s.client != nil {
		client = *s.client
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &client
}
func (s *assistantChatGPT) status(ctx context.Context) chatGPTStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := chatGPTStatus{State: "idle", Detail: s.detail}
	index, err := s.index()
	if err != nil {
		return chatGPTStatus{State: "error", Detail: err.Error()}
	}
	for _, p := range index.Profiles {
		out.Accounts = append(out.Accounts, chatGPTAccountOption{p.ID, p.label()})
	}
	profile := index.profile(index.Active)
	if profile.ID != "" {
		out.AccountID = profile.ID
		out.Account = profile.label()
		_, ok, err := s.credentials(ctx, "exists", profile.ID, chatGPTTokenSet{})
		if err != nil {
			out.State = "error"
			out.Detail = err.Error()
		} else if ok && profile.PlanDisabled {
			out.PlanDisabled = true
			if out.Detail == "" {
				out.Detail = "You signed in to ChatGPT. Enable plan usage to send messages with this account."
			}
		} else if ok {
			out.State = "connected"
		}
	}
	if s.pending != nil {
		out.State = "pending"
	} else if s.failed && out.State != "connected" {
		out.State = "error"
	}
	return out
}
func (s *assistantChatGPT) provider(ctx context.Context) assistantProviderStatus {
	st := s.status(ctx)
	source := "none"
	if st.State == "connected" {
		source = "session"
		if s.persistentTokens() {
			source = "keychain"
		}
	}
	return assistantProviderStatus{ID: "chatgpt", Configured: st.State == "connected", Source: source, Warning: st.Detail}
}
func (s *assistantChatGPT) handle(w http.ResponseWriter, r *http.Request, req assistantRequest) {
	ctx := r.Context()
	switch req.Action {
	case "chatgpt-start":
		location, err := s.start(ctx, req.Account)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]string{"url": location})
	case "chatgpt-status":
		writeJSON(w, s.status(ctx))
	case "chatgpt-forget":
		if err := s.forget(ctx); err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		writeJSON(w, s.status(ctx))
	}
}

func chatGPTRandom() string {
	var bytes [32]byte
	_, _ = rand.Read(bytes[:])
	return base64.RawURLEncoding.EncodeToString(bytes[:])
}
func newChatGPTHost() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("urn:uuid:%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
func listenChatGPTCallback(handler http.Handler) (string, func(), error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", nil, errors.New("Runway could not start its local ChatGPT sign-in callback. Try again")
	}
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 45 * time.Second, MaxHeaderBytes: 16 << 10}
	go func() { _ = server.Serve(listener) }()
	return "http://" + listener.Addr().String() + "/auth/callback", func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = server.Shutdown(ctx)
		}()
	}, nil
}
func (s *assistantChatGPT) stopAttempt() {
	a := s.pending
	if a == nil {
		return
	}
	s.pending = nil
	if a.timer != nil {
		a.timer.Stop()
	}
	if a.cancel != nil {
		a.cancel()
	}
	a.stop()
}

func (s *assistantChatGPT) start(ctx context.Context, account string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := s.lockProfiles(ctx)
	if err != nil {
		return "", err
	}
	defer unlock()
	index, err := s.index()
	if err != nil {
		return "", err
	}
	if index.Host == "" {
		index.Host = newChatGPTHost()
		if err = s.saveIndex(index); err != nil {
			return "", err
		}
	}
	if account == "" {
		account = index.Active
	}
	selected := index.profile(account)
	if account != "" && account != "new" && selected.ID == "" {
		return "", errors.New("Choose a saved ChatGPT account or add a new one")
	}
	s.stopAttempt()
	a := &chatGPTAttempt{state: chatGPTRandom(), nonce: chatGPTRandom(), verifier: chatGPTRandom(), subject: selected.Subject, clientID: selected.ClientID}
	if account != "new" && a.clientID == "" {
		a.clientID = s.retryClient
	}
	challenge := sha256.Sum256([]byte(a.verifier))
	listen := s.listen
	if listen == nil {
		listen = listenChatGPTCallback
	}
	a.redirect, a.stop, err = listen(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { s.callback(a, w, r) }))
	if err != nil {
		return "", err
	}
	s.pending = a
	s.failed = false
	s.detail = ""
	a.timer = time.AfterFunc(5*time.Minute, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.pending == a {
			s.stopAttempt()
			s.failed = true
			s.detail = "ChatGPT sign-in expired. Start again."
		}
	})
	query := url.Values{"response_type": {"code"}, "scope": {"openid profile email offline_access resource.invoke " + chatGPTPlanScope}, "resource": {chatGPTResource}, "ext_agent_host_id": {index.Host}, "state": {a.state}, "nonce": {a.nonce}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])}, "redirect_uri": {a.redirect}}
	if a.clientID == "" {
		query.Set("client_id", "dynamic_agent_client")
		query.Set("agent_name_hint", "Rancher Runway")
	} else {
		query.Set("client_id", a.clientID)
		if selected.PlanDisabled {
			query.Set("prompt", "consent")
		}
		if selected.Email != "" {
			query.Set("login_hint", selected.Email)
		}
	}
	return chatGPTOAuthBase + "/authorize?" + query.Encode(), nil
}

func (s *assistantChatGPT) callback(a *chatGPTAttempt, w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if r.Method != http.MethodGet || r.URL.Path != "/auth/callback" {
		http.NotFound(w, r)
		return
	}
	s.mu.Lock()
	redirect, _ := url.Parse(a.redirect)
	query := r.URL.Query()
	if s.pending != a || a.busy || redirect.Host != r.Host || subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(a.state)) != 1 {
		s.mu.Unlock()
		http.Error(w, "This sign-in request is no longer valid. Return to Runway.", http.StatusBadRequest)
		return
	}
	a.busy = true
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	a.cancel = cancel
	s.mu.Unlock()
	profile, tok, err := s.complete(ctx, a, query)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending != a {
		http.Error(w, "This sign-in was canceled. Return to Runway.", http.StatusBadRequest)
		return
	}
	if err == nil {
		err = s.storeVerified(ctx, profile, tok)
	}
	if errors.Is(err, errChatGPTGrant) && a.clientID == "" {
		s.retryClient = query.Get("client_id")
	}
	s.stopAttempt()
	if err != nil {
		s.failed = true
		s.detail = err.Error()
		http.Error(w, "Sign-in did not finish. Return to Runway for details.", http.StatusBadRequest)
		return
	}
	s.cancelChats()
	s.failed = false
	s.detail = ""
	s.retryClient = ""
	if profile.PlanDisabled {
		_, _ = w.Write([]byte("Signed in. Return to Rancher Runway to choose how to enable chat. You can close this tab."))
		return
	}
	_, _ = w.Write([]byte("ChatGPT is connected. Return to Rancher Runway. You can close this tab."))
}

func (s *assistantChatGPT) complete(ctx context.Context, a *chatGPTAttempt, q url.Values) (chatGPTProfile, chatGPTTokenSet, error) {
	var profile chatGPTProfile
	var empty chatGPTTokenSet
	if q.Get("error") != "" {
		return profile, empty, errors.New("ChatGPT sign-in was declined or canceled. Your previous connection is still available if you had one")
	}
	clientID := q.Get("client_id")
	if clientID == "" {
		clientID = a.clientID
	}
	if clientID == "" || clientID == "dynamic_agent_client" || len(clientID) > 256 || (a.clientID != "" && a.clientID != clientID) || q.Get("code") == "" {
		return profile, empty, errors.New("ChatGPT returned an incomplete or different account registration. Start sign-in again")
	}
	client := s.httpClient()
	tok, err := chatGPTExchange(ctx, client, url.Values{"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {q.Get("code")}, "code_verifier": {a.verifier}, "redirect_uri": {a.redirect}, "resource": {chatGPTResource}})
	if err != nil {
		return profile, empty, err
	}
	claims, err := verifyChatGPTIdentity(ctx, client, tok.IDToken, clientID, a.nonce)
	if err != nil {
		return profile, empty, err
	}
	if a.subject != "" && claims.Subject != a.subject {
		return profile, empty, errors.New("ChatGPT returned a different user for the selected connection. Choose Add account to use another one")
	}
	profile = chatGPTProfile{PlanDisabled: !slices.Contains(strings.Fields(tok.Scope), chatGPTPlanScope), ID: chatGPTProfileID(clientID), Subject: claims.Subject, Email: claims.Email, ClientID: clientID}
	return profile, tok.chatGPTTokenSet, nil
}

func (s *assistantChatGPT) cancelChats() {
	for _, cancel := range s.activeChats {
		cancel()
	}
}

func (s *assistantChatGPT) forget(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failed = false
	s.detail = ""
	s.retryClient = ""
	if s.pending != nil {
		s.stopAttempt()
		return nil
	}
	s.cancelChats()
	unlock, err := s.lockProfiles(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	index, err := s.index()
	if err != nil {
		return err
	}
	p := index.profile(index.Active)
	if p.ID == "" {
		return nil
	}
	tok, ok, err := s.credentials(ctx, "read", p.ID, chatGPTTokenSet{})
	if err != nil {
		return err
	}
	if ok && tok.RefreshToken != "" {
		revokeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		confirmed := false
		for attempt := 0; attempt < 2; attempt++ {
			resp, e := chatGPTOAuthPost(revokeCtx, s.httpClient(), "/oauth/revoke", url.Values{"token": {tok.RefreshToken}, "token_type_hint": {"refresh_token"}, "client_id": {p.ClientID}})
			if e == nil {
				resp.Body.Close()
				confirmed = resp.StatusCode == http.StatusOK
				if confirmed || resp.StatusCode < 500 {
					break
				}
			}
			if attempt == 0 {
				select {
				case <-time.After(200 * time.Millisecond):
				case <-revokeCtx.Done():
				}
			}
		}
		cancel()
		if !confirmed {
			s.detail = "Signed out locally. Remote revocation was not confirmed. You can disconnect Runway in ChatGPT settings."
		}
	}
	clearCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	_, _, err = s.credentials(clearCtx, "delete", p.ID, chatGPTTokenSet{})
	return err
}

func (s *assistantChatGPT) accessToken(ctx context.Context) (string, error) {
	unlock, err := s.lockProfiles(ctx)
	if err != nil {
		return "", err
	}
	defer unlock()
	index, err := s.index()
	if err != nil {
		return "", err
	}
	p := index.profile(index.Active)
	if p.ID == "" {
		return "", assistantError(http.StatusUnauthorized, "Connect a ChatGPT account before sending a message")
	}
	tok, ok, err := s.credentials(ctx, "read", p.ID, chatGPTTokenSet{})
	if err != nil {
		return "", err
	}
	if !ok || !slices.Contains(strings.Fields(tok.Scope), chatGPTPlanScope) {
		return "", assistantError(http.StatusUnauthorized, "Connect ChatGPT and enable plan usage before sending a message")
	}
	if time.Until(tok.Expires) > time.Minute {
		return tok.AccessToken, nil
	}
	if tok.RefreshToken == "" {
		if time.Now().Before(tok.Expires) {
			return tok.AccessToken, nil
		}
		_, _, _ = s.credentials(ctx, "delete", p.ID, chatGPTTokenSet{})
		return "", assistantError(http.StatusUnauthorized, "Your ChatGPT session expired. Reconnect to continue")
	}
	updated, err := chatGPTExchange(ctx, s.httpClient(), url.Values{"grant_type": {"refresh_token"}, "client_id": {p.ClientID}, "resource": {chatGPTResource}, "refresh_token": {tok.RefreshToken}})
	if err != nil {
		if errors.Is(err, errChatGPTGrant) {
			_, _, _ = s.credentials(ctx, "delete", p.ID, chatGPTTokenSet{})
			return "", assistantError(http.StatusUnauthorized, err.Error())
		}
		return "", err
	}
	if updated.Scope == "" {
		updated.Scope = tok.Scope
	}
	if !slices.Contains(strings.Fields(updated.Scope), chatGPTPlanScope) {
		_, _, _ = s.credentials(ctx, "delete", p.ID, chatGPTTokenSet{})
		return "", assistantError(http.StatusForbidden, "ChatGPT plan usage is no longer enabled. Reconnect to grant access")
	}
	if updated.RefreshToken == "" {
		updated.RefreshToken = tok.RefreshToken
	}
	if _, _, err = s.credentials(ctx, "write", p.ID, updated.chatGPTTokenSet); err != nil {
		return "", err
	}
	return updated.AccessToken, nil
}
func (s *assistantChatGPT) chat(ctx context.Context, req assistantRequest) (string, error) {
	s.mu.Lock()
	token, err := s.accessToken(ctx)
	if err != nil {
		s.mu.Unlock()
		return "", err
	}
	chatCtx, cancel := context.WithCancel(ctx)
	if s.activeChats == nil {
		s.activeChats = make(map[uint64]context.CancelFunc)
	}
	s.nextChat++
	id := s.nextChat
	s.activeChats[id] = cancel
	s.mu.Unlock()
	defer func() { cancel(); s.mu.Lock(); delete(s.activeChats, id); s.mu.Unlock() }()
	return chatGPTPlanReply(chatCtx, s.httpClient(), token, req)
}
