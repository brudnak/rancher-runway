package test

// Match results to the plan captured for this session. The working plan may
// have been renamed, reordered, or replaced since the session began.
func agentSessionOutcomes(pkg issuePackage, session issuePackageSession, offset int) agentRow {
	outcomes := make(map[string]string, len(session.Results))
	for _, r := range session.Results {
		outcomes[r.CaseID] = r.Outcome
	}
	counts := map[string]int{}
	cases := make([]agentRow, 0, len(session.Cases))
	for _, c := range session.Cases {
		outcome := outcomes[c.ID]
		if outcome == "" {
			outcome = "unrecorded"
		}
		counts[outcome]++
		cases = append(cases, agentRow{"caseId": c.ID, "title": c.Title, "outcome": outcome})
	}
	page := agentPage(cases, offset)
	page["packageId"] = pkg.ID
	page["issueUrl"] = pkg.IssueURL
	page["sessionId"] = session.ID
	page["name"] = session.Name
	page["status"] = session.Status
	page["purpose"] = session.Purpose
	page["finding"] = session.Finding
	page["fixCommit"] = session.FixCommit
	page["outcomeCounts"] = counts
	if !session.StartedAt.IsZero() {
		page["startedAt"] = session.StartedAt
	}
	if !session.FinishedAt.IsZero() {
		page["finishedAt"] = session.FinishedAt
	}
	return page
}
