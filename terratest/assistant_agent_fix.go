package test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/brudnak/ha-rancher-rke2/internal/imagelookup"
	"github.com/brudnak/ha-rancher-rke2/internal/prbuild"
	"github.com/brudnak/ha-rancher-rke2/terratest/settings"
)

type agentBuild struct {
	Server string   `json:"server"`
	Agent  string   `json:"agent"`
	PRs    []string `json:"pullRequests"`
}

func agentImagePair(server, agent string) error {
	s, err := imagelookup.ParseTaggedInstallImage(server)
	if err != nil {
		return err
	}
	a, err := imagelookup.ParseTaggedInstallImage(agent)
	if err != nil {
		return err
	}
	switch s.Registry {
	case "registry.suse.com", "stgregistry.suse.com", "registry.rancher.com", "docker.io":
	default:
		return fmt.Errorf("unsupported Rancher registry")
	}
	if (s.Repository != "rancher/rancher-server" && s.Repository != "rancher/rancher") || a.Registry != s.Registry || a.Repository != "rancher/rancher-agent" || a.Tag != s.Tag || a.Digest == "" || s.Digest == "" {
		return fmt.Errorf("expected matching tagged server and agent references with their own sha256 digests")
	}
	return nil
}
func agentBuilds(r prbuild.Report, issue string) []agentBuild {
	builds := []agentBuild{}
	if !strings.EqualFold(strings.TrimSuffix(issue, "/"), strings.TrimSuffix(r.Issue.URL, "/")) || !r.LinksComplete || !r.PRsComplete || r.Verdict != "ready" || r.Platform != "linux/amd64" {
		return builds
	}
	for _, b := range r.Builds {
		if !b.Ready || b.RequiredFixes <= 0 || b.RequiredFixes != b.IncludedFixes || len(b.ProvenFixPRs) != b.RequiredFixes || r.TargetLine != "" && r.TargetLine != b.Line {
			continue
		}
		proved := map[string]bool{}
		for _, url := range b.ProvenFixPRs {
			proved[strings.ToLower(url)] = false
		}
		if len(proved) != b.RequiredFixes {
			continue
		}
		for _, m := range b.Matches {
			key := strings.ToLower(m.PR)
			if _, ok := proved[key]; !ok || m.Server.Verdict != "included" {
				continue
			}
			for _, pr := range r.PRs {
				if strings.EqualFold(pr.Pull.URL, m.PR) && pr.Error == "" && pr.Pull.Merged && (m.Agent.Verdict == "included" || strings.EqualFold(pr.Pull.Repository, "rancher/webhook") && m.Agent.Verdict == "not_applicable") {
					proved[key] = true
					break
				}
			}
		}
		valid := true
		for _, ok := range proved {
			valid = valid && ok
		}
		pin := func(img prbuild.ImageResult) string {
			if !img.Found || img.Error != "" || img.Platform != "linux/amd64" || strings.Contains(img.Reference, "@") {
				return ""
			}
			ref, err := imagelookup.ParseTaggedInstallImage(img.Reference)
			if err != nil || ref.Registry != b.Registry || ref.Tag != b.Tag {
				return ""
			}
			return ref.Canonical + "@" + img.PlatformDigest
		}
		s, a := pin(b.Server), pin(b.Agent)
		if valid && s != "" && a != "" && agentImagePair(s, a) == nil {
			builds = append(builds, agentBuild{s, a, b.ProvenFixPRs})
		}
	}
	return builds
}
func agentObservedServer(c clusterView) string {
	if c.Type != "local" || !c.Reachable {
		return ""
	}
	identity := ""
	for _, pod := range c.Pods {
		found := false
		for _, img := range pod.Images {
			if img.Name != "rancher" {
				continue
			}
			found = true
			ref, err := imagelookup.New().ParseReference(img.Image, false)
			digest := clusterDeploymentImageDigest(img.ImageID)
			if err != nil || !img.Ready || digest == "" {
				return ""
			}
			pin := ref.Registry + "/" + ref.Repository + "@" + digest
			if identity != "" && pin != identity {
				return ""
			}
			identity = pin
		}
		if !found {
			return ""
		}
	}
	return identity
}

func agentServerMatch(observed, server string) bool {
	want, err := imagelookup.ParseTaggedInstallImage(server)
	return err == nil && want.Digest != "" && observed == want.Registry+"/"+want.Repository+"@"+want.Digest
}

