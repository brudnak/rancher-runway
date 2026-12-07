# Issue Packages

Issue Packages keeps an issue's manual test plan, reproduction attempts, fix validation, and lab evidence together. Open it under **Investigate & prepare**, choose **Create issue package** on an Issue Radar card, or start from a cluster workspace. Packages are personal and local first; sharing and private backup are explicit actions.

Issue-linked package rows and their open overview include **Is this issue ready to test?**. The read-only scan checks issue/project status, linked pull requests, and whether merged fixes appear together in observed server and agent head images. See [Issue readiness](issue-readiness.md) for the evidence rules and limits.

## Milestone library

The library groups packages into named milestone buckets such as **v2.16.0 · Frameworks**, with an **Unfiled** area for new and imported investigations. Create a bucket, rename it when release plans change, and use its menu to reorder it. Delete any bucket from its menu; its packages move to the end of Unfiled in their existing order, preserving their plans, sessions, and evidence. Unfiled itself cannot be deleted. Buckets are local organization; renaming or moving one does not update a GitHub milestone.

Drag a package to another bucket or position, or use its **Move to bucket**, **Move package up**, and **Move package down** actions. Package identity, saved plans, recovery drafts, and preserved sessions stay intact. Search and status filters apply inside the buckets. Placement and order are stored in the private `.library.json` index separately from package revisions. Concurrent organization changes are rejected; refresh before retrying.

Choose **Export this bucket** or **Export library** to review a bulk export. The ZIP follows bucket and package order and contains individual portable `.runway-issue-package.json` bundles, Markdown reports, `library.json`, and a readable `README.md` index. Private notes and copied logs/databases are excluded by default; include them explicitly after reviewing their contents. Only saved plans and observations are exported. Exports use private file permissions and unique filenames in Downloads, with a 256 MiB total uncompressed limit. Export a smaller bucket or omit evidence when it exceeds that bound.

Unzip the archive and import individual package bundles through the existing preview/import flow. This first bulk-export version does not import the ZIP or restore bucket placement automatically. Each package imports as an independent local copy in Unfiled; the included index records the original organization and order.

## Link a case to Test Lab

In the case editor, expand **Automation**, then **Choose Test Lab plan**. Save a plan in Test Lab first if none are available. Linking copies its selections, exact `rancher/tests` source commit, reference, build tags, and timeout into the case; it does not copy credentials. Save the package plan before starting a session. Existing sessions retain their original automation source, even if the plan or saved Test Lab plan changes later.

In an active session, select the linked case and choose **Review & run in Test Lab**. Test Lab loads that frozen source and selection, sets the session's recorded Rancher target, and keeps its normal configuration/preflight/command review and typed execution confirmation. Supply credentials in Test Lab. Runs must match the recorded target and cluster, source, selection, tags, and timeout to remain linked. Use **Detach run from package** to perform a separate experiment with different options.

When a linked run finishes, Runway automatically copies its result metadata and sanitized retained log into the originating session as case-scoped evidence. The metadata includes the exact source commit, selected tests, options, status, and test results. Completed package sessions, reports, baseline comparisons, and portable exports retain that evidence after Test Lab cleanup. The case outcome and session finding remain explicit tester decisions; a passing command does not automatically validate every manual assertion.

A session cannot be finished while its linked run is awaiting preservation. If copying evidence fails, Test Lab displays the reason and keeps the original result. Opening or refreshing Issue Packages retries unsaved finished results, including interrupted runs recovered after restart. Repeated preservation does not duplicate evidence. A removed package/session or an already completed session cannot be rewritten; use the original Test Lab result to document another active attempt.

## Plan, record, preserve

