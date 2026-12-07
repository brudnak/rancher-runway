package runwaymcp

import (
	"encoding/json"
	"testing"

	"github.com/brudnak/ha-rancher-rke2/terratest/ui"
)

func TestGoalsOfferAUsableFirstCall(t *testing.T) {
	const issue = "https://github.com/rancher/rancher/issues/4321"
	for _, tc := range []struct {
		query, tool, key string
		value            any
	}{
		{"what should I test today?", "triage_my_work", "live", true},
		{"show my saved assigned issues offline", "triage_my_work", "live", false},
		{"spin up latest head", "prepare_environment", "tag", "head"},
		{"spin up 2.16-head", "prepare_environment", "tag", "2.16-head"},
		{"find an existing environment with the fix for " + issue, "find_environment_for_fix", "issueUrl", issue},
		{"which case outcomes did we record last time for " + issue, "list_packages", "issueUrl", issue},
		{"which workspace am I connected to?", "connection_status", "", nil},
		{"show run provisioning progress", "list_runs", "", nil},
		{issue, "issue_readiness", "issueUrl", issue},
		{"what did my AWS clusters cost?", "cost_history", "", nil},
		{"review my Linode cleanup candidates", "linode_inventory", "", nil},
		{"why did this test fail?", "test_history", "", nil},
		{"compare two finished test runs for regressions", "test_history", "", nil},
		{"open the SQL cache snapshots", "cache_snapshots", "", nil},
		{"does https://github.com/rancher/rancher/pull/123 appear in 2.16-head?", "verify_pr_build", "pullRequest", "https://github.com/rancher/rancher/pull/123"},
		{"v2.16-head", "find_builds", "query", "v2.16-head"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			result := discover(tc.query).(object)
			hits := result["workflows"].([]object)
			if len(hits) == 0 || len(hits) > 3 || len(result["workspaces"].([]object)) > 4 {
				t.Fatal(result)
			}
			first := hits[0]["firstCall"].(object)
			args, ready := first["arguments"].(object)
			if first["tool"] != tc.tool || !ready || (tc.key != "" && args[tc.key] != tc.value) {
				t.Errorf("first call = %v, want %s %s=%v", first, tc.tool, tc.key, tc.value)
			}
		})
	}
}

func TestWorkspaceOverviewIncludesCleanupCostsAndQA(t *testing.T) {
	for _, query := range []string{"", "show me what I can do here", "workspace overview"} {
		want := map[string]bool{"linode_inventory": true, "aws_inventory": true, "cost_history": true, "triage_my_work": true}
		for _, flow := range discover(query).(object)["workflows"].([]object) {
			delete(want, flow["firstCall"].(object)["tool"].(string))
		}
		if len(want) != 0 {
			t.Fatalf("%s omitted %v", query, want)
		}
	}
}

func TestDiscoveryKeepsMissingInputsAndUnsupportedTargetsExplicit(t *testing.T) {
	for _, q := range []string{"find existing environment with this fix", "find existing environment with fix for https://github.com/a/b/issues/1 or https://github.com/a/b/issues/2", "prepare a Rancher head for 2.16"} {
		call := discover(q).(object)["workflows"].([]object)[0]["firstCall"].(object)
		if call["missingInputs"] == nil || call["arguments"] != nil {
			t.Errorf("%q invented arguments: %v", q, call)
		}
	}
	for _, q := range []string{"spin up latest head in Linode Docker", "does head contain this fix?"} {
		for _, hit := range discover(q).(object)["workflows"].([]object) {
			if hit["firstCall"].(object)["tool"] == "prepare_environment" {
				t.Errorf("%q suggested an AWS plan", q)
			}
		}
	}
	if got := discover("what can Runway do?").(object); len(got["workspaces"].([]object)) != len(guideFor) {
		t.Fatal("a general question should surface the complete map")
	}
	if got := discover("unicycling").(object); len(got["workspaces"].([]object)) != 0 || got["usage"] == nil {
		t.Fatal(got)
	}
	if got := discover("verify_pr_build").(object); got["tool"].(object)["name"] != "verify_pr_build" {
		t.Fatal(got)
	}
}

func TestWorkflowCatalogReferencesExecutableSchemas(t *testing.T) {
	var catalog capabilityCatalog
	if err := json.Unmarshal([]byte(ui.RunwayCapabilitiesJSON), &catalog); err != nil {
		t.Fatal(err)
	}
	for _, a := range catalog.Actions {
		if a.Surface != "mcp" {
			continue
		}
		for _, n := range append([]string{a.FirstCall.Tool}, a.Tools...) {
			if toolByName(n) == nil {
				t.Fatalf("%s names missing tool %s", a.ID, n)
			}
		}
		for _, w := range a.Workspaces {
			if guideFor[w] == "" {
				t.Fatalf("%s references missing workspace %s", a.ID, w)
			}
		}
		tDef := toolByName(a.FirstCall.Tool)
		for k := range a.Input {
			if _, ok := tDef.Fields[k]; !ok {
				t.Errorf("%s needs unknown input %s", a.ID, k)
			}
		}
		for k := range a.FirstCall.Arguments {
			if _, ok := tDef.Fields[k]; !ok {
				t.Errorf("%s supplies unknown input %s", a.ID, k)
			}
		}
	}
}
