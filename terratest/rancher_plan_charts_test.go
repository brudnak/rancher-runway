package test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPreviousRancherMinorLine(t *testing.T) {
	previousMinorLine, err := previousRancherMinorLine("2.15")
	if err != nil {
		t.Fatalf("expected previous Rancher minor line, got error: %v", err)
	}

	if previousMinorLine != "2.14" {
		t.Fatalf("expected previous Rancher minor line 2.14, got %s", previousMinorLine)
	}
}

func TestFindLatestMinorReleaseIgnoresPrereleases(t *testing.T) {
	results := []helmSearchResult{
		{Version: "2.15.0-alpha3"},
		{Version: "2.14.1-rc1"},
		{Version: "2.14.1"},
		{Version: "2.14.0"},
	}

	version, err := findLatestMinorRelease(results, "2.14")
	if err != nil {
		t.Fatalf("expected released chart version, got error: %v", err)
	}

	if version != "2.14.1" {
		t.Fatalf("expected latest released 2.14.x chart version, got %s", version)
	}
}

func TestFindLatestMinorReleaseErrorsWithoutGA(t *testing.T) {
	results := []helmSearchResult{
		{Version: "2.15.0-alpha3"},
		{Version: "2.15.0-rc1"},
	}

	_, err := findLatestMinorRelease(results, "2.15")
	if err == nil {
		t.Fatal("expected an error when no released chart version exists")
	}
}

func TestFindLatestReleaseIgnoresPrereleases(t *testing.T) {
	results := []helmSearchResult{
		{Version: "2.15.0-alpha3"},
		{Version: "2.14.2"},
		{Version: "2.14.1"},
		{Version: "2.13.9"},
	}

	version, err := findLatestRelease(results)
	if err != nil {
		t.Fatalf("expected latest released chart version, got error: %v", err)
	}
	if version != "2.14.2" {
		t.Fatalf("expected latest released chart version 2.14.2, got %s", version)
	}
}

func TestRCSBuildsUseStagingSources(t *testing.T) {
	for _, requestedDistro := range []string{"auto", "community"} {
		repoCandidates, resolvedDistro, _ := chooseRancherSourceCandidates(requestedDistro, "rcs")
		if resolvedDistro != "community-staging" {
			t.Fatalf("expected RCS build in %s mode to resolve community-staging, got %q", requestedDistro, resolvedDistro)
		}
		if !slices.Contains(repoCandidates, "optimus-rancher-latest") {
			t.Fatalf("expected RCS build in %s mode to include staging chart candidates, got %v", requestedDistro, repoCandidates)
		}
	}

	image, tag, agent, _ := resolveImageSettings("2.15.0-rcs-e20f.1", "rcs", "community-staging")
	if image != "stgregistry.suse.com/rancher/rancher" || tag != "v2.15.0-rcs-e20f.1" {
		t.Fatalf("expected staging Rancher image for an RCS build, got image=%q tag=%q", image, tag)
	}
	if agent != "stgregistry.suse.com/rancher/rancher-agent:v2.15.0-rcs-e20f.1" {
		t.Fatalf("expected staging agent image for an RCS build, got %q", agent)
	}
}

func TestParseHelmSearchResultsSkipsLeadingWarnings(t *testing.T) {
	output := []byte(`WARNING: Kubernetes configuration file is group-readable. This is insecure.
WARNING: Kubernetes configuration file is world-readable. This is insecure.
[{"name":"rancher-latest/rancher","version":"2.14.1","app_version":"v2.14.1"}]`)

	results, err := parseHelmSearchResults(output)
	if err != nil {
		t.Fatalf("expected helm search results despite leading warnings, got error: %v", err)
	}
	if len(results) != 1 || results[0].Name != "rancher-latest/rancher" || results[0].Version != "2.14.1" {
		t.Fatalf("unexpected helm search results: %#v", results)
	}
}

