package test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestTestLabGitHubWorkflowsUsesOnlyConnectedPrivateRepository(t *testing.T) {
	s := testLabFixture(t)
	s.credential.AccessToken = "fixture-token"
	s.library.GitHub.Repository = "fixture/qa"
	var paths []string
	repoResponse := `{"full_name":"fixture/qa","private":true}`
	status := http.StatusOK
	s.client = &http.Client{Transport: testLabRoundTrip(func(r *http.Request) (*http.Response, error) {
		paths = append(paths, r.URL.RequestURI())
		if r.Method != http.MethodGet || r.URL.Host != "api.github.com" {
			t.Fatalf("unexpected workflow operation: %s %s", r.Method, r.URL)
		}
		body, code := repoResponse, http.StatusOK
		switch r.URL.RequestURI() {
		case "/repos/fixture/qa":
		case "/repos/fixture/qa/actions/workflows?per_page=100":
			body, code = `{"total_count":1,"workflows":[{"id":7,"name":"Validation","path":".github/workflows/test.yml","state":"active"}]}`, status
		default:
			t.Fatalf("unexpected path %s", r.URL)
		}
		return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	load := func(repo string) (any, error) {
		return s.githubAction(context.Background(), testLabRequest{Action: "github-workflows", Repository: repo})
	}
	if _, err := load("fixture/other"); err == nil || len(paths) != 0 {
		t.Fatalf("stale repository made a request: %v", paths)
	}
	result, err := load("fixture/qa")
	data, _ := json.Marshal(result)
	if err != nil || len(paths) != 2 || !strings.Contains(string(data), ".github/workflows/test.yml") {
		t.Fatalf("workflow list: %s %v %v", data, err, paths)
	}
	status = http.StatusForbidden
	if _, err = load("fixture/qa"); err == nil || !strings.Contains(err.Error(), "Actions read permission") {
		t.Fatalf("missing permission recovery: %v", err)
	}
	repoResponse = `{"full_name":"fixture/qa","private":false}`
	paths = nil
	if _, err = load("fixture/qa"); err == nil || len(paths) != 1 {
		t.Fatalf("changed repository eligibility: %v %v", paths, err)
	}
}
