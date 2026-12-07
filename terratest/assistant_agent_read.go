package test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/brudnak/ha-rancher-rke2/internal/cachelab"
	"github.com/brudnak/ha-rancher-rke2/internal/imagelookup"
	"github.com/brudnak/ha-rancher-rke2/internal/prbuild"
	"github.com/spf13/viper"
)

type agentRow = map[string]any
type agentArgs struct {
	Label, MilestoneTitle, Distribution, Channel            string
	Reference, Platform, Query, Repo, User, Registry        string
	IssueURL, PullRequest, Tag, RunID, PackageID, SessionID string
	Server, Agent, ReviewID                                 string
	Live, AllMilestones, Expanded, Archived                 bool
	Milestone, Offset, Limit                                int
}

// NewAgentReader is used only in a dedicated CLI/stdio process. Runway's older
// run records resolve relative paths from terratest, as in the desktop backend.
func NewAgentReader(repo string) (func(context.Context, string, json.RawMessage) (any, error), error) {
	root, dir, err := resolveControlPanelPaths(repo)
	if err != nil {
		return nil, err
	}
	if err = os.Chdir(dir); err != nil {
		return nil, err
	}
	// These readers share the process-wide Viper state with one another.
	// Reload an edited desktop configuration before publishing current settings.
	configPath := filepath.Join(root, "tool-config.yml")
	var mu sync.RWMutex
	var last os.FileInfo
	lockConfig := func() (func(), error) {
		info, err := os.Stat(configPath)
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		mu.RLock()
		if last == nil && info == nil || last != nil && info != nil && os.SameFile(last, info) && last.Size() == info.Size() && last.ModTime() == info.ModTime() {
			return mu.RUnlock, nil
		}
		mu.RUnlock()
		mu.Lock()
		if info == nil {
			viperConfigMu.Lock()
			viper.Reset()
			viperConfigMu.Unlock()
		} else if err := setupConfigE(root); err != nil {
			mu.Unlock()
			return nil, err
		}
		last = info
		return mu.Unlock, nil
	}

	return func(ctx context.Context, name string, raw json.RawMessage) (any, error) {
		release, err := lockConfig()
		if err != nil {
			return nil, err
		}
		defer release()
		// Use fresh snapshots for each request, including changes made in the GUI.
		p := &localControlPanel{repoRoot: root, testDir: dir, totalHAs: 1, operations: newPanelOperations(), rancherTokens: map[string]string{}, downstreamKubeconfigCache: map[string]string{}}
		var a agentArgs
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		return p.agentRead(ctx, name, a)
	}, nil
}
func agentPageSlice[T any](rows []T, offset int) ([]T, int) {
	offset = min(max(0, offset), len(rows))
	end := min(offset+25, len(rows))
	items := append([]T{}, rows[offset:end]...)
	if end < len(rows) {
		return items, end
	}
	return items, 0
}
func agentPage[T any](rows []T, offset int) agentRow {
	items, next := agentPageSlice(rows, offset)
	page := agentRow{"items": items, "total": len(rows)}
	if next != 0 {
		page["nextOffset"] = next
	}
	return page
}
func (p *localControlPanel) agentRead(ctx context.Context, name string, a agentArgs) (any, error) {
	if a.Offset < 0 {
		return nil, errors.New("offset must be nonnegative")
	}
	switch name {
	case "connection_status":
		return p.agentConnectionStatus(ctx)
	case "issue_radar", "workspace_settings", "aws_inventory", "linode_inventory", "helm_charts":
		return p.agentInventory(ctx, name, a)
	case "my_work":
		return p.agentMyWork(ctx, a)
	case "triage_my_work":
		return p.agentTriageMyWork(ctx, a)
	case "daily_readiness":
		return agentDailyReadiness(a.Offset)
	case "cache_snapshots":
		return agentCacheSnapshots(a.Offset)
	case "inspect_image":
		return agentInspectImage(ctx, a)
	case "list_milestones":
		if a.Repo == "" {
			a.Repo = "rancher/rancher"
		}
		repo, err := issueRadarRepo(a.Repo)
		if err != nil {
			return nil, err
		}
		ms, err := p.issueRadarBackend().milestones(ctx, repo)
		if err != nil {
			return nil, err
		}
		open := ms[:0]
		for _, m := range ms {
			if m.State == "open" {
				open = append(open, m)
			}
		}
		return open, nil
	case "list_packages":
		return agentPackages(ctx, a)
	case "list_runs":
		rows := []agentRow{}
		for _, r := range p.readRunRecords(false) {
			if a.RunID == "" || a.RunID == r.RunID {
				rows = append(rows, agentRow{"runId": r.RunID, "status": r.Status, "deploymentType": r.DeploymentType, "versions": r.RancherVersions, "createdAt": r.CreatedAt, "updatedAt": r.UpdatedAt})
			}
		}
		page := agentPage(rows, a.Offset)
		page["source"] = "saved run records"
		page["statusMeaning"] = "Status at updatedAt. Use connection_status for local lifecycle activity. Cloud resources require a provider inventory check."
		return page, nil
	case "list_cluster_workspaces":
		if err := p.readClusterWorkspaces(agentDataPath("cluster-workspaces.json")); err != nil {
			return nil, err
		}
		var ids []string
		for id := range p.clusterWorkspaces {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		rows := []agentRow{}
		for _, id := range ids {
			c := p.clusterWorkspaces[id]
			if c.Purged || c.Deleted || c.Archived != a.Archived {
				continue
			}
			rows = append(rows, agentRow{"clusterId": id, "runId": c.RunID, "name": c.Name, "nickname": c.Nickname, "version": c.Version, "milestone": c.Milestone, "archived": c.Archived})
		}
		return agentPage(rows, a.Offset), nil
	case "test_history", "find_tests":
		var lib testLabLibrary
		raw, err := issuePackageReadBounded(filepath.Join(agentDataPath("test-lab"), "library.json"), 16<<20)
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		if err == nil && (json.Unmarshal(raw, &lib) != nil || lib.Version != 1) {
			return nil, errors.New("unsupported or unreadable Test Lab library")
		}
		rows := []agentRow{}
		if name == "test_history" {
			for _, r := range lib.Runs {
				if a.RunID != "" && r.ID != a.RunID {
					continue
				}
				row := agentRow{"runId": r.ID, "name": r.Name, "clusterId": r.ClusterID, "status": r.Status, "startedAt": r.StartedAt, "finishedAt": r.FinishedAt, "ref": r.Ref, "sha": r.SHA}
				if a.RunID != "" {
					// Legacy records can contain full URLs. Only expose a validated
					// Test Lab hostname so a client can verify the target as well as the ID.
					base, err := clusterWorkspaceURL(r.Host)
					host, https := strings.CutPrefix(base, "https://")
					if err == nil && https && host != "" && !strings.Contains(host, "/") {
						row["host"] = host
					}
					row["selection"] = r.Selection
					row["results"] = r.Results
				}
				rows = append(rows, row)
			}
		} else {
			for _, e := range lib.Catalog.Entries {
				if strings.Contains(strings.ToLower(e.Package+" "+e.Suite+" "+e.Test+" "+e.Description), strings.ToLower(a.Query)) {
					rows = append(rows, agentRow{"id": e.ID, "package": e.Package, "suite": e.Suite, "test": e.Test, "description": e.Description})
				}
			}
		}
		page := agentPage(rows, a.Offset)
		if name == "find_tests" {
			page["catalogFetchedAt"] = lib.Catalog.FetchedAt
			page["ref"] = lib.Catalog.Ref
		}
		return page, nil
	case "steve_runs":
		rows := []agentRow{}
		for _, r := range p.listSteveLabRunRecords() {
			rows = append(rows, agentRow{"runId": r.RunID, "status": r.Status, "cluster": r.ClusterName, "k3s": r.K3SVersion, "ref": r.SteveRef, "commit": r.SteveCommit})
		}
		return agentPage(rows, a.Offset), nil
	case "k3d_clusters":
		rows := []agentRow{}
		for _, r := range p.listK3DLabRecords() {
			rows = append(rows, agentRow{"runId": r.RunID, "status": r.Status, "cluster": r.ClusterName, "k3s": r.K3SVersion})
		}
		return agentPage(rows, a.Offset), nil
	case "cost_history":
		return savedAWSCostSummary(ctx)
	case "find_builds":
		if a.Limit == 0 {
			a.Limit = 8
		}
		if a.Limit < 1 || a.Limit > 30 {
			return nil, errors.New("limit must be between 1 and 30")
		}
		return imagelookup.New().Search(ctx, imagelookup.SearchRequest{Query: a.Query, Registry: a.Registry, Limit: a.Limit, RecentDays: 30})
	case "verify_pr_build":
		return p.prBuildVerifierBackend().Verify(ctx, prbuild.VerifyRequest{PullRequest: a.PullRequest, Tag: a.Tag})
	case "issue_readiness", "find_environment_for_fix":
		return p.agentFix(ctx, name, a)
	default:
		return nil, fmt.Errorf("unknown Runway read tool %q", name)
	}
}

type agentWorkPage struct {
	Available   bool                 `json:"available"`
	Source      string               `json:"source"`
	Scope       myWorkConfig         `json:"scope"`
	GeneratedAt *time.Time           `json:"generatedAt,omitempty"`
	Milestone   *issueRadarMilestone `json:"milestone,omitempty"`
	Items       []issueRadarIssue    `json:"items"`
	Total       *int                 `json:"total,omitempty"`
	NextOffset  int                  `json:"nextOffset,omitempty"`
	Next        string               `json:"next,omitempty"`
}

func (p *localControlPanel) agentMyWork(ctx context.Context, a agentArgs) (*agentWorkPage, error) {
	s := &issuePackageService{root: agentDataPath("issue-packages")}
	snap, err := s.myWork()
	if err != nil {
		return nil, err
	}
	source := "saved"
	if a.Live {
		source = "github"
		c := snap.Config
		if a.Repo != "" && !strings.EqualFold(c.Repo, a.Repo) {
			c = myWorkConfig{Repo: a.Repo}
		}
		if c.Repo == "" {
			c.Repo = "rancher/rancher"
		}
		if a.Milestone < 0 {
			return nil, errors.New("milestone must be positive")
		}
		if a.AllMilestones {
			if a.Milestone != 0 {
				return nil, errors.New("choose one milestone or allMilestones")
			}
			c.Milestone, c.Label = 0, ""
		} else if a.Milestone > 0 {
			c.Milestone = a.Milestone
		}
		c.Scope = "mine"
		c.User = a.User
		// With no saved milestone, show current open assignments across this repo.
		if c.Milestone == 0 {
			c.Milestone = 1
			c, err = normalizeMyWorkConfig(c)
			if err != nil {
				return nil, err
			}
			c.Milestone = 0
			backend := p.issueRadarBackend()
			if c.User == "" {
				c.User, err = backend.authenticatedLogin(ctx)
				if err != nil {
					return nil, err
				}
			}
			pageSize := 25
			if a.Offset%pageSize != 0 {
				return nil, errors.New("use the returned nextOffset for live assignments")
			}
			q := url.Values{"assignee": {c.User}, "state": {"open"}, "per_page": {"25"}, "page": {strconv.Itoa(a.Offset/pageSize + 1)}}
			var batch []issueRadarIssue
			if err := backend.githubGet(ctx, "repos/"+c.Repo+"/issues?"+q.Encode(), "map({number,title,html_url,state,updated_at,pull_request,assignees:[.assignees[]|{login}],labels:[.labels[]|{name}]})", &batch); err != nil {
				return nil, err
			}
			rows := []issueRadarIssue{}
			for _, i := range batch {
				if i.PullRequest == nil {
					rows = append(rows, i)
				}
			}
			now := time.Now().UTC()
			out := &agentWorkPage{Available: true, Source: source, Scope: c, GeneratedAt: &now, Items: rows}
			if len(batch) == pageSize {
				out.NextOffset = a.Offset + pageSize
			}
			return out, nil
		}
		c, err = normalizeMyWorkConfig(c)
		if err == nil {
			snap, err = p.issueRadarBackend().pullMyWork(ctx, c)
		}
		if err != nil {
			return nil, err
		}
	} else if a.Repo != "" || a.User != "" || a.Milestone != 0 || a.AllMilestones {
		return nil, errors.New("set live=true to change the assignment scope")
	}
	for i := range snap.Issues {
		snap.Issues[i].Body = ""
	}
	items, next := agentPageSlice(snap.Issues, a.Offset)
	total := len(snap.Issues)
	out := &agentWorkPage{
		Available: !snap.GeneratedAt.IsZero() || snap.Config.Scope != "" || total > 0,
		Source:    source, Scope: snap.Config, Milestone: &snap.Milestone,
		Items: items, Total: &total, NextOffset: next,
	}
	if !snap.GeneratedAt.IsZero() {
		out.GeneratedAt = &snap.GeneratedAt
	}
	if !out.Available {
		out.Next = "Call my_work with live=true to check GitHub assignments."
	}
	return out, nil
}

func visitAgentPackages(ctx context.Context, packageID string, visit func(issuePackage)) error {
	root := agentDataPath("issue-packages")
	entries, err := os.ReadDir(root)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		id := entry.Name()
		if !entry.IsDir() || !cachelab.IDPattern.MatchString(id) || packageID != "" && id != packageID || id == issuePackagePlanDirectory {
			continue
		}
		raw, err := issuePackageReadBounded(filepath.Join(root, id, "package.json"), issuePackageManifestLimit)
		if err != nil {
			return err
		}
		var pkg issuePackage
		if err := decodeIssuePackage(raw, &pkg); err != nil || pkg.ID != id {
			return fmt.Errorf("could not read package %s", id)
		}
		visit(pkg)
	}
	return nil
}