type agentFixMatch struct {
	ClusterID  string `json:"clusterId"`
	RunID      string `json:"runId"`
	Server     string `json:"server"`
	RancherURL string `json:"rancherUrl,omitempty"`
}

type agentFixScan struct {
	Matches     []agentFixMatch
	Unchecked   []agentRow
	Checked     int
	Unreachable int
}

// A matching cluster's own server-url setting is a better handoff than a
// hostname inferred from today's workspace settings. Return only an HTTPS
// origin; the link does not convey credentials or assert web availability.
func agentRancherOrigin(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.ForceQuery || u.RawQuery != "" || u.Fragment != "" || (u.EscapedPath() != "" && u.EscapedPath() != "/") {
		return ""
	}
	return "https://" + u.Host
}

func (p *localControlPanel) agentFixKubeconfig(r panelRunRecord, instance int) string {
	root := r.HAOutputRoot
	if root == "" {
		root = p.haOutputRootForRun(r.RunID)
		if !pathExists(root) {
			// Old non-isolated runs shared a directory. Only the current
			// legacy record can substantiate which run owns that kubeconfig.
			if current, ok := p.readCurrentRunRecord(); ok && sameRunID(current.RunID, r.RunID) && current.HAOutputRoot == "" {
				root = p.testDir
			}
		}
	}
	return filepath.Join(root, fmt.Sprintf("high-availability-%d", instance), "kube_config.yaml")
}

func (p *localControlPanel) agentFix(ctx context.Context, name string, a agentArgs) (any, error) {
	report, err := p.prBuildVerifierBackend().CheckIssue(ctx, prbuild.Request{IssueURL: a.IssueURL, Expanded: a.Expanded})
	if err != nil {
		return nil, err
	}
	return p.agentFixResult(ctx, name, a, report)
}

// Preserve the verifier's order within a registry. If no preferred registry
// has a proven pair, the verifier's first result is still a valid option.
func agentPreferredFixBuild(builds []agentBuild) agentBuild {
	viperConfigMu.RLock()
	registries := settings.CurrentPreferredImageRegistries()
	viperConfigMu.RUnlock()
	for _, registry := range registries {
		for _, b := range builds {
			if strings.HasPrefix(b.Server, registry+"/") {
				return b
			}
		}
	}
	return builds[0]
}

