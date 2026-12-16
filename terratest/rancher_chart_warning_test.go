package test

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/brudnak/ha-rancher-rke2/internal/imagelookup"
)

func TestRancherAssetsPreflightWarningExactInstall(t *testing.T) {
	const tag = "v2.16.1-83eabe0-head"
	const server = "stgregistry.suse.com/rancher/rancher-server:" + tag
	const agent = "stgregistry.suse.com/rancher/rancher-agent:" + tag
	const source = "83eabe0306f431333b8631fded8eb75d46ded86b"
	const revision = "c3fbb91f2280cf49bb20cf987b4a2298ca3240b2"
	const withdrawal = "3d75adcdaf7fd0ecc9d596c0b28803a6a200acea"
	const webhook = "111.0.2+up0.12.2"
	const entry = "entries/rancher-webhook/" + webhook + ".yaml"
	const command = "helm install rancher the-chart --set image.tag=" + tag
	installFakeHelm(t, `#!/bin/sh
cat <<'YAML'
kind: Deployment
spec:
  template:
    spec:
      initContainers: [{name: rancher-charts-copy, image: `+preflightAssetsImage+`}]
      containers:
        - name: rancher
          image: `+server+`
          env: [{name: IMPERATIVE_API_DIRECT, value: "true"}]
YAML
`)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte("#!/bin/sh\necho '"+revision+" refs/heads/dev-v2.16'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	images := preflightImages{
		server: {Labels: map[string]string{
			imagelookup.CanonicalReferenceLabel: server,
			imagelookup.SourceLabel:             "https://github.com/rancher/rancher-prime.git",
			imagelookup.RevisionLabel:           preflightServerCommit,
			imagelookup.OSSRevisionLabel:        source,
		}},
		agent:                {Labels: map[string]string{imagelookup.CanonicalReferenceLabel: agent}},
		preflightAssetsImage: {Env: []string{"CHART_COMMIT=" + preflightChartsCommit}},
	}
	catalog := &helmLabCatalogService{client: &http.Client{Transport: rancherPlanRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		var body string
		switch req.URL.Path {
		case "/rancher/rancher/" + source + "/build.yaml":
			body = "chartDefaultBranch: dev-v2.16\nwebhookVersion: " + webhook + "\nremoteDialerProxyVersion: 111.0.3+up0.9.3\nturtlesVersion: 111.0.1+up0.28.1\nfleetVersion: 111.0.2+up0.17.1\n"
		case "/rancher/charts/" + revision + "/index.yaml":
			body = `apiVersion: v1
entries:
  rancher-webhook: [{version: 111.0.2+up0.12.2-rc.3}]
  fleet: [{version: 111.0.2+up0.17.1}]
  fleet-crd: [{version: 111.0.2+up0.17.1}]
`
		case "/rancher/charts/" + revision + "/" + entry:
			body = "name: rancher-webhook\nversion: " + webhook + "\nwithdrawn: true\n"
		case "/rancher/charts/" + revision + "/entries/rancher-turtles/111.0.1+up0.28.1.yaml":
			return nil, errors.New("no metadata")
		case "/repos/rancher/charts/commits":
			query := req.URL.Query()
			if query.Get("path") != entry || query.Get("sha") != revision {
				t.Errorf("wrong withdrawal lookup %s", req.URL)
			}
			body = `[{"sha":"` + withdrawal + `"}]`
		case "/repos/rancher/charts/commits/" + withdrawal + "/pulls":
			body = `[{"number":9921,"title":"[staging] withdraw rancher-webhook 111.0.2+up0.12.2","body":"Reason: Chart contains CVEs\n\nDetails","merged_at":"2026-12-15T20:54:56Z","merge_commit_sha":"` + withdrawal + `"}]`
		default:
			t.Errorf("unexpected URL %s", req.URL)
			return nil, errors.New("unexpected URL")
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
	checkWarning := func(summary string) {
		t.Helper()
		for _, want := range []string{
			"dev-v2.16", revision[:12], "rancher-webhook@" + webhook + " (withdrawn",
			"Chart contains CVEs", "rancher/charts#9921", "may not become ready",
			"rancher-turtles@111.0.1+up0.28.1 (reason unknown)",
		} {
			if !strings.Contains(summary, want) {
				t.Fatalf("expected %q in %q", want, summary)
			}
		}
		if strings.Contains(summary, "fleet@") || strings.Contains(summary, "remotedialer-proxy") {
			t.Fatalf("unexpected chart warning in %q", summary)
		}
	}
	preview, err := inspectSetupBuild(t.Context(), server, images, catalog, setupBuildOptions{fromReport: true})
	if err != nil || preview.Reference != server || preview.AgentReference != agent || preview.ChartRevision != revision {
		t.Fatalf("preview=%+v err=%v", preview, err)
	}
	checkWarning(preview.ChartWarning)
	for _, tc := range []struct {
		request, operation string
		warn               bool
	}{
		{server, rancherHelmOperationInstall, true},
		{"2.16.1-83eabe0-head", rancherHelmOperationInstall, true},
		{server, rancherHelmOperationUpgrade, false},
		{"2.16.1-head", rancherHelmOperationInstall, false},
		{"2.16.1-abcdef0-head", rancherHelmOperationInstall, false},
		{"2.16.1", rancherHelmOperationInstall, false},
	} {
		plan := &RancherResolvedPlan{RequestedVersion: tc.request, HelmCommands: []string{command}}
		summary, err := checkPlannedRancherAssets(t.Context(), command, "1.36.7", images, catalog, plan, tc.operation)
		if !tc.warn {
			if err == nil || !strings.Contains(err.Error(), "rancher-webhook@"+webhook) {
				t.Fatalf("%s %s should still block: %q %v", tc.operation, tc.request, summary, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		plan.SystemChartPreflight = summary
		dialog := buildResolvedPlansDialogMessage([]*RancherResolvedPlan{plan})
		if !strings.Contains(dialog, "System chart preflight: Warning: ") || plan.HelmCommands[0] != command {
			t.Fatalf("expected warning and unchanged command: %s", dialog)
		}
		checkWarning(dialog)
	}
	manual := &RancherResolvedPlan{Mode: "manual"}
	if !explicitCommitInstall(manual, command, server) || explicitCommitInstall(manual, "helm upgrade rancher the-chart", server) {
		t.Fatal("only manual installs qualify for a warning")
	}
	digestRef := server + "@sha256:" + strings.Repeat("a", 64)
	if !explicitCommitInstall(&RancherResolvedPlan{RequestedVersion: digestRef}, command, digestRef) {
		t.Fatal("the digest must not hide the explicit commit")
	}
	delete(images, preflightAssetsImage)
	_, err = checkPlannedRancherAssets(t.Context(), command, "1.36.7", images, catalog, &RancherResolvedPlan{RequestedVersion: server}, rancherHelmOperationInstall)
	if err == nil || !strings.Contains(err.Error(), "registry could not find the rancher-assets image") {
		t.Fatalf("expected missing image to block, got %v", err)
	}
}

func TestRancherAssetsPreflightWarningRequiresEvidence(t *testing.T) {
	const version = "111.0.2+up0.12.2"
	const entry = "name: rancher-webhook\nversion: " + version + "\n"
	for _, tc := range []struct{ metadata, want string }{
		{entry + "withdrawn: true", "withdrawn"},
		{entry + "withdrawn: false", "reason unknown"},
		{strings.Replace(entry, version, "1.2.3", 1) + "withdrawn: true", "reason unknown"},
		{"broken: [", "reason unknown"},
	} {
		catalog := &helmLabCatalogService{client: &http.Client{Transport: rancherPlanRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Host == "api.github.com" {
				return nil, errors.New("GitHub API unavailable")
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(tc.metadata))}, nil
		})}}
		if got := chartAbsenceReason(t.Context(), catalog, preflightChartsCommit, "rancher-webhook", version); got != tc.want {
			t.Errorf("got %q, want %q for %q", got, tc.want, tc.metadata)
		}
	}
}
