package test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/brudnak/ha-rancher-rke2/internal/prbuild"
)

func TestAgentTriageJoinsSavedEvidenceByIssueAndRespectsUpdates(t *testing.T) {
	ws := t.TempDir()
	t.Setenv("RANCHER_RUNWAY_WORKSPACE", ws)
	root := filepath.Join(ws, "runway-data", "issue-packages")
	write := func(path string, value any) []byte {
		t.Helper()
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		return raw
	}
	finish := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	start := finish.Add(-time.Hour)
	scope := myWorkConfig{Repo: "rancher/rancher", Milestone: 7, Scope: "mine", User: "tester"}
	report := &dailyReadinessReport{ID: "scan", Status: "interrupted", StartedAt: start, FinishedAt: &finish, Config: scope}
	snap := myWorkSnapshot{Config: scope, GeneratedAt: finish.Add(2 * time.Hour)}
	for _, updated := range []time.Time{start.Add(-time.Hour), finish.Add(time.Minute), start, start, start, start, start, start} {
		number := len(snap.Issues) + 1
		issueURL := fmt.Sprintf("https://github.com/rancher/rancher/issues/%d", number)
		issue := issueRadarIssue{Number: number, URL: issueURL, State: "open", UpdatedAt: updated.Format(time.RFC3339), Body: "private sentinel"}
		entry := dailyReadinessEntry{Number: number, IssueURL: strings.Replace(issueURL, "rancher/rancher", "Rancher/Rancher", 1) + "/", Verdict: "ready", Complete: true, Workflow: prbuild.Workflow{State: "qa_ready", GreenLight: true}}
		switch number {
		case 2:
			issue.URL = "" // Older snapshots can identify an issue by scope and number.
		case 4:
			entry.IssueURL = "https://github.com/rancher/other/issues/4"
			issue.Labels = append(issue.Labels, struct {
				Name string `json:"name"`
			}{"status/to-test"})
		case 5:
			issue.State = "closed"
		case 6:
			issue.Labels = append(issue.Labels, struct {
				Name string `json:"name"`
			}{"QA/None"})
		case 7:
			entry.Verdict = "pending"
		case 8:
			entry.Error = "private sentinel"
		}
		snap.Issues = append(snap.Issues, issue)
		report.Entries = append(report.Entries, entry)
	}
	workData := write(".my-work.json", snap)
	scanData := write(".daily-readiness.json", dailyReadinessState{Version: 1, Report: report})
	const planned, empty, other = "aaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbb", "cccccccccccccccccccccccc"
	write(planned+"/package.json", issuePackage{ID: planned, IssueURL: snap.Issues[0].URL, Notes: "private sentinel", Cases: []issuePackageCase{{ID: "case"}}, UpdatedAt: finish})
	write(empty+"/package.json", issuePackage{ID: empty, IssueURL: snap.Issues[0].URL + "/", Sessions: []issuePackageSession{{ID: "session"}}, UpdatedAt: start})
	write(other+"/package.json", issuePackage{ID: other, IssueURL: "https://github.com/rancher/other/issues/4"})

	result, err := (&localControlPanel{}).agentRead(t.Context(), "triage_my_work", agentArgs{})
	if err != nil {
		t.Fatal(err)
	}
	out := result.(agentRow)
	items := out["items"].([]agentRow)
	if len(items) != 8 || out["source"] != "saved" || out["readinessScan"].(agentRow)["status"] != "interrupted" {
		t.Fatalf("wrong scope or scan: %v", out)
	}
	if out["pageSummary"].(agentRow)["savedCandidatesToVerify"] != 1 {
		t.Fatal(out["pageSummary"])
	}
	action := func(i int, j int) agentRow { return items[i]["nextActions"].([]agentRow)[j] }
	if action(0, 0)["tool"] != "find_environment_for_fix" || action(0, 0)["arguments"].(agentRow)["issueUrl"] != snap.Issues[0].URL {
		t.Fatal(action(0, 0))
	}
	plans := items[0]["testPlan"].(agentRow)
	if plans["packageCount"] != 2 || plans["packagesWithCases"] != 1 || plans["packages"].([]agentPackageCoverage)[0].PackageID != planned || action(0, 1)["arguments"].(agentRow)["issueUrl"] != snap.Issues[0].URL {
		t.Fatal(plans, action(0, 1))
	}
	for i, expected := range map[int]string{1: "updated_after_scan", 2: "updated_since_scan_started"} {
		if items[i]["savedReadiness"].(agentRow)["issueTiming"] != expected || action(i, 0)["tool"] != "issue_readiness" {
			t.Fatal(items[i])
		}
	}
	if items[3]["savedReadiness"].(agentRow)["available"] != false || items[3]["testPlan"].(agentRow)["packageCount"] != 0 {
		t.Fatal("cross-repository evidence leaked", items[3])
	}
	labeled := out["pageSummary"].(agentRow)["issuesLabeledForTesting"].([]int)
	if len(labeled) != 1 || labeled[0] != 4 || items[3]["testingLabel"] != "status/to-test" || action(3, 0)["tool"] != "issue_readiness" {
		t.Fatal(out["pageSummary"], items[3])
	}
	for _, i := range []int{4, 5} {
		if len(items[i]["nextActions"].([]agentRow)) != 0 {
			t.Fatalf("inactive QA work suggested a live check: %v", items[i])
		}
	}
	for i, expected := range map[int]string{6: "unchecked", 7: "failed"} {
		if items[i]["savedReadiness"].(agentRow)["status"] != expected || items[i]["savedReadiness"].(agentRow)["available"] != false {
			t.Fatal(items[i])
		}
	}
	raw, _ := json.Marshal(result)
	if bytes.Contains(raw, []byte("private sentinel")) {
		t.Fatal("private notes or error details exposed")
	}
	for path, before := range map[string][]byte{".my-work.json": workData, ".daily-readiness.json": scanData} {
		after, err := os.ReadFile(filepath.Join(root, path))
		if err != nil || !bytes.Equal(after, before) {
			t.Fatalf("triage changed %s: %v", path, err)
		}
	}
}