func TestFilterHelmSearchResultsByRepoAliasRejectsFuzzyMatches(t *testing.T) {
	const targetVersion = "2.15.1-dd124b489440ca731df3c45205e782e6750912af-head"
	results := []helmSearchResult{
		{Name: "optimus-rancher-latest/rancher", Version: targetVersion, AppVersion: "v" + targetVersion},
		{Name: "rancher-latest/rancher-webhook", Version: "110.0.2+up0.11.1-rc.3"},
		{Name: "rancher-latest/rancher", Version: "2.15.0", AppVersion: "v2.15.0"},
	}

	filtered := filterHelmSearchResultsByRepoAlias(results, "rancher-latest")
	if len(filtered) != 1 {
		t.Fatalf("expected one exact rancher-latest chart result, got %#v", filtered)
	}
	if filtered[0].Name != "rancher-latest/rancher" || filtered[0].Version != "2.15.0" {
		t.Fatalf("unexpected exact chart result: %#v", filtered[0])
	}
	if hasChartVersion(filtered, targetVersion) {
		t.Fatalf("fuzzy Optimus result leaked into rancher-latest results: %#v", filtered)
	}
}

func TestSearchHelmRepoVersionsRejectsFuzzyRepositoryMatches(t *testing.T) {
	const targetVersion = "2.15.1-dd124b489440ca731df3c45205e782e6750912af-head"
	fakeHelm := `#!/bin/sh
printf '%s\n' '[{"name":"optimus-rancher-latest/rancher","version":"` + targetVersion + `","app_version":"v` + targetVersion + `"},{"name":"rancher-latest/rancher","version":"2.15.0","app_version":"v2.15.0"}]'
`
	installFakeHelm(t, fakeHelm)

	results, err := searchHelmRepoVersions("rancher-latest")
	if err != nil {
		t.Fatalf("search rancher-latest: %v", err)
	}
	if len(results) != 1 || results[0].Name != "rancher-latest/rancher" || results[0].Version != "2.15.0" {
		t.Fatalf("fuzzy Optimus chart leaked into rancher-latest results: %#v", results)
	}
}

func TestFindExactRequestedChartAcrossReposUsesPlainGlobalSearch(t *testing.T) {
	const targetVersion = "2.15.1-dd124b489440ca731df3c45205e782e6750912af-head"
	fakeHelm := `#!/bin/sh
if [ "$1" = "search" ] && [ "$2" = "repo" ] && [ "$3" = "rancher" ] && [ "$4" = "--devel" ]; then
  printf '%s\n' '[{"name":"rancher-latest/rancher","version":"2.15.0","app_version":"v2.15.0"},{"name":"optimus-rancher-latest/rancher","version":"` + targetVersion + `","app_version":"v` + targetVersion + `"}]'
else
  printf '%s\n' '[]'
fi
`
	installFakeHelm(t, fakeHelm)

	match, err := findExactRequestedChartAcrossRepos(
		[]string{"rancher-prime", "rancher-latest", "optimus-rancher-latest"},
		targetVersion,
	)
	if err != nil {
		t.Fatalf("find exact requested chart: %v", err)
	}
	if match.repoAlias != "optimus-rancher-latest" || match.chartVersion != targetVersion {
		t.Fatalf("expected exact Optimus chart, got %#v", match)
	}
}

func installFakeHelm(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "helm")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake Helm executable: %v", err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestResolveChartAndBaselinePrimeHeadSelectsExactOptimusChart(t *testing.T) {
	target := "2.15.1-dd124b489440ca731df3c45205e782e6750912af-head"
	binDir := t.TempDir()
	helmScript := `#!/bin/sh
case "$3" in
  rancher-prime/rancher)
    printf '%s\n' '[{"name":"rancher-prime/rancher","version":"2.14.4","app_version":"v2.14.4"}]'
    ;;
  rancher-latest/rancher)
    printf '%s\n' '[{"name":"rancher-latest/rancher","version":"2.15.0","app_version":"v2.15.0"}]'
    ;;
  optimus-rancher-latest/rancher)
    printf '%s\n' '[{"name":"optimus-rancher-latest/rancher","version":"2.15.1-dd124b489440ca731df3c45205e782e6750912af-head","app_version":"v2.15.1-dd124b489440ca731df3c45205e782e6750912af-head"}]'
    ;;
  *)
    printf '%s\n' '[{"name":"rancher-prime/rancher","version":"2.14.4","app_version":"v2.14.4"},{"name":"rancher-latest/rancher","version":"2.15.0","app_version":"v2.15.0"},{"name":"optimus-rancher-latest/rancher","version":"2.15.1-dd124b489440ca731df3c45205e782e6750912af-head","app_version":"v2.15.1-dd124b489440ca731df3c45205e782e6750912af-head"}]'
    ;;
esac
`
	if err := os.WriteFile(filepath.Join(binDir, "helm"), []byte(helmScript), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	candidates, _, _ := chooseRancherSourceCandidates("prime", "head")
	repo, chart, baseline, err := resolveChartAndBaseline(candidates, target, "2.15", "head")
	if err != nil {
		t.Fatalf("resolve Prime head chart: %v", err)
	}
	if repo != "optimus-rancher-latest" || chart != target || baseline != "2.15.0" {
		t.Fatalf("unexpected Prime head resolution: repo=%q chart=%q baseline=%q", repo, chart, baseline)
	}
}

