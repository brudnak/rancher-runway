// Package runwaymcp exposes local Runway workflows over MCP standard I/O.
package runwaymcp

import (
	"encoding/json"
	"fmt"
	"strings"

	guides "github.com/brudnak/ha-rancher-rke2/docs"
)

type object = map[string]any
type workspace struct{ ID, Label, Description, Keywords string }
type catalogAction struct {
	ID, Surface, Prompt, Keywords, Outcome string
	Starter                                bool
	Workspaces, Tools                      []string
	Input                                  map[string]string
	FirstCall                              struct {
		Tool      string
		Arguments object
	}
}
type capabilityCatalog struct {
	Actions    []catalogAction
	Home       workspace
	Workspaces []workspace
}
type toolDef struct {
	Name, Description, Workspace string
	Fields                       map[string]string
	Required                     []string
	Write                        bool
}

var workFields = map[string]string{
	"live": "boolean", "allMilestones": "boolean", "offset": "integer", "milestone": "integer",
	"repo": "GitHub owner/repository", "user": "GitHub login for a live query, defaults to the authenticated account",
}

var typedFieldDescriptions = map[string]string{
	"live":          "Read current assignments from GitHub. Omit to read the saved workspace snapshot.",
	"allMilestones": "With live=true, read open assignments across the repository even if the workspace has a saved milestone. Omit milestone when using this option.",
	"milestone":     "GitHub milestone number.",
	"expanded":      "Search additional Rancher head builds for evidence.",
	"archived":      "Read archived cluster workspaces.",
	"offset":        "Pass the nextOffset from the preceding page to continue the same query.",
	"limit":         "Maximum build results, from 1 to 30. Defaults to 8.",
}

