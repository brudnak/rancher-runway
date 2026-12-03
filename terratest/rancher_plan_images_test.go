package test

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/brudnak/ha-rancher-rke2/internal/imagelookup"
	"github.com/spf13/viper"
)

func TestClassifyRancherCustomImageAsHead(t *testing.T) {
	image := "docker.io/tomleb/rancher:fix-tls-internal-cn-hostname-injection-1"
	buildType, minorLine, err := classifyRancherVersionOrImage(image)
	if err != nil {
		t.Fatalf("classifyRancherVersionOrImage returned error: %v", err)
	}
	if buildType != "head" || minorLine != "" {
		t.Fatalf("expected custom image to classify as head, got buildType=%q minorLine=%q", buildType, minorLine)
	}

	request, ok, err := parseCustomRancherImageRequest(image)
	if err != nil {
		t.Fatalf("parseCustomRancherImageRequest returned error: %v", err)
	}
	if !ok {
		t.Fatal("expected a custom image request")
	}
	if request.serverRepository != "docker.io/tomleb/rancher" {
		t.Fatalf("unexpected server repository %q", request.serverRepository)
	}
	if request.tag != "fix-tls-internal-cn-hostname-injection-1" {
		t.Fatalf("unexpected image tag %q", request.tag)
	}
	if request.agentImage != "docker.io/tomleb/rancher-agent:fix-tls-internal-cn-hostname-injection-1" {
		t.Fatalf("unexpected agent image %q", request.agentImage)
	}
}

func TestDockerHubShorthandCustomImageRetainsCompatibilityLine(t *testing.T) {
	image := "bigkevmcd/rancher:v2.16-da0ab2f1dc-head"
	buildType, minorLine, err := classifyRancherVersionOrImage(image)
	if err != nil {
		t.Fatalf("classifyRancherVersionOrImage returned error: %v", err)
	}
	if buildType != "head" || minorLine != "2.16" {
		t.Fatalf("expected 2.16 head classification, got buildType=%q minorLine=%q", buildType, minorLine)
	}

	request, ok, err := parseCustomRancherImageRequest(image)
	if err != nil {
		t.Fatalf("parseCustomRancherImageRequest returned error: %v", err)
	}
	if !ok {
		t.Fatal("expected a custom image request")
	}
	if request.serverRepository != "docker.io/bigkevmcd/rancher" {
		t.Fatalf("unexpected server repository %q", request.serverRepository)
	}
	if request.tag != "v2.16-da0ab2f1dc-head" {
		t.Fatalf("unexpected image tag %q", request.tag)
	}
	if request.agentImage != "docker.io/bigkevmcd/rancher-agent:v2.16-da0ab2f1dc-head" {
		t.Fatalf("unexpected agent image %q", request.agentImage)
	}
	if hint := rancherVersionHintFromImageTag(request.tag); hint != "2.16-da0ab2f1dc-head" {
		t.Fatalf("unexpected compatibility version hint %q", hint)
	}
}

func TestCustomImageVersionHintUsesMinorPrefixForOpaqueBuildTag(t *testing.T) {
	if hint := rancherVersionHintFromImageTag("v2.16-my-local-fix"); hint != "2.16-head" {
		t.Fatalf("expected 2.16 compatibility hint, got %q", hint)
	}
	if hint := rancherVersionHintFromImageTag("my-local-fix"); hint != "" {
		t.Fatalf("expected an opaque tag to use the generic head fallback, got %q", hint)
	}
}

func TestReleaseLookingCustomImageRemainsAnImageOverride(t *testing.T) {
	const image = "example/rancher:v2.16.0"
	buildType, minorLine, err := classifyRancherVersionOrImage(image)
	if err != nil {
		t.Fatalf("classifyRancherVersionOrImage returned error: %v", err)
	}
	if buildType != "head" || minorLine != "2.16" {
		t.Fatalf("expected custom image override with 2.16 compatibility, got buildType=%q minorLine=%q", buildType, minorLine)
	}
	if hint := rancherVersionHintFromImageTag("v2.16.0"); hint != "2.16.0" {
		t.Fatalf("expected exact release compatibility hint, got %q", hint)
	}
}

