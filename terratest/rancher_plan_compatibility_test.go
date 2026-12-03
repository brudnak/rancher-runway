package test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestSupportMatrixRequestCacheFetchesOnce(t *testing.T) {
	t.Setenv(releaseLookupCachePathEnv, filepath.Join(t.TempDir(), "release-cache.json"))
	hits := 0
	previousClient := rancherLookupHTTPClient
	rancherLookupHTTPClient = &http.Client{Transport: rancherPlanRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		hits++
		body := `<html><body><div>RKE2 v1.33 v1.35</div></body></html>`
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    req,
		}, nil
	})}
	t.Cleanup(func() { rancherLookupHTTPClient = previousClient })

	cache := map[string]supportedRKE2Resolution{}
	supportMatrixURL := buildSupportMatrixURL("2.15.0")
	for attempt := 0; attempt < 2; attempt++ {
		resolved, err := resolveSupportMatrixWithCache(cache, supportMatrixURL)
		if err != nil {
			t.Fatalf("resolve support matrix: %v", err)
		}
		if resolved.HighestMinor != 35 || resolved.ResolvedURL != supportMatrixURL {
			t.Fatalf("unexpected support resolution: %#v", resolved)
		}
	}
	if hits != 1 {
		t.Fatalf("expected one support matrix HTTP request, got %d", hits)
	}
}

func TestRKE2PatchRequestCacheFetchesOnce(t *testing.T) {
	t.Setenv(releaseLookupCachePathEnv, filepath.Join(t.TempDir(), "release-cache.json"))
	hits := 0
	assetHits := 0
	previousClient := rancherLookupHTTPClient
	rancherLookupHTTPClient = &http.Client{Transport: rancherPlanRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		var body string
		switch req.URL.Path {
		case "/release-notes/v1.35.X":
			hits++
			body = `v1.35.7+rke2r1 v1.35.6+rke2r1`
		case "/rancher/rke2/releases/download/v1.35.7+rke2r1/rke2-images.linux-amd64.tar.zst",
			"/rancher/rke2/releases/download/v1.35.7+rke2r1/sha256sum-amd64.txt":
			assetHits++
		default:
			t.Fatalf("unexpected RKE2 lookup: %s", req.URL)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    req,
		}, nil
	})}
	t.Cleanup(func() { rancherLookupHTTPClient = previousClient })

	cache := map[int]string{}
	for attempt := 0; attempt < 2; attempt++ {
		resolved, err := resolveRKE2PatchWithCache(cache, 35)
		if err != nil {
			t.Fatalf("resolve RKE2 patch: %v", err)
		}
		if resolved != "v1.35.7+rke2r1" {
			t.Fatalf("unexpected RKE2 patch: %q", resolved)
		}
	}
	if hits != 1 {
		t.Fatalf("expected one RKE2 release-notes HTTP request, got %d", hits)
	}
	if assetHits != 2 {
		t.Fatalf("expected one lookup for each of the two RKE2 release assets, got %d", assetHits)
	}
}

func TestInstallerSHA256RequestCacheFetchesOnce(t *testing.T) {
	hits := 0
	previousClient := rancherLookupHTTPClient
	rancherLookupHTTPClient = &http.Client{Transport: rancherPlanRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		hits++
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("#!/bin/sh\necho installer\n")),
			Request:    req,
		}, nil
	})}
	t.Cleanup(func() { rancherLookupHTTPClient = previousClient })

	cache := map[string]string{}
	var first string
	for attempt := 0; attempt < 2; attempt++ {
		resolved, err := resolveInstallerSHA256WithCache(cache, "v1.35.7+rke2r1")
		if err != nil {
			t.Fatalf("resolve installer SHA256: %v", err)
		}
		if resolved == "" {
			t.Fatal("expected a non-empty installer SHA256")
		}
		if attempt == 0 {
			first = resolved
		} else if resolved != first {
			t.Fatalf("cached SHA256 changed: first=%q second=%q", first, resolved)
		}
	}
	if hits != 1 {
		t.Fatalf("expected one installer HTTP request, got %d", hits)
	}
}

func TestResolveLatestReleasePatchWritesCacheOnSuccess(t *testing.T) {
	cachePath := filepath.Join(t.TempDir(), "release-cache.json")
	t.Setenv(releaseLookupCachePathEnv, cachePath)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/release-notes/v1.31.X" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`RKE2 releases v1.31.9+rke2r1 and v1.31.8+rke2r1`))
	}))
	t.Cleanup(server.Close)

	config := releaseProductConfig{
		ProductName: "RKE2",
		CacheKey:    "rke2",
		Pattern:     rke2ReleasePattern(31),
	}
	got, err := resolveLatestCachedReleasePatch(config, 31, server.URL+"/release-notes/v1.31.X", firstReleaseVersion)
	if err != nil {
		t.Fatalf("expected release lookup to succeed, got %v", err)
	}
	if got != "v1.31.9+rke2r1" {
		t.Fatalf("expected latest RKE2 release from docs order, got %q", got)
	}

	data, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatalf("expected cache file to be written: %v", err)
	}
	for _, want := range []string{`"rke2"`, `"v1.31"`, `"v1.31.9+rke2r1"`, `"v1.31.8+rke2r1"`} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("expected cache to contain %s, got:\n%s", want, string(data))
		}
	}
}

