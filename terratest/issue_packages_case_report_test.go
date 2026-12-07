package test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/brudnak/ha-rancher-rke2/internal/cachelab"
)

func TestIssuePackageCaseReportUsesOnlyTheSelectedFrozenCase(t *testing.T) {
	p, s, pkg := issuePackageTransferFixture(t)
	session := &pkg.Sessions[0]
	session.Status = "completed"
	session.FinishedAt = session.StartedAt.Add(time.Minute)
	session.Conclusion = "whole-session conclusion"
	session.Results[0].Outcome = "failed"
	session.Results[0].Notes = "Selected observation"
	c := session.Cases[0]
	pkg.Cases[0].Title = "later plan title"
	session.Evidence[0].CaseID = c.ID
	session.Evidence[0].StepID = c.Steps[0].ID
	sibling := issuePackageCase{ID: cachelab.ID(), Title: "Sibling case", Automation: "manual"}
	session.Cases = append(session.Cases, sibling)
	session.Results = append(session.Results, issuePackageResult{CaseID: sibling.ID, Outcome: "passed", Notes: "sibling observation"})
	for _, group := range []struct{ name, caseID string }{{"Session evidence", ""}, {"Sibling evidence", sibling.ID}} {
		session.Evidence = append(session.Evidence, issuePackageEvidence{
			ID: cachelab.ID(), Kind: "note", Name: group.name, CaseID: group.caseID, Metadata: json.RawMessage("{}"),
			CapturedAt: session.StartedAt, AttachedAt: session.StartedAt, Description: group.name,
		})
	}
	other := cloneIssuePackage(pkg).Sessions[0]
	other.ID = cachelab.ID()
	other.Evidence = nil
	other.Results[0].Notes = "other session, same case ID"
	pkg.Sessions = append(pkg.Sessions, other)
	if err := s.saveLocked(pkg); err != nil {
		t.Fatal(err)
	}
	req := issuePackageRequest{Action: "case-report", ID: pkg.ID, SessionID: session.ID, CaseID: c.ID, IncludeNotes: true}
	value, err := p.handleIssuePackageTransfer(context.Background(), s, req)
	if err != nil {
		t.Fatal(err)
	}
	report := value.(map[string]any)["markdown"].(string)
	for _, want := range []string{c.Title + " — failed", c.Expected, c.Steps[0].Instruction, "*Marked ", "Selected observation", session.Environment.RancherVersion, session.Evidence[0].Name, "step 1", "Recorded result events: 1 passed"} {
		if !strings.Contains(report, want) {
			t.Errorf("missing %q in %s", want, report)
		}
	}
	for _, hidden := range []string{pkg.Notes, pkg.Cases[0].Title, session.Conclusion, sibling.Title, "sibling observation", "Sibling evidence", "Session evidence", other.Results[0].Notes, session.Environment.URL, session.Evidence[0].Artifact.Name} {
		if strings.Contains(report, hidden) {
			t.Errorf("case report included %q", hidden)
		}
	}
}

func TestIssuePackageCaseReportRequiresCompletedCase(t *testing.T) {
	_, _, pkg := issuePackageTransferFixture(t)
	s := &pkg.Sessions[0]
	caseID := s.Cases[0].ID
	if _, err := issuePackageCaseMarkdown(pkg, s.ID, caseID); err == nil {
		t.Fatal("copied an active session")
	}
	s.Status, s.FinishedAt = "completed", s.StartedAt
	if _, err := issuePackageCaseMarkdown(pkg, s.ID, caseID); err == nil {
		t.Fatal("copied an unrun case")
	}
	s.Results[0].Outcome = "blocked"
	for _, scope := range [][2]string{{"", caseID}, {s.ID, ""}, {s.ID, cachelab.ID()}} {
		if _, err := issuePackageCaseMarkdown(pkg, scope[0], scope[1]); err == nil {
			t.Fatalf("invalid selection %q returned a report", scope)
		}
	}
	report, err := issuePackageCaseMarkdown(pkg, s.ID, caseID)
	if err != nil || !strings.Contains(report, "No evidence attached to this case.") {
		t.Fatalf("case with session-only evidence: %v, %s", err, report)
	}
}
