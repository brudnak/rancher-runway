package test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestAssistantNotesRoundTripLimitsAndSearch(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Assistant")
	s := assistantNotes{root: dir}
	run := func(req assistantRequest) assistantNotesResult {
		t.Helper()
		got, err := s.action(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	list := assistantRequest{Action: "notes-list"}
	empty := run(list)
	if empty.Total != 0 || empty.Notes == nil || empty.Limit != 50 || empty.MaxChars != 1000 {
		t.Fatalf("bad empty list: %#v", empty)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("reading empty notes created their directory")
	}
	add := func(text string) assistantNotesResult { return run(assistantRequest{Action: "notes-save", Text: text}) }
	n := add("  Verify QA\r\non Linux  ").Notes[0]
	if n.ID == "" || n.Revision == "" || n.Text != "Verify QA\non Linux" || n.UpdatedAt.IsZero() {
		t.Fatal("missing normalized note")
	}
	if got := add("Verify   QA on Linux"); got.Total != 1 || got.Notes[0].Revision != n.Revision {
		t.Fatal("repeated creation duplicated or rewrote a note")
	}
	full := strings.Repeat("🌲", 1000)
	add(full)
	if _, err := s.action(context.Background(), assistantRequest{Action: "notes-save", Text: full + "x"}); err == nil {
		t.Fatal("exceeded Unicode limit")
	}
	for _, private := range []string{"Bearer credentials: Authorization: Bearer example_token", "API_KEY=private-unpublished", "sk-proj-1234567890123456", "-----BEGIN PRIVATE KEY-----\nexample", "token-abcd:qwerty"} {
		if _, err := s.action(context.Background(), assistantRequest{Action: "notes-save", Text: private}); err == nil {
			t.Fatalf("stored credential pattern: %s", private[:5])
		}
	}
	restart := assistantNotes{root: dir}
	got, err := restart.action(context.Background(), assistantRequest{Action: "notes-list", Query: "linux qa"})
	if err != nil || got.Total != 2 || len(got.Notes) != 1 || got.Notes[0] != n {
		t.Fatalf("after restart %v %#v", err, got)
	}
	if runtime.GOOS != "windows" {
		for path, mode := range map[string]os.FileMode{dir: 0700, filepath.Join(dir, "notes.json"): 0600, filepath.Join(dir, "notes.lock"): 0600} {
			info, err := os.Stat(path)
			if err != nil || info.Mode().Perm() != mode {
				t.Fatalf("wrong permissions for %s", path)
			}
		}
	}
	for i := 2; i < assistantNoteLimit; i++ {
		add(fmt.Sprintf("Unique %d", i))
	}
	if _, err := s.action(context.Background(), assistantRequest{Action: "notes-save", Text: "one too many"}); err == nil {
		t.Fatal("silently exceeded limit")
	}
	if got := add(full); got.Total != assistantNoteLimit {
		t.Fatal("duplicate failed at capacity")
	}
}

func TestAssistantNotesCompareAndSwapAndRetry(t *testing.T) {
	s := assistantNotes{root: t.TempDir()}
	ctx := context.Background()
	initial, err := s.action(ctx, assistantRequest{Action: "notes-save", Text: "first"})
	if err != nil {
		t.Fatal(err)
	}
	n := initial.Notes[0]
	edit := assistantRequest{Action: "notes-save", ID: n.ID, Revision: n.Revision, Text: "first revision"}
	newer, err := s.action(ctx, edit)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.action(ctx, edit); err != nil || got.Notes[0] != newer.Notes[0] {
		t.Fatal("ambiguous edit retry overwrote the note")
	}
	edit.Text = "from a stale window"
	var status *assistantHTTPError
	if _, err = s.action(ctx, edit); !errors.As(err, &status) || status.code != http.StatusConflict {
		t.Fatalf("stale edit returned %v", err)
	}
	remove := assistantRequest{Action: "notes-delete", ID: n.ID, Revision: n.Revision}
	if _, err = s.action(ctx, remove); !errors.As(err, &status) || status.code != http.StatusConflict {
		t.Fatalf("stale delete returned %v", err)
	}
	remove.Revision = newer.Notes[0].Revision
	for range 2 {
		got, err := s.action(ctx, remove)
		if err != nil || got.Total != 0 {
			t.Fatalf("delete/retry: %v %#v", err, got)
		}
	}
	if _, err = s.action(ctx, edit); !errors.As(err, &status) || status.code != http.StatusConflict {
		t.Fatal("stale edit revived deleted note")
	}
}

func TestAssistantNotesSeparateProcesses(t *testing.T) {
	if dir := os.Getenv("RUNWAY_NOTES_TEST_CHILD_DIRECTORY"); dir != "" {
		s := assistantNotes{root: dir}
		_, err := s.action(context.Background(), assistantRequest{Action: "notes-save", Text: os.Getenv("RUNWAY_NOTES_TEST_CHILD_TEXT")})
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	dir := t.TempDir()
	var wg sync.WaitGroup
	for _, str := range []string{"One", "Two", "Three", "Four"} {
		wg.Go(func() {
			cmd := exec.Command(os.Args[0], "-test.run=^TestAssistantNotesSeparateProcesses$")
			cmd.Env = append(os.Environ(), "RUNWAY_NOTES_TEST_CHILD_DIRECTORY="+dir, "RUNWAY_NOTES_TEST_CHILD_TEXT="+str)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("child failed: %v %s", err, out)
			}
		})
	}
	wg.Wait()
	s := assistantNotes{root: dir}
	got, err := s.action(context.Background(), assistantRequest{Action: "notes-list"})
	if err != nil || got.Total != 4 {
		t.Fatalf("concurrent updates lost: %v %#v", err, got)
	}
}

func TestAssistantNotesRefusesArbitraryPathAndPreservesUnreadableStore(t *testing.T) {
	dir := t.TempDir()
	s, _, _ := assistantFixture(t)
	s.notes.root = dir
	panel := &localControlPanel{token: "test-token"}
	panel.assistantOnce.Do(func() { panel.assistant = s })
	handler := panel.handler()
	post := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "http://runway.test/api/assistant", strings.NewReader(body))
		req.Header.Set("X-Control-Panel-Token", "test-token")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}
	if w := post(`{"action":"notes-list","path":"/example"}`); w.Code != 400 {
		t.Fatalf("client-selected path accepted: %d", w.Code)
	}
	if w := post(`{"action":"notes-save","text":"My explicit note"}`); w.Code != 200 || !strings.Contains(w.Body.String(), "My explicit note") {
		t.Fatalf("normal route: %d %s", w.Code, w.Body.String())
	}
	path := filepath.Join(dir, "notes.json")
	bad := []byte(`{"version":3,"notes":[]}`)
	if err := os.WriteFile(path, bad, 0600); err != nil {
		t.Fatal(err)
	}
	if w := post(`{"action":"notes-save","text":"cannot overwrite"}`); w.Code != 500 {
		t.Fatalf("replaced unreadable store: %d", w.Code)
	}
	preserved, err := os.ReadFile(path)
	if err != nil || string(preserved) != string(bad) {
		t.Fatal("unknown newer data changed")
	}
}

