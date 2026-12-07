# Connect your AI to Rancher Runway

## Use Runway from your own AI

1. In Runway, open **AI connections** in the top bar. Choose **Codex**, **Claude Code**, **VS Code**, or the configuration for another local MCP client.
2. If Runway finds Codex or Claude Code on this computer, choose **Connect to Codex** or **Connect to Claude Code**. This adds a local server named `runway` in your client’s user settings. The separate Runway Preview registers as `runway-preview`, so both builds can be connected at once. Runway recognizes an existing connection to the same workspace. If that name belongs to another server, the panel explains the conflict and lets you copy this workspace’s settings to add under a different name. You can also copy a setup command for Terminal. For VS Code or another local MCP client, add the displayed entry to its MCP settings.
3. Start a new conversation in your client and ask **“Use Runway to show what’s assigned to me on GitHub and which fixes I can test.”** You can close the desktop window. Your client starts the local MCP server when it needs Runway.

Runway uses standard input and output (stdio). The client needs to be able to launch a process on the computer that holds your workspace. A client that accepts only a remote server URL needs its own local connection mechanism. To check the connection offline, ask **“Check which Runway workspace you’re connected to.”** The `connection_status` tool reports the serving executable, version, workspace path, local lifecycle activity and saved AWS cost estimates. Run records describe the last saved status. Use AWS Inventory or Linode Resources to check what still exists in the cloud. If it shows a different workspace than you expected, copy the setup from the intended Runway installation and reconnect.

From a checkout, `go run ./cmd/rancher-runway mcp config` prints the reusable local server entry. With an installed CLI, use `rancher-runway mcp config`. Both commands work with the desktop closed. To select a different checkout explicitly, use `mcp -repo /path/to/checkout config`.

When switching from a Wails development build to the Homebrew release, open the
app in Applications and choose **AI connections → Connect to Codex**. Runway can
replace the standard checkout build entry with the installed app's launcher.
Start a new client session to use it. Future Homebrew upgrades replace the
executable at that same path. Customized Codex entries can be updated manually
using the configuration shown in **AI connections**.

## Start with assigned work

Use `triage_my_work` to see your issues alongside their saved readiness observations, local test-plan coverage and suggested next checks. Ask for current assignments to use `live: true`. Runway checks GitHub in the saved milestone, or checks open assignments across the repository when there is no saved milestone. You can give it a specific repository, milestone number or GitHub login. Ask for all open assignments across that repository to use `live: true` with `allMilestones: true`, including issues outside the saved milestone. An offline query uses a saved **Assigned to me** snapshot. If the last saved scope was a team milestone or unassigned work, Runway offers to check your personal assignments on GitHub.

An issue's assignment and its build evidence can have different dates. A live assignment lookup does not refresh every issue’s image checks. Use the reported source, scan time and scope to interpret each row. If an issue has no observation, ask your AI to check that issue directly. [My Work](my-work.md) · [Daily readiness briefing](issue-readiness.md#daily-my-work-briefing)

## Find an environment with a fix

With an issue selected in **My Work** or **Issue Packages**, open **AI connections** and copy the prompt for that issue. You can also paste its GitHub URL directly into your client. Ask **“Do I already have a Rancher where I can test this fix?”**

Runway’s `find_environment_for_fix` checks the issue's linked fixes and the Linux/amd64 server and agent images that contain them. It then compares the proven server digest with ready Rancher containers in reachable, recorded AWS HA management clusters. A match includes the cluster and run IDs. Unreachable clusters remain unverified. Use **Clusters** if you also need to inspect deployed agent or component versions.

If the search finds a proven image pair and no matching environment, ask your AI to prepare an AWS HA plan with those exact server and agent references. If evidence is incomplete, read the reported reason. Where a wider image search would help, the same tool accepts `expanded: true`. [Build evidence](issue-readiness.md#build-evidence)

## Prepare the latest Rancher head

Ask **“Prepare the latest unversioned Rancher head on AWS HA and show me the plan.”** The AI calls `prepare_environment` with `{"tag":"head"}`, then reads the resolved plan with `get_plan`. Runway updates the shared Setup draft for one management Rancher, with the workspace’s region and server count and no optional downstream or GPU worker.

Review the target, region, node count and resolved image digests in your client. When you approve that plan, the client can call `start_environment` with its review ID and use the returned run ID with `list_runs`. An approved run continues in the background while this computer is running. Use `discard_plan` to release a pending review. Use **Destroy** in Runway for teardown.

## Discover the rest of Runway

If your client lists MCP prompts, look for **What should I test next?**, **Where can I test this fix?** or **Prepare the latest Rancher head**. In any connected client, ask the same question in your own words. The `discover` tool maps a goal to workspaces, callable tools and sections of the shipped guides. Open `runway://overview` for the complete map or use `guide` to read a section offline.

| Ask your AI | What Runway can look up |
| --- | --- |
| “Does this PR appear in `2.16-head`?” | `verify_pr_build` checks the PR commit against the requested head. `inspect_image` reads digest and platform details. |
| “What did we test last time for this issue?” | `list_packages` finds linked packages by issue URL. Read one by package ID for the current plan and session history, then pass its package ID and session ID together to read the cases and outcomes recorded in that session. |
| “What automated coverage do we have?” | `find_tests` searches the saved Test Lab catalog. |
| “Which tests started failing after this run?” | `test_history` lists saved runs. Read both run IDs to see the recorded targets, `rancher/tests` revisions, selections and individual results. Compare runs with the same cluster ID and host, matching each test by package and full name. |
| “What else is running, and what have I cleaned up?” | `list_runs` and `list_cluster_workspaces` read local records. `aws_inventory` and `linode_inventory` read live cloud resources. `cost_history` reads saved cleanup estimates. |
| “How can I compare two SQL cache snapshots?” | `cache_snapshots` lists saved snapshots. The Cache Lab guide explains the desktop comparison workflow. |

## What Runway keeps

The MCP server reads the same Runway workspace as the desktop. Your client receives the results of the tools it calls. Signing in to a model and retaining conversation history are controlled by that client. Live GitHub, registry, Kubernetes and cloud lookups use the access already configured for Runway on the computer. A missing credential or an unreachable service can leave part of a result unknown.

## Use a source checkout

Build the command once and configure a local stdio client with the absolute path to the executable and arguments `mcp -repo /absolute/path/to/rancher-runway`. These commands inspect and call tools directly from the checkout.

```sh
go run ./cmd/rancher-runway agent connection_status
go run ./cmd/rancher-runway agent tools
go run ./cmd/rancher-runway agent discover '{"query":"assigned fixes"}'
go run ./cmd/rancher-runway agent tools triage_my_work
go run ./cmd/rancher-runway agent triage_my_work '{"live":true}'
```

For the offline list of desktop workspaces and supported actions, run `go run ./cmd/rancher-runway capabilities -json`.
