package test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/brudnak/ha-rancher-rke2/internal/cachelab"
)

func TestAgentPackageSessionReadsHistoricalCaseOutcomes(t *testing.T) {
	workspace := t.TempDir()
	t.Setenv("RANCHER_RUNWAY_WORKSPACE", workspace)
	pkg := issuePackage{
		ID: cachelab.ID(), IssueURL: "https://github.com/rancher/rancher/issues/88",
		Cases: []issuePackageCase{{ID: "same-case", Title: "Renamed in current plan"}},
		Sessions: []issuePackageSession{
			{
				ID: "baseline", Name: "Reproduce", Purpose: "reproduction", Status: "completed",
				Finding: "reproduced", FixCommit: "abcd1234",
				Cases: []issuePackageCase{
					{ID: "same-case", Title: "Original title"}, {ID: "added", Title: "No saved result"},
				},
				Results:  []issuePackageResult{{CaseID: "same-case", Outcome: "failed", Notes: "secret result note"}},
				Evidence: []issuePackageEvidence{{Name: "secret attachment"}},
			},
			{
				ID: "validation", Status: "active", Cases: []issuePackageCase{{ID: "same-case", Title: "Retest"}},
				Results: []issuePackageResult{{CaseID: "same-case", Outcome: "passed"}},
			},
		},
	}
	dir := filepath.Join(workspace, "runway-data", "issue-packages", pkg.ID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(pkg)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "package.json")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	panel := &localControlPanel{}
	for _, tt := range []struct{ id, title, outcome string }{
		{"baseline", "Original title", "failed"},
		{"validation", "Retest", "passed"},
	} {
		resp, err := panel.agentRead(t.Context(), "list_packages", agentArgs{PackageID: pkg.ID, SessionID: tt.id})
		if err != nil {
			t.Fatal(err)
		}
		session := resp.(agentRow)
		items := session["items"].([]agentRow)
		counts := session["outcomeCounts"].(map[string]int)
		if session["sessionId"] != tt.id || items[0]["title"] != tt.title || items[0]["outcome"] != tt.outcome || counts[tt.outcome] != 1 {
			t.Fatalf("unexpected %s session: %v", tt.id, resp)
		}
		if tt.id == "baseline" && (session["finding"] != "reproduced" || counts["unrecorded"] != 1 || items[1]["outcome"] != "unrecorded") {
			t.Fatalf("missing result and session evidence: %v", resp)
		}
		data, err := json.Marshal(resp)
		if err != nil || strings.Contains(string(data), "secret") || strings.Contains(string(data), "Renamed") {
			t.Fatalf("session detail includes unrelated content: %s (%v)", data, err)
		}
	}
	for _, args := range []agentArgs{
		{SessionID: "baseline"}, {PackageID: pkg.ID, SessionID: "missing"},
		{PackageID: pkg.ID, SessionID: "baseline", IssueURL: "https://github.com/rancher/rancher/issues/99"},
	} {
		if _, err := panel.agentRead(t.Context(), "list_packages", args); err == nil {
			t.Fatalf("accepted mismatched session scope: %+v", args)
		}
	}
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(raw, after) {
		t.Fatal("reading session outcomes changed the package")
	}
}

func TestAgentSessionPagesCasesWithWholeSessionCounts(t *testing.T) {
	session := issuePackageSession{ID: "paged"}
	for i := range 26 {
		id := fmt.Sprintf("case-%d", i)
		session.Cases = append(session.Cases, issuePackageCase{ID: id})
		session.Results = append(session.Results, issuePackageResult{CaseID: id, Outcome: "not-run"})
	}
	page := agentSessionOutcomes(issuePackage{}, session, 0)
	if page["nextOffset"] != 25 || page["total"] != 26 || page["outcomeCounts"].(map[string]int)["not-run"] != 26 {
		t.Fatalf("unexpected first page: %v", page)
	}
	page = agentSessionOutcomes(issuePackage{}, session, 25)
	if len(page["items"].([]agentRow)) != 1 || page["nextOffset"] != nil || page["items"].([]agentRow)[0]["caseId"] != "case-25" {
		t.Fatalf("unexpected final page: %v", page)
	}
}
