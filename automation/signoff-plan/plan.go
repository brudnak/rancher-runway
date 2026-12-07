package main

import (
	"context"
	"fmt"
	"strings"
	"time"
)

const (
	currentCoveragePolicy          = "alpha-webhook-signoff-v2"
	laneWebhookFreshInstall        = "webhook-fresh-install"
	laneWebhookUpgrade             = "webhook-upgrade"
	laneWebhookCandidateOnPrevious = "webhook-candidate-on-previous"
	laneFrameworkRegression        = "framework-regression"
)

type plan struct {
	ResolvedTargetVersion string        `json:"resolved_target_version,omitempty"`
	TargetVersion         string        `json:"target_version"`
	ReleaseLine           string        `json:"release_line"`
	PreviousVersion       string        `json:"previous_version"`
	RancherDistro         string        `json:"rancher_distro"`
	RancherImageRegistry  string        `json:"rancher_image_registry,omitempty"`
	RancherImage          string        `json:"rancher_image,omitempty"`
	RancherAgentImage     string        `json:"rancher_agent_image,omitempty"`
	RancherImageDigest    string        `json:"rancher_image_digest,omitempty"`
	RancherAgentDigest    string        `json:"rancher_agent_image_digest,omitempty"`
	RancherImageSource    string        `json:"rancher_image_source,omitempty"`
	RancherImageRevision  string        `json:"rancher_image_revision,omitempty"`
	RancherOSSRevision    string        `json:"rancher_image_oss_revision,omitempty"`
	TargetWebhookBuild    string        `json:"target_webhook_build"`
	TargetWebhookTag      string        `json:"target_webhook_tag"`
	PreviousWebhookBuild  string        `json:"previous_webhook_build"`
	PreviousWebhookTag    string        `json:"previous_webhook_tag"`
	WebhookChanged        bool          `json:"webhook_changed"`
	WebhookImage          string        `json:"webhook_image"`
	SigningPolicyInput    string        `json:"signing_policy_input"`
	SigningPolicy         string        `json:"signing_policy"`
	SigningRegistry       string        `json:"signing_registry"`
	RunID                 string        `json:"run_id,omitempty"`
	StateKeyRoot          string        `json:"state_key_root,omitempty"`
	Lanes                 []lane        `json:"lanes"`
	SkippedLanes          []skippedLane `json:"skipped_lanes,omitempty"`
	GeneratedAt           string        `json:"generated_at"`
}

type planSet struct {
	Mode            string   `json:"mode"`
	MaxAgeDays      int      `json:"max_age_days"`
	Plans           []plan   `json:"plans"`
	ResolutionNotes []string `json:"resolution_notes,omitempty"`
	GeneratedAt     string   `json:"generated_at"`
}

type lane struct {
	Name                   string `json:"name"`
	InstallRancher         string `json:"install_rancher"`
	InstallRancherDistro   string `json:"install_rancher_distro"`
	UpgradeToRancher       string `json:"upgrade_to_rancher,omitempty"`
	UpgradeToRancherDistro string `json:"upgrade_to_rancher_distro,omitempty"`
	ProvisionDownstream    bool   `json:"provision_downstream"`
	WebhookOverrideImage   string `json:"webhook_override_image,omitempty"`
	TerraformStateKey      string `json:"terraform_state_key,omitempty"`
	AWSPrefix              string `json:"aws_prefix,omitempty"`
	Description            string `json:"description"`
}

type skippedLane struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

