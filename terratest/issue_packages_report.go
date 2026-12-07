package test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

func issuePackageMarkdownText(s string) string {
	escape := strings.NewReplacer("\\", "\\\\", "<", "&lt;", ">", "&gt;", "&", "&amp;", "`", "\\`", "*", "\\*", "_", "\\_", "[", "\\[", "]", "\\]", "#", "\\#", "|", "\\|", "!", "\\!")
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n"), "\n")
	for i, line := range lines {
		lines[i] = escape.Replace(line)
	}
	return strings.Join(lines, "  \n")
}
func issuePackageReportValue(s string) string {
	if strings.TrimSpace(s) == "" {
		return "Unknown"
	}
	return issuePackageMarkdownText(s)
}
func issuePackageReportTime(t time.Time) string {
	if t.IsZero() {
		return "Not recorded"
	}
	return t.UTC().Format("Jan 2, 2006 · 15:04 UTC")
}
func issuePackageMarkdown(pkg issuePackage, sessionID string, includeNotes bool) (string, error) {
	if err := validateIssuePackage(pkg); err != nil {
		return "", err
	}
	var out strings.Builder
	fmt.Fprintf(&out, "# %s\n\n**Runway Issue Package** · %s\n\n", issuePackageMarkdownText(pkg.Title), issuePackageMarkdownText(pkg.Status))
	if pkg.IssueURL != "" {
		fmt.Fprintf(&out, "**Issue:** %s\n\n", issuePackageMarkdownText(pkg.IssueURL))
	}
	if pkg.IssueTitle != "" {
		fmt.Fprintf(&out, "**Issue title:** %s\n\n", issuePackageMarkdownText(pkg.IssueTitle))
	}
	if pkg.FixURL != "" {
		fmt.Fprintf(&out, "**Fix:** %s\n\n", issuePackageMarkdownText(pkg.FixURL))
	}
	if pkg.FixTitle != "" {
		fmt.Fprintf(&out, "**Fix title:** %s\n\n", issuePackageMarkdownText(pkg.FixTitle))
	}
	if pkg.Summary != "" {
		fmt.Fprintf(&out, "%s\n\n", issuePackageMarkdownText(pkg.Summary))
	}
	fmt.Fprintf(&out, "| Package | Updated | Planned cases | Recorded sessions |\n| --- | --- | ---: | ---: |\n| `%s` | %s | %d | %d |\n\n", pkg.ID, issuePackageReportTime(pkg.UpdatedAt), len(pkg.Cases), len(pkg.Sessions))
	out.WriteString("> Outcomes are recorded per case. Manual step timestamps are markers, not proof that logs were collected or that all behavior was covered.\n\n")
	sessions := pkg.Sessions
	if sessionID != "" {
		sessions = nil
		for _, session := range pkg.Sessions {
			if session.ID == sessionID {
				sessions = append(sessions, session)
			}
		}
		if len(sessions) == 0 {
			return "", errors.New("session not found")
		}
	}
	reportPackage := pkg
	reportPackage.Sessions = sessions
	issuePackageWriteJourneyReport(&out, reportPackage)
	if len(sessions) > 0 {
		out.WriteString("## Session comparison\n\n| Session | Purpose | Rancher / Kubernetes | Finding | Passed / failed / blocked / skipped / not run |\n| --- | --- | --- | --- | --- |\n")
		for _, session := range sessions {
			counts := map[string]int{}
			for _, result := range session.Results {
				counts[result.Outcome]++
			}
			fmt.Fprintf(&out, "| %s | %s | %s / %s | %s | %d / %d / %d / %d / %d |\n", issuePackageReportCell(session.Name), issuePackageReportCell(session.Purpose), issuePackageReportCell(session.Environment.RancherVersion), issuePackageReportCell(session.Environment.KubernetesVersion), issuePackageReportCell(session.Finding), counts["passed"], counts["failed"], counts["blocked"], counts["skipped"], counts["not-run"])
		}
		out.WriteString("\n")
	}
	if len(sessions) == 0 {
		out.WriteString("## Test plan\n\nNo execution sessions have been recorded.\n\n")
		for index, c := range pkg.Cases {
			issuePackageWriteReportCase(&out, index, c, issuePackageResult{Outcome: "not-run"}, false)
		}
	}
	for _, session := range sessions {
		fmt.Fprintf(&out, "## %s\n\n**%s** · %s · Finding: **%s**\n\nStarted %s · Finished %s\n\n", issuePackageMarkdownText(session.Name), issuePackageMarkdownText(session.Purpose), issuePackageMarkdownText(session.Status), issuePackageMarkdownText(session.Finding), issuePackageReportTime(session.StartedAt), issuePackageReportTime(session.FinishedAt))
		if session.FixURL != "" {
			fix := issuePackageMarkdownText(session.FixURL)
			if title := strings.TrimSpace(session.FixTitle); title != "" {
				fix = issuePackageMarkdownText(title) + " · " + fix
			}
			if session.FixCommit != "" {
				fix += " · commit " + session.FixCommit
			}
			fmt.Fprintf(&out, "**Fix under test:** %s (recorded when this session started)\n\n", fix)
		}
		issuePackageWriteBaselineReport(&out, session)
		env := session.Environment
		fmt.Fprintf(&out, "### Environment snapshot\n\n| Cluster | Rancher | Kubernetes | Source | Recorded |\n| --- | --- | --- | --- | --- |\n| %s | %s | %s | %s | %s |\n\n", issuePackageReportCell(env.ClusterName), issuePackageReportCell(env.RancherVersion), issuePackageReportCell(env.KubernetesVersion), issuePackageReportCell(env.Source), issuePackageReportTime(env.RecordedAt))
		if env.ClusterID != "" {
			fmt.Fprintf(&out, "Cluster identity: %s. Target URL is omitted.\n\n", issuePackageMarkdownText(env.ClusterID))
		}
		if env.Configuration != "" {
			fmt.Fprintf(&out, "**Configuration notes:** %s\n\n", issuePackageMarkdownText(env.Configuration))
		}
		if len(env.Details) > 0 {
			out.WriteString("| Detail | Value | Provenance | Observed |\n| --- | --- | --- | --- |\n")
			for _, detail := range env.Details {
				observed := "—"
				if detail.ObservedAt != nil {
					observed = issuePackageReportTime(*detail.ObservedAt)
				}
				fmt.Fprintf(&out, "| %s | %s | %s | %s |\n", issuePackageReportCell(detail.Label), issuePackageReportCell(detail.Value), issuePackageReportCell(detail.Source), observed)
			}
			out.WriteString("\n")
		}
		if command := sanitizeIssuePackageHelmCommand(env.HelmCommand); command != "" {
			fmt.Fprintf(&out, "**Recorded Helm install command** (credentials, hostnames, custom values, and local paths redacted; review placeholders before reuse):\n\n```sh\n%s\n```\n\n", command)
		}
		for _, warning := range env.Warnings {
			fmt.Fprintf(&out, "> %s\n\n", issuePackageMarkdownText(warning))
		}
		for _, image := range env.Images {
			fmt.Fprintf(&out, "- Image: %s\n", issuePackageMarkdownText(image))
		}
		if len(env.Images) > 0 {
			out.WriteString("\n")
		}
		counts := map[string]int{}
		results := map[string]issuePackageResult{}
		for _, result := range session.Results {
			counts[result.Outcome]++
			results[result.CaseID] = result
		}
		fmt.Fprintf(&out, "### Results\n\n| Passed | Failed | Blocked | Skipped | Not run |\n| ---: | ---: | ---: | ---: | ---: |\n| %d | %d | %d | %d | %d |\n\n", counts["passed"], counts["failed"], counts["blocked"], counts["skipped"], counts["not-run"])
		for index, c := range session.Cases {
			issuePackageWriteReportCase(&out, index, c, results[c.ID], true)
		}
		if session.Conclusion != "" {
			fmt.Fprintf(&out, "### Conclusion\n\n%s\n\n", issuePackageMarkdownText(session.Conclusion))
		}
		if len(session.Evidence) > 0 {
			out.WriteString("### Preserved evidence\n\n")
			for _, e := range session.Evidence {
				issuePackageWriteReportEvidence(&out, e, session.Cases)
			}
			out.WriteString("\n")
		}
	}
	if includeNotes && pkg.Notes != "" {
		fmt.Fprintf(&out, "## Included private notes\n\n%s\n\n", issuePackageMarkdownText(pkg.Notes))
	}
	out.WriteString("---\n\nPrepared from saved Runway records. Review author-written notes and evidence before sharing. Credentials, local file paths, target URLs, and artifact bytes are not added by the report generator.\n")
	return out.String(), nil
}
func issuePackageWriteReportCase(out *strings.Builder, index int, c issuePackageCase, result issuePackageResult, recorded bool) {
	outcome := result.Outcome
	if outcome == "" {
		outcome = "not-run"
	}
	fmt.Fprintf(out, "#### %d. %s — %s\n\n", index+1, issuePackageMarkdownText(c.Title), issuePackageMarkdownText(outcome))
	if c.Preconditions != "" {
		fmt.Fprintf(out, "**Preconditions:** %s\n\n", issuePackageMarkdownText(c.Preconditions))
	}
	if c.Expected != "" {
		fmt.Fprintf(out, "**Expected:** %s\n\n", issuePackageMarkdownText(c.Expected))
	}
	done := map[string]issuePackageStepResult{}
	for _, step := range result.Steps {
		done[step.StepID] = step
	}
	for n, step := range c.Steps {
		mark := done[step.ID]
		status := "Not marked"
		if mark.Done {
			status = "Marked " + issuePackageReportTime(mark.At)
		}
		fmt.Fprintf(out, "**Step %d:** %s\n\n", n+1, issuePackageMarkdownText(step.Instruction))
		if step.Expected != "" {
			fmt.Fprintf(out, "**Expected:** %s\n\n", issuePackageMarkdownText(step.Expected))
		}
		if recorded {
			fmt.Fprintf(out, "*%s*\n\n", status)
		}
	}
	if len(c.Steps) > 0 {
		out.WriteString("\n")
	}
	if result.Notes != "" {
		fmt.Fprintf(out, "**Observed:** %s\n\n", issuePackageMarkdownText(result.Notes))
	}
	fmt.Fprintf(out, "Automation: %s.\n\n", issuePackageMarkdownText(c.Automation))
	if a := c.AutomationSource; a != nil {
		fmt.Fprintf(out, "Pinned automation: %s · rancher/tests@%s · tags: %s · timeout: %d minutes per suite.\n\n", issuePackageMarkdownText(a.Name), a.SHA, issuePackageMarkdownText(a.Tags), a.Timeout)
	}
	if c.AutomationURL != "" {
		fmt.Fprintf(out, "Automation reference: %s\n\n", issuePackageMarkdownText(c.AutomationURL))
	}
	if len(c.Selection) > 0 {
		out.WriteString("Referenced Test Lab selections:\n\n")
		for _, selection := range c.Selection {
			fmt.Fprintf(out, "- %s\n", issuePackageMarkdownText(selection))
		}
		out.WriteString("\n")
	}
}

