package main

import (
	"strings"
)

func applyLaneRuntimeFields(lanes []lane, targetVersion, releaseLine, runID, stateKeyRoot, awsBasePrefix string) {
	runID = strings.TrimSpace(runID)
	stateKeyRoot = strings.Trim(strings.TrimSpace(stateKeyRoot), "/")
	for i := range lanes {
		lanes[i].AWSPrefix = buildLaneAWSPrefix(runID, lanes[i].Name, awsBasePrefix)
		if runID != "" && stateKeyRoot != "" {
			lanes[i].TerraformStateKey = buildTerraformStateKey(stateKeyRoot, releaseLine, targetVersion, runID, lanes[i].Name)
		}
	}
}

func buildTerraformStateKey(root, releaseLine, targetVersion, runID, laneName string) string {
	parts := []string{
		strings.Trim(root, "/"),
		sanitizeStateKeyPart(releaseLine),
		sanitizeStateKeyPart(targetVersion),
		sanitizeStateKeyPart(runID),
		sanitizeStateKeyPart(laneName),
		"terraform.tfstate",
	}
	return strings.Join(parts, "/")
}

func buildLaneAWSPrefix(runID, laneName, basePrefix string) string {
	laneCode := map[string]string{
		laneFrameworkRegression:        "fr",
		laneWebhookFreshInstall:        "wf",
		laneWebhookUpgrade:             "wu",
		laneWebhookCandidateOnPrevious: "wp",
	}[laneName]
	if laneCode == "" {
		laneCode = "ln"
	}
	basePrefix = sanitizeAWSNamePart(basePrefix)
	runID = compactRunID(runID)
	if runID == "" {
		if basePrefix != "" {
			return "local-" + basePrefix + "-" + laneCode
		}
		return "local-" + laneCode
	}
	if basePrefix != "" {
		return "gha-" + basePrefix + "-" + runID + "-" + laneCode
	}
	return "gha-" + runID + "-" + laneCode
}

func compactRunID(runID string) string {
	runID = sanitizeAWSNamePart(runID)
	if len(runID) <= 8 {
		return runID
	}
	return runID[len(runID)-8:]
}

func sanitizeStateKeyPart(value string) string {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, "/")
	value = strings.ReplaceAll(value, " ", "-")
	if value == "" {
		return "unknown"
	}
	return value
}

func sanitizeAWSNamePart(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		}
	}
	return strings.Trim(b.String(), "-")
}