func TestParseRegistryImageUsesDockerHubForNamespaceShorthand(t *testing.T) {
	tests := []struct {
		name           string
		image          string
		wantRegistry   string
		wantRepository string
	}{
		{
			name:           "Docker Hub namespace",
			image:          "bigkevmcd/rancher:v2.16-da0ab2f1dc-head",
			wantRegistry:   "docker.io",
			wantRepository: "bigkevmcd/rancher",
		},
		{
			name:           "explicit registry",
			image:          "registry.example.com/team/rancher:v2.16-head",
			wantRegistry:   "registry.example.com",
			wantRepository: "team/rancher",
		},
		{
			name:           "registry with port",
			image:          "localhost:5000/team/rancher:v2.16-head",
			wantRegistry:   "localhost:5000",
			wantRepository: "team/rancher",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			registry, repository, tag, err := imagelookup.ParseRegistryImage(tt.image)
			if err != nil {
				t.Fatalf("imagelookup.ParseRegistryImage returned error: %v", err)
			}
			if registry != tt.wantRegistry || repository != tt.wantRepository || tag == "" {
				t.Fatalf("imagelookup.ParseRegistryImage(%q) = registry %q, repository %q, tag %q", tt.image, registry, repository, tag)
			}
		})
	}
}

func TestNormalizeCustomAgentImageCanonicalizesDockerHubShorthand(t *testing.T) {
	image, err := normalizeCustomAgentImage("bigkevmcd/rancher-agent:v2.16-da0ab2f1dc-head")
	if err != nil {
		t.Fatalf("normalizeCustomAgentImage returned error: %v", err)
	}
	if image != "docker.io/bigkevmcd/rancher-agent:v2.16-da0ab2f1dc-head" {
		t.Fatalf("unexpected canonical agent image %q", image)
	}
}

func TestValidateResolvedRancherImagesUsesDockerHubNamespacePaths(t *testing.T) {
	const tag = "v2.16-da0ab2f1dc-head"
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.URL.Path)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	previousBases := rancherRegistryBaseURLs
	rancherRegistryBaseURLs = map[string]string{"docker.io": server.URL}
	t.Cleanup(func() { rancherRegistryBaseURLs = previousBases })

	err := validateResolvedRancherImages(
		"docker.io/bigkevmcd/rancher",
		tag,
		"docker.io/bigkevmcd/rancher-agent:"+tag,
	)
	if err != nil {
		t.Fatalf("validateResolvedRancherImages returned error: %v", err)
	}
	want := []string{
		"/v2/bigkevmcd/rancher/manifests/" + tag,
		"/v2/bigkevmcd/rancher-agent/manifests/" + tag,
	}
	if !slices.Equal(requests, want) {
		t.Fatalf("unexpected registry requests: got %#v, want %#v", requests, want)
	}
}

func TestCustomRancherImageRequiresRancherRepository(t *testing.T) {
	_, ok, err := parseCustomRancherImageRequest("docker.io/tomleb/not-rancher:test")
	if !ok || err == nil {
		t.Fatalf("expected invalid custom image error, got ok=%t err=%v", ok, err)
	}
}

func TestCustomRancherAgentImageDerivesServerImage(t *testing.T) {
	image := "docker.io/tomleb/rancher-agent:fix-tls-internal-cn-hostname-injection-1"
	request, ok, err := parseCustomRancherImageRequest(image)
	if err != nil {
		t.Fatalf("parseCustomRancherImageRequest returned error: %v", err)
	}
	if !ok {
		t.Fatal("expected a custom image request")
	}
	if request.serverRepository != "docker.io/tomleb/rancher" {
		t.Fatalf("unexpected server repository %q", request.serverRepository)
	}
	if request.agentImage != image {
		t.Fatalf("unexpected agent image %q", request.agentImage)
	}
}

func TestRequestedAgentImageOverridesAllowExplicitPair(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.Set("rancher.agent_images", []string{"docker.io/tomleb/rancher-agent:agent-fix"})

	overrides, err := getRequestedAgentImageOverrides(1)
	if err != nil {
		t.Fatalf("getRequestedAgentImageOverrides returned error: %v", err)
	}
	if len(overrides) != 1 || overrides[0] != "docker.io/tomleb/rancher-agent:agent-fix" {
		t.Fatalf("unexpected overrides: %#v", overrides)
	}
	if err := validateCustomAgentImage(overrides[0]); err != nil {
		t.Fatalf("validateCustomAgentImage returned error: %v", err)
	}
}