func issuePackageReportCell(s string) string {
	return issuePackageReportValue(strings.Join(strings.Fields(s), " "))
}

func issuePackageWriteReportEvidence(out *strings.Builder, e issuePackageEvidence, cases []issuePackageCase) {
	fmt.Fprintf(out, "- **%s** · %s · Captured %s\n", issuePackageMarkdownText(e.Name), issuePackageMarkdownText(e.Kind), issuePackageReportTime(e.CapturedAt))
	if e.Description != "" {
		fmt.Fprintf(out, "  %s\n", issuePackageMarkdownText(e.Description))
	}
	if e.CaseID != "" {
		label := e.CaseID
		for _, c := range cases {
			if c.ID == e.CaseID {
				label = c.Title
				for index, step := range c.Steps {
					if step.ID == e.StepID {
						label += fmt.Sprintf(" · step %d", index+1)
					}
				}
			}
		}
		fmt.Fprintf(out, "  Scope: %s.\n", issuePackageMarkdownText(label))
	}
	switch e.Kind {
	case "pod-logs":
		var metadata issuePackageLogMetadata
		if decodeIssuePackage(e.Metadata, &metadata) == nil {
			fmt.Fprintf(out, "  Pod: %s/%s · Container: %s · Component: %s.\n", issuePackageMarkdownText(metadata.Namespace), issuePackageMarkdownText(metadata.Pod), issuePackageMarkdownText(metadata.Container), issuePackageMarkdownText(metadata.Component))
			fmt.Fprintf(out, "  Collected %s to %s · Last %d seconds · Up to %d lines · Previous container: %t · Truncated: %t.\n", issuePackageReportTime(metadata.StartedAt), issuePackageReportTime(metadata.CompletedAt), metadata.SinceSeconds, metadata.TailLines, metadata.Previous, metadata.Truncated)
			fmt.Fprintf(out, "  Pod UID: %s · Current container image: %s · Current runtime image: %s · Restarts: %d.\n", issuePackageMarkdownText(metadata.PodUID), issuePackageReportValue(metadata.Image), issuePackageReportValue(metadata.ImageID), metadata.Restarts)
			if metadata.Previous {
				out.WriteString("  Logs are from the previous container instance; that instance's image is not verified.\n")
			}
			out.WriteString("  A bounded snapshot, not a continuous recording. Known credential patterns are redacted; review log contents before sharing.\n")
		}
	case "test-run":
		var metadata issuePackageTestRunMetadata
		if decodeIssuePackage(e.Metadata, &metadata) == nil {
			counts := map[string]int{}
			for _, result := range metadata.Results {
				counts[result.Status]++
			}
			fmt.Fprintf(out, "  Source status: %s. Recorded result events: %d passed, %d failed, %d skipped. These source events do not set manual case outcomes.\n", issuePackageReportValue(metadata.Status), counts["pass"]+counts["passed"], counts["fail"]+counts["failed"], counts["skip"]+counts["skipped"])
			if metadata.SHA != "" {
				fmt.Fprintf(out, "  Pinned source revision: %s.\n", issuePackageMarkdownText(metadata.SHA))
			}
		}
	case "cache-snapshot":
		var metadata issuePackageCacheMetadata
		if decodeIssuePackage(e.Metadata, &metadata) == nil {
			fmt.Fprintf(out, "  Snapshot: %d tables · %d bytes.\n", metadata.Tables, metadata.Bytes)
			if metadata.SHA256 != "" {
				fmt.Fprintf(out, "  SHA-256: %s.\n", issuePackageMarkdownText(metadata.SHA256))
			}
			if metadata.Image != "" {
				fmt.Fprintf(out, "  Source image: %s.\n", issuePackageMarkdownText(metadata.Image))
			}
		}
	}
	if e.Artifact != nil {
		if e.Artifact.Omitted {
			fmt.Fprintf(out, "  Metadata only: %s artifact (%d bytes) was omitted from this package copy.\n", issuePackageMarkdownText(e.Artifact.MediaType), e.Artifact.Bytes)
		} else {
			fmt.Fprintf(out, "  Artifact record: %s, %d bytes. Artifact bytes are separate from this report.\n", issuePackageMarkdownText(e.Artifact.MediaType), e.Artifact.Bytes)
		}
	}
}

