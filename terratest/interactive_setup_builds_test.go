package test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/brudnak/ha-rancher-rke2/internal/imagelookup"
)

func TestInteractiveSetupBuildSelectors(t *testing.T) {
	const prime = "v2.17.0-a123456-head"
	const community = "v2.17-b123456-head"
	tags := []string{prime, community, "head", "v2.17-head", "v2.17.1-head", "v2.17.0", "v2.170-head", "v2.17.0-a123456-head-amd64", "v2.17.0-a123456-head.sig"}
	for _, tc := range []struct {
		query string
		want  []string
	}{
		{"v2.17-head", []string{prime, community, "v2.17-head", "v2.17.1-head"}},
		{"2.17.0-head", []string{prime}},
		{prime, []string{prime}},
		{"2.17.0", []string{"v2.17.0"}},
		{"2.17", []string{prime, community, "v2.17-head", "v2.17.1-head", "v2.17.0"}},
		{"head", []string{prime, community, "head", "v2.17-head", "v2.17.1-head", "v2.170-head"}},
		{"", tags[:7]},
	} {
		match, err := setupBuildMatcher(tc.query)
		if err != nil {
			t.Fatal(err)
		}
		got := slices.DeleteFunc(slices.Clone(tags), func(tag string) bool { return !match(tag) })
		if !slices.Equal(got, tc.want) {
			t.Errorf("%q matched %v, want %v", tc.query, got, tc.want)
		}
	}
}

func TestInteractiveSetupBuildRegistryIsolation(t *testing.T) {
	list := func(_ context.Context, registry, repository string) ([]string, error) {
		switch {
		case registry == "registry.rancher.com":
			return nil, errors.New("registry unavailable")
		case repository == "rancher/rancher-server" && registry == "stgregistry.suse.com":
			return []string{"v2.16.0-feedbee-head", "v2.16.0-head", "v2.16.0-feedbee-head", "v2.16.1-head"}, nil
		case repository == "rancher/rancher" && registry == "docker.io":
			return []string{"v2.16.0-head"}, nil
		}
		return nil, nil
	}
	for _, docker := range []bool{false, true} {
		groups, err := findSetupBuilds(t.Context(), "2.16.0-head", docker, list)
		if err != nil {
			t.Fatal(err)
		}
		matches, failures := 0, 0
		for _, group := range groups {
			matches += group.Matched
			if group.Error != "" {
				failures++
			}
			if group.Matched == 2 && !slices.Equal(group.Tags, []string{"v2.16.0-head", "v2.16.0-feedbee-head"}) {
				t.Errorf("unexpected tag order: %v", group.Tags)
			}
			if docker && group.Repository != "rancher/rancher" {
				t.Fatalf("offered split server image for Docker: %+v", group)
			}
		}
		if (docker && (matches != 1 || failures != 1)) || (!docker && (matches != 3 || failures != 2)) {
			t.Errorf("docker=%t: got %d matches, %d errors", docker, matches, failures)
		}
	}
}

func TestInteractiveSetupBuildLatestHeads(t *testing.T) {
	// Retain every immutable candidate: a current alias may be stale, and a
	// lexically small hash may have the newest created timestamp.
	tags := []string{"v2.9.0-head", "v2.15.0-head", "v2.16.0-head", "v2.17.0-head", "v2.17.1-head", "v2.17-head", "v3.0.0-head", "v2.17.0-abcdefg-head"}
	for i := 0; i < 250; i++ {
		tags = append(tags, fmt.Sprintf("v2.17.0-%07x-head", i))
	}
	list := func(_ context.Context, registry, repository string) ([]string, error) {
		if registry == "stgregistry.suse.com" && repository == "rancher/rancher-server" {
			return tags, nil
		}
		return nil, nil
	}
	groups, err := findSetupBuilds(t.Context(), "latest-heads", false, list)
	if err != nil {
		t.Fatal(err)
	}
	for _, group := range groups {
		if group.Matched == 0 {
			continue
		}
		if group.Matched != 253 || len(group.Tags) != 253 {
			t.Fatalf("lost immutable candidates or included older/invalid lines: %+v", group)
		}
		for _, tag := range []string{"v2.17.0-head", "v2.16.0-head", "v2.15.0-head", "v2.17.0-0000000-head"} {
			if !slices.Contains(group.Tags, tag) {
				t.Errorf("missing %s", tag)
			}
		}
	}
	for _, query := range []string{"2.x.0-head", "2.*.0-head"} {
		match, err := setupBuildMatcher(query)
		if err != nil || !match("v2.9.0-head") || !match("v2.17.0-123abcd-head") || match("v2.17.1-head") || match("v2.17.0-123abcd-head-amd64") {
			t.Fatalf("incorrect wildcard head matching for %s", query)
		}
	}
}