var tools = []toolDef{
	{"discover", "Find a first tool call for a goal in your own words, with missing inputs and relevant guides. Omit query for starter workflows and the compact workspace map.", "home", map[string]string{"query": "Optional goal, tool name or workspace, e.g. what should I test today?"}, nil, false},
	{"connection_status", "Brief the user on this workspace: serving executable and version, local lifecycle activity, and starter workflows. Works offline.", "settings", nil, nil, false},
	{"guide", "List a shipped guide’s section headings, or read one exact section. Use the guide name from discover without the runway://guide/ prefix.", "home", map[string]string{"guide": "Guide name", "section": "Optional exact heading"}, []string{"guide"}, false},
	{"my_work", "Read saved My Work assignments with snapshot time. Set live=true to check GitHub for your current assignments in the saved milestone, or across the repo if there is no saved milestone. Reads only; does not import packages.", "my-work", workFields, nil, false},
	{"triage_my_work", "Brief me on assigned work. Join GitHub assignments (live=true) or saved My Work with dated local readiness evidence, saved test plans and a next action for each issue.", "my-work", workFields, nil, false},
	{"list_milestones", "List open GitHub milestones for choosing a My Work scope.", "issues", map[string]string{"repo": "GitHub owner/repository, defaults to rancher/rancher"}, nil, false},
	{"issue_readiness", "Check linked fixes, merge evidence, target line and verified server/agent image pairs for a GitHub issue.", "pr-builds", map[string]string{"issueUrl": "Canonical GitHub issue URL", "expanded": "boolean"}, []string{"issueUrl"}, false},
	{"find_environment_for_fix", "Find a currently reachable management Rancher whose live server digest matches a proven build for this issue. Otherwise return pinned server and agent references for prepare_environment.", "clusters", map[string]string{"issueUrl": "Canonical GitHub issue URL", "expanded": "boolean"}, []string{"issueUrl"}, false},
	{"verify_pr_build", "Check whether the PR commit is included in a Rancher head build across known registries.", "pr-builds", map[string]string{"pullRequest": "Canonical GitHub pull request URL", "tag": "head or minor release-line head"}, []string{"pullRequest", "tag"}, false},
	{"find_builds", "Search recent Rancher images by tag or release line. Returns registry, tag and pair evidence.", "images", map[string]string{"query": "Build tag or release line", "registry": "Optional Runway registry", "limit": "integer"}, []string{"query"}, false},
	{"list_runs", "Read saved run records and their last recorded status. Use connection_status for local lifecycle activity and provider inventory for live resources.", "runs", map[string]string{"runId": "Optional exact run ID", "offset": "integer"}, nil, false},
	{"list_packages", "Find saved issue packages by issue URL. Read a working plan and session summaries by package ID, or supply both packageId and sessionId for historical case titles and recorded outcomes.", "packages", map[string]string{"packageId": "Saved package ID, required with sessionId", "sessionId": "Optional recorded session ID from this package", "issueUrl": "Optional linked GitHub issue URL", "offset": "integer"}, nil, false},
	{"aws_inventory", "List owner- and run-scoped AWS inventory and cleanup candidates. A candidate still requires review in AWS Inventory.", "aws", map[string]string{"offset": "integer"}, nil, false},
	{"linode_inventory", "List resources visible to the configured Linode account.", "linode", map[string]string{"offset": "integer"}, nil, false},
	{"helm_charts", "Browse published Helm Lab Rancher chart versions and Kubernetes compatibility.", "helm", map[string]string{"distribution": "community or prime (default community)", "channel": "ga, rc, alpha, or prime head (default ga)", "query": "Optional version substring", "offset": "integer"}, nil, false},
	{"workspace_settings", "Read the saved deployment target, AWS region, distro, node count and registry preferences.", "settings", nil, nil, false},
	{"issue_radar", "Read open team issues, including unassigned work, for a label and optional milestone. Returns assignees for each issue.", "issues", map[string]string{"repo": "GitHub owner/repository", "label": "Team label or comma-separated labels", "milestoneTitle": "Optional exact milestone title", "user": "Comma-separated team logins for the board", "offset": "integer"}, []string{"label", "user"}, false},
	{"steve_runs", "Read saved Steve Lab runs, source commit, cluster name, and K3s version.", "steve", map[string]string{"offset": "integer"}, nil, false},
	{"k3d_clusters", "List recorded local K3D cluster names, status and K3s versions.", "k3d", map[string]string{"offset": "integer"}, nil, false},
	{"daily_readiness", "Read the last saved milestone briefing, including ready fixes, issues needing a test plan, and scan time.", "my-work", map[string]string{"offset": "integer"}, nil, false},
	{"cache_snapshots", "List saved Cache Lab snapshot identities, timestamps, sizes and table counts.", "cache", map[string]string{"offset": "integer"}, nil, false},
	{"inspect_image", "Inspect an OCI image digest, supported platforms and Rancher build provenance.", "images", map[string]string{"reference": "Tagged or digest-pinned image reference", "platform": "Defaults to linux/amd64"}, []string{"reference"}, false},
	{"find_tests", "Search the saved Test Lab catalog by suite, package, case or description.", "tests", map[string]string{"query": "Optional case or suite text", "offset": "integer"}, nil, false},
	{"test_history", "Read recorded Test Lab runs. Supply a run ID for the test selection and individual results. The SHA identifies the rancher/tests revision.", "tests", map[string]string{"runId": "Optional Test Lab run ID", "offset": "integer"}, nil, false},
	{"list_cluster_workspaces", "Find saved cluster workspaces by ID and version. Set archived=true to browse retained cluster history.", "history", map[string]string{"archived": "boolean", "offset": "integer"}, nil, false},
	{"cost_history", "Read estimated AWS cost totals from recorded cleanups, in USD.", "destroy", nil, nil, false},
	{"prepare_environment", "Resolve one AWS HA Rancher using saved settings. Supply a head tag or the verified server and agent pins from issue_readiness. Updates the shared Setup draft. Returns a review ID; no infrastructure starts.", "setup", map[string]string{"tag": "head or a version-line head", "server": "Verified Rancher server reference including platform digest", "agent": "Matching Rancher agent reference including platform digest"}, nil, true},
	{"get_plan", "Read the resolution status and plan summary for the given review ID.", "setup", map[string]string{"reviewId": "Review ID returned by prepare_environment"}, []string{"reviewId"}, false},
	{"start_environment", "After the user approves this resolved plan, start its isolated AWS run. Use list_runs with its run ID to follow progress.", "setup", map[string]string{"reviewId": "Exact reviewed plan ID"}, []string{"reviewId"}, true},
	{"discard_plan", "Close a resolved plan by its review ID so a new plan can be prepared.", "setup", map[string]string{"reviewId": "Exact reviewed plan ID"}, []string{"reviewId"}, true},
}

