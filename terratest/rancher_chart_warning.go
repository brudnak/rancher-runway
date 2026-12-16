package test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/brudnak/ha-rancher-rke2/internal/imagelookup"
	"gopkg.in/yaml.v3"
)

// A moving alias can resolve to the same image. Only relax the check when
// the requested commit matches the rendered tag, or a manual install pins it.
func explicitCommitInstall(plan *RancherResolvedPlan, command, rendered string) bool {
	if plan == nil {
		return false
	}
	server, err := imagelookup.ParseTaggedInstallImage(rendered)
	if err != nil {
		return false
	}
	version := imagelookup.NormalizeVersionInput(server.Tag)
	if !isCommitHeadRancherVersion(version) {
		return false
	}
	if plan.Mode == "manual" {
		fields, err := parseHelmCommandFields(command)
		return err == nil && len(fields) > 1 && fields[1] == rancherHelmOperationInstall
	}
	request := plan.RequestedVersion
	if strings.Contains(request, "/") {
		image, err := imagelookup.ParseTaggedInstallImage(request)
		if err != nil {
			return false
		}
		request = image.Tag
	}
	return imagelookup.NormalizeVersionInput(request) == version
}

type systemChartMismatch struct {
	server, source, revision string
	missing                  []string
}

func missingSystemCharts(index systemChartIndex, pins map[string]string, server, source, revision string) *systemChartMismatch {
	var missing []string
	for chart, version := range pins {
		if version != "" && !index.contains(chart, version) {
			missing = append(missing, chart+"@"+version)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	slices.Sort(missing)
	return &systemChartMismatch{server: server, source: source, revision: revision, missing: missing}
}

func (m *systemChartMismatch) Error() string {
	return fmt.Sprintf("%s requires %s, missing from %s (rancher/charts %s). Select a Rancher build and chart catalog containing these versions", m.server, strings.Join(m.missing, ", "), m.source, m.revision)
}

// Diagnostic lookups share a short deadline. The index alone establishes
// absence. Only a matching entry at the same commit establishes withdrawal.
func (m *systemChartMismatch) warning(ctx context.Context, catalog *helmLabCatalogService) string {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	details := make([]string, len(m.missing))
	var wg sync.WaitGroup
	for i, pin := range m.missing {
		wg.Go(func() {
			name, version, _ := strings.Cut(pin, "@")
			details[i] = pin + " (" + chartAbsenceReason(ctx, catalog, m.revision, name, version) + ")"
		})
	}
	wg.Wait()
	verb := "is"
	if len(details) > 1 {
		verb = "are"
	}
	return fmt.Sprintf("%s %s missing from %s (rancher/charts %.12s). You can continue with this build, but Rancher may not become ready.", strings.Join(details, ", "), verb, m.source, m.revision)
}

var chartEntryName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,79}$`)
var chartEntryVersion = regexp.MustCompile(`^[0-9][0-9A-Za-z.+-]{0,127}$`)

func chartAbsenceReason(ctx context.Context, catalog *helmLabCatalogService, revision, chart, version string) string {
	const unknown = "reason unknown"
	if ctx.Err() != nil || !imagelookup.GitRevisionPattern.MatchString(revision) || !chartEntryName.MatchString(chart) || !chartEntryVersion.MatchString(version) {
		return unknown
	}
	path := "entries/" + chart + "/" + version + ".yaml"
	raw, err := catalog.fetch(ctx, "https://raw.githubusercontent.com/rancher/charts/"+revision+"/"+path, 128<<10, false)
	var entry struct {
		Name, Version string
		Withdrawn     bool
	}
	if err != nil || yaml.Unmarshal(raw, &entry) != nil || entry.Name != chart || entry.Version != version || !entry.Withdrawn {
		return unknown
	}
	// Only attribute a reason to a merged withdrawal for this exact entry.
	const api = "https://api.github.com/repos/rancher/charts/commits"
	query := url.Values{"sha": {revision}, "path": {path}, "per_page": {"1"}}
	raw, err = catalog.fetch(ctx, api+"?"+query.Encode(), 128<<10, false)
	var history []struct{ SHA string }
	if err != nil || json.Unmarshal(raw, &history) != nil || len(history) == 0 || !imagelookup.GitRevisionPattern.MatchString(history[0].SHA) {
		return "withdrawn"
	}
	raw, err = catalog.fetch(ctx, api+"/"+history[0].SHA+"/pulls", 512<<10, false)
	var pulls []struct {
		Number      int
		Title, Body string
		MergeCommit string `json:"merge_commit_sha"`
		MergedAt    string `json:"merged_at"`
	}
	if err != nil || json.Unmarshal(raw, &pulls) != nil {
		return "withdrawn"
	}
	for _, pr := range pulls {
		if pr.Number <= 0 || pr.MergedAt == "" || pr.MergeCommit != history[0].SHA || !strings.HasSuffix(" "+pr.Title, " withdraw "+chart+" "+version) {
			continue
		}
		reason := "withdrawn"
		for _, line := range strings.Split(pr.Body, "\n") {
			if value, ok := strings.CutPrefix(line, "Reason:"); ok {
				value = imagelookup.SafeOCIProvenanceLabel(value)
				if value != "" && len(value) <= 160 {
					reason += " — " + value
				}
				break
			}
		}
		return fmt.Sprintf("%s, rancher/charts#%d", reason, pr.Number)
	}
	return "withdrawn"
}