func buildPlan(ctx context.Context, client githubClient, targetVersion, previousVersion, webhookImage, signingPolicyInput, runID, stateKeyRoot, awsBasePrefix string) (plan, error) {
	target, err := parseTargetVersion(targetVersion)
	if err != nil {
		return plan{}, err
	}
	requestedTargetVersion := target.Raw
	targetVersion = target.Raw
	resolvedTarget := target
	targetInstallReference := targetVersion
	targetBuildReference := targetVersion
	rancherDistro := "auto"
	var targetImages rancherImagePair
	if target.Kind == "head" {
		resolved, resolvedImages, buildReference, err := client.resolveHeadTarget(ctx, target)
		if err != nil {
			return plan{}, err
		}
		resolvedTarget = resolved
		targetImages = resolvedImages
		targetInstallReference = targetImages.Server.Reference
		targetBuildReference = buildReference
		if resolvedTarget.PatchSpecified || isRancherPrimeSource(targetImages.Server.Source) {
			rancherDistro = "prime"
		}
	}

	if previousVersion == "" {
		resolved, err := client.resolvePreviousRelease(ctx, resolvedTarget)
		if err != nil {
			return plan{}, err
		}
		previousVersion = resolved
	}
	previousVersion = normalizeTag(previousVersion)
	if _, err := parseReleaseVersion(previousVersion); err != nil {
		return plan{}, fmt.Errorf("previous Rancher version must be a release tag like v2.14.0: %w", err)
	}

	targetBuild, err := client.webhookBuild(ctx, targetBuildReference)
	if err != nil {
		return plan{}, fmt.Errorf("target %s: %w", targetVersion, err)
	}
	previousBuild, err := client.webhookBuild(ctx, previousVersion)
	if err != nil {
		return plan{}, fmt.Errorf("previous %s: %w", previousVersion, err)
	}

	targetWebhookTag, err := webhookTagFromBuild(targetBuild)
	if err != nil {
		return plan{}, fmt.Errorf("target webhook build %q: %w", targetBuild, err)
	}
	previousWebhookTag, err := webhookTagFromBuild(previousBuild)
	if err != nil {
		return plan{}, fmt.Errorf("previous webhook build %q: %w", previousBuild, err)
	}

	if strings.TrimSpace(webhookImage) == "" {
		resolvedImage, err := client.resolveWebhookImage(ctx, targetWebhookTag)
		if err != nil {
			return plan{}, err
		}
		webhookImage = resolvedImage
	}
	registry, _, _, err := parseImage(webhookImage)
	if err != nil {
		return plan{}, err
	}
	if err := client.validateWebhookImage(ctx, webhookImage, targetWebhookTag); err != nil {
		return plan{}, err
	}
	resolvedPolicy, err := resolveSigningPolicy(signingPolicyInput, registry)
	if err != nil {
		return plan{}, err
	}

	webhookChanged := targetWebhookTag != previousWebhookTag
	lanes := []lane{
		{
			Name:                 laneFrameworkRegression,
			InstallRancher:       targetInstallReference,
			InstallRancherDistro: rancherDistro,
			ProvisionDownstream:  false,
			Description:          fmt.Sprintf("Fresh install %s, run framework regression suites against the local cluster.", targetVersion),
		},
		{
			Name:                 laneWebhookFreshInstall,
			InstallRancher:       targetInstallReference,
			InstallRancherDistro: rancherDistro,
			ProvisionDownstream:  true,
			Description:          fmt.Sprintf("Fresh install %s, provision downstream Linode, run webhook suite.", targetVersion),
		},
		{
			Name:                   laneWebhookUpgrade,
			InstallRancher:         previousVersion,
			InstallRancherDistro:   "auto",
			UpgradeToRancher:       targetInstallReference,
			UpgradeToRancherDistro: rancherDistro,
			ProvisionDownstream:    true,
			Description:            fmt.Sprintf("Install %s, provision downstream Linode, upgrade to %s, run webhook suite.", previousVersion, targetVersion),
		},
	}

	var skipped []skippedLane
	if webhookChanged {
		lanes = append(lanes, lane{
			Name:                 laneWebhookCandidateOnPrevious,
			InstallRancher:       previousVersion,
			InstallRancherDistro: "auto",
			ProvisionDownstream:  true,
			WebhookOverrideImage: webhookImage,
			Description:          fmt.Sprintf("Install %s, provision downstream Linode, override local and downstream webhook to %s, run webhook suite.", previousVersion, webhookImage),
		})
	} else {
		skipped = append(skipped, skippedLane{
			Name:   laneWebhookCandidateOnPrevious,
			Reason: fmt.Sprintf("Target Rancher build reuses previous Rancher webhook tag %s; overriding the old Rancher to the same webhook adds no coverage.", targetWebhookTag),
		})
	}
	applyLaneRuntimeFields(lanes, targetVersion, fmt.Sprintf("v%d.%d", resolvedTarget.Major, resolvedTarget.Minor), runID, stateKeyRoot, awsBasePrefix)

	return plan{
		ResolvedTargetVersion: resolvedVersionIfDifferent(requestedTargetVersion, resolvedTarget.Raw),
		TargetVersion:         targetVersion,
		ReleaseLine:           fmt.Sprintf("v%d.%d", resolvedTarget.Major, resolvedTarget.Minor),
		PreviousVersion:       previousVersion,
		RancherDistro:         rancherDistro,
		RancherImageRegistry:  targetImages.Registry,
		RancherImage:          targetImages.Server.Reference,
		RancherAgentImage:     targetImages.Agent.Reference,
		RancherImageDigest:    targetImages.Server.Digest,
		RancherAgentDigest:    targetImages.Agent.Digest,
		RancherImageSource:    targetImages.Server.Source,
		RancherImageRevision:  targetImages.Server.Revision,
		RancherOSSRevision:    targetImages.Server.OSSRevision,
		TargetWebhookBuild:    targetBuild,
		TargetWebhookTag:      targetWebhookTag,
		PreviousWebhookBuild:  previousBuild,
		PreviousWebhookTag:    previousWebhookTag,
		WebhookChanged:        webhookChanged,
		WebhookImage:          webhookImage,
		SigningPolicyInput:    normalizePolicyInput(signingPolicyInput),
		SigningPolicy:         resolvedPolicy,
		SigningRegistry:       registry,
		RunID:                 strings.TrimSpace(runID),
		StateKeyRoot:          strings.Trim(strings.TrimSpace(stateKeyRoot), "/"),
		Lanes:                 lanes,
		SkippedLanes:          skipped,
		GeneratedAt:           time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func resolvedVersionIfDifferent(requested, resolved string) string {
	if requested == resolved {
		return ""
	}
	return resolved
}