func TestHighestSemverReleaseVersionSelectsLatestK3sPatch(t *testing.T) {
	got, err := highestSemverReleaseVersion([]string{
		"v1.31.8+k3s1",
		"v1.31.10+k3s1",
		"v1.31.9+k3s2",
	}, "+k3s")
	if err != nil {
		t.Fatalf("expected K3s release selection to succeed, got %v", err)
	}
	if got != "v1.31.10+k3s1" {
		t.Fatalf("expected highest K3s patch release, got %q", got)
	}
}

func TestResolveLatestReleasePatchFallsBackToValidatedCacheOn404(t *testing.T) {
	cachePath := filepath.Join(t.TempDir(), "release-cache.json")
	t.Setenv(releaseLookupCachePathEnv, cachePath)
	updateReleaseCache(releaseProductConfig{
		ProductName: "RKE2",
		CacheKey:    "rke2",
		Pattern:     rke2ReleasePattern(31),
	}, 31, "https://docs.rke2.io/release-notes/v1.31.X", "v1.31.8+rke2r1", []string{"v1.31.8+rke2r1"})

	server := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(server.Close)

	got, err := resolveLatestCachedReleasePatch(releaseProductConfig{
		ProductName: "RKE2",
		CacheKey:    "rke2",
		Pattern:     rke2ReleasePattern(31),
	}, 31, server.URL+"/release-notes/v1.31.X", firstReleaseVersion)
	if err != nil {
		t.Fatalf("expected cached release lookup to be used, got %v", err)
	}
	if got != "v1.31.8+rke2r1" {
		t.Fatalf("expected cached RKE2 release, got %q", got)
	}
}

