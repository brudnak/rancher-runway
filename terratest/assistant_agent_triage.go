package test

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/brudnak/ha-rancher-rke2/internal/prbuild"
)

func agentNextAction(tool string, arguments agentRow, reason string) agentRow {
	return agentRow{"tool": tool, "arguments": arguments, "reason": reason}
}

func (p *localControlPanel) agentTriageMyWork(ctx context.Context, a agentArgs) (any, error) {
	work, err := p.agentMyWork(ctx, a)
	if err != nil {
		return nil, err
	}
	out := agentRow{"available": work.Available, "source": work.Source, "scope": work.Scope, "items": []agentRow{}, "nextActions": []agentRow{}}
	if work.GeneratedAt != nil {
		out["generatedAt"] = work.GeneratedAt
	}
	if !work.Available || work.Source == "saved" && work.Scope.Scope != "mine" {
		reason := "There is no saved personal assignment snapshot. Check the authenticated GitHub user's assignments."
		if work.Available {
			reason = "The saved My Work scope is not personal. Check the authenticated GitHub user's assignments in this scope."
		}
		out["available"] = false
		out["nextActions"] = []agentRow{agentNextAction("triage_my_work", agentRow{"live": true}, reason)}
		return out, nil
	}

	if work.Total != nil {
		out["total"] = *work.Total
	}
	if work.NextOffset != 0 {
		out["nextOffset"] = work.NextOffset
		args := agentRow{"offset": work.NextOffset}
		if a.Live {
			args["live"] = true
			args["repo"] = work.Scope.Repo
			args["user"] = work.Scope.User
			if work.Scope.Milestone > 0 {
				args["milestone"] = work.Scope.Milestone
			} else {
				args["allMilestones"] = true
			}
		}
		out["nextActions"] = []agentRow{agentNextAction("triage_my_work", args, "Read the next page of assignments.")}
	}
	if len(work.Items) == 0 {
		return out, nil
	}

	report, readErr := readAgentDailyReport()
	scan := agentRow{"available": report != nil}
	entries := map[string]dailyReadinessEntry{}
	if readErr != nil {
		scan["error"] = "The saved daily readiness scan could not be read."
	}
	if report != nil {
		scan["scanId"], scan["status"], scan["scope"] = report.ID, report.Status, report.agentScope()
		if !report.StartedAt.IsZero() {
			scan["startedAt"] = report.StartedAt
		}
		if report.FinishedAt != nil {
			scan["finishedAt"] = report.FinishedAt
		}
		for _, entry := range report.Entries {
			entries[dailyIssueKey(entry.IssueURL)] = entry
		}
	}
	out["readinessScan"] = scan

	// Use the full GitHub identity, including the repository. Some older saved
	// assignments only have a number and the snapshot's repository.
	urls := make([]string, len(work.Items))
	coverage := map[string][]agentPackageCoverage{}
	for i, issue := range work.Items {
		raw := issue.URL
		if raw == "" {
			raw = fmt.Sprintf("https://github.com/%s/issues/%d", work.Scope.Repo, issue.Number)
		}
		target, err := prbuild.ParseIssueURL(raw)
		if err == nil {
			urls[i] = target.URL()
			coverage[dailyIssueKey(urls[i])] = nil
		}
	}
	// Read the local library once per assignment page, irrespective of how many
	// issues have no packages or how many packages reference the same issue.
	packageErr := visitAgentPackages(ctx, "", func(pkg issuePackage) {
		key := dailyIssueKey(pkg.IssueURL)
		if _, ok := coverage[key]; ok {
			coverage[key] = append(coverage[key], agentPackageCoverage{pkg.ID, len(pkg.Cases), len(pkg.Sessions), pkg.UpdatedAt})
		}
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if packageErr != nil {
		out["packageLibraryError"] = "Local issue package coverage could not be read."
	}
	needsCheck, readyToVerify := 0, 0
	var labeledForTesting []int
	rows := make([]agentRow, 0, len(work.Items))
	for i, issue := range work.Items {
		key := dailyIssueKey(urls[i])
		entry, scanned := entries[key]
		row := agentRow{"number": issue.Number, "title": issue.Title, "state": issue.State}
		if issue.UpdatedAt != "" {
			row["issueUpdatedAt"] = issue.UpdatedAt
		}
		if key == "" {
			row["nextActions"] = []agentRow{}
			row["detail"] = "This assignment has no usable GitHub issue identity."
			if !a.Live {
				row["nextActions"] = []agentRow{agentNextAction("triage_my_work", agentRow{"live": true}, "Refresh assignments to resolve the issue identity.")}
			}
			rows = append(rows, row)
			continue
		}
		row["issueUrl"] = urls[i]
		row["testPlan"] = agentTriagePlans(coverage[key], packageErr == nil)
		readiness, candidate := agentTriageReadiness(report, entry, scanned, issue)
		row["savedReadiness"] = readiness

		actions := []agentRow{}
		qaNone := prbuild.IssueQANone(issue)
		if issue.State != "closed" && !qaNone {
			tool, reason := "issue_readiness", "Check current linked fixes, workflow status and build evidence."
			if label := prbuild.QATestingLabel(issue); label != "" {
				row["testingLabel"] = label
				labeledForTesting = append(labeledForTesting, issue.Number)
				reason = "The issue is labeled for testing. Check its current project status and verify a build contains the fix."
			}
			if candidate {
				tool, reason = "find_environment_for_fix", "The saved scan found a QA-ready build. Verify current evidence and find a matching environment."
				readyToVerify++
			} else {
				needsCheck++
			}
			actions = append(actions, agentNextAction(tool, agentRow{"issueUrl": urls[i]}, reason))
		} else if qaNone {
			row["qaNotRequired"] = true
		}
		if packageErr == nil && len(coverage[key]) != 0 {
			args := agentRow{"issueUrl": urls[i]}
			if len(coverage[key]) == 1 {
				args = agentRow{"packageId": coverage[key][0].PackageID}
			}
			actions = append(actions, agentNextAction("list_packages", args, "Inspect saved test cases and session history."))
		}
		row["nextActions"] = actions
		rows = append(rows, row)
	}
	out["items"] = rows
	summary := agentRow{"assignments": len(rows), "savedCandidatesToVerify": readyToVerify, "needReadinessCheck": needsCheck}
	if len(labeledForTesting) > 0 {
		summary["issuesLabeledForTesting"] = labeledForTesting
	}
	out["pageSummary"] = summary
	return out, nil
}

func agentTriageReadiness(r *dailyReadinessReport, entry dailyReadinessEntry, found bool, issue issueRadarIssue) (agentRow, bool) {
	switch {
	case !found:
		return agentRow{"available": false}, false
	case entry.Error != "":
		return agentRow{"available": false, "status": "failed"}, false
	case entry.Verdict == "pending" || entry.Verdict == "":
		return agentRow{"available": false, "status": "unchecked"}, false
	}
	timing := agentScanTiming(r, issue.UpdatedAt)
	readiness := agentRow{
		"available": true, "verdict": entry.Verdict, "complete": entry.Complete,
		"qaState": entry.QAState, "qaComplete": entry.QAComplete,
		"workflow": entry.Workflow.State, "greenLight": entry.Workflow.GreenLight,
		"issueTiming": timing, "closedWhenScanned": entry.Closed, "qaNotRequiredWhenScanned": entry.QANone,
	}
	verifiedAtScan := entry.Complete && entry.Verdict == "ready" && entry.Workflow.GreenLight && !entry.Closed && !entry.QANone
	return readiness, verifiedAtScan && issue.State == "open" && timing == "updated_before_scan"
}

type agentPackageCoverage struct {
	PackageID string    `json:"packageId"`
	Cases     int       `json:"cases"`
	Sessions  int       `json:"sessions"`
	UpdatedAt time.Time `json:"updatedAt,omitzero"`
}

func agentTriagePlans(packages []agentPackageCoverage, available bool) agentRow {
	if !available {
		return agentRow{"available": false}
	}
	sort.SliceStable(packages, func(i, j int) bool { return packages[i].UpdatedAt.After(packages[j].UpdatedAt) })
	withCases := 0
	for _, pkg := range packages {
		if pkg.Cases > 0 {
			withCases++
		}
	}
	shown := append([]agentPackageCoverage{}, packages[:min(3, len(packages))]...)
	return agentRow{"available": true, "packageCount": len(packages), "packagesWithCases": withCases, "packages": shown}
}

func agentScanTiming(r *dailyReadinessReport, issueUpdatedAt string) string {
	updated, err := time.Parse(time.RFC3339, issueUpdatedAt)
	switch {
	case err != nil || r.StartedAt.IsZero():
		return "unknown"
	case r.FinishedAt != nil && updated.After(*r.FinishedAt):
		return "updated_after_scan"
	case !updated.Before(r.StartedAt):
		return "updated_since_scan_started"
	default:
		return "updated_before_scan"
	}
}
