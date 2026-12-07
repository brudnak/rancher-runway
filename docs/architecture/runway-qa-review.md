# Runway QA review, December 2026

This review records the desktop chat prototype and the tests run during its development. For the current workflow in an external AI client, open **AI connections**. [Connect your AI to Runway](../assistant.md#use-runway-from-your-own-ai)

## Start with an issue

Open an issue in My Work, or select an Issue Package linked to a GitHub issue. Choose **Ask** and type “Spin up an environment with this fix.” Runway checks the issue's linked pull requests and the available Rancher builds. The result identifies a verified server and agent pair for Linux/amd64, shows the digest for each image, and lets the tester choose an AWS HA Setup row. Setup resolves the chart and checks that its rendered deployment preserves the pins. The tester reviews the plan before starting infrastructure. Unsupported or incomplete evidence stays visible in the assistant. [Readiness evidence](../issue-readiness.md#build-evidence)

For writing, open an empty Test plan, enter a title, press Enter for steps, add the expected outcome if useful, and save once. Writing a first case works offline. A writer can paste a checklist, add another case, recover an unfinished draft, or review suggested case titles from the assistant before adding them to the plan. [Issue Packages](../issue-packages.md)

## What the assistant remembers

“What did we test last time for this issue?” searches the selected investigation on this device and links back to the completed session. A saved plan can answer a question about intended steps. An older session keeps its original case and recorded outcome even if someone changes the plan later. Search reads those records in place and returns up to four matches.

Chat and retrieved passages last for the current window. A tester can deliberately keep a reusable preference in **Saved notes**. Runway stores up to 50 notes of 1,000 characters each per OS user on the device. Duplicate saves reuse a note. Reaching the limit leaves the choice of what to edit or delete with the tester. Sending a case excerpt or a note to a model requires choosing it for that message.

“What do you remember about me?” opens the full local list, including in a disconnected provider’s chat. “Show my saved notes about k3s” filters the list. When a revised preference overlaps an existing note, the tester can review both versions and update the existing entry even with all 50 slots in use.

The managed Mac app stores investigation records and assistant notes in the current user's Application Support directory. Development checkouts can keep investigation records in a Git-ignored workspace. Assistant notes use the personal directory in both builds.

## Other fixes exercised by reviewers

| Surface | What changed |
| --- | --- |
| Build picker and Setup | Refresh keeps the selected historical build. Changing the age window clears stale previews. Refresh respects Docker and hosted-tenant row limits. A manually supplied RKE2 version retains its installer checksum when entered without a leading v. |
| Runs, Clusters and Test Lab | Following a run to a cluster works with an earlier search in place. Closing a loading log lets the next cluster open immediately. Delayed Docker, pod, Steve and Test Lab results stay with the original selection. |
| Release Trackers and navigation | Home and My Work respect an open tracker draft. Workspace shortcuts respect dialogs and text composition. Activity indicators continue to show ongoing work after switching tabs. |
| Issue Package bundles | Export checks the displayed revision, report drafts respect changed sharing options, and private restore preserves selections through GitHub authorization. Recent backups display titles when metadata matches the exact revision. Older backups can be identified in preview. |
| GitHub Actions | From Test Lab, connect a private repository, browse workflows, inspect a manual trigger and required inputs, then open that specific workflow on GitHub. Account changes clear stale choices. A newly created remote repository can be reconnected after a local save failure. |
| Large source files | Setup's script, the image inspection panel and the Rancher plan tests were broken into focused files. Small text plans import without downloading the generated DOCX or PDF parsers. |

Two follow-ups remain for local exports. Restoring a library ZIP requires choosing its package bundles individually. A process or power failure between publishing a bundle and its companion Markdown file could also leave a single file on disk.

The bundle and GitHub Actions manager assigned ten reviewers to each feature. The feature board weighed daily QA, occasional use and engineering costs. A separate R&D group proposed improvements, and integration reviewers retested the resulting changes together. [Feature decisions and remaining experiments](runway-feature-review.md)

## Validation boundaries

The December 3 run passed all 389 frontend tests. Tests replayed the request for an unversioned Rancher head on AWS HA and Linode Docker through inline approval and access to setup logs for the returned run ID. They also covered changing the target in chat, preserving a multi-Rancher draft, missing credentials, a resolver failure, and an expired plan. Across 30 Go packages, 1,048 top-level tests passed, 14 skipped and 103 listener-related tests were excluded on this host. The assistant race checks passed. A temporary-profile upgrade with the rebuilt Mac QA bundle preserved an existing note file and Issue Package. The earlier review also passed `go vet` and captured three requests to a local model stub to verify the displayed excerpts, consent reset and treatment of replies that quote private text.

The frontend suite uses mounted Vue components and local fixtures. The Go checks use request recorders, mock provider transports, signed test identities, and locally rendered Helm charts. Live subscriber consent, hosted model inference, workflow dispatch and cloud provisioning require a separate live run. The desktop host also restricted the local TCP listeners used by part of the Go suite. A live pilot can follow the first workflow above and compare the running server and agent manifests to the pair selected during review.