func TestResolveLatestReleasePatchTriesArchivedReleaseNotes(t *testing.T) {
	cachePath := filepath.Join(t.TempDir(), "release-cache.json")
	t.Setenv(releaseLookupCachePathEnv, cachePath)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/release-notes/v1.32.X":
			http.NotFound(w, r)
		case "/release-notes-old/v1.32.X":
			_, _ = w.Write([]byte(`K3s releases v1.32.12+k3s1 and v1.32.13+k3s1`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	config := releaseProductConfig{
		ProductName:              "K3s",
		CacheKey:                 "k3s",
		Pattern:                  regexp.MustCompile(`v1\.32\.\d+\+k3s\d+`),
		ReleaseNotesFallbackURLs: []string{server.URL + "/release-notes-old/v1.32.X"},
	}
	got, err := resolveLatestCachedReleasePatch(config, 32, server.URL+"/release-notes/v1.32.X", func(matches []string) (string, error) {
		return highestSemverReleaseVersion(matches, "+k3s")
	})
	if err != nil {
		t.Fatalf("expected archived release notes lookup to succeed, got %v", err)
	}
	if got != "v1.32.13+k3s1" {
		t.Fatalf("expected latest archived K3s release, got %q", got)
	}
}

func TestResolveLatestReleasePatchFallsBackToGitHubTagsWithoutCache(t *testing.T) {
	cachePath := filepath.Join(t.TempDir(), "release-cache.json")
	t.Setenv(releaseLookupCachePathEnv, cachePath)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/release-notes/v1.31.X":
			http.NotFound(w, r)
		case "/repos/rancher/rke2/git/matching-refs/tags/v1.31.":
			_, _ = w.Write([]byte(`[
				{"ref":"refs/tags/v1.31.8+rke2r1"},
				{"ref":"refs/tags/v1.31.10+rke2r1"},
				{"ref":"refs/tags/v1.31.10+rke2r2"},
				{"ref":"refs/tags/v1.32.1+rke2r1"}
			]`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	got, err := resolveLatestCachedReleasePatch(releaseProductConfig{
		ProductName:       "RKE2",
		CacheKey:          "rke2",
		Pattern:           rke2ReleasePattern(31),
		GitHubTagRefsURL:  server.URL + "/repos/rancher/rke2/git/matching-refs/tags/v1.31.",
		GitHubBuildPrefix: "+rke2",
	}, 31, server.URL+"/release-notes/v1.31.X", firstReleaseVersion)
	if err != nil {
		t.Fatalf("expected GitHub tag fallback to be used, got %v", err)
	}
	if got != "v1.31.10+rke2r2" {
		t.Fatalf("expected highest RKE2 tag fallback release, got %q", got)
	}

	data, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatalf("expected fallback lookup to write cache: %v", err)
	}
	for _, want := range []string{`"rke2"`, `"v1.31"`, `"v1.31.10+rke2r2"`} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("expected cache to contain %s, got:\n%s", want, string(data))
		}
	}
}

func TestResolveLatestReleasePatchGitHubFallbackSkipsTagsMissingRequiredAssets(t *testing.T) {
	cachePath := filepath.Join(t.TempDir(), "release-cache.json")
	t.Setenv(releaseLookupCachePathEnv, cachePath)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/release-notes/v1.31.X":
			http.NotFound(w, r)
		case r.URL.Path == "/repos/rancher/rke2/git/matching-refs/tags/v1.31.":
			_, _ = w.Write([]byte(`[
				{"ref":"refs/tags/v1.31.9+rke2r1"},
				{"ref":"refs/tags/v1.31.10+rke2r1"},
				{"ref":"refs/tags/v1.31.10+rke2r2"}
			]`))
		case r.Method == http.MethodHead && (strings.HasPrefix(r.URL.Path, "/rancher/rke2/releases/download/v1.31.10+rke2r1/") ||
			strings.HasPrefix(r.URL.Path, "/rancher/rke2/releases/download/v1.31.9+rke2r1/")):
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	got, err := resolveLatestCachedReleasePatch(releaseProductConfig{
		ProductName:           "RKE2",
		CacheKey:              "rke2",
		Pattern:               rke2ReleasePattern(31),
		GitHubTagRefsURL:      server.URL + "/repos/rancher/rke2/git/matching-refs/tags/v1.31.",
		GitHubBuildPrefix:     "+rke2",
		GitHubDownloadBaseURL: server.URL + "/rancher/rke2/releases/download",
		GitHubAssetNames: []string{
			"rke2-images.linux-amd64.tar.zst",
			"sha256sum-amd64.txt",
		},
	}, 31, server.URL+"/release-notes/v1.31.X", firstReleaseVersion)
	if err != nil {
		t.Fatalf("expected GitHub tag fallback to skip assetless tags, got %v", err)
	}
	if got != "v1.31.10+rke2r1" {
		t.Fatalf("expected latest RKE2 tag with required assets, got %q", got)
	}
}

func TestResolveLatestReleasePatchReturnsHelpfulErrorWithoutCache(t *testing.T) {
	cachePath := filepath.Join(t.TempDir(), "release-cache.json")
	t.Setenv(releaseLookupCachePathEnv, cachePath)

	server := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(server.Close)

	_, err := resolveLatestCachedReleasePatch(releaseProductConfig{
		ProductName: "RKE2",
		CacheKey:    "rke2",
		Pattern:     rke2ReleasePattern(31),
	}, 31, server.URL+"/release-notes/v1.31.X", firstReleaseVersion)
	if err == nil {
		t.Fatal("expected release lookup to fail without cache")
	}
	for _, want := range []string{"RKE2 release-note lookup is unavailable", "HTTP 404", "no cached lookup"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("expected error to contain %q, got %q", want, err.Error())
		}
	}
}

func TestResolveCachedSupportRangeFallsBackToValidatedCache(t *testing.T) {
	cachePath := filepath.Join(t.TempDir(), "release-cache.json")
	t.Setenv(releaseLookupCachePathEnv, cachePath)
	supportMatrixURL := "https://www.suse.com/suse-rancher/support-matrix/all-supported-versions/rancher-v2-14-1/"
	updateSupportRangeCache("RKE2", supportMatrixURL, "Support matrix certifies RKE2 from v1.30 through v1.31", 30, 31)

	highestMinor, summary, resolvedURL, err := resolveCachedSupportRange("RKE2", supportMatrixURL, httpStatusError{URL: supportMatrixURL, StatusCode: http.StatusNotFound})
	if err != nil {
		t.Fatalf("expected cached support range, got %v", err)
	}
	if highestMinor != 31 || summary != "Support matrix certifies RKE2 from v1.30 through v1.31" {
		t.Fatalf("unexpected cached support range: minor=%d summary=%q", highestMinor, summary)
	}
	if resolvedURL != supportMatrixURL {
		t.Fatalf("unexpected cached support matrix URL: %q", resolvedURL)
	}
}