// ToolSchemas is also available to shell agents without an MCP client.
func ToolSchemas(name string) ([]object, error) {
	if name != "" {
		t := toolByName(name)
		if t == nil {
			return nil, fmt.Errorf("unknown tool %q", name)
		}
		return []object{t.schema()}, nil
	}
	list := make([]object, 0, len(tools))
	for _, t := range tools {
		list = append(list, t.schema())
	}
	return list, nil
}

func toolByName(name string) *toolDef {
	for i := range tools {
		if tools[i].Name == name {
			return &tools[i]
		}
	}
	return nil
}
func (t toolDef) schema() object {
	props := object{}
	for key, desc := range t.Fields {
		typ := "string"
		field := object{}
		switch desc {
		case "integer", "boolean":
			typ = desc
			field["description"] = typedFieldDescriptions[key]
		default:
			field["description"] = desc
		}
		field["type"] = typ
		props[key] = field
	}
	schema := object{"type": "object", "properties": props, "additionalProperties": false}
	if len(t.Required) > 0 {
		schema["required"] = t.Required
	}
	return object{"name": t.Name, "description": t.Description, "inputSchema": schema, "annotations": object{"readOnlyHint": !t.Write}}
}

var guideFor = map[string]string{"home": "README", "setup": "advanced-usage", "runs": "desktop-guide", "clusters": "desktop-guide", "history": "issue-packages", "aws": "desktop-guide", "linode": "desktop-guide", "destroy": "aws-cost-history", "images": "desktop-guide", "pr-builds": "issue-readiness", "helm": "desktop-guide", "cache": "desktop-guide", "my-work": "my-work", "issues": "desktop-guide", "packages": "issue-packages", "k3d": "desktop-guide", "steve": "desktop-guide", "tests": "test-lab", "settings": "assistant"}

var sectionFor = map[string]string{"home": "Documentation", "setup": "Rancher Server Images", "runs": "Run Slots And Cleanup", "clusters": "Desktop Workflow", "history": "Cluster history and evidence", "aws": "Cleaning up leftover AWS resources", "linode": "Desktop Workflow", "destroy": "AWS cleanup and local cost history", "images": "Image Lookup", "pr-builds": "Build evidence", "helm": "Helm Lab", "cache": "Cache Lab", "my-work": "My Work", "issues": "Issue Radar", "packages": "Plan, record, preserve", "k3d": "K3D Lab", "steve": "Steve Lab", "tests": "Test Lab", "settings": "Use Runway from your own AI"}

func resources() []object {
	out := []object{{"uri": "runway://overview", "name": "Runway capability map", "mimeType": "application/json"}}
	fs, _ := guides.Files.ReadDir(".")
	for _, f := range fs {
		if strings.HasSuffix(f.Name(), ".md") {
			out = append(out, object{"uri": "runway://guide/" + strings.TrimSuffix(f.Name(), ".md"), "name": f.Name(), "mimeType": "text/markdown"})
		}
	}
	return out
}
func readResource(uri string) (object, error) {
	for _, r := range resources() {
		if uri != r["uri"] {
			continue
		}
		var data []byte
		if uri == "runway://overview" {
			data, _ = json.Marshal(discover(""))
		} else {
			data, _ = guides.Files.ReadFile(r["name"].(string))
		}
		return object{"uri": uri, "mimeType": r["mimeType"], "text": string(data)}, nil
	}
	return nil, fmt.Errorf("unknown Runway resource")
}