func TestInteractiveSetupBuildSummarySkipsCatalog(t *testing.T) {
	const ref = "stgregistry.suse.com/rancher/rancher-server:v2.17.0-head"
	images := preflightImages{ref: {Labels: map[string]string{
		"org.opencontainers.image.created": "2026-11-17T01:02:03+02:00",
		imagelookup.VersionLabel:           "v2.17.0-123abcd-head",
	}}}
	// No catalog service or companion image is needed for date sorting.
	got, err := inspectSetupBuild(t.Context(), ref, images, nil, setupBuildOptions{summary: true})
	if err != nil || got.Created != "2026-11-16T23:02:03Z" || got.Version != "v2.17.0-123abcd-head" || !got.Moving || got.Charts != nil || got.CatalogImage != "" {
		t.Fatalf("unexpected summary: %+v, %v", got, err)
	}
}

type setupPickerImages struct {
	preflightImages
	digests map[string]string
}

func (s setupPickerImages) Inspect(ctx context.Context, req imagelookup.InspectRequest) (imagelookup.InspectResponse, error) {
	img, err := s.preflightImages.Inspect(ctx, req)
	img.CreatedAt = "2026-11-16T12:34:56Z"
	if digest := s.digests[req.Reference]; digest != "" {
		img.Digest = digest
	}
	return img, err
}