func TestExplicitAgentImageOverrideSupportsCustomImagesAndRCSBuilds(t *testing.T) {
	tests := []struct {
		name             string
		requestedVersion string
		isCustomImage    bool
		want             bool
	}{
		{name: "custom image", requestedVersion: "docker.io/example/rancher:fix", isCustomImage: true, want: true},
		{name: "RCS build", requestedVersion: "2.16.0-rcs-0844.1", want: true},
		{name: "RCS build with v prefix", requestedVersion: "v2.16.0-rcs-0844.1", want: true},
		{name: "compact RCS build", requestedVersion: "2.15.1-rcs-c936", want: true},
		{name: "released version", requestedVersion: "2.15.3", want: false},
		{name: "standard RC", requestedVersion: "2.16.0-rc1", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := allowsExplicitAgentImageOverride(tt.requestedVersion, tt.isCustomImage); got != tt.want {
				t.Fatalf("allowsExplicitAgentImageOverride(%q, %t) = %t, want %t", tt.requestedVersion, tt.isCustomImage, got, tt.want)
			}
		})
	}
}

func TestResolveImageSettingsAllowsMixedReleaseAndAlphaSources(t *testing.T) {
	releaseImage, releaseTag, releaseAgent, _ := resolveImageSettings("2.14.0", "release", "community")
	if releaseImage != "" || releaseTag != "" || releaseAgent != "" {
		t.Fatalf("expected community release to use chart defaults, got image=%q tag=%q agent=%q", releaseImage, releaseTag, releaseAgent)
	}

	alphaImage, alphaTag, alphaAgent, _ := resolveImageSettings("2.14.1-alpha7", "alpha", "community-staging")
	if alphaImage != "stgregistry.suse.com/rancher/rancher" || alphaTag != "v2.14.1-alpha7" {
		t.Fatalf("expected staging Rancher image for alpha, got image=%q tag=%q", alphaImage, alphaTag)
	}
	if alphaAgent != "stgregistry.suse.com/rancher/rancher-agent:v2.14.1-alpha7" {
		t.Fatalf("expected staging agent image for alpha, got %q", alphaAgent)
	}

	headImage, headTag, headAgent, _ := resolveImageSettings("2.14-head", "head", "community")
	if headImage != "" || headTag != "v2.14-head" || headAgent != "" {
		t.Fatalf("expected community head to use chart image with tag override only, got image=%q tag=%q agent=%q", headImage, headTag, headAgent)
	}

	commitHeadImage, commitHeadTag, commitHeadAgent, _ := resolveImageSettings("2.13-a2770149753c8e4a48aec2c1e2598bb30cbb2652-head", "head", "community")
	if commitHeadImage != "" || commitHeadTag != "v2.13-a2770149753c8e4a48aec2c1e2598bb30cbb2652-head" || commitHeadAgent != "" {
		t.Fatalf("expected community commit head to use chart image with tag override only, got image=%q tag=%q agent=%q", commitHeadImage, commitHeadTag, commitHeadAgent)
	}

	plainHeadImage, plainHeadTag, plainHeadAgent, _ := resolveImageSettings("head", "head", "community")
	if plainHeadImage != "" || plainHeadTag != "head" || plainHeadAgent != "" {
		t.Fatalf("expected plain head to use Docker Hub head tag without agent override, got image=%q tag=%q agent=%q", plainHeadImage, plainHeadTag, plainHeadAgent)
	}
}

func TestResolveImageSettingsUsesStagingServerAndAgentForRCSBuild(t *testing.T) {
	for _, version := range []string{"2.16.0-rcs-0844.1", "2.15.1-rcs-c936"} {
		t.Run(version, func(t *testing.T) {
			image, tag, agent, _ := resolveImageSettings(version, "rcs", "community-staging")
			if image != "stgregistry.suse.com/rancher/rancher" || tag != "v"+version {
				t.Fatalf("expected staging Rancher image for RCS build, got image=%q tag=%q", image, tag)
			}
			if agent != "stgregistry.suse.com/rancher/rancher-agent:v"+version {
				t.Fatalf("expected staging agent image for RCS build, got %q", agent)
			}
		})
	}
}