1. Give the package a title, issue link, summary, and workflow status. Link the fix pull request when one exists, with an optional label; the link appears on the package heading and in reports. **Look up on GitHub** reads the pull request through the Test Lab GitHub connection and offers its title as the label and any issues it says it closes as the issue link. The lookup is explicit and read-only; nothing is saved until you save the plan, and it does not verify that those issues exist. Keep discussion notes and follow-up questions in Notes. Issue Radar may provide a shortened description; verify it against the original issue.
2. Open **Test plan** and write the first case directly. Enter a case title, press Enter to move to **Steps**, and add an optional **Expected outcome**. Steps accept plain lines, numbered lists, bullets and GitHub checkboxes. Indent continuation text or an `Expected:` line beneath its action for a step-specific check. Expand **Setup & notes** when you need prerequisites. **Add case** starts another case. To outline several cases at once, choose **Paste case titles** and enter one title per line. **Add cases to plan** or Cmd/Ctrl+Enter adds the list to your working plan. **Back to plan** or Escape keeps unfinished titles under **Resume title list**. Use **Save plan** once when ready, or Cmd/Ctrl+Enter in the inline case editor. This checkpoint feeds new sessions, reports, and exports. Runway also keeps a private recovery draft of unfinished cases, title lists, environment selection, and notes. Wait for **Draft secured locally** before closing. **Remove case** offers **Undo**. Earlier sessions retain their recorded copies. **Focus** hides surrounding navigation while writing (Escape exits).
3. Start a reproduction, validation, or exploration session. Choose a recorded cluster or enter environment details manually. The environment preview includes available recorded versions, deployment details, images, immutable image IDs, and a redacted copy of the saved Helm install command. Previously observed cluster details are reused with their observation times. Choose **Refresh from cluster** to read the exact Rancher server, Kubernetes server, webhook chart version, and current container images before starting. The session freezes those details and the current cases; starting itself does not contact Rancher. A validation session also records the fix under test, pre-filled from the package's fix link, and keeps that reference even if the package link changes later. **Look up the current head commit** fills in the commit under test from GitHub; for a merged pull request you can choose the merge commit instead, or enter a commit by hand. The recorded commit states what you meant to test. Runway does not verify that the candidate build contains it. Missing details remain unknown, and failed probes retain earlier observations with their original timestamps.
4. Use **Add steps as you test** or **Edit case details** in an active session to flesh out a title-only case. **Use these details** updates that session and its matching saved plan case together. Existing notes remain, new or changed steps start unchecked, and material edits reset the case outcome to Not run. Steps with attached evidence cannot be removed. Independently changed plans require reconciliation before session details can be edited; completed sessions and frozen baselines remain unchanged. Mark steps as you perform them, then record each case's outcome and notes. A checked step records a timestamp, **not a passing result**. These are manual markers, not an audit of actions performed in Rancher.
5. Attach existing Test Lab results, Cache Lab snapshots, written observations, or a live Rancher/webhook log snapshot. Complete the session with an explicit finding and conclusion. Completed sessions are preserved; start another session for another attempt.

