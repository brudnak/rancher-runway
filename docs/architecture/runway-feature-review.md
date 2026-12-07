# Runway feature decisions

Three R&D agents investigated build evidence, reproducible handoff and cross-workspace friction. A separate board of three reviewed the proposals twice from daily QA, occasional-user and engineering perspectives. These decisions reflect inspection of the desktop workflows, source and tests. We had no usage telemetry or observed user timings.

## Shipped in this review

**Make the saved build count answer “Which issues can I test here?”** All three board members ranked this first. In My Work → Readiness briefing, choose **Show issues** on a head build. The list uses both image references and both observed platform digests. Testers can see the original workflow verdict, filter to green lights, and open the issue or its package without rerunning the scan. Earlier reports missing either digest keep their count. Two mounted regressions exercise overlapping issues, identical servers with different agents, missing evidence, interrupted reports, reopening the full list and report changes. [Daily briefing](../issue-readiness.md#daily-my-work-briefing) · [Regression tests](../../terratest/ui/vue/src/daily-readiness-builds.test.mjs)

**Retire the Git interruption during local case authoring.** The first case now saves offline. Repository setup, branch selection and command review remain available under Files & repository when a tester chooses to share plans. Existing imported plans retain their origin. [Local authoring](../issue-packages.md#reports-and-portable-bundles)

## Keep, merge or retire next

| Priority and risk | Decision | How to decide |
| --- | --- | --- |
| Next · low | Keep readable reports, editable Git plans and portable investigations distinct. Local export and private backup already share inclusion controls. Recent backups now show the title and linked issue when their metadata matches the current archive revision. | Test restore from a fresh machine with recent and legacy archives. An older ID-only entry reveals its title in preview. Bulk ZIP recovery still uses individual bundle imports. [Package sharing](../issue-packages.md#optional-private-github-archive) |
| Pilot · moderate | Try one **Builds** entry for Image Lookup and PR Image Check. One inspects an image and the other proves which builds contain a change. The verifier already opens its digest in Image Lookup. | Have testers complete both tasks from Home and Jump to before removing either entry. Preserve aliases, last route, platform selection and each tool’s credential policy. [Existing handoff](../../terratest/ui/vue/src/PRBuildVerifierPanel.vue) |
| Defer · higher | A linked private repository now exposes its workflows and their manual inputs. Users choose the branch and dispatch on GitHub. Managed Test Lab runs would also need remote configuration, correlation, cancellation and result ingestion. | The occasional-user reviewer would keep the browser tucked under the repository. Engineering preferred a direct Actions link. Time both routes to a named workflow before retiring either. [Repository workflows](../test-lab.md#browse-existing-repository-workflows) |

Keep My Work for intake, Issue Packages for preserved findings and Test Lab for execution. A case can already open its frozen test selection and receive run evidence. Keep Setup, Runs and Clusters for planning, monitoring and inspection. Steve Lab provisions its own k3d cluster and standalone K3D Lab has a separate entry. [Case automation](../issue-packages.md#link-a-case-to-test-lab) · [Workspace routes](../../terratest/ui/runway-capabilities.json)

## QA handoffs

Testers can copy one registry build’s readiness evidence from the issue report and one recorded case from a completed reproduction session. Each action uses the selected build or case and includes the evidence available for it. [Build evidence](../issue-readiness.md#build-evidence) · [Case reports](../issue-packages.md#reports-and-portable-bundles)

## R&D backlog

Defer automatic “tested this build” claims. Runway can record a declared digest when a runtime ID is unavailable, and a runtime ID can describe different image content than a registry manifest digest. Capture comparable, role-specific runtime provenance before introducing match or mismatch verdicts. [Container observations](../../terratest/cluster_deployment_details.go) · [Registry observations](../../internal/prbuild/inspection.go)

## December 7 follow-up vote

The product and R&D reviewers proposed six changes. Three reviewers ranked their top three independently, awarding three, two and one point. The CEO selected the three highest totals for the local preview.

| Proposal | Daily QA | Occasional user | Engineering | Total |
| --- | ---: | ---: | ---: | ---: |
| Compare two finished Test Lab runs on the same cluster | 3 | 1 | 3 | 7 |
| Resume an active QA session directly from Home | 2 | 3 | 1 | 6 |
| Pin and compare image inspections | 1 | 0 | 2 | 3 |
| Show active QA sessions before single-cluster destruction | 0 | 2 | 0 | 2 |
| Show readiness changes since the last completed scan with matching scope | 0 | 0 | 0 | 0 |
| Copy issue-level QA guidance with its source | 0 | 0 | 0 | 0 |

Daily QA and engineering put run comparison first because saved results already identify the package, full test name and test-source revision. The occasional-user reviewer prioritized resuming interrupted work, including sessions in packages outside the four most recent. That reviewer also favored showing which sessions would lose their cluster before deletion. The three lower-scoring proposals remain candidates for a future pass.
