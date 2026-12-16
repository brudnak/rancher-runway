package test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/brudnak/ha-rancher-rke2/internal/imagelookup"
)

func TestRancherIssueBuildPinsSurviveSetupAndHelm(t *testing.T) {
	serverDigest := "sha256:" + strings.Repeat("a", 64)
	agentDigest := "sha256:" + strings.Repeat("b", 64)
	repo := "stgregistry.suse.com/rancher/rancher-server"
	serverRef := repo + ":v2.16-head@" + serverDigest
	agentRef := "stgregistry.suse.com/rancher/rancher-agent:v2.16-head@" + agentDigest
	versions, err := normalizePreflightVersions([]string{serverRef})
	if err != nil || versions[0] != serverRef {
		t.Fatalf("server input: %v %v", versions, err)
	}
	agents, err := normalizePreflightAgentImages([]string{agentRef}, 1)
	if err != nil || agents[0] != agentRef {
		t.Fatalf("agent input: %v %v", agents, err)
	}
	server, custom, err := parseCustomRancherImageRequest(versions[0])
	if err != nil || !custom || server.agentImage != "" || server.serverRepository+":"+server.tag != serverRef {
		t.Fatalf("server parsed as %+v: %v", server, err)
	}
	build, line, err := classifyRancherVersionOrImage(serverRef)
	if err != nil || build != "head" || line != "2.16" {
		t.Fatalf("chart selection: %q %q %v", build, line, err)
	}
	agent, err := normalizeCustomAgentImage(agents[0])
	if err != nil || agent != agentRef {
		t.Fatalf("normalized agent %q: %v", agent, err)
	}

	plan := &RancherResolvedPlan{RancherImage: repo, RancherImageTag: server.tag, AgentImage: agent}
	for _, modern := range []bool{false, true} {
		helm := buildAutoHelmCommand(rancherHelmOperationInstall, "rancher-prime", "2.16.0", "fixture", repo, server.tag, agent, modern)
		if !strings.Contains(helm, server.tag) || !strings.Contains(helm, "rancher/rancher-agent:v2.16-head@"+agentDigest) {
			t.Fatalf("missing pin in Helm command")
		}
		c := systemChartContainer{Image: serverRef, Env: []systemChartEnvVar{{Name: "CATTLE_AGENT_IMAGE", Value: strings.TrimPrefix(agent, "stgregistry.suse.com/")}, {Name: "CATTLE_SYSTEM_DEFAULT_REGISTRY", Value: "stgregistry.suse.com"}}}
		if err := verifyRenderedRancherPins(c, plan); err != nil {
			t.Fatal(err)
		}
		c.Env[0].Value = strings.Split(c.Env[0].Value, "@")[0]
		if err := verifyRenderedRancherPins(c, plan); err == nil {
			t.Fatal("chart dropped agent digest")
		}
		c.Image = repo + ":v2.16-head"
		c.Env[0].Value = agent
		if err := verifyRenderedRancherPins(c, plan); err == nil {
			t.Fatal("chart dropped server digest")
		}
	}
	original := inspectPreferredRancherImage
	t.Cleanup(func() { inspectPreferredRancherImage = original })
	wrong := false
	inspectPreferredRancherImage = func(_ context.Context, ref string) (imagelookup.Provenance, bool, error) {
		digest := serverDigest
		switch ref {
		case serverRef:
		case agentRef:
			if !wrong {
				digest = agentDigest
			}
		default:
			t.Fatalf("inspected a mutable or different reference %q", ref)
		}
		return imagelookup.Provenance{Digest: digest}, true, nil
	}
	if _, err := inspectExplicitRancherImagePair(repo, server.tag, agent); err != nil {
		t.Fatal(err)
	}
	wrong = true
	if _, err := inspectExplicitRancherImagePair(repo, server.tag, agent); err == nil {
		t.Fatal("digest mismatch accepted")
	}
	if _, _, _, err := rancherUpgradeImageSettings(helmLabChart{Values: map[string]any{"rancherImage": ""}}, "2.16.0", serverRef); err == nil {
		t.Fatal("an upgrade must not derive an agent using the server's manifest digest")
	}

	for _, bad := range []string{repo + ":v2.16-head@sha256:7", repo + "@" + serverDigest, agentRef, serverRef + "@" + agentDigest} {
		if _, _, err := parseCustomRancherImageRequest(bad); err == nil {
			t.Fatalf("accepted invalid server pin %s", bad)
		}
	}
}

func TestRancherIssueBuildPreflightChecksActualHelmRender(t *testing.T) {
	if _, err := exec.LookPath("helm"); err != nil {
		t.Skip("Helm is unavailable")
	}
	chart := t.TempDir()
	if err := os.Mkdir(filepath.Join(chart, "templates"), 0755); err != nil {
		t.Fatal(err)
	}
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(chart, path), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("Chart.yaml", "apiVersion: v2\nname: rancher\nversion: 2.16.0\n")
	write("values.yaml", "image: {}\nextraEnv: []\n")
	template := `apiVersion: apps/v1
kind: Deployment
metadata:
  name: rancher
spec:
  template:
    spec:
      containers:
      - name: rancher
        image: "{{ .Values.image.registry }}/{{ .Values.image.repository }}:{{ .Values.image.tag }}"
        env:
{{ toYaml .Values.extraEnv | indent 8 }}
`
	write("templates/deployment.yaml", template)
	plan := &RancherResolvedPlan{RancherImage: "docker.io/rancher/rancher", RancherImageTag: "v2.16-head@sha256:" + strings.Repeat("a", 64), AgentImage: "docker.io/rancher/rancher-agent:v2.16-head@sha256:" + strings.Repeat("b", 64)}
	command := buildAutoHelmCommand(rancherHelmOperationInstall, "rancher-latest", "2.16.0", "fixture", plan.RancherImage, plan.RancherImageTag, plan.AgentImage, true)
	command = strings.Replace(command, "rancher-latest/rancher", chart, 1)
	if _, err := checkPlannedRancherAssets(t.Context(), command, "1.32.0", nil, nil, plan, rancherHelmOperationInstall); err != nil {
		t.Fatal(err)
	}
	write("templates/deployment.yaml", strings.Replace(template, "{{ .Values.image.tag }}", "v2.16-head", 1))
	if _, err := checkPlannedRancherAssets(t.Context(), command, "1.32.0", nil, nil, plan, rancherHelmOperationInstall); err == nil {
		t.Fatal("rendered chart silently discarded its server pin")
	}
}
