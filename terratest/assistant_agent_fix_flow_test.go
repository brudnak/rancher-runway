package test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/brudnak/ha-rancher-rke2/internal/prbuild"
)

func agentFixReportFixture(t *testing.T) prbuild.Report {
	t.Helper()
	// The verifier's nested row types are intentionally private. Exercise its
	// actual JSON contract, including different immutable server/agent digests.
	raw := fmt.Sprintf(`{
		"issue":{"html_url":"https://github.com/rancher/rancher/issues/42","state":"open"},
		"prs":[{"pull":{"url":"https://github.com/rancher/rancher/pull/12","merged":true}}],
		"linksComplete":true,"prsComplete":true,"verdict":"ready","targetLine":"2.16","platform":"linux/amd64",
		"workflow":{"state":"qa_ready","greenLight":true},
		"builds":[{"ready":true,"line":"2.16","registry":"docker.io","tag":"head","requiredFixes":1,"includedFixes":1,
			"provenFixPRs":["https://github.com/rancher/rancher/pull/12"],
			"matches":[{"pr":"https://github.com/rancher/rancher/pull/12","server":{"verdict":"included"},"agent":{"verdict":"included"}}],
			"server":{"reference":"docker.io/rancher/rancher:head","platform":"linux/amd64","platformDigest":"sha256:%s","found":true},
			"agent":{"reference":"docker.io/rancher/rancher-agent:head","platform":"linux/amd64","platformDigest":"sha256:%s","found":true}
		}]}`, strings.Repeat("a", 64), strings.Repeat("b", 64))
	var report prbuild.Report
	if err := json.Unmarshal([]byte(raw), &report); err != nil {
		t.Fatal(err)
	}
	return report
}

func checkAgentFixAction(t *testing.T, got agentRow, status, tool string, args agentRow) {
	t.Helper()
	if status != "" && got["environmentStatus"] != status {
		t.Fatalf("environmentStatus = %v, want %s", got["environmentStatus"], status)
	}
	actions := got["nextActions"].([]agentRow)
	if len(actions) != 1 || actions[0]["tool"] != tool || !reflect.DeepEqual(actions[0]["arguments"], args) {
		t.Fatalf("next actions = %#v, want %s %#v", actions, tool, args)
	}
}

func TestAgentFixWorkflowDistinguishesProofFromAvailability(t *testing.T) {
	root := t.TempDir()
	t.Setenv("RANCHER_RUNWAY_WORKSPACE", root)
	p := &localControlPanel{testDir: root}
	for _, tt := range []struct {
		name, verdict, issueState, workflow, line, status, tool string
		expanded                                                bool
	}{
		{"ready", "ready", "open", "qa_ready", "2.16", "no_matching_server", "prepare_environment", false},
		{"closed", "ready", "closed", "closed", "2.16", "no_matching_server", "list_packages", false},
		{"blocked", "ready", "open", "blocked", "2.16", "no_matching_server", "list_packages", false},
		{"open PR", "in_progress", "open", "in_progress", "2.16", "no_verified_build", "list_packages", false},
		{"no PR", "no_prs", "open", "other", "2.16", "no_verified_build", "list_packages", false},
		{"one broader search", "awaiting_build", "open", "qa_ready", "2.16", "no_verified_build", "find_environment_for_fix", false},
		{"already expanded", "awaiting_build", "open", "qa_ready", "2.16", "no_verified_build", "list_packages", true},
		{"already searched every head", "awaiting_build", "open", "qa_ready", "", "no_verified_build", "list_packages", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := agentFixReportFixture(t)
			r.Verdict, r.Issue.State, r.Workflow.State, r.TargetLine = tt.verdict, tt.issueState, tt.workflow, tt.line
			out, err := p.agentFixResult(t.Context(), "find_environment_for_fix", agentArgs{IssueURL: r.Issue.URL, Expanded: tt.expanded}, r)
			if err != nil {
				t.Fatal(err)
			}
			args := agentRow{"issueUrl": r.Issue.URL}
			switch tt.tool {
			case "find_environment_for_fix":
				args["expanded"] = true
			case "prepare_environment":
				args = agentRow{"server": "docker.io/rancher/rancher:head@sha256:" + strings.Repeat("a", 64), "agent": "docker.io/rancher/rancher-agent:head@sha256:" + strings.Repeat("b", 64)}
			}
			checkAgentFixAction(t, out, tt.status, tt.tool, args)
		})
	}
	r := agentFixReportFixture(t)
	a := agentArgs{IssueURL: r.Issue.URL, Expanded: true}
	out, err := p.agentFixResult(t.Context(), "issue_readiness", a, r)
	if err != nil {
		t.Fatal(err)
	}
	checkAgentFixAction(t, out, "", "find_environment_for_fix", agentRow{"issueUrl": r.Issue.URL, "expanded": true})
	r.Builds[0].Agent.PlatformDigest = ""
	out, err = p.agentFixResult(t.Context(), "find_environment_for_fix", a, r)
	if err != nil {
		t.Fatal(err)
	}
	checkAgentFixAction(t, out, "no_verified_build", "list_packages", agentRow{"issueUrl": r.Issue.URL})
	if out["verificationDetail"] == nil {
		t.Fatal("missing explanation for unlaunchable build")
	}
}