func TestHelmChartSearchSessionReusesOneGlobalSearchAcrossPlansAndBaselines(t *testing.T) {
	const target15 = "2.15.1-dd124b489440ca731df3c45205e782e6750912af-head"
	const target13 = "2.13.9-cbe53e9ce507e4b10d42076e51f1a1b937087224-head"
	callLog := filepath.Join(t.TempDir(), "helm-calls")
	t.Setenv("HELM_CALL_LOG", callLog)
	installFakeHelm(t, `#!/bin/sh
printf '%s\n' call >> "$HELM_CALL_LOG"
printf '%s\n' '[{"name":"rancher-latest/rancher","version":"2.15.0","app_version":"v2.15.0"},{"name":"rancher-latest/rancher","version":"2.13.8","app_version":"v2.13.8"},{"name":"rancher-prime/rancher","version":"2.15.0","app_version":"v2.15.0"},{"name":"optimus-rancher-latest/rancher","version":"`+target15+`","app_version":"v`+target15+`"},{"name":"optimus-rancher-latest/rancher","version":"`+target13+`","app_version":"v`+target13+`"}]'
`)

	session := newHelmChartSearchSession()
	candidates := []string{"rancher-prime", "rancher-latest", "optimus-rancher-latest"}
	for _, testCase := range []struct {
		version      string
		minorLine    string
		wantBaseline string
	}{
		{version: target15, minorLine: "2.15", wantBaseline: "2.15.0"},
		{version: target13, minorLine: "2.13", wantBaseline: "2.13.8"},
	} {
		repo, chart, baseline, err := resolveChartAndBaselineWithSearchSession(session, candidates, testCase.version, testCase.minorLine, "head")
		if err != nil {
			t.Fatalf("resolve %s: %v", testCase.version, err)
		}
		if repo != "optimus-rancher-latest" || chart != testCase.version || baseline != testCase.wantBaseline {
			t.Fatalf("unexpected resolution for %s: repo=%q chart=%q baseline=%q", testCase.version, repo, chart, baseline)
		}
	}

	calls, err := os.ReadFile(callLog)
	if err != nil {
		t.Fatalf("read Helm call log: %v", err)
	}
	if got := len(strings.Fields(string(calls))); got != 1 {
		t.Fatalf("expected one global Helm search reused across both plans and their baselines, got %d calls", got)
	}
}

func TestRecordResolvedChartMatchPrefersExactTargetOverFallbackBaseline(t *testing.T) {
	var best *resolvedChartMatch
	recordResolvedChartMatch(&best, "rancher-prime", "2.14.0", "2.14.0", 1)
	recordResolvedChartMatch(&best, "optimus-rancher-alpha", "2.14.1-alpha7", "2.14.0", 0)

	if best == nil {
		t.Fatal("expected a chart match")
	}
	if best.repoAlias != "optimus-rancher-alpha" || best.chartVersion != "2.14.1-alpha7" {
		t.Fatalf("expected exact alpha chart to beat fallback baseline, got %#v", best)
	}
}

func TestRecordResolvedChartMatchKeepsPrimeOnExactTie(t *testing.T) {
	var best *resolvedChartMatch
	recordResolvedChartMatch(&best, "rancher-prime", "2.14.1-alpha7", "2.14.0", 0)
	recordResolvedChartMatch(&best, "rancher-alpha", "2.14.1-alpha7", "2.14.0", 0)

	if best == nil {
		t.Fatal("expected a chart match")
	}
	if best.repoAlias != "rancher-prime" {
		t.Fatalf("expected first exact Prime match to win the tie, got %#v", best)
	}
}
