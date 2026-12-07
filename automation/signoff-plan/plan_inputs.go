package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

type signoffLedger struct {
	Entries map[string]map[string]ledgerEntry `json:"entries"`
}

type targetList struct {
	Targets []targetSpec `json:"targets"`
}

type targetSpec struct {
	RancherVersion         string `json:"rancher_version"`
	PreviousRancherVersion string `json:"previous_rancher_version,omitempty"`
	WebhookImage           string `json:"webhook_image,omitempty"`
	SigningPolicy          string `json:"signing_policy,omitempty"`
	Enabled                *bool  `json:"enabled,omitempty"`
}

type ledgerEntry struct {
	Status         string `json:"status"`
	CoveragePolicy string `json:"coverage_policy"`
	RunID          string `json:"run_id"`
	CompletedAt    string `json:"completed_at"`
}

func readLedger(path string) (signoffLedger, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return signoffLedger{}, nil
	}
	if err != nil {
		return signoffLedger{}, err
	}
	if strings.TrimSpace(string(data)) == "" {
		return signoffLedger{}, nil
	}
	var ledger signoffLedger
	if err := json.Unmarshal(data, &ledger); err != nil {
		return signoffLedger{}, err
	}
	return ledger, nil
}

func readTargetList(path string) (targetList, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return targetList{}, nil
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return targetList{}, nil
	}
	if err != nil {
		return targetList{}, err
	}
	if strings.TrimSpace(string(data)) == "" {
		return targetList{}, nil
	}
	var targets targetList
	if err := json.Unmarshal(data, &targets); err != nil {
		return targetList{}, err
	}
	return normalizeTargetList(targets), nil
}

func normalizeTargetList(targets targetList) targetList {
	normalized := targetList{Targets: make([]targetSpec, 0, len(targets.Targets))}
	seen := map[string]bool{}
	for _, target := range targets.Targets {
		if target.Enabled != nil && !*target.Enabled {
			continue
		}
		target.RancherVersion = normalizeTag(target.RancherVersion)
		target.PreviousRancherVersion = normalizeOptionalTag(target.PreviousRancherVersion)
		target.WebhookImage = strings.TrimSpace(target.WebhookImage)
		target.SigningPolicy = strings.TrimSpace(target.SigningPolicy)
		if target.RancherVersion == "" || seen[target.RancherVersion] {
			continue
		}
		seen[target.RancherVersion] = true
		normalized.Targets = append(normalized.Targets, target)
	}
	return normalized
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}

func applyLedgerSkips(p plan, ledger signoffLedger) plan {
	if ledger.Entries == nil {
		return p
	}
	byLane := ledger.Entries[p.TargetVersion]
	if len(byLane) == 0 {
		return p
	}
	remaining := make([]lane, 0, len(p.Lanes))
	for _, lane := range p.Lanes {
		entry, ok := byLane[lane.Name]
		if !ok || entry.Status != "success" || entry.CoveragePolicy != currentCoveragePolicy {
			remaining = append(remaining, lane)
			continue
		}
		reason := fmt.Sprintf("Already recorded successful sign-off for %s/%s", p.TargetVersion, lane.Name)
		var details []string
		if entry.RunID != "" {
			details = append(details, "run "+entry.RunID)
		}
		if entry.CompletedAt != "" {
			details = append(details, "completed "+entry.CompletedAt)
		}
		if len(details) > 0 {
			reason += " (" + strings.Join(details, ", ") + ")"
		}
		p.SkippedLanes = append(p.SkippedLanes, skippedLane{Name: lane.Name, Reason: reason})
	}
	p.Lanes = remaining
	return p
}
