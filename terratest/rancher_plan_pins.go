package test

import (
	"fmt"
	"strings"

	"github.com/brudnak/ha-rancher-rke2/internal/imagelookup"
)

// Compare the rendered deployment against each requested manifest before allocating infrastructure.
// A staging chart can supply the agent's registry separately from its relative image name.
func verifyRenderedRancherPins(server systemChartContainer, plan *RancherResolvedPlan) error {
	lookup := imagelookup.New()
	check := func(role, wanted, rendered string) error {
		if !strings.Contains(wanted, "@") {
			return nil
		}
		expected, err := lookup.ParseReference(wanted, true)
		if err != nil {
			return err
		}
		actual, err := lookup.ParseReference(rendered, true)
		if err != nil || actual.Digest == "" || actual.Canonical != expected.Canonical {
			return fmt.Errorf("rendered Rancher %s image %q does not match the selected image %s", role, rendered, wanted)
		}
		return nil
	}
	if err := check("server", plan.RancherImage+":"+plan.RancherImageTag, server.Image); err != nil {
		return err
	}
	agent := server.envValue("CATTLE_AGENT_IMAGE")
	registry := strings.TrimSuffix(server.envValue("CATTLE_SYSTEM_DEFAULT_REGISTRY"), "/")
	if _, _, qualified := splitRegistryRepository(agent); agent != "" && !qualified && registry != "" {
		agent = registry + "/" + agent
	}
	return check("agent", plan.AgentImage, agent)
}