func agentPackages(ctx context.Context, a agentArgs) (any, error) {
	if a.SessionID != "" && a.PackageID == "" {
		return nil, errors.New("sessionId requires packageId from list_packages")
	}
	rows := []agentRow{}
	var detailErr error
	err := visitAgentPackages(ctx, a.PackageID, func(pkg issuePackage) {
		if a.IssueURL != "" && dailyIssueKey(a.IssueURL) != dailyIssueKey(pkg.IssueURL) {
			return
		}
		if a.SessionID != "" {
			for _, session := range pkg.Sessions {
				if session.ID == a.SessionID {
					rows = append(rows, agentSessionOutcomes(pkg, session, a.Offset))
					return
				}
			}
			detailErr = errors.New("session not found in this issue package; omit sessionId to list its sessions")
			return
		}
		row := agentRow{"packageId": pkg.ID, "title": pkg.Title, "revision": pkg.Revision, "issueUrl": pkg.IssueURL, "fixUrl": pkg.FixURL, "status": pkg.Status, "cases": len(pkg.Cases), "sessions": len(pkg.Sessions), "updatedAt": pkg.UpdatedAt}
		if a.PackageID != "" {
			row["plan"] = pkg.Cases
			sessions := []agentRow{}
			for _, s := range pkg.Sessions {
				sessions = append(sessions, agentRow{"sessionId": s.ID, "name": s.Name, "status": s.Status, "fixCommit": s.FixCommit, "startedAt": s.StartedAt, "finishedAt": s.FinishedAt, "resultCount": len(s.Results)})
			}
			row["sessionHistory"] = sessions
		}
		rows = append(rows, row)
	})
	if err != nil {
		return nil, err
	}
	if detailErr != nil {
		return nil, detailErr
	}
	if a.PackageID != "" {
		if len(rows) > 0 {
			return rows[0], nil
		}
		return nil, errors.New("issue package not found")
	}
	return agentPage(rows, a.Offset), nil
}