func TestAgentFixReusesMatchingClusterAndReportsMissingEvidence(t *testing.T) {
	root := t.TempDir()
	t.Setenv("RANCHER_RUNWAY_WORKSPACE", root)
	p := &localControlPanel{testDir: root}
	write := func(path, data string, mode os.FileMode) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), mode); err != nil {
			t.Fatal(err)
		}
	}
	r := agentFixReportFixture(t)
	args := agentArgs{IssueURL: r.Issue.URL}
	current := panelRunRecord{RunID: "current", HAOutputRoot: filepath.Join(root, "ha")}
	run, _ := json.Marshal(current)
	write(p.currentRunRecordPath(), string(run), 0600)
	// The old run must never borrow the current run's kubeconfig.
	write(p.runRecordPath("old"), `{"runId":"old"}`, 0600)
	write(p.agentFixKubeconfig(current, 1), "test", 0600)
	write(filepath.Join(root, "bin", "kubectl"), `#!/bin/sh
case "$*" in
  *"get pods "*) printf '%s' "$RUNWAY_TEST_PODS" ;;
  *"get settings.management.cattle.io server-url "*) printf '%s' "$RUNWAY_TEST_SERVER" ;;
  *) exit 1 ;;
esac
`, 0700)
	t.Setenv("PATH", filepath.Join(root, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("RUNWAY_TEST_SERVER", "https://runway.example.test/")
	t.Setenv("RUNWAY_TEST_PODS", fmt.Sprintf(`{"items":[{"spec":{"containers":[{"name":"rancher","image":"rancher/rancher:head"}]},"status":{"phase":"Running","containerStatuses":[{"name":"rancher","ready":true,"imageID":"docker-pullable://docker.io/rancher/rancher@sha256:%s"}]}}]}`, strings.Repeat("a", 64)))
	read := func() agentRow {
		t.Helper()
		out, err := p.agentFixResult(t.Context(), "find_environment_for_fix", args, r)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	out := read()
	checkAgentFixAction(t, out, "matching_server", "list_packages", agentRow{"issueUrl": r.Issue.URL})
	matches := out["matches"].([]agentFixMatch)
	if len(matches) != 1 || matches[0].RunID != current.RunID || matches[0].RancherURL != "https://runway.example.test" || out["reachableManagementClustersChecked"] != 1 || out["unreachableManagementClusters"] != 1 {
		t.Fatalf("unexpected inventory result: %#v", out)
	}
	t.Setenv("RUNWAY_TEST_SERVER", "https://admin:secret@runway.example.test/?token=secret")
	if matches := read()["matches"].([]agentFixMatch); len(matches) != 1 || matches[0].RancherURL != "" {
		t.Fatalf("unsafe URL returned: %#v", matches)
	}
	t.Setenv("RUNWAY_TEST_PODS", `{"items":[]}`)
	out = read()
	checkAgentFixAction(t, out, "inventory_incomplete", "list_runs", agentRow{})
	if out["reachableManagementClustersChecked"] != 1 || out["unreachableManagementClusters"] != 1 || len(out["uncheckedClusters"].([]agentRow)) != 2 {
		t.Fatalf("empty pod response was treated as definitive: %#v", out)
	}
	if err := os.Remove(p.runRecordPath("old")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RUNWAY_TEST_PODS", `{}`)
	checkAgentFixAction(t, read(), "inventory_incomplete", "list_runs", agentRow{"runId": "current"})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := p.agentFixResult(ctx, "find_environment_for_fix", args, r); err != context.Canceled {
		t.Fatalf("cancelled request returned %v", err)
	}
}