func TestResolveCommitHeadImageSettingsFindsStagingPair(t *testing.T) {
	tag := "v2.13-a2770149753c8e4a48aec2c1e2598bb30cbb2652-head"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/rancher/rancher/manifests/" + tag,
			"/v2/rancher/rancher-agent/manifests/" + tag:
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	previousBases := rancherRegistryBaseURLs
	rancherRegistryBaseURLs = map[string]string{
		"stgregistry.suse.com": server.URL,
		"docker.io":            server.URL,
		"registry.rancher.com": server.URL,
	}
	t.Cleanup(func() {
		rancherRegistryBaseURLs = previousBases
	})

	image, imageTag, agentImage, _, err := resolveCommitHeadImageSettings("2.13-a2770149753c8e4a48aec2c1e2598bb30cbb2652-head")
	if err != nil {
		t.Fatalf("expected commit head image settings to resolve, got error: %v", err)
	}
	if image != "stgregistry.suse.com/rancher/rancher" || imageTag != tag || agentImage != "stgregistry.suse.com/rancher/rancher-agent:"+tag {
		t.Fatalf("unexpected commit head image settings: image=%q tag=%q agent=%q", image, imageTag, agentImage)
	}
}

func TestResolvePatchCommitHeadImageSettingsDoesNotFallBackFromStaging(t *testing.T) {
	tag := "v2.15.1-1f680e71accf728c75478ff6b728d59c9f9a7b8b-head"
	var stagingCalls int
	staging := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stagingCalls++
		w.WriteHeader(http.StatusNotFound)
	}))
	defer staging.Close()
	var fallbackCalls int
	fallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fallbackCalls++
		w.WriteHeader(http.StatusOK)
	}))
	defer fallback.Close()

	previousBases := rancherRegistryBaseURLs
	rancherRegistryBaseURLs = map[string]string{
		"stgregistry.suse.com": staging.URL,
		"docker.io":            fallback.URL,
		"registry.rancher.com": fallback.URL,
	}
	t.Cleanup(func() { rancherRegistryBaseURLs = previousBases })

	_, _, _, _, err := resolveCommitHeadImageSettings(strings.TrimPrefix(tag, "v"))
	if err == nil || !strings.Contains(err.Error(), "staging registry") {
		t.Fatalf("expected staging miss to fail, got %v", err)
	}
	if stagingCalls != 1 {
		t.Fatalf("expected missing staging agent to stop the pair check, got %d calls", stagingCalls)
	}
	if fallbackCalls != 0 {
		t.Fatalf("patch-qualified head unexpectedly checked a non-staging registry %d times", fallbackCalls)
	}
}

func TestRancherLatestTagOnlyDoesNotClearCommitHeadImages(t *testing.T) {
	if shouldUseRancherLatestTagOnly("head", "rancher-latest", "2.13-a2770149753c8e4a48aec2c1e2598bb30cbb2652-head") {
		t.Fatal("commit-specific head builds must keep discovered explicit image registry settings")
	}
	if !shouldUseRancherLatestTagOnly("head", "rancher-latest", "2.13-head") {
		t.Fatal("minor-line head builds should keep the rancher-latest tag-only behavior")
	}
	if shouldUseRancherLatestTagOnly("head", "rancher-latest", "2.15.1-head") {
		t.Fatal("patch-qualified head selectors must keep their pinned staging image pair")
	}
}

func TestRancherLatestTagOnlyDoesNotClearRCSStagingImages(t *testing.T) {
	for _, version := range []string{"2.16.0-rcs-0844.1", "2.15.1-rcs-c936"} {
		if shouldUseRancherLatestTagOnly("rcs", "rancher-latest", version) {
			t.Fatalf("RCS build %s must keep explicit staging image settings", version)
		}
	}

	const serverImage = "stgregistry.suse.com/rancher/rancher"
	const imageTag = "v2.16.0-rcs-0844.1"
	const agentImage = "stgregistry.suse.com/rancher/rancher-agent:v2.16.0-rcs-0844.1"
	wantExplanation := []string{"Using exact staging Rancher and agent images"}
	gotServer, gotTag, gotAgent, gotExplanation, applied := applyRancherLatestTagOnlySettings(
		"rcs", "rancher-latest", "2.16.0-rcs-0844.1", serverImage, imageTag, agentImage, wantExplanation,
	)
	if applied {
		t.Fatal("RCS build unexpectedly entered tag-only mode")
	}
	if gotServer != serverImage || gotTag != imageTag || gotAgent != agentImage {
		t.Fatalf("RCS staging images changed: image=%q tag=%q agent=%q", gotServer, gotTag, gotAgent)
	}
	if strings.Join(gotExplanation, "|") != strings.Join(wantExplanation, "|") {
		t.Fatalf("RCS image explanation changed: %#v", gotExplanation)
	}
}