func TestAssistantChatIncludesSavedNoteOnlyWhenExplicitlyAttached(t *testing.T) {
	s, _, _ := assistantFixture(t)
	s.notes.root = t.TempDir()
	note := "Use three downstream worker nodes."
	if _, err := s.notes.action(context.Background(), assistantRequest{Action: "notes-save", Text: note}); err != nil {
		t.Fatal(err)
	}
	s.keys["openai"] = "test-key"
	var payload string
	s.client.Transport = testLabRoundTrip(func(req *http.Request) (*http.Response, error) {
		b, err := io.ReadAll(req.Body)
		if err != nil {
			t.Fatal(err)
		}
		payload = string(b)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"output":[{"type":"message","content":[{"type":"output_text","text":"answer"}]}]}`))}, nil
	})
	req := assistantRequest{Messages: []assistantMessage{{"user", "Which tests should I run?"}}}
	for _, attach := range []bool{false, true} {
		if attach {
			req.Context = note
		}
		_, err := s.providerChat(context.Background(), assistantProviders[0], req)
		if err != nil || strings.Contains(payload, note) != attach {
			t.Fatalf("selection was not respected: attached=%v, err=%v", attach, err)
		}
	}
	got, err := s.notes.action(context.Background(), assistantRequest{Action: "notes-list"})
	if err != nil || got.Total != 1 || got.Notes[0].Text != note {
		t.Fatal("chat unexpectedly wrote into saved notes")
	}
}
