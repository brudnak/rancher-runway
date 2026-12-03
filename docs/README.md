# Documentation

Start with the [quick start](../README.md) to install the desktop app.
These guides cover detailed app usage, development, and repository automation.

## Start Here

- [Desktop guide: setup, configuration, labs, and cleanup](desktop-guide.md)
- [Connect your AI to Runway and use its MCP tools](assistant.md#use-runway-from-your-own-ai)
- [Development: source builds, checks, and architecture](development.md)
- [Advanced usage: CLI and guarded infrastructure tests](advanced-usage.md)

- [AWS cleanup and local cost history](aws-cost-history.md)
- [Issue Packages: cases, preserved sessions, evidence, and sharing](issue-packages.md)
- [My Work: milestone intake and issue progress](my-work.md)
- [Issue readiness: linked fixes and head image evidence](issue-readiness.md)
- [Test Lab: validation tests and reusable cattle-configs](test-lab.md)

- [Homebrew installation and release process](homebrew-release.md)
- [GitHub Actions setup](github-actions-setup.md)
- Sign-off planner CLI: [automation/signoff-plan](../automation/signoff-plan)
- Terraform state bootstrap: [bootstrap/terraform-state](../bootstrap/terraform-state)

## Intended Split

### Local Rancher Environments

Use the desktop app to configure an environment in **Setup**, review and start
it, follow **Runs** and **Clusters**, and clean up through **Destroy**.
See the [desktop guide](desktop-guide.md) for the full workflow, or
[Advanced Usage](advanced-usage.md) for CLI and guarded Go entry points.

Desktop provisioning does not require GitHub Actions or the automation backend.

### Repository-Owned Automation

The original repository can layer scheduled GitHub Actions on top:

1. Select Rancher head builds or prereleases for validation.
2. Resolve a publication-aware, exact Rancher server/agent image pair and the
   webhook candidate from build metadata.
3. Plan the sign-off bundle based on whether the target build changed webhook
   versions.
4. Use a persistent S3/DynamoDB Terraform backend for isolated per-lane state.
5. Render report artifacts.
6. Clean up all AWS and Linode resources.

That automation should live behind Actions templates and environment secrets, so
forks can ignore it unless they intentionally configure their own cloud accounts.

Current workflow layers:

- `signoff-plan.yml`: manual planner from `signoff-targets.json` or one supported
  head/prerelease Rancher version. Dispatch suppresses identical active lanes
  and successful immutable targets unless `rerun_successful_lanes=true`.
  Mutable `head`, `vX.Y-head`, and staging-only `vX.Y.Z-head` aliases are
  reconsidered after active runs finish so a successful run against an older
  image does not make the alias permanently stale.
- `plan-rancher-regression.yml`: manual regression-only launcher that starts
  the full planner with a locked `framework-regression` filter and waits for
  the planner to finish.
- `bootstrap-terraform-state.yml`: manual S3/DynamoDB backend bootstrap, plan-only unless `apply=true`.
- `run-rancher-signoff-lane.yml`: manual sign-off lane runner for
  `framework-regression`, `webhook-fresh-install`, `webhook-upgrade`, or
  `webhook-candidate-on-previous`, with automatic Helm repo setup, Rancher
  readiness gates, optional Linode downstream provisioning, webhook overrides,
  optional direct `rancher/tests` suites, compact JSON receipts, and automatic
  cleanup.
## Actions Visibility And State Bootstrap

Run `bootstrap-terraform-state.yml` from GitHub Actions when you want the repo-owned automation to create the S3 state bucket and DynamoDB lock table. Keep it behind the protected `automation-bootstrap` environment with an OIDC role in `AWS_BOOTSTRAP_ROLE_ARN`.

Configure the backend region, bucket, and lock-table names as individual
environment secrets before running the bootstrap. Put the same protected values
in the `rancher-signoff` environment. The workflows do not print or upload
these identifiers, state keys, owner metadata, or AWS resource prefixes. The
protected values are exposed only to the trusted steps that consume them, not
to every command in the job.

## Design Principle

This can be one repository if local and automated concerns stay separate:

- Local defaults stay simple and interactive.
- Actions defaults are headless, tagged, isolated, and disposable.
- Lane receipts are compact JSON artifacts so results can be read without
  scraping raw logs or uploading generated credentials.
- Safety infrastructure, especially Terraform state storage, is bootstrapped separately and reused.