func TestApplyRancherLatestTagOnlySettingsClearsStagingOverridesAndExplanation(t *testing.T) {
	rancherImage, imageTag, agentImage, explanation, applied := applyRancherLatestTagOnlySettings(
		"rc",
		"rancher-latest",
		"2.15.0-rc2",
		"stgregistry.suse.com/rancher/rancher",
		"v2.15.0-rc2",
		"stgregistry.suse.com/rancher/rancher-agent:v2.15.0-rc2",
		[]string{"Using staging Rancher images"},
	)
	if !applied {
		t.Fatal("expected rancher-latest RC tag-only settings to apply")
	}
	if rancherImage != "" || imageTag != "v2.15.0-rc2" || agentImage != "" {
		t.Fatalf("unexpected tag-only settings: image=%q tag=%q agent=%q", rancherImage, imageTag, agentImage)
	}
	if len(explanation) != 0 {
		t.Fatalf("expected staging explanation to be cleared, got %#v", explanation)
	}
}

func TestValidateResolvedRCSImagesOnlyContactsStagingRegistry(t *testing.T) {
	var requests []string
	previousClient := rancherRegistryHTTPClient
	previousBases := rancherRegistryBaseURLs
	rancherRegistryHTTPClient = &http.Client{Transport: rancherPlanRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		requests = append(requests, req.URL.String())
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     make(http.Header),
			Body:       http.NoBody,
			Request:    req,
		}, nil
	})}
	rancherRegistryBaseURLs = map[string]string{}
	t.Cleanup(func() {
		rancherRegistryHTTPClient = previousClient
		rancherRegistryBaseURLs = previousBases
	})

	err := validateResolvedRancherImages(
		"stgregistry.suse.com/rancher/rancher",
		"v2.16.0-rcs-0844.1",
		"stgregistry.suse.com/rancher/rancher-agent:v2.16.0-rcs-0844.1",
	)
	if err != nil {
		t.Fatalf("expected exact RCS images to validate, got %v", err)
	}
	if len(requests) != 2 {
		t.Fatalf("expected server and agent manifest requests, got %#v", requests)
	}
	for _, requestURL := range requests {
		if !strings.HasPrefix(requestURL, "https://stgregistry.suse.com/") || strings.Contains(requestURL, "docker.io") {
			t.Fatalf("RCS validation escaped the staging registry: %s", requestURL)
		}
	}
}

func TestValidateResolvedRancherImagesChecksExplicitRancherAndAgentImages(t *testing.T) {
	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth":
			_, _ = w.Write([]byte(`{"token":"test-token"}`))
		case "/v2/rancher/rancher/manifests/v2.14.1-alpha7",
			"/v2/rancher/rancher-agent/manifests/v2.14.1-alpha7":
			if r.Header.Get("Authorization") != "Bearer test-token" {
				w.Header().Set("WWW-Authenticate", `Bearer realm="`+serverURL+`/auth",service="registry",scope="repository:rancher/rancher:pull"`)
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte("ok"))
		default:
			http.NotFound(w, r)
		}
	}))
	serverURL = server.URL
	t.Cleanup(server.Close)

	previousClient := rancherRegistryHTTPClient
	previousBases := rancherRegistryBaseURLs
	rancherRegistryHTTPClient = server.Client()
	rancherRegistryBaseURLs = map[string]string{"stgregistry.suse.com": server.URL}
	t.Cleanup(func() {
		rancherRegistryHTTPClient = previousClient
		rancherRegistryBaseURLs = previousBases
	})

	err := validateResolvedRancherImages(
		"stgregistry.suse.com/rancher/rancher",
		"v2.14.1-alpha7",
		"stgregistry.suse.com/rancher/rancher-agent:v2.14.1-alpha7",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateRancherWebhookImageRejectsMissingManifest(t *testing.T) {
	previousClient := rancherRegistryHTTPClient
	rancherRegistryHTTPClient = &http.Client{Transport: rancherPlanRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusNotFound, Status: "404 Not Found", Header: make(http.Header), Body: http.NoBody, Request: req}, nil
	})}
	t.Cleanup(func() { rancherRegistryHTTPClient = previousClient })

	image := "stgregistry.suse.com/rancher/rancher-webhook:v0.12.1-rcs-0844.1"
	err := validateRancherWebhookImage(image)
	if err == nil || !strings.Contains(err.Error(), image+" was not found in registry") {
		t.Fatalf("expected missing webhook manifest error, got %v", err)
	}
}