func TestAgentTriageColdStartAndLivePaging(t *testing.T) {
	ws := t.TempDir()
	t.Setenv("RANCHER_RUNWAY_WORKSPACE", ws)
	calls := 0
	p := &localControlPanel{issueRadar: &issueRadarService{runCommand: radarRunner(t, func(endpoint *url.URL) ([]byte, error) {
		calls++
		switch endpoint.Path {
		case "user":
			return radarResponse(t, map[string]string{"login": "tester"}), nil
		case "repos/rancher/rancher/issues":
			if endpoint.Query().Get("assignee") != "tester" || endpoint.Query().Get("state") != "open" {
				t.Fatal(endpoint)
			}
			if endpoint.Query().Get("page") == "2" {
				return radarResponse(t, []issueRadarIssue{}), nil
			}
			batch := make([]issueRadarIssue, 25)
			for i := range batch {
				batch[i] = issueRadarIssue{Number: i + 1, State: "open"}
			}
			batch[3].PullRequest = &struct{}{}
			return radarResponse(t, batch), nil
		default:
			t.Fatalf("unexpected network request %s", endpoint)
			return nil, nil
		}
	})}}
	run := func(a agentArgs) agentRow {
		out, err := p.agentTriageMyWork(t.Context(), a)
		if err != nil {
			t.Fatal(err)
		}
		return out.(agentRow)
	}
	initial := run(agentArgs{})
	next := initial["nextActions"].([]agentRow)[0]
	if calls != 0 || initial["available"] != false || initial["generatedAt"] != nil || next["tool"] != "triage_my_work" || next["arguments"].(agentRow)["live"] != true {
		t.Fatal(initial)
	}
	page := run(agentArgs{Live: true})
	args := page["nextActions"].([]agentRow)[0]["arguments"].(agentRow)
	if calls != 2 || page["source"] != "github" || page["generatedAt"] == nil || len(page["items"].([]agentRow)) != 24 || args["offset"] != 25 || args["user"] != "tester" {
		t.Fatal(page)
	}
	page = run(agentArgs{Live: true, Repo: args["repo"].(string), User: args["user"].(string), Offset: 25})
	if calls != 3 || len(page["items"].([]agentRow)) != 0 || page["available"] != true || page["nextOffset"] != nil {
		t.Fatal(page)
	}
	entries, err := os.ReadDir(ws)
	if err != nil || len(entries) > 0 {
		t.Fatalf("live triage wrote into clean workspace: %v %v", entries, err)
	}
	root := filepath.Join(ws, "runway-data", "issue-packages")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	saved := []byte(`{"config":{"repo":"rancher/rancher","scope":"mine","milestone":9,"label":"team/security","user":"someone"}}`)
	if err := os.WriteFile(filepath.Join(root, ".my-work.json"), saved, 0600); err != nil {
		t.Fatal(err)
	}
	page = run(agentArgs{Live: true, AllMilestones: true})
	scope := page["scope"].(myWorkConfig)
	args = page["nextActions"].([]agentRow)[0]["arguments"].(agentRow)
	if scope.Milestone != 0 || scope.Label != "" || scope.User != "tester" || args["allMilestones"] != true {
		t.Fatalf("repo-wide assignments inherited a milestone scope: %v %v", scope, args)
	}
	for _, invalid := range []agentArgs{{AllMilestones: true}, {Live: true, AllMilestones: true, Milestone: 9}} {
		if _, err := p.agentTriageMyWork(t.Context(), invalid); err == nil {
			t.Fatal("accepted conflicting assignment scope", invalid)
		}
	}
}

func TestAgentTriageTeamQueueAndUnreadableLocalEvidence(t *testing.T) {
	ws := t.TempDir()
	t.Setenv("RANCHER_RUNWAY_WORKSPACE", ws)
	root := filepath.Join(ws, "runway-data", "issue-packages")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, path), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func() agentRow {
		out, err := (&localControlPanel{}).agentTriageMyWork(t.Context(), agentArgs{})
		if err != nil {
			t.Fatal(err)
		}
		return out.(agentRow)
	}
	body := `{"config":{"scope":"all","repo":"rancher/rancher","milestone":12},"issues":[{"number":2,"state":"open"}]}`
	write(".my-work.json", body)
	out := run()
	if out["available"] != false || len(out["items"].([]agentRow)) > 0 || out["nextActions"].([]agentRow)[0]["arguments"].(agentRow)["live"] != true {
		t.Fatal(out)
	}
	write(".my-work.json", strings.Replace(body, `"all"`, `"mine"`, 1))
	write(".daily-readiness.json", `{"version":999}`)
	if err := os.Mkdir(filepath.Join(root, strings.Repeat("a", 24)), 0700); err != nil {
		t.Fatal(err)
	}
	out = run()
	row := out["items"].([]agentRow)[0]
	if out["readinessScan"].(agentRow)["error"] == nil || out["packageLibraryError"] == nil || row["testPlan"].(agentRow)["available"] != false || row["nextActions"].([]agentRow)[0]["tool"] != "issue_readiness" {
		t.Fatal(out)
	}
}