func TestInteractiveSetupBuildMetadata(t *testing.T) {
	const alias = "stgregistry.suse.com/rancher/rancher-server:v2.16.0-head"
	const pin = "stgregistry.suse.com/rancher/rancher-server:v2.16.0-e3599b9-head"
	const assets = "stgregistry.suse.com/rancher/rancher-assets:v2.16.0-e3599b9-head"
	config := imagelookup.ImageConfig{
		Env:    []string{"CATTLE_SERVER_VERSION=v2.16.0-e3599b9-head", "CATTLE_RANCHER_WEBHOOK_VERSION=" + preflightWebhookPin},
		Labels: map[string]string{imagelookup.SourceLabel: "https://github.com/rancher/rancher", imagelookup.RevisionLabel: preflightServerCommit},
	}
	config.Labels[imagelookup.CanonicalReferenceLabel] = pin
	const agentPin = "stgregistry.suse.com/rancher/rancher-agent:v2.16.0-e3599b9-head"
	const agentAlias = "stgregistry.suse.com/rancher/rancher-agent:v2.16.0-head"
	images := setupPickerImages{preflightImages{
		alias: config, pin: config, assets: {Env: []string{"CHART_COMMIT=" + preflightChartsCommit}},
		agentPin:   {Labels: map[string]string{imagelookup.CanonicalReferenceLabel: agentPin}},
		agentAlias: {},
	}, map[string]string{}}
	catalog := &helmLabCatalogService{client: &http.Client{Transport: rancherPlanRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		var body string
		switch req.URL.Path {
		case "/rancher/rancher/" + preflightServerCommit + "/build.yaml":
			body = "webhookVersion: ignored\nfleetVersion: " + preflightFleetPin + "\nturtlesVersion: " + preflightTurtlesPin
		case "/rancher/charts/" + preflightChartsCommit + "/index.yaml":
			body = "apiVersion: v1\nentries:\n  fleet: [{version: " + preflightFleetPin + "}]\n  rancher-webhook: [{version: older}]"
		default:
			t.Fatalf("unexpected request %s", req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
	got, err := inspectSetupBuild(t.Context(), alias, images, catalog, setupBuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Reference != pin || got.AgentReference != agentPin || got.Moving || got.Revision != preflightServerCommit || got.Created != "2026-11-16T12:34:56Z" || got.Digest == "" {
		t.Fatalf("incorrect build identity: %+v", got)
	}
	if got.Charts["rancher-webhook"] != preflightWebhookPin || got.Charts["fleet"] != preflightFleetPin || got.Charts["rancher-turtles"] != preflightTurtlesPin ||
		got.CatalogImage != assets || got.ChartRevision != preflightChartsCommit || !slices.Equal(got.CatalogVersions["rancher-webhook"], []string{"older"}) {
		t.Fatalf("incorrect chart evidence: %+v", got)
	}
	// An alias may move independently while the picker is open.
	images.digests[pin] = "sha256:" + strings.Repeat("a", 64)
	got, err = inspectSetupBuild(t.Context(), alias, images, catalog, setupBuildOptions{})
	if err != nil || got.Reference != alias || got.AgentReference != agentAlias || !got.Moving || got.CatalogVersions != nil || got.CatalogStatus == "" || got.Charts["fleet"] != preflightFleetPin {
		t.Fatalf("changed alias or unknown catalog presented as verified: %+v, %v", got, err)
	}
}

func TestInteractiveSetupBuildRoutes(t *testing.T) {
	for _, base := range []string{"", "/setup-editor"} {
		mux := http.NewServeMux()
		(&interactiveServer{token: "fixture"}).registerHandlersAt(mux, nil, base)
		for _, tc := range []struct {
			method, path string
			status       int
		}{
			{"GET", "/api/rancher-builds", 403},
			{"POST", "/api/rancher-builds?token=fixture", 405},
			{"GET", "/api/rancher-builds?token=fixture&version=not-a-selector", 400},
			{"GET", "/api/rancher-builds?token=fixture&reference=example.org/rancher/rancher:v2.17-head", 400},
			{"GET", "/static/setup_build_picker.js?token=fixture", 200},
		} {
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(tc.method, base+tc.path, nil))
			if response.Code != tc.status {
				t.Errorf("%s %s returned %d, want %d", tc.method, base+tc.path, response.Code, tc.status)
			}
		}
	}
}

func TestInteractiveSetupBuildRequiresMatchingAgent(t *testing.T) {
	const tag = "v2.16.1-83eabe0-head"
	const server = "stgregistry.suse.com/rancher/rancher-server:" + tag
	const agent = "stgregistry.suse.com/rancher/rancher-agent:" + tag
	images := preflightImages{server: {Labels: map[string]string{
		imagelookup.CanonicalReferenceLabel: "rancher/rancher-server:" + tag,
	}}}
	if _, err := inspectSetupBuild(t.Context(), server, images, &helmLabCatalogService{}, setupBuildOptions{}); err == nil || !strings.Contains(err.Error(), agent) {
		t.Fatalf("expected missing agent to block selection, got %v", err)
	}
	images[agent] = imagelookup.ImageConfig{Labels: map[string]string{
		imagelookup.CanonicalReferenceLabel: "rancher/rancher-agent:v2.16.1-1234567-head",
	}}
	if _, err := inspectSetupBuild(t.Context(), server, images, &helmLabCatalogService{}, setupBuildOptions{}); err == nil || !strings.Contains(err.Error(), "mismatched canonical tags") {
		t.Fatalf("expected mismatched agent to block selection, got %v", err)
	}
}

type setupBuildLookup struct {
	preflightImages
	calls []string
	fail  map[string]error
}

func (s *setupBuildLookup) Inspect(ctx context.Context, req imagelookup.InspectRequest) (imagelookup.InspectResponse, error) {
	s.calls = append(s.calls, req.Reference)
	if err := s.fail[req.Reference]; err != nil {
		return imagelookup.InspectResponse{}, err
	}
	return s.preflightImages.Inspect(ctx, req)
}

func TestInteractiveSetupBuildReportResolvesSameTag(t *testing.T) {
	const tag = "v2.16.1-83eabe0-head"
	const prefix = "stgregistry.suse.com/rancher/"
	const server = prefix + "rancher-server:" + tag
	const legacy = prefix + "rancher:" + tag
	const agent = prefix + "rancher-agent:" + tag
	const assets = prefix + "rancher-assets:" + tag
	// Even a cached report naming the old repository must resolve to the
	// production server and the corresponding agent for that exact build.
	report := strings.Replace(indexedBuildReport("2.16", tag), server, legacy, 1)
	build, err := parseSetupBuildReport("reports/v2.16/"+tag+".md", []byte(report))
	if err != nil || build.Reference != legacy {
		t.Fatalf("unexpected report: %+v, %v", build, err)
	}
	serverConfig := func(ref string) imagelookup.ImageConfig {
		return imagelookup.ImageConfig{Labels: map[string]string{
			imagelookup.CanonicalReferenceLabel: ref,
			imagelookup.SourceLabel:             "https://github.com/rancher/rancher-prime.git",
			imagelookup.OSSRevisionLabel:        "83eabe0306f431333b8631fded8eb75d46ded86b",
		}}
	}
	for _, tc := range []struct {
		name                  string
		opts                  setupBuildOptions
		wantServer, wantAgent string
		calls                 []string
	}{
		{"production", setupBuildOptions{fromReport: true}, server, agent, []string{server, agent, assets}},
		{"legacy only", setupBuildOptions{fromReport: true}, legacy, agent, []string{server, legacy, agent, assets}},
		{"direct remains exact", setupBuildOptions{}, legacy, agent, []string{legacy, agent, assets}},
		{"docker full image", setupBuildOptions{fromReport: true, docker: true}, legacy, "", []string{legacy, assets}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			images := &setupBuildLookup{preflightImages: preflightImages{
				tc.wantServer: serverConfig(tc.wantServer),
				agent:         {Labels: map[string]string{imagelookup.CanonicalReferenceLabel: agent}},
			}}
			got, err := inspectSetupBuild(t.Context(), build.Reference, images, nil, tc.opts)
			if err != nil || got.Reference != tc.wantServer || got.AgentReference != tc.wantAgent || !slices.Equal(images.calls, tc.calls) {
				t.Fatalf("unexpected review: %+v, %v, calls=%v", got, err, images.calls)
			}
			if !tc.opts.docker {
				request, custom, err := parseCustomRancherImageRequest(got.Reference)
				if err != nil || !custom || request.agentImage != got.AgentReference {
					t.Fatalf("planner derived a different agent: %+v, %v", request, err)
				}
			}
		})
	}
	t.Run("lookup error does not switch repositories", func(t *testing.T) {
		images := &setupBuildLookup{fail: map[string]error{server: context.DeadlineExceeded}}
		_, err := inspectSetupBuild(t.Context(), build.Reference, images, nil, setupBuildOptions{fromReport: true})
		if !errors.Is(err, context.DeadlineExceeded) || !slices.Equal(images.calls, []string{server}) {
			t.Fatalf("unexpected fallback after %v: %v", err, images.calls)
		}
	})
	t.Run("wrong revision", func(t *testing.T) {
		cfg := serverConfig(server)
		cfg.Labels[imagelookup.OSSRevisionLabel] = strings.Repeat("a", 40)
		images := preflightImages{server: cfg, agent: {Labels: map[string]string{imagelookup.CanonicalReferenceLabel: agent}}}
		_, err := inspectSetupBuild(t.Context(), build.Reference, images, nil, setupBuildOptions{fromReport: true})
		if err == nil || !strings.Contains(err.Error(), "public OSS revision") {
			t.Fatalf("expected conflicting report revision to block selection, got %v", err)
		}
	})
}