func (p *localControlPanel) agentFixResult(ctx context.Context, name string, a agentArgs, report prbuild.Report) (agentRow, error) {
	builds := agentBuilds(report, a.IssueURL)
	out := agentRow{
		"issueUrl": report.Issue.URL, "issueTitle": report.Issue.Title, "issueState": report.Issue.State,
		"checkedAt": report.CheckedAt, "verdict": report.Verdict, "detail": report.Detail,
		"recommendation": report.Recommendation, "workflow": report.Workflow,
		"targetLine": report.TargetLine, "searchScope": report.SearchScope,
		"pullRequests": report.PRs, "verifiedBuilds": builds, "warnings": report.Warnings,
	}
	scan := agentFixScan{Matches: []agentFixMatch{}, Unchecked: []agentRow{}}
	findEnvironment := name == "find_environment_for_fix"
	if findEnvironment && len(builds) > 0 {
		p.agentScanFixEnvironments(ctx, builds, &scan)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	issueArgs := agentRow{"issueUrl": report.Issue.URL}
	next := agentNextAction("list_packages", issueArgs, "Check for a saved test plan or previous QA session for this issue.")
	if findEnvironment {
		out["matches"] = scan.Matches
		out["reachableManagementClustersChecked"] = scan.Checked
		out["unreachableManagementClusters"] = scan.Unreachable
		out["uncheckedClusters"] = scan.Unchecked
		out["evidence"] = "Recorded AWS HA management clusters only. Each match has the proven server digest in every observed ready Rancher server container. Agent and installed component versions require separate verification."
	}
	switch {
	case len(builds) == 0:
		if findEnvironment {
			out["environmentStatus"] = "no_verified_build"
		}
		if report.Verdict == "ready" {
			out["verificationDetail"] = "The readiness report found a build, but its evidence did not establish a matching, immutable linux/amd64 server and agent pair for this issue."
		}
		if report.Verdict == "awaiting_build" && report.Issue.State == "open" && report.TargetLine != "" && !a.Expanded {
			next = agentNextAction(name, agentRow{"issueUrl": report.Issue.URL, "expanded": true}, "Check other release heads once for a pair that proves every required fix on the target line.")
		}
	case !findEnvironment:
		if report.Issue.State == "open" {
			args := agentRow{"issueUrl": report.Issue.URL}
			if a.Expanded {
				args["expanded"] = true
			}
			next = agentNextAction("find_environment_for_fix", args, "Look for an existing Rancher running a verified server before preparing a new environment.")
		}
	case len(scan.Matches) != 0:
		out["environmentStatus"] = "matching_server"
		next = agentNextAction("list_packages", issueArgs, "Use the matching Rancher server and check for saved cases that exercise this fix.")
	case len(scan.Unchecked) != 0:
		out["environmentStatus"] = "inventory_incomplete"
		args := agentRow{}
		if len(scan.Unchecked) == 1 {
			args["runId"] = scan.Unchecked[0]["runId"]
		}
		next = agentNextAction("list_runs", args, "Check the recorded run status. An unchecked management cluster may already have the fix.")
	default:
		out["environmentStatus"] = "no_matching_server"
		if report.Issue.State == "open" && report.Workflow.State != "blocked" {
			pair := agentPreferredFixBuild(builds)
			next = agentNextAction("prepare_environment", agentRow{"server": pair.Server, "agent": pair.Agent}, "To prepare a new AWS HA environment, use this verified pair together. Read the resolved plan and obtain approval before starting it.")
		}
	}
	out["nextActions"] = []agentRow{next}
	return out, nil
}

func (p *localControlPanel) agentScanFixEnvironments(ctx context.Context, builds []agentBuild, scan *agentFixScan) {
	// Only read management resources. Full desktop inventory can create
	// downstream kubeconfigs and is unnecessary for a server digest check.
	for _, r := range p.readRunRecords(false) {
		if r.Status == "destroyed" || (r.DeploymentType != "" && r.DeploymentType != deploymentTypeHARKE2) {
			continue
		}
		for i := 1; i <= max(1, r.TotalHAs); i++ {
			if ctx.Err() != nil {
				return
			}
			if destroyedHA(r.TerraformModuleDir, i) || r.TerraformModuleDir != "" && pathExists(destroyedHAPath(r.TerraformModuleDir, i)+".pending") {
				continue
			}
			id := localClusterIDForRun(r.RunID, i)
			prbuild.Notify(ctx, "Checking the running Rancher server in "+id)
			config := p.agentFixKubeconfig(r, i)
			if !pathExists(config) {
				scan.Unreachable++
				scan.Unchecked = append(scan.Unchecked, agentRow{"runId": r.RunID, "clusterId": id, "reason": "missing_kubeconfig"})
				continue
			}
			raw, err := runKubectlContext(ctx, config, "get", "pods", "-n", "cattle-system", "-l", "app=rancher", "-o", "json")
			var list kubectlPodList
			if err != nil || json.Unmarshal([]byte(raw), &list) != nil || list.Items == nil {
				scan.Unreachable++
				scan.Unchecked = append(scan.Unchecked, agentRow{"runId": r.RunID, "clusterId": id, "reason": "pods_unavailable"})
				continue
			}
			c := clusterView{ID: id, Type: "local", Reachable: true}
			for _, pod := range list.Items {
				c.Pods = append(c.Pods, podViewFromKubectlPod(pod, ""))
			}
			scan.Checked++
			observed := agentObservedServer(c)
			if observed == "" {
				scan.Unchecked = append(scan.Unchecked, agentRow{"runId": r.RunID, "clusterId": id, "reason": "no_stable_server_digest"})
				continue
			}
			for _, b := range builds {
				if agentServerMatch(observed, b.Server) {
					m := agentFixMatch{ClusterID: id, RunID: r.RunID, Server: b.Server}
					if rawURL, err := runKubectlContext(ctx, config, "get", "settings.management.cattle.io", "server-url", "-o", "jsonpath={.value}"); err == nil {
						m.RancherURL = agentRancherOrigin(rawURL)
					}
					scan.Matches = append(scan.Matches, m)
					break
				}
			}
		}
	}
}