From your AI client, ask “What did we test last time for this issue?” and include its GitHub URL. Runway can read the linked package and recorded session outcomes. To use suggested case titles in an editable plan, copy them into **Paste case titles**, review the list and save the plan. [Use Runway from your own AI](assistant.md#use-runway-from-your-own-ai)

**Where this stands** on the Overview shows four derived stages: test plan, reproduction, fix, and validation, with a suggested next step and a button that opens it. Stages are computed from saved cases, preserved sessions, and the fix link every time they are shown, so they cannot drift from the records. The latest session of each purpose determines its stage; exploration sessions do not move it. The summary never changes the package status, chooses a finding, or marks a case passed. The same table appears as **Progress** in reports.

Reproduction and validation have different meanings. A failing behavioral case can demonstrate successful reproduction of the original bug. The session finding stays separate from individual case outcomes, and cases you did not run remain **Not run**. Marking a package Verified is an organizational choice, not an automatic claim that every case passed.

Sessions survive app closure. Leaving the workspace does not finish an active session. Plan editing and background status refreshes do not reset session history. Unfinished case observations are also recovered after reopening. Stale saves are rejected so another view cannot silently overwrite newer work. If writing changes in another window, review both copies and choose what to keep. Observations whose sessions were changed, finished, or removed are retained separately for recovery; they never rewrite preserved results.

The progress summary treats a validation of a different fix (or a session with no recorded fix) as needing attention when a current fix is linked. Historical findings stay preserved. Reports restricted to one session derive their progress from that session only. Changing the fix URL clears the Overview lookup so its label and linked issues cannot be applied to another pull request.

## Validate against a baseline

Finish a reproduction session, then choose **Validate against this baseline**. Select the candidate environment or describe it manually, review its versions, and start the validation. The new session uses the baseline’s exact frozen cases with fresh outcomes and step markers—even if the current package plan has since changed. Starting does not run tests or change the selected cluster.

During execution, the baseline’s observation stays beside the current case (above it on smaller screens). **Next unrun case** moves to the next unfinished case; blocked cases remain available to revisit. Choosing an outcome does not automatically advance or mark untouched steps performed.

The comparison shows baseline and candidate outcomes, case-scoped evidence counts, coverage gaps, and recorded environment differences. Cases are matched by stable identity and checked for content changes, so renamed or materially edited cases are never silently treated as equivalent. Unknown versions remain unknown. Outcome changes alone do not establish that a fix caused the difference; the session finding is still your explicit conclusion.

Each candidate owns a frozen baseline comparison record, including cases, results, environment, and evidence summaries. It survives restart, source-session deletion, and portable export/import. Baseline attachment files remain owned by their original session; deleting that session removes those files while retaining the candidate’s comparison summaries. Keep or export the source session when those original files are needed.

## Cluster history and evidence

Sessions link to stable cluster IDs and appear under that cluster's **Issue Packages** section. Current cluster nicknames are used for navigation; the session retains the environment name and details recorded at the time.

Attached evidence belongs to the package:

- A completed Test Lab run contributes result metadata and a copy of its retained activity log when available.
- A Cache Lab snapshot contributes snapshot metadata. Copying the SQLite database is optional and explicit, with a 32 MiB limit per database.
- An observation records written evidence without claiming that logs were collected automatically.
- **Get log snapshot** reads a selected Rancher or rancher-webhook container in `cattle-system`, then preserves a package-owned log file and capture metadata. Select a time window, a line limit, and optionally the previous container instance. Attach it to the session, a case, or a specific step using **Get logs for this step**.

Cleaning up a source test result, cache workspace, or cluster does not erase copies already attached to a package. Conversely, deleting a package or its session only removes that package's local data; it does not clean up a cluster or alter the original lab record. Completed sessions cannot have their evidence rewritten.

Live log snapshots require an active session started with a currently registered, kubeconfig-backed Rancher management cluster. The source is checked before and after capture; changed pod identities, restarts, changed connections, stale package revisions, and completed sessions cannot silently produce a mislabeled attachment. Each capture is bounded to 10,000 lines within the last 24 hours and 4 MiB of retained logs, with a timeout and no streaming. Requested windows are subsets of retained Kubernetes logs, not a complete audit. Recognizable credentials are redacted, but arbitrary application log content may still be sensitive and should be reviewed before sharing.

Checking a step does not automatically capture logs. Issue Packages does not run a case or recreate infrastructure from imported environment metadata. Imported plans and preserved version information guide reproduction; they do not guarantee that every environmental dependency has been captured.

## Reports and portable bundles

In a completed reproduction session, select a case with a recorded outcome and choose **Copy case report**. The Markdown includes the case definition from that session, its outcome, the recorded environment versions and evidence attached to that case or its steps.

**Copy Markdown for GitHub** in the test plan saves the current edits and copies a template with a linked P0 case table, expandable case details, back-to-top links, steps, expected outcomes, and actual outcomes. It follows the formatting in the `test-plan-gen` script. Choose a Rancher environment in the quiet row above the editor to fill the environment table, including known RKE2 HA, K3s hosted-tenant, or Linode Docker installation details. Missing values stay marked **Not recorded**. The table follows the environment template and includes available versions, deployment metadata, and a redacted Helm command. This reads saved deployment data; it does not probe or change a cluster.

The default copy is an unexecuted plan. To include outcomes, expand the environment row and choose a session under **Include results from**. That copy uses the session’s preserved environment and includes outcomes only for unchanged case definitions; cases added or edited since the session remain not tested. Markdown is copied locally for you to paste into GitHub.

Open **Files & repository** in the test plan to find its saved Markdown. Each saved plan has a folder beneath the Issue Packages data directory, grouped by issue repository, milestone bucket, and issue number. Stable package and bucket IDs prevent collisions. Unlinked plans use an unlinked folder, and plans without a milestone use Unfiled. **Open folder location** opens that exact folder. It contains `test-plan.md` in the same GitHub format and `plan.json` for structured portability. The selected environment is captured from saved deployment details and included in subsequent Markdown saves. Renaming or moving a milestone updates the managed folder; unrelated files and externally edited Markdown are preserved with a visible warning. The latest 50 distinct Markdown snapshots are available under **Saved Markdown history**.

New issue packages and empty test plans open directly for local writing. When you want to sync a plan to GitHub, open **Files & repository** in its test plan and choose **Link repository**. You can keep writing locally while offline.

The repository connection is optional and supports public or private **github.com** repositories through HTTPS or SSH. **Link repository** remembers an existing repository URL and branch as the default for all ordinary and new test plans, including after restarting Runway. Imported plans keep their original repository file connection so a later default change cannot redirect their saves. The setup guide links to [Create a repository on GitHub](https://github.com/new?name=runway-test-cases), suggesting `runway-test-cases`; choose Public or Private and add a README so the repository has a branch. Use the branch name shown by GitHub. See [GitHub’s repository creation guide](https://docs.github.com/en/repositories/creating-and-managing-repositories/creating-a-new-repository) for the full setup.

**Test connection** prepares a read-only remote-branch check and shows its exact command for approval. A successful check confirms read access to the selected branch, with the time checked; it does not claim push permission. **Refresh** reloads saved connection and history information. **Relink** lets you change the repository or branch, with Cancel preserving the current link. After relinking, Runway prepares a pull review to reload that repository; approve its commands to fetch the files. Ordinary plans share the remembered default; imported plans identify their separate source connection. **Unlink** removes the association and invalidates pending approvals; local plans, saved Markdown, checkouts, history, and GitHub files remain. Linking, relinking, unlinking, and refreshing local status do not run Git or contact GitHub.

 **Review save to Git** shows the destination, Markdown files, and exact commands; **Approve & save to Git** executes that reviewed operation. The first operation clones into a separate Runway-managed checkout. Saving pulls with `--ff-only`, stages only the reviewed Markdown, commits changes, and pushes to the selected branch. Reviews expire after ten minutes and are invalidated by writing, repository, branch, or saved-plan changes. No Git command or network operation runs when preparing a review. Conflicts and remote file changes stop the operation for review; Runway does not force-push or automatically resolve conflicts. Failed operations appear in local history and can be reviewed again.

The library search finds a case-insensitive phrase anywhere in saved plans, case titles, setup, steps, expectations, notes, session results and conclusions, preserved baselines (even after the original session is deleted), archived plans, saved Markdown versions, and repository Markdown already pulled onto this computer. For example, search `sql-cache` to see matching snippets and open the relevant case or session, open a historical Markdown version, or import a repository plan. Searches include archived plans regardless of the library status filter. Search does not contact GitHub; pull the repository first to refresh its cached files. Unsaved recovery drafts and attached log/database contents are excluded. Large searches are bounded and show a notice when more specific terms are needed.

**Review pull from Git** uses the same approval flow, then lists Markdown files from the repository. Import supports the `test-plan-gen` format and Runway’s generated format, preserving titles, steps, expectations, and documented environment values. Import creates a new local plan linked to that repository file; later approved saves update its original path. Existing sessions are never overwritten by an import. Repository sync uploads Markdown only; private package notes, copied evidence, databases, and the structured JSON file remain local. Git and working authentication must already be available on the machine; the command review identifies the credential helper used. No token is entered or stored in this screen.

Preview and copy a Markdown report for an issue comment. Reports describe cases, frozen sessions, outcomes, findings, and evidence, including the linked fix, the progress table, the fix and commit each validation session recorded, and a case comparison and environment differences for each baseline-linked validation. Sharing does not post anything to GitHub. Private package notes are excluded unless explicitly selected. User-authored case text, conclusions, and evidence descriptions still require review before sharing; Runway does not promise complete secret detection.

Export writes a readable `.runway-issue-package.json` bundle and a Markdown report to Downloads. Choose which artifact bytes to include. Unselected artifacts remain described as omitted rather than being represented as portable files. Database contents and logs can contain sensitive data, so they are excluded by default.

The versioned archive envelope uses:

```json
{
  "format": "rancher-runway/issue-package",
  "version": 1,
  "exportedAt": "...",
  "package": { "id": "...", "revision": "...", "cases": [], "sessions": [] },
  "artifacts": []
}
```

Each included artifact has an opaque name, media type, SHA-256 checksum, and base64 data. Imports validate the schema, bounds, references, and checksums before offering a preview that names the package's issue and fix links. Confirming creates a new local package with original lineage; it never overwrites another package or executes tests. Sessions imported while active become preserved, incomplete attempts. Imported history is identified as imported rather than work performed on this computer.

## Optional private GitHub archive

Connect GitHub through Test Lab's existing connection, then select a private repository in the package's Archive view. Inspect the destination and inclusion options before saving. Runway uses the same portable bundle format at a fixed path under `packages/`; local export and remote restore share the same validation rules.

Choose **Browse saved packages** to find a backup by its package title or linked GitHub issue number. Each new backup records its title, issue reference (when present), original package ID and file revision in the private repository’s backup commit. Browsing checks the latest 100 commits affecting `packages/` without downloading the packages. If a matching label is unavailable, the row shows a backup ID. Choose **Review import** to read that file and see its verified title, issue and contents before deciding whether to import.

Backup is explicit, not continuous synchronization. The save checks the inspected local revision and remote file revision so a changed remote package is not silently overwritten. A failed remote operation leaves local work in place. Restore loads and previews a bundle, then imports an independent local copy after confirmation. A private repository can be created from the archive flow; repository deletion remains a manual action on GitHub.

The GitHub integration must be configured and authorized for repository contents access. An existing Test Lab connection does not imply access to every repository. Archive operations do not install workflows or run Actions. Binary-heavy investigations can exceed the bounded bundle/API limits; export selected evidence separately or split the package.

## Local storage and limits

Packages live in `runway-data/issue-packages/` in the active workspace. In an installed macOS release, the workspace is `~/Library/Application Support/Rancher Runway/workspace/terratest/` for the current macOS user. A checkout-backed desktop session defaults to the checkout’s `terratest/` directory. Setting `RANCHER_RUNWAY_WORKSPACE` for development selects a different workspace. When it is unset, a development session also honors `GITHUB_WORKSPACE`. Git ignores `runway-data/`. Each workspace has its own package library.

Each package has a private `package.json` and owns the files in its `artifacts/` directory. Writes are atomic and revisioned. An unfinished plan or observation has a separate private `draft.json` with its own revision and an 8 MiB limit. Reports, portable bundles and GitHub backups include saved work only. Local files have private filesystem permissions and are unencrypted. Back up the workspace to preserve them. Runway reports invalid or unrecognized data and leaves it in place.

The initial limits are 500 packages, 250 cases per package, 100 steps per case, 500 sessions per package, 250 evidence items per session, an 8 MiB manifest, 32 MiB per artifact, and 64 MiB of evidence per package. Portable bundles have their own bounded encoded size. Large database investigations should use selective evidence or separate packages.