func TestSupportMatrixResolutionUsesNearestPublishedCompatibilityProxy(t *testing.T) {
	cachePath := filepath.Join(t.TempDir(), "release-cache.json")
	t.Setenv(releaseLookupCachePathEnv, cachePath)

	requestedURL := buildSupportMatrixURL("2.16.0")
	fallbackURL := buildSupportMatrixURL("2.14.4")
	offline := false
	previousClient := rancherLookupHTTPClient
	rancherLookupHTTPClient = &http.Client{Transport: rancherPlanRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		status := http.StatusOK
		body := ""
		if offline {
			status = http.StatusServiceUnavailable
		} else {
			switch req.URL.String() {
			case requestedURL:
				status = http.StatusNotFound
			case supportMatrixIndexURL:
				body = `<a href="/suse-rancher/support-matrix/all-supported-versions/rancher-v2-14-4/">2.14.4</a>
				<a href="/suse-rancher/support-matrix/all-supported-versions/rancher-v2-13-7/">2.13.7</a>`
			case fallbackURL:
				body = `<html><body><nav>K3S 1.X v1.36 v1.35</nav><div>RKE2 v1.33 v1.35</div><div>k3s v1.32 v1.34</div></body></html>`
			default:
				status = http.StatusNotFound
			}
		}
		return &http.Response{
			StatusCode: status,
			Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    req,
		}, nil
	})}
	t.Cleanup(func() { rancherLookupHTTPClient = previousClient })

	rke2Minor, rke2Summary, rke2URL, err := resolveHighestSupportedRKE2Minor(requestedURL)
	if err != nil {
		t.Fatalf("expected RKE2 compatibility proxy resolution to succeed, got %v", err)
	}
	if rke2Minor != 35 || rke2URL != fallbackURL {
		t.Fatalf("unexpected RKE2 fallback: minor=%d URL=%q", rke2Minor, rke2URL)
	}
	for _, want := range []string{"nearest published compatibility proxy", "not being reported as certified", "RKE2 from v1.33 through v1.35"} {
		if !strings.Contains(rke2Summary, want) {
			t.Fatalf("expected RKE2 explanation to contain %q, got %q", want, rke2Summary)
		}
	}

	k3sMinor, k3sSummary, k3sURL, err := resolveHighestSupportedHostedK3SMinor(requestedURL)
	if err != nil {
		t.Fatalf("expected K3s compatibility proxy resolution to succeed, got %v", err)
	}
	if k3sMinor != 34 || k3sURL != fallbackURL {
		t.Fatalf("unexpected K3s fallback: minor=%d URL=%q", k3sMinor, k3sURL)
	}
	if !strings.Contains(k3sSummary, "K3s from v1.32 through v1.34") {
		t.Fatalf("unexpected K3s explanation: %q", k3sSummary)
	}

	offline = true
	cachedMinor, cachedSummary, cachedURL, err := resolveHighestSupportedRKE2Minor(requestedURL)
	if err != nil {
		t.Fatalf("expected requested-to-proxy support range cache to survive an outage, got %v", err)
	}
	if cachedMinor != 35 || !strings.Contains(cachedSummary, "nearest published compatibility proxy") || !strings.Contains(cachedSummary, "not being reported as certified") {
		t.Fatalf("unexpected cached compatibility proxy result: minor=%d summary=%q", cachedMinor, cachedSummary)
	}
	if cachedURL != fallbackURL {
		t.Fatalf("expected cached compatibility proxy URL %q, got %q", fallbackURL, cachedURL)
	}
}

func TestSelectSupportMatrixFallbackPrefersNearestSameMinorPatch(t *testing.T) {
	got, ok := selectSupportMatrixFallback(
		supportMatrixVersion{Major: 2, Minor: 14, Patch: 0},
		[]supportMatrixVersion{
			{Major: 2, Minor: 14, Patch: 4},
			{Major: 2, Minor: 13, Patch: 7},
			{Major: 2, Minor: 14, Patch: 1},
		},
	)
	if !ok || got != (supportMatrixVersion{Major: 2, Minor: 14, Patch: 1}) {
		t.Fatalf("expected nearest 2.14 patch, got %#v ok=%t", got, ok)
	}
}

type rancherPlanRoundTripFunc func(*http.Request) (*http.Response, error)

func (fn rancherPlanRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func rke2ReleasePattern(highestMinor int) *regexp.Regexp {
	return regexp.MustCompile(fmt.Sprintf(`v1\.%d\.\d+\+rke2r\d+`, highestMinor))
}

func TestNormalizeRKE2VersionInputAddsLeadingV(t *testing.T) {
	got, err := normalizeRKE2VersionInput("1.34.6+rke2r1")
	if err != nil {
		t.Fatalf("normalizeRKE2VersionInput returned error: %v", err)
	}
	if got != "v1.34.6+rke2r1" {
		t.Fatalf("expected normalized RKE2 version, got %q", got)
	}
}

func TestNormalizeRKE2VersionInputRejectsBadValue(t *testing.T) {
	if _, err := normalizeRKE2VersionInput("banana"); err == nil {
		t.Fatal("expected invalid RKE2 version to be rejected")
	}
}