func issuePackageCaseMarkdown(pkg issuePackage, sessionID, caseID string) (string, error) {
	if err := validateIssuePackage(pkg); err != nil {
		return "", err
	}
	sessionIndex := slices.IndexFunc(pkg.Sessions, func(s issuePackageSession) bool { return s.ID == sessionID })
	if sessionIndex < 0 {
		return "", errors.New("session not found")
	}
	session := pkg.Sessions[sessionIndex]
	if session.Status != "completed" || session.Purpose != "reproduction" {
		return "", errors.New("choose a completed reproduction session")
	}
	index := slices.IndexFunc(session.Cases, func(c issuePackageCase) bool { return c.ID == caseID })
	if index < 0 {
		return "", errors.New("case not found in this session")
	}
	resultIndex := slices.IndexFunc(session.Results, func(r issuePackageResult) bool { return r.CaseID == caseID })
	if resultIndex < 0 || session.Results[resultIndex].Outcome == "not-run" {
		return "", errors.New("this case has no recorded outcome")
	}
	c := session.Cases[index]
	var out strings.Builder
	fmt.Fprintf(&out, "### Reproduction case\n\nSession: %s · Finished %s\n\n", issuePackageMarkdownText(session.Name), issuePackageReportTime(session.FinishedAt))
	if pkg.IssueURL != "" {
		fmt.Fprintf(&out, "Currently linked issue: %s\n\n", issuePackageMarkdownText(pkg.IssueURL))
	}
	env := session.Environment
	fmt.Fprintf(&out, "Rancher: %s · Kubernetes: %s\n\n", issuePackageReportValue(env.RancherVersion), issuePackageReportValue(env.KubernetesVersion))
	for _, image := range env.Images {
		fmt.Fprintf(&out, "- Image: %s\n", issuePackageMarkdownText(image))
	}
	if len(env.Images) > 0 {
		out.WriteString("\n")
	}
	issuePackageWriteReportCase(&out, index, c, session.Results[resultIndex], true)
	out.WriteString("#### Case evidence\n\n")
	count := 0
	for _, e := range session.Evidence {
		if e.CaseID == c.ID {
			issuePackageWriteReportEvidence(&out, e, []issuePackageCase{c})
			count++
		}
	}
	if count == 0 {
		out.WriteString("No evidence attached to this case.\n")
	}
	return out.String(), nil
}
