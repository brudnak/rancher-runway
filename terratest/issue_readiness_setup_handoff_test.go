package test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/brudnak/ha-rancher-rke2/internal/imagelookup"
	"github.com/brudnak/ha-rancher-rke2/internal/prbuild"
)

func TestIssueReadinessHandsSelectedImageLeavesToSetup(t *testing.T) {
	const issue = "https://github.com/rancher/rancher/issues/1"
	const pullURL = "https://github.com/rancher/rancher/pull/12"
	const platform = "linux/amd64"
	sha := strings.Repeat("a", 40)
	indexDigest := "sha256:" + strings.Repeat("e", 64)
	serverDigest := "sha256:" + strings.Repeat("b", 64)
	agentDigest := "sha256:" + strings.Repeat("c", 64)

	// A scoped milestone exercises normal issue discovery and registry inspection
	// without reading remote tags, GitHub, or a live cluster.
	github := func(_ context.Context, _ string, args, _ []string, _ int64) ([]byte, error) {
		query := strings.Join(args, " ")
		if strings.Contains(query, "repos/rancher/rancher/issues/1") {
			return []byte(`{"number":1,"state":"open","title":"Test fix","milestone":{"number":3,"title":"v2.16.1"}}`), nil
		}
		for _, key := range []string{"closedByPullRequestsReferences", "timelineItems", "comments", "projectItems"} {
			if strings.Contains(query, key+"(") {
				nodes := "[]"
				if key == "closedByPullRequestsReferences" {
					nodes = `[{"url":"` + pullURL + `"}]`
				}
				return fmt.Appendf(nil, `{"data":{"repository":{"issue":{"%s":{"nodes":%s,"pageInfo":{"hasNextPage":false}}}}}}`, key, nodes), nil
			}
		}
		return nil, fmt.Errorf("unexpected fixture request: %s", query)
	}
	pull := prbuild.GitHubPull{Number: 12, HTMLURL: pullURL, Merged: true, MergeCommitSHA: sha, State: "closed"}
	pull.Base.Ref, pull.Base.Repo.FullName, pull.Head.SHA = "release/v2.16", "rancher/rancher", sha
	for _, tc := range []struct {
		name, agentPlatform string
		ready               bool
	}{
		{"matching image pair", platform, true},
		{"wrong agent architecture", "linux/arm64/v8", false},
		{"unconfirmed agent platform", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := prbuild.NewWithOptions(prbuild.Options{
				RunCommand: github,
				FetchPull:  func(context.Context, prbuild.Target) (prbuild.GitHubPull, error) { return pull, nil },
				Compare: func(context.Context, prbuild.Target, string, string) (prbuild.GitHubCompare, error) {
					return prbuild.GitHubCompare{Status: "identical", MergeBaseSHA: sha}, nil
				},
				Inspect: func(_ context.Context, request imagelookup.InspectRequest) (imagelookup.InspectResponse, error) {
					digest, selectedPlatform := serverDigest, platform
					if strings.Contains(request.Reference, "/rancher-agent:") {
						digest, selectedPlatform = agentDigest, tc.agentPlatform
					}
					return imagelookup.InspectResponse{
						Reference: request.Reference, Digest: indexDigest, Platform: request.Platform,
						SelectedManifestDigest: digest, SelectedPlatform: selectedPlatform,
						Config: imagelookup.ImageConfig{Labels: map[string]string{
							imagelookup.SourceLabel: "https://github.com/rancher/rancher", imagelookup.RevisionLabel: sha,
						}},
					}, nil
				},
			})
			report, err := service.CheckIssue(t.Context(), prbuild.Request{IssueURL: issue})
			if err != nil {
				t.Fatal(err)
			}
			pairs := agentBuilds(report, issue)
			if !tc.ready {
				if report.Verdict == "ready" || len(pairs) != 0 {
					t.Fatalf("unverified pair reached Setup: verdict %s, pairs %+v", report.Verdict, pairs)
				}
				return
			}
			if report.Verdict != "ready" || len(pairs) == 0 {
				t.Fatalf("confirmed pair unavailable: verdict %s, warnings %v", report.Verdict, report.Warnings)
			}
			for _, pair := range pairs {
				servers, err := normalizePreflightVersions([]string{pair.Server})
				if err != nil || len(servers) != 1 || !strings.HasSuffix(servers[0], "@"+serverDigest) {
					t.Fatalf("Setup server leaf: %v, %v", servers, err)
				}
				agents, err := normalizePreflightAgentImages([]string{pair.Agent}, 1)
				if err != nil || len(agents) != 1 || !strings.HasSuffix(agents[0], "@"+agentDigest) {
					t.Fatalf("Setup agent leaf: %v, %v", agents, err)
				}
			}
		})
	}
}
