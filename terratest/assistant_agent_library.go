package test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/brudnak/ha-rancher-rke2/internal/cachelab"
	"github.com/brudnak/ha-rancher-rke2/internal/imagelookup"
)

// Read retained files in place, including workspaces from before the durable
// library migration. A second process reading a live library must not run its
// startup recovery (Test Lab and daily scans mark orphaned jobs interrupted).
func agentDataPath(name string) string {
	path := filepath.Join(durableDataDir(), name)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return filepath.Join(automationOutputDir(), "control-panel", name)
	}
	return path
}
func agentReadLibrary(path string, maxBytes int64, target any) (bool, error) {
	raw, err := issuePackageReadBounded(path, maxBytes)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal(raw, target)
}
func readAgentDailyReport() (*dailyReadinessReport, error) {
	var state dailyReadinessState
	found, err := agentReadLibrary(filepath.Join(agentDataPath("issue-packages"), ".daily-readiness.json"), 8<<20, &state)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, nil
	}
	if state.Version != 1 {
		return nil, errors.New("unsupported daily readiness library")
	}
	return state.Report, nil
}
func (r *dailyReadinessReport) agentScope() any {
	if r.TrackerID != "" {
		return agentRow{"trackerId": r.TrackerID, "name": r.Milestone}
	}
	return r.Config
}

func agentDailyReadiness(offset int) (any, error) {
	r, err := readAgentDailyReport()
	if err != nil {
		return nil, err
	}
	if r == nil {
		return agentRow{"available": false}, nil
	}
	rows := []agentRow{}
	for _, i := range r.Entries {
		rows = append(rows, agentRow{"issueUrl": i.IssueURL, "title": i.Title, "packageId": i.PackageID, "needsPlan": i.NeedsPlan, "verdict": i.Verdict, "complete": i.Complete, "qaState": i.QAState, "detail": i.Detail})
	}
	out := agentPage(rows, offset)
	out["available"] = true
	out["scanId"] = r.ID
	out["status"] = r.Status
	out["scope"] = r.agentScope()
	out["startedAt"] = r.StartedAt
	out["finishedAt"] = r.FinishedAt
	out["ready"] = r.Ready
	out["needsPlan"] = r.NeedsPlan
	out["checked"] = r.Checked
	return out, nil
}
func agentCacheSnapshots(offset int) (any, error) {
	var lib cachelab.Library
	found, err := agentReadLibrary(filepath.Join(agentDataPath("cache-lab"), "library.json"), 16<<20, &lib)
	if err != nil {
		return nil, err
	}
	if found && lib.Version != 1 {
		return nil, errors.New("unsupported Cache Lab library")
	}
	rows := []agentRow{}
	for _, s := range lib.Snapshots {
		rows = append(rows, agentRow{"id": s.ID, "workspace": s.Workspace, "name": s.Name, "createdAt": s.CreatedAt, "tables": s.Tables, "bytes": s.Bytes, "sha256": s.SHA256})
	}
	return agentPage(rows, offset), nil
}
func agentInspectImage(ctx context.Context, a agentArgs) (any, error) {
	platform := a.Platform
	if platform == "" {
		platform = "linux/amd64"
	}
	r, err := imagelookup.New().Inspect(ctx, imagelookup.InspectRequest{Reference: a.Reference, Platform: platform})
	if err != nil {
		return nil, err
	}
	return agentRow{"reference": r.Reference, "digest": r.Digest, "platform": r.Platform, "platforms": r.Platforms, "head": r.PrimeHead, "warnings": r.Warnings}, nil
}
