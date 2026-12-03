package test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestTestLabGitHubWorkflowReviewRoute(t *testing.T) {
	const workflowPath = ".github/workflows/QA checks.yml"
	const defaultBranch = "release/qa+ci"
	const repoURI = "/repos/fixture/qa"
	const workflowURI = repoURI + "/actions/workflows/7"
	const sourceURI = repoURI + "/contents/.github/workflows/QA%20checks.yml?ref=release%2Fqa%2Bci"
	for _, tc := range []struct {
		name           string
		source         string
		manual         bool
		inputs         []testLabWorkflowInput
		disabled       bool
		deniedURI      string
		deniedStatus   int
		wantPermission string
	}{
		{name: "scalar", source: "on: workflow_dispatch", manual: true},
		{name: "sequence", source: "on: [pull_request, workflow_dispatch]", manual: true},
		{name: "empty mapping event", source: "on:\n  workflow_dispatch:", manual: true},
		{name: "scalar alias", source: "env: {EVENT: &manual workflow_dispatch}\non: *manual", manual: true},
		{name: "sequence event alias", source: "env: {EVENT: &manual workflow_dispatch}\non: [push, *manual]", manual: true},
		{name: "aliased push", source: "env: {EVENT: &workflow_dispatch push}\non: [*workflow_dispatch]"},
		{name: "mapping event alias", source: "env: {EVENT: &manual workflow_dispatch}\non:\n  ? *manual\n  : {inputs: {target: {required: true}}}", manual: true, inputs: []testLabWorkflowInput{{Name: "target", Required: true}}},
		{
			name: "mapping inputs", manual: true,
			source: `on:
  push:
  workflow_dispatch:
    inputs:
      target:
        required: true
      notes:
        type: string
      verbose:
        required: false`,
			inputs: []testLabWorkflowInput{{Name: "notes"}, {Name: "target", Required: true}, {Name: "verbose"}},
		},
		{name: "push only", source: "name: workflow_dispatch\non: push"},
		{name: "disabled skips source", disabled: true},
		{name: "Actions forbidden", deniedURI: workflowURI, deniedStatus: http.StatusForbidden, wantPermission: "Actions"},
		{name: "Actions inaccessible", deniedURI: workflowURI, deniedStatus: http.StatusNotFound, wantPermission: "Actions"},
		{name: "Contents forbidden", deniedURI: sourceURI, deniedStatus: http.StatusForbidden, wantPermission: "Contents"},
		{name: "Contents inaccessible", deniedURI: sourceURI, deniedStatus: http.StatusNotFound, wantPermission: "Contents"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := testLabFixture(t)
			s.credential.AccessToken = "fixture-token"
			s.library.GitHub.Repository = "fixture/qa"
			state := "active"
			if tc.disabled {
				state = "disabled_manually"
			}
			var requests []string
			s.client = &http.Client{Transport: testLabRoundTrip(func(r *http.Request) (*http.Response, error) {
				if r.Method != http.MethodGet || r.URL.Host != "api.github.com" {
					t.Fatalf("unexpected request %s %s", r.Method, r.URL)
				}
				uri := r.URL.RequestURI()
				requests = append(requests, uri)
				status := http.StatusOK
				var payload any
				switch uri {
				case repoURI:
					payload = map[string]any{"full_name": "fixture/qa", "private": true, "default_branch": defaultBranch}
				case workflowURI:
					payload = map[string]any{"id": 7, "state": state, "path": workflowPath}
				case sourceURI:
					payload = map[string]string{"type": "file", "path": workflowPath, "encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte(tc.source))}
				default:
					t.Fatalf("unexpected URL %s", r.URL)
				}
				if uri == tc.deniedURI {
					status, payload = tc.deniedStatus, nil
				}
				body, err := json.Marshal(payload)
				if err != nil {
					t.Fatal(err)
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader(body))}, nil
			})}
			panel := &localControlPanel{testLab: s, token: "fixture-panel-token"}
			req := httptest.NewRequest(http.MethodPost, "/api/test-lab", strings.NewReader(`{"action":"github-workflow-review","repository":"fixture/qa","id":"7","ref":"caller-branch"}`))
			req.Header.Set("X-Control-Panel-Token", panel.token)
			w := httptest.NewRecorder()
			panel.handleTestLab(w, req)

			wantRequests := []string{repoURI, workflowURI}
			if !tc.disabled && tc.deniedURI != workflowURI {
				wantRequests = append(wantRequests, sourceURI)
			}
			if !slices.Equal(requests, wantRequests) {
				t.Fatalf("GET requests = %v, want %v", requests, wantRequests)
			}
			if tc.deniedURI != "" {
				if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), tc.wantPermission+" read permission") {
					t.Fatalf("wanted %s permission guidance, got %d %s", tc.wantPermission, w.Code, w.Body.String())
				}
				return
			}
			if w.Code != http.StatusOK {
				t.Fatalf("review returned %d %s", w.Code, w.Body.String())
			}
			var review testLabWorkflowReview
			if err := json.NewDecoder(w.Body).Decode(&review); err != nil {
				t.Fatal(err)
			}
			if review.Branch != defaultBranch || review.State != state || review.Manual != tc.manual {
				t.Fatalf("unexpected review %+v", review)
			}
			if !slices.Equal(review.Inputs, tc.inputs) {
				t.Fatalf("inputs = %+v, want %+v", review.Inputs, tc.inputs)
			}
		})
	}
}
