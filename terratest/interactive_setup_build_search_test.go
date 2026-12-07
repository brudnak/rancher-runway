package test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestInteractiveSetupBuildIdentitySearch(t *testing.T) {
	const hash = "abcdef0"
	now := time.Now().UTC()
	row := func(version string, age int) string {
		return fmt.Sprintf("| `%s` | `prime-head` | %s | Image built | Clean | `v0.12.1` | - | checked | [open](tag.md) |\n", version, now.AddDate(0, 0, -age).Format("2006-01-02"))
	}
	const root = "/brudnak/webhook-ranch-hand/main/"
	resources := map[string]string{
		"README.md":               "### Prime heads\n[open](reports/v2.16/v2.16.0-3456789-head.md)\n[open](reports/v2.17/v2.17.0-4567890-head.md)\n[open](reports/v2.18/v2.18.0-5678901-head.md)\n",
		"reports/v2.16/README.md": row("v2.16.2-abcdef0-head", 3) + row("v2.16.0-abcdef0-head", 55),
		"reports/v2.17/README.md": row("v2.17.0-0123456-head", 0) + row("v2.17.0-abcdef0-head", 1),
	}
	var mu sync.Mutex
	calls := map[string]int{}
	s := &interactiveServer{token: "test-token"}
	s.buildIndex.client = &http.Client{Transport: rancherPlanRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		path := strings.TrimPrefix(r.URL.Path, root)
		mu.Lock()
		defer mu.Unlock()
		calls[path]++
		if r.URL.Host != "raw.githubusercontent.com" || (path != "README.md" && !strings.HasSuffix(path, "/README.md")) {
			t.Errorf("unexpected external fetch: %s", r.URL)
		}
		body, ok := resources[path]
		if !ok {
			return nil, fmt.Errorf("source unavailable")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	mux := http.NewServeMux()
	s.registerHandlersAt(mux, nil, "/setup")
	search := func(query string, status int) setupBuildIndexResponse {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/setup/api/rancher-builds?token=test-token&catalog=1&"+query, nil))
		if w.Code != status {
			t.Fatalf("%s: %d: %s", query, w.Code, w.Body.String())
		}
		var page setupBuildIndexResponse
		if status == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
				t.Fatal(err)
			}
		}
		return page
	}

	for _, bad := range []string{"identity=", "identity=abc123", "identity=2." + strings.Repeat("9", 128) + ".0-abcdef0", "identity=XXabcdef0", "identity=abcdef0&line=2.17", "identity=abcdef0&q=other", "identity=v2.17.0-head"} {
		search(bad, 400)
	}
	if len(calls) != 0 {
		t.Fatal("invalid query reached the catalog")
	}
	tag := search("identity=2.16.2-ABCDEF0-head&days=7", 200)
	if tag.Total != 1 || tag.Builds[0].Version != "v2.16.2-abcdef0-head" || len(calls) != 1 || calls["reports/v2.16/README.md"] != 1 {
		t.Fatalf("a tag should address a single release line: %+v, %v", tag, calls)
	}
	partial := search("identity="+hash+strings.Repeat("0", 33)+"&days=7&limit=1", 200)
	if partial.Total != 2 || !partial.More || partial.NextOffset != 1 || partial.Builds[0].Line != "2.17" || len(partial.Warnings) != 1 {
		t.Fatalf("unexpected prefix matches across release lines: %+v", partial)
	}
	page := search("identity=abcdef0&days=7&limit=1&offset=1", 200)
	if page.More || len(page.Builds) != 1 || page.Builds[0].Line != "2.16" {
		t.Fatalf("incorrect second page: %+v", page)
	}
	all := search("identity=abcdef0&days=0", 200)
	if all.Total != 3 || all.Builds[2].Version != "v2.16.0-abcdef0-head" {
		t.Fatalf("all dates lost an older match: %+v", all)
	}
	status := search("identity=abcdef0ffff&days=0", 200)
	if status.Total != 3 || status.Builds[0].Reference != "" {
		t.Fatal("prefix-only index evidence should not claim a verified reference")
	}
	// Refresh falls back to the last good line document and includes recovered lines.
	delete(resources, "reports/v2.17/README.md")
	resources["reports/v2.18/README.md"] = row("v2.18.0-abcdef0-head", 0)
	retry := search("identity=abcdef0&days=7&refresh=1", 200)
	if !retry.Stale || len(retry.Warnings) != 0 || retry.Total != 3 || retry.Builds[0].Line != "2.18" {
		t.Fatalf("refresh did not surface stale and recovered lines: %+v", retry)
	}
	search("identity=v2.11.0-abcdef0&days=0", 502)
}
