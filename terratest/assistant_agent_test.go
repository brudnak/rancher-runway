package test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/brudnak/ha-rancher-rke2/internal/prbuild"
)

func TestAgentWorkspaceBriefingSeparatesHistoryFromLocalActivity(t *testing.T) {
	t.Setenv("RANCHER_RUNWAY_WORKSPACE", t.TempDir())
	p := &localControlPanel{}
	if err := os.MkdirAll(p.runRecordsDir(), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.runRecordPath("old"), []byte(`{"runId":"old","status":"ready"}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ journal, status string }{
		{"", "idle"}, {`{"setup":{"Running":false,"RunID":"old"}}`, "idle"},
		{`{"setup":{"Running":true,"RunID":"old","PID":0}}`, "unverified"},
		{fmt.Sprintf(`{"setup:now":{"Running":true,"RunID":"now","PID":%d,"Output":["private sentinel"]}}`, os.Getpid()), "running"},
		{"incomplete", "unknown"},
	} {
		if tc.journal != "" {
			if err := os.WriteFile(p.lifecycleStatePath(), []byte(tc.journal), 0600); err != nil {
				t.Fatal(err)
			}
		}
		brief, err := p.agentConnectionStatus(t.Context())
		if err != nil || brief["localLifecycle"].(agentRow)["status"] != tc.status {
			t.Fatalf("expected %s, got %v (%v)", tc.status, brief, err)
		}
		if data, _ := json.Marshal(brief); strings.Contains(string(data), "private sentinel") {
			t.Fatal("lifecycle logs leaked into overview")
		}
	}
	if _, err := os.Stat(costLedgerPath()); !os.IsNotExist(err) {
		t.Fatal("workspace overview created a cost database")
	}
}

func TestAgentSavedWorkAndCatalogAreReadOnly(t *testing.T) {
	ws := t.TempDir()
	t.Setenv("RANCHER_RUNWAY_WORKSPACE", ws)
	root := filepath.Join(ws, "runway-data")
	for _, d := range []string{"issue-packages", "test-lab", "cache-lab"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, path), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("issue-packages/.my-work.json", `{"config":{"milestone":9,"repo":"rancher/rancher","scope":"mine","user":"tester"},"issues":[{"number":42,"title":"Assigned case","body":"private sentinel"}]}`)
	write("test-lab/library.json", `{"version":1,"runs":[{"id":"test-1","name":"Smoke","clusterId":"cluster-a","host":"https://QA.example.test:443/","status":"running","selection":["pkg/TestGroup"],"results":[{"package":"pkg","name":"TestGroup/TestCase","status":"pass"}],"error":"private sentinel"}]}`)
	write("cache-lab/library.json", `{"version":1,"snapshots":[{"id":"snapshot-1","name":"Before upgrade","notes":"private sentinel"}]}`)
	p := &localControlPanel{}
	for tool, want := range map[string]string{"my_work": "Assigned case", "test_history": "running", "cache_snapshots": "Before upgrade"} {
		result, err := p.agentRead(t.Context(), tool, agentArgs{})
		if err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(result)
		if !strings.Contains(string(data), want) || strings.Contains(string(data), "private sentinel") {
			t.Fatalf("%s: %s", tool, data)
		}
	}
	for _, id := range []string{"", "test-1"} {
		result, err := p.agentRead(t.Context(), "test_history", agentArgs{RunID: id})
		if err != nil {
			t.Fatal(err)
		}
		rows := result.(agentRow)["items"].([]agentRow)
		if len(rows) != 1 || rows[0]["clusterId"] != "cluster-a" {
			t.Fatalf("historical target missing: %v", rows)
		}
		selection, hasSelection := rows[0]["selection"]
		results, hasResults := rows[0]["results"]
		if id == "" {
			if hasSelection || hasResults {
				t.Fatalf("summary included individual results: %v", rows)
			}
			continue
		}
		selected, ok := selection.([]string)
		recorded, recordedOK := results.([]testLabResult)
		if rows[0]["host"] != "qa.example.test" || !ok || len(selected) != 1 || selected[0] != "pkg/TestGroup" ||
			!recordedOK || len(recorded) != 1 || recorded[0].Package != "pkg" || recorded[0].Name != "TestGroup/TestCase" {
			t.Fatalf("detail missing selection or observed tests: %v", rows)
		}
	}
	raw, _ := os.ReadFile(filepath.Join(root, "test-lab/library.json"))
	if !strings.Contains(string(raw), `"status":"running"`) {
		t.Fatal("a read interrupted an active test")
	}
}
func TestAgentReviewedPlanStartsOnceAcrossRetries(t *testing.T) {
	var n atomic.Int32
	editor := &interactiveServer{token: "private", reviewID: "review", phase: phaseReview, submitted: true, plans: []*RancherResolvedPlan{{RancherImage: "rancher/rancher", RancherImageTag: "head", HelmCommands: []string{"password sentinel"}}}, responseHandler: func(action string, _ []*RancherResolvedPlan) (interactiveRunStart, error) {
		if action == "continue" {
			n.Add(1)
		}
		return interactiveRunStart{RunID: "run-1", DeploymentType: deploymentTypeHARKE2}, nil
	}}
	mux := http.NewServeMux()
	editor.registerHandlersAt(mux, nil, controlPanelSetupEditorBasePath)
	server := &ControlPanelServer{panel: &localControlPanel{token: "private", setupEditor: editor, server: &http.Server{Handler: mux}}}
	server.agentPlans.current = "review"
	args := json.RawMessage(`{"reviewId":"review"}`)
	if _, err := server.AgentPlan(t.Context(), "start_environment", args); err == nil {
		t.Fatal("an unseen plan started")
	}
	got, err := server.AgentPlan(t.Context(), "get_plan", args)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(got)
	if strings.Contains(string(data), "sentinel") {
		t.Fatal("plan exposed Helm command")
	}
	if _, err := server.AgentPlan(t.Context(), "start_environment", json.RawMessage(`{"reviewId":"stale"}`)); err == nil {
		t.Fatal("stale review accepted")
	}
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			reply, err := server.AgentPlan(context.Background(), "start_environment", args)
			if err != nil || reply.(map[string]string)["runId"] != "run-1" {
				t.Errorf("start: %v %v", reply, err)
			}
		}()
	}
	wg.Wait()
	if n.Load() != 1 {
		t.Fatalf("started %d times", n.Load())
	}
}
func TestAgentFixRejectsMixedRolloutsAndUnprovenBuilds(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	server := "docker.io/rancher/rancher:head@" + digest
	img := containerImageView{Name: "rancher", Image: "rancher/rancher:head", ImageID: "docker-pullable://docker.io/rancher/rancher@" + digest, Ready: true}
	c := clusterView{Type: "local", Reachable: true, Pods: []podView{{Images: []containerImageView{img}}}}
	if !agentServerMatch(agentObservedServer(c), server) {
		t.Fatal("ready server did not match")
	}
	img.Ready = false
	c.Pods = append(c.Pods, podView{Images: []containerImageView{img}})
	if agentServerMatch(agentObservedServer(c), server) {
		t.Fatal("mixed rollout matched")
	}
	issue := "https://github.com/rancher/rancher/issues/1"
	pr := "https://github.com/rancher/rancher/pull/2"
	raw := map[string]any{"issue": agentRow{"html_url": issue}, "verdict": "ready", "linksComplete": true, "prsComplete": true, "platform": "linux/amd64", "prs": []agentRow{{"pull": agentRow{"url": pr, "repository": "rancher/rancher", "merged": true}}}}
	image := func(repo string) agentRow {
		return agentRow{"found": true, "platform": "linux/amd64", "reference": "docker.io/rancher/" + repo + ":head", "platformDigest": digest}
	}
	b := agentRow{"ready": true, "tag": "head", "registry": "docker.io", "requiredFixes": 1, "includedFixes": 1, "provenFixPRs": []string{pr}, "matches": []agentRow{{"pr": pr, "server": agentRow{"verdict": "included"}, "agent": agentRow{"verdict": "included"}}}, "server": image("rancher"), "agent": image("rancher-agent")}
	raw["builds"] = []agentRow{b}
	check := func(want int) {
		t.Helper()
		data, _ := json.Marshal(raw)
		var r prbuild.Report
		if err := json.Unmarshal(data, &r); err != nil {
			t.Fatal(err)
		}
		if got := len(agentBuilds(r, issue)); got != want {
			t.Fatalf("got %d verified pairs, want %d", got, want)
		}
	}
	check(1)
	raw["linksComplete"] = false
	check(0)
	raw["linksComplete"] = true
	b["matches"] = nil
	check(0)
}
