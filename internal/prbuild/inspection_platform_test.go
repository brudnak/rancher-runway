package prbuild

import (
	"context"
	"strings"
	"testing"

	"github.com/brudnak/ha-rancher-rke2/internal/imagelookup"
	"github.com/google/go-containerregistry/pkg/v1/types"
)

func TestPRBuildPinsOnlyProvenPlatformManifests(t *testing.T) {
	leaf := "sha256:" + strings.Repeat("a", 64)
	index := "sha256:" + strings.Repeat("b", 64)
	direct := imagelookup.Platform{OS: "linux", Architecture: "arm64", Variant: "v8", Digest: leaf, MediaType: string(types.OCIManifestSchema1)}
	legacy := imagelookup.InspectResponse{Platform: "linux/arm64", Digest: index, MediaType: string(types.OCIImageIndex),
		Platforms: []imagelookup.Platform{direct}, Config: imagelookup.ImageConfig{OS: "linux", Architecture: "arm64"}}
	nested := direct
	nested.MediaType = string(types.OCIImageIndex)
	modify := func(f func(*imagelookup.InspectResponse)) imagelookup.InspectResponse {
		r := legacy
		f(&r)
		return r
	}
	for _, tc := range []struct {
		name, request, platform, digest string
		report                          imagelookup.InspectResponse
	}{
		{"unique legacy leaf", "linux/arm64", "linux/arm64/v8", leaf, legacy},
		{"wrong legacy variant", "linux/arm64/v9", "", "", legacy},
		{"duplicate candidates", "linux/arm64", "", "", modify(func(r *imagelookup.InspectResponse) { r.Platforms = []imagelookup.Platform{direct, direct} })},
		{"legacy nested", "linux/arm64", "", "", modify(func(r *imagelookup.InspectResponse) { r.Platforms = []imagelookup.Platform{nested} })},
		{"missing descriptors", "linux/arm64", "", "", modify(func(r *imagelookup.InspectResponse) { r.Platforms = nil })},
		{"legacy mismatched config", "linux/arm64", "", "", modify(func(r *imagelookup.InspectResponse) { r.Config.Architecture = "amd64" })},
		{"confirmed leaf", "linux/arm64/v8", "linux/arm64/v8", leaf, modify(func(r *imagelookup.InspectResponse) {
			r.SelectedPlatform = "linux/arm64/v8"
			r.SelectedManifestDigest = leaf
		})},
		{"index misidentified as leaf", "linux/arm64", "", "", modify(func(r *imagelookup.InspectResponse) {
			r.SelectedPlatform, r.SelectedManifestDigest = "linux/arm64/v8", index
		})},
		{"unconfirmed leaf platform", "linux/arm64", "", "", modify(func(r *imagelookup.InspectResponse) { r.SelectedManifestDigest = leaf })},
		{"wrong confirmed variant", "linux/arm64/v8", "", "", modify(func(r *imagelookup.InspectResponse) {
			r.SelectedPlatform = "linux/arm64/v9"
			r.SelectedManifestDigest = leaf
		})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			platform, digest := prBuildPlatformIdentity(tc.report, tc.request)
			if platform != tc.platform || digest != tc.digest {
				t.Errorf("got platform %q digest %q, want %q %q", platform, digest, tc.platform, tc.digest)
			}
		})
	}
}

func TestPRBuildWrongArchitectureCannotProveInclusionOrReadiness(t *testing.T) {
	digest := "sha256:" + strings.Repeat("b", 64)
	s := &Service{
		fetchPull: func(context.Context, Target) (GitHubPull, error) { return testPRBuildPull(42), nil },
		inspect: func(_ context.Context, req imagelookup.InspectRequest) (imagelookup.InspectResponse, error) {
			return imagelookup.InspectResponse{Reference: req.Reference, Digest: digest, Platform: req.Platform,
				SelectedPlatform: "linux/arm64", SelectedManifestDigest: digest,
				Config: imagelookup.ImageConfig{Labels: map[string]string{
					imagelookup.SourceLabel: "https://github.com/rancher/rancher", imagelookup.RevisionLabel: prBuildTestHeadSHA,
				}}}, nil
		},
	}
	report, err := s.Verify(context.Background(), VerifyRequest{PullRequest: "https://github.com/rancher/rancher/pull/42", Tag: "2.14-head"})
	if err != nil {
		t.Fatal(err)
	}
	if report.Summary.Verdict != "unknown" || report.Summary.ScanComplete || report.Summary.CompletePairRegistries != 0 {
		t.Fatalf("wrong platform summary: %+v", report.Summary)
	}
	for _, registry := range report.Registries {
		if registry.PairAvailable || !registry.Server.Found || registry.Status != "error" || registry.Server.Match.Verdict != "unknown" || registry.Server.PlatformDigest != "" {
			t.Fatalf("wrong platform evidence: %+v", registry)
		}
	}
	match := readinessTestPR(42, "rancher/rancher", "release-v2.14")
	pair := report.Registries[0]
	readiness := Report{LinksComplete: true, PRsComplete: true, PRs: []issueReadinessPR{match}, Builds: []issueReadinessBuild{{
		Line: "2.14", Server: pair.Server, Agent: pair.Agent, Matches: []issueReadinessMatch{readinessTestMatch(match, "included", "included")},
	}}}
	summarizeIssueReadiness(&readiness)
	if readiness.Builds[0].Ready {
		t.Fatal("a mismatched platform was marked ready")
	}
}
