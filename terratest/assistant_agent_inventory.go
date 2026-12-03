package test

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/brudnak/ha-rancher-rke2/internal/linodeinventory"
	"github.com/brudnak/ha-rancher-rke2/terratest/settings"
	"github.com/spf13/viper"
)

func (p *localControlPanel) agentInventory(ctx context.Context, name string, a agentArgs) (any, error) {
	rows := []agentRow{}
	switch name {
	case "aws_inventory":
		state := p.discoverAWSInventoryContext(ctx, p.readRunRecords(false))
		for _, i := range state.Items {
			rows = append(rows, agentRow{"id": i.ID, "name": i.Name, "type": i.Type, "region": i.Region, "status": i.Status, "runId": i.RunID, "cleanupCandidate": i.CleanupEligible})
		}
		out := agentPage(rows, a.Offset)
		out["updatedAt"] = state.UpdatedAt
		out["region"] = state.Region
		out["owner"] = state.Owner
		if state.Error != "" {
			out["warning"] = state.Error
		}
		return out, nil
	case "linode_inventory":
		deadline, cancel := context.WithTimeout(ctx, 90*time.Second)
		defer cancel()
		state, err := (linodeinventory.Client{}).List(deadline, linodeAccessToken())
		if err != nil {
			return nil, err
		}
		for _, i := range state.Items {
			rows = append(rows, agentRow{"id": i.ID, "name": i.Label, "type": i.Type, "region": i.Region, "status": i.Status})
		}
		out := agentPage(rows, a.Offset)
		out["collectedAt"] = state.CollectedAt
		out["warnings"] = state.Warnings
		return out, nil
	case "helm_charts":
		if a.Distribution == "" {
			a.Distribution = "community"
		}
		if a.Channel == "" {
			a.Channel = "ga"
		}
		repo := helmLabRepositories[a.Distribution+"/"+a.Channel]
		if repo == "" {
			return nil, errors.New("unsupported Helm distribution or channel")
		}
		deadline, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		catalog, err := p.helmCatalog.load(deadline, repo, a.Channel, "", false)
		if err != nil {
			return nil, err
		}
		for _, v := range catalog.Versions {
			if strings.Contains(v.Version, a.Query) {
				rows = append(rows, agentRow{"version": v.Version, "appVersion": v.AppVersion, "kubeVersion": v.KubeVersion, "created": v.Created, "digest": v.Digest})
			}
		}
		out := agentPage(rows, a.Offset)
		out["repository"] = repo
		out["fetchedAt"] = catalog.FetchedAt
		return out, nil
	case "workspace_settings":
		return agentRow{"deploymentType": deploymentType(), "awsRegion": viper.GetString("tf_vars.aws_region"), "serverCount": settings.CurrentRKE2ServerCount(), "preferredRegistries": viper.GetStringSlice("rancher.preferred_image_registries"), "distro": viper.GetString("rancher.distro")}, nil
	case "issue_radar":
		if a.Repo == "" {
			a.Repo = "rancher/rancher"
		}
		c, err := normalizeIssueRadarConfig(issueRadarConfig{Repo: a.Repo, Label: a.Label, Milestone: a.MilestoneTitle, Users: strings.Split(a.User, ",")})
		if err != nil {
			return nil, err
		}
		issues, err := p.issueRadarBackend().issues(ctx, c, "", 0)
		if err != nil {
			return nil, err
		}
		for i := range issues {
			issues[i].Body = ""
		}
		out := agentPage(issues, a.Offset)
		out["config"] = c
		out["checkedAt"] = time.Now().UTC()
		return out, nil
	}
	return nil, errors.New("unknown inventory tool")
}
