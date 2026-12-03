package test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

func TestBuildAutoHelmCommandUsesExactDockerHubImagePair(t *testing.T) {
	command := buildAutoHelmCommand(
		rancherHelmOperationInstall,
		"rancher-latest",
		"2.16.1",
		"admin",
		"docker.io/bigkevmcd/rancher",
		"v2.16-da0ab2f1dc-head",
		"docker.io/bigkevmcd/rancher-agent:v2.16-da0ab2f1dc-head",
		true,
	)
	for _, want := range []string{
		"--set image.registry=docker.io",
		"--set image.repository=bigkevmcd/rancher",
		"--set image.tag=v2.16-da0ab2f1dc-head",
		"--set 'extraEnv[0].value=docker.io/bigkevmcd/rancher-agent:v2.16-da0ab2f1dc-head'",
	} {
		if !strings.Contains(command, want) {
			t.Fatalf("expected exact-image Helm command to contain %q, got:\n%s", want, command)
		}
	}
}

func TestChartImageFieldSupportCacheRunsHelmShowOnce(t *testing.T) {
	callLog := filepath.Join(t.TempDir(), "helm-calls")
	t.Setenv("HELM_CALL_LOG", callLog)
	installFakeHelm(t, `#!/bin/sh
printf '%s\n' call >> "$HELM_CALL_LOG"
printf '%s\n' 'image:' '  repository: rancher/rancher' '  tag: test'
`)

	cache := map[string]bool{}
	for attempt := 0; attempt < 2; attempt++ {
		supported, err := resolveChartImageFieldSupportWithCache(cache, "optimus-rancher-latest", "2.15.1-deadbeef-head")
		if err != nil {
			t.Fatalf("inspect chart values: %v", err)
		}
		if !supported {
			t.Fatal("expected current image fields to be detected")
		}
	}

	calls, err := os.ReadFile(callLog)
	if err != nil {
		t.Fatalf("read Helm call log: %v", err)
	}
	if got := len(strings.Fields(string(calls))); got != 1 {
		t.Fatalf("expected one helm show invocation, got %d", got)
	}
}

func TestManualHelmCommandParserAllowsQuotedSetString(t *testing.T) {
	command := `helm install rancher rancher-latest/rancher \
  --namespace cattle-system \
  --version 2.14.1 \
  --set-string 'bootstrapPassword=abc'\''def\,ghi' \
  --set tls=external`

	fields, err := parseHelmCommandFields(command)
	if err != nil {
		t.Fatalf("parseHelmCommandFields returned error: %v", err)
	}
	if len(fields) < 8 {
		t.Fatalf("expected parsed fields, got %#v", fields)
	}
	invocation, err := manualHelmInvocationFromFields(fields)
	if err != nil {
		t.Fatalf("manualHelmInvocationFromFields returned error: %v", err)
	}
	if invocation.releaseName != "rancher" || invocation.chartRef != "rancher-latest/rancher" {
		t.Fatalf("unexpected invocation: %#v", invocation)
	}
	if err := validateManualHelmCommandStructure(command); err != nil {
		t.Fatalf("expected manual command structure to validate, got %v", err)
	}
}

func TestManualHelmCommandParserRejectsShellControlOperators(t *testing.T) {
	command := `helm install rancher rancher-latest/rancher --set tls=external && rm -rf /`
	if err := validateManualHelmCommandStructure(command); err == nil {
		t.Fatal("expected shell control operator to be rejected")
	}
}

func TestHelmKubeVersionFromRKE2VersionStripsRKE2BuildMetadata(t *testing.T) {
	got := helmKubeVersionFromRKE2Version("v1.34.6+rke2r1")
	if got != "1.34.6" {
		t.Fatalf("expected Helm kube version 1.34.6, got %q", got)
	}
}

func TestHelmFlagValueReadsEqualsAndSeparateForms(t *testing.T) {
	if got := helmFlagValue([]string{"helm", "install", "rancher", "rancher-latest/rancher", "--version=2.14.0"}, "--version"); got != "2.14.0" {
		t.Fatalf("expected equals flag value, got %q", got)
	}
	if got := helmFlagValue([]string{"helm", "install", "rancher", "rancher-latest/rancher", "--version", "2.13.3"}, "--version"); got != "2.13.3" {
		t.Fatalf("expected separate flag value, got %q", got)
	}
}

func TestBuildAutoHelmCommandKeepsExactRCSStagingImages(t *testing.T) {
	command := buildAutoHelmCommand(
		rancherHelmOperationInstall,
		"rancher-latest",
		"2.16.0-rcs-0844.1",
		"admin",
		"stgregistry.suse.com/rancher/rancher",
		"v2.16.0-rcs-0844.1",
		"stgregistry.suse.com/rancher/rancher-agent:v2.16.0-rcs-0844.1",
		true,
	)
	for _, want := range []string{
		"--set image.registry=stgregistry.suse.com",
		"--set image.repository=rancher/rancher",
		"--set image.tag=v2.16.0-rcs-0844.1",
		"--set 'extraEnv[0].value=stgregistry.suse.com/rancher/rancher-agent:v2.16.0-rcs-0844.1'",
	} {
		if !strings.Contains(command, want) {
			t.Fatalf("expected exact RCS Helm command to contain %q, got:\n%s", want, command)
		}
	}
}

func TestBuildAutoHelmCommandsUsesImageFieldsForNewOptimusAlpha(t *testing.T) {
	commands := buildAutoHelmCommands(
		1,
		rancherHelmOperationInstall,
		"optimus-rancher-alpha",
		"2.14.1-alpha3",
		"admin",
		"stgregistry.suse.com/rancher/rancher",
		"v2.14.1-alpha3",
		"stgregistry.suse.com/rancher/rancher-agent:v2.14.1-alpha3",
		true,
	)

	command := commands[0]
	expectedSnippets := []string{
		"--server-side=false",
		"--set tls=external",
		"--set image.registry=stgregistry.suse.com",
		"--set image.repository=rancher/rancher",
		"--set image.tag=v2.14.1-alpha3",
		"--set 'extraEnv[0].name=CATTLE_AGENT_IMAGE'",
		"--set 'extraEnv[0].value=stgregistry.suse.com/rancher/rancher-agent:v2.14.1-alpha3'",
	}

	for _, snippet := range expectedSnippets {
		if !strings.Contains(command, snippet) {
			t.Fatalf("expected helm command to contain %q, got:\n%s", snippet, command)
		}
	}
	if strings.Contains(command, "ingress.tls.source=secret") {
		t.Fatalf("expected external TLS termination, got:\n%s", command)
	}
	if strings.Contains(command, "rancherImage") || strings.Contains(command, "systemDefaultRegistry") || strings.Contains(command, "webhook.global") {
		t.Fatalf("expected Optimus alpha command to use new image fields without default registry or webhook overrides, got:\n%s", command)
	}
}

func TestBuildAutoHelmCommandSetsSingleServerReplicasInPlan(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.Set("rke2.server_count", 1)

	command := buildAutoHelmCommand(
		rancherHelmOperationInstall,
		"rancher-latest",
		"2.14.1",
		"admin",
		"",
		"",
		"",
		false,
	)

	if !strings.Contains(command, "--set replicas=1") {
		t.Fatalf("expected single-server auto plan command to include replicas=1, got:\n%s", command)
	}
	if strings.Index(command, "--set replicas=1") > strings.Index(command, "--set agentTLSMode=system-store") {
		t.Fatalf("expected replicas setting before final command line, got:\n%s", command)
	}
}

func TestBuildAutoHelmCommandsKeepsLegacyOverridesForOldOptimusAlpha(t *testing.T) {
	commands := buildAutoHelmCommands(
		1,
		rancherHelmOperationInstall,
		"optimus-rancher-alpha",
		"2.11.13-alpha5",
		"admin",
		"stgregistry.suse.com/rancher/rancher",
		"v2.11.13-alpha5",
		"stgregistry.suse.com/rancher/rancher-agent:v2.11.13-alpha5",
		false,
	)

	command := commands[0]
	expectedSnippets := []string{
		"--set rancherImage=stgregistry.suse.com/rancher/rancher",
		"--set rancherImageTag=v2.11.13-alpha5",
		"--set 'extraEnv[0].value=stgregistry.suse.com/rancher/rancher-agent:v2.11.13-alpha5'",
	}
	for _, snippet := range expectedSnippets {
		if !strings.Contains(command, snippet) {
			t.Fatalf("expected helm command to contain %q, got:\n%s", snippet, command)
		}
	}
	if strings.Contains(command, "image.registry") || strings.Contains(command, "image.repository") || strings.Contains(command, "image.tag") {
		t.Fatalf("expected old Optimus alpha command to keep legacy image values, got:\n%s", command)
	}
}

func TestBuildAutoHelmCommandSetsPrimeStagingRuntimeRegistry(t *testing.T) {
	command := buildAutoHelmCommand(
		rancherHelmOperationInstall,
		"rancher-prime",
		"2.13.4",
		"admin",
		"stgregistry.suse.com/rancher/rancher",
		"v2.13.5-alpha6",
		"stgregistry.suse.com/rancher/rancher-agent:v2.13.5-alpha6",
		true,
	)

	expectedSnippets := []string{
		"helm install rancher rancher-prime/rancher",
		"--version 2.13.4",
		"--set systemDefaultRegistry=",
		"--set image.registry=stgregistry.suse.com",
		"--set image.repository=rancher/rancher",
		"--set image.tag=v2.13.5-alpha6",
		"--set 'extraEnv[0].value=rancher/rancher-agent:v2.13.5-alpha6'",
		"--set 'extraEnv[1].name=CATTLE_SYSTEM_DEFAULT_REGISTRY'",
		"--set-string 'extraEnv[1].value=stgregistry.suse.com'",
	}
	for _, snippet := range expectedSnippets {
		if !strings.Contains(command, snippet) {
			t.Fatalf("expected helm command to contain %q, got:\n%s", snippet, command)
		}
	}
}

func TestBuildAutoHelmCommandPrimeStagingUpgradeReplacesPersistedRegistry(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	for _, useImageFields := range []bool{false, true} {
		t.Run(fmt.Sprintf("image-fields=%t", useImageFields), func(t *testing.T) {
			command := buildAutoHelmCommand(
				rancherHelmOperationUpgrade, "rancher-prime", "2.14.5", "admin",
				"stgregistry.suse.com/rancher/rancher", "v2.14.6-8276843-head",
				"stgregistry.suse.com/rancher/rancher-agent:v2.14.6-8276843-head", useImageFields,
			)
			fields, err := parseHelmCommandFields(command)
			if err != nil {
				t.Fatalf("parse generated Helm command: %v", err)
			}
			for _, want := range []string{
				"systemDefaultRegistry=",
				"extraEnv[0].name=CATTLE_AGENT_IMAGE",
				"extraEnv[0].value=rancher/rancher-agent:v2.14.6-8276843-head",
				"extraEnv[1].name=CATTLE_SYSTEM_DEFAULT_REGISTRY",
				"extraEnv[1].value=stgregistry.suse.com",
			} {
				if !slices.Contains(fields, want) {
					t.Errorf("missing Helm argument %q in:\n%s", want, command)
				}
			}
			// Omitting the runtime registry retains Rancher's old database value;
			// retaining a qualified agent would cause the new registry to repeat.
			if strings.Count(command, ".name=CATTLE_SYSTEM_DEFAULT_REGISTRY") != 1 {
				t.Fatalf("expected exactly one runtime registry override:\n%s", command)
			}
			if strings.Contains(command, "extraEnv[0].value=stgregistry.suse.com/") {
				t.Fatalf("agent must be relative to the runtime registry:\n%s", command)
			}
			if useImageFields {
				for _, want := range []string{"image.registry=stgregistry.suse.com", "image.repository=rancher/rancher", "image.tag=v2.14.6-8276843-head"} {
					if !slices.Contains(fields, want) {
						t.Errorf("missing Rancher server image argument %q", want)
					}
				}
			} else if !slices.Contains(fields, "rancherImage=stgregistry.suse.com/rancher/rancher") || !slices.Contains(fields, "rancherImageTag=v2.14.6-8276843-head") {
				t.Fatalf("legacy server image must remain qualified:\n%s", command)
			}
		})
	}
}

func TestNormalizeHelmImageSettingsDoesNotPromoteCustomAgentRegistry(t *testing.T) {
	for _, images := range []struct{ server, agent string }{
		{"stgregistry.suse.com/rancher/rancher", "custom.example/rancher-agent:test"},
		{"custom.example/rancher", "stgregistry.suse.com/rancher/rancher-agent:test"},
		{"custom.example/rancher", "custom.example/rancher-agent:test"},
	} {
		settings := normalizeHelmImageSettings("rancher-prime", images.server, "test", images.agent, false)
		if !settings.clearSystemDefaultRegistry || settings.runtimeSystemDefaultRegistry != "" || settings.agentImage != images.agent {
			t.Fatalf("custom image behavior changed for %+v: %+v", images, settings)
		}
	}
}

func TestBuildAutoHelmCommandsCanUseCommunityAlphaImageFallback(t *testing.T) {
	commands := buildAutoHelmCommands(
		1,
		rancherHelmOperationInstall,
		"rancher-alpha",
		"2.15.0-alpha3",
		"admin",
		"",
		"v2.15.0-alpha3",
		"",
		true,
	)

	command := commands[0]
	expectedSnippets := []string{
		"helm install rancher rancher-alpha/rancher",
		"--set image.tag=v2.15.0-alpha3",
	}

	for _, snippet := range expectedSnippets {
		if !strings.Contains(command, snippet) {
			t.Fatalf("expected helm command to contain %q, got:\n%s", snippet, command)
		}
	}
	if strings.Contains(command, "stgregistry.suse.com") || strings.Contains(command, "CATTLE_AGENT_IMAGE") {
		t.Fatalf("expected community fallback command not to include staging overrides, got:\n%s", command)
	}
}

func TestBuildAutoHelmCommandsCommunityHeadDoesNotOverrideAgentImage(t *testing.T) {
	commands := buildAutoHelmCommands(
		1,
		rancherHelmOperationInstall,
		"rancher-latest",
		"2.14.1",
		"admin",
		"",
		"v2.14-head",
		"",
		true,
	)

	command := commands[0]
	expectedSnippets := []string{
		"helm install rancher rancher-latest/rancher",
		"--version 2.14.1",
		"--set image.tag=v2.14-head",
	}

	for _, snippet := range expectedSnippets {
		if !strings.Contains(command, snippet) {
			t.Fatalf("expected helm command to contain %q, got:\n%s", snippet, command)
		}
	}
	forbiddenSnippets := []string{
		"rancher-agent:v2.14-head",
		"CATTLE_AGENT_IMAGE",
		"stgregistry.suse.com",
	}
	for _, snippet := range forbiddenSnippets {
		if strings.Contains(command, snippet) {
			t.Fatalf("expected community head command not to contain %q, got:\n%s", snippet, command)
		}
	}
}

func TestBuildAutoHelmCommandsPlainHeadUsesDockerHubHeadTag(t *testing.T) {
	commands := buildAutoHelmCommands(
		1,
		rancherHelmOperationInstall,
		"rancher-latest",
		"2.14.1",
		"admin",
		"",
		"head",
		"",
		true,
	)

	command := commands[0]
	expectedSnippets := []string{
		"helm install rancher rancher-latest/rancher",
		"--version 2.14.1",
		"--set image.tag=head",
	}
	for _, snippet := range expectedSnippets {
		if !strings.Contains(command, snippet) {
			t.Fatalf("expected helm command to contain %q, got:\n%s", snippet, command)
		}
	}
	forbiddenSnippets := []string{
		"image.tag=vhead",
		"CATTLE_AGENT_IMAGE",
		"stgregistry.suse.com",
	}
	for _, snippet := range forbiddenSnippets {
		if strings.Contains(command, snippet) {
			t.Fatalf("expected plain head command not to contain %q, got:\n%s", snippet, command)
		}
	}
}

func TestBuildAutoHelmCommandUpgradeUsesSameResolvedSettings(t *testing.T) {
	command := buildAutoHelmCommand(
		rancherHelmOperationUpgrade,
		"optimus-rancher-alpha",
		"2.14.1-alpha6",
		"admin",
		"stgregistry.suse.com/rancher/rancher",
		"v2.14.1-alpha6",
		"stgregistry.suse.com/rancher/rancher-agent:v2.14.1-alpha6",
		true,
	)

	expectedSnippets := []string{
		"helm upgrade rancher optimus-rancher-alpha/rancher",
		"--install",
		"--version 2.14.1-alpha6",
		"--set hostname=placeholder",
		"--set tls=external",
		"--set image.registry=stgregistry.suse.com",
		"--set image.repository=rancher/rancher",
		"--set image.tag=v2.14.1-alpha6",
		"--set 'extraEnv[0].name=CATTLE_AGENT_IMAGE'",
		"--set 'extraEnv[0].value=stgregistry.suse.com/rancher/rancher-agent:v2.14.1-alpha6'",
		"--wait=legacy",
		"--server-side=false",
		"--wait-for-jobs",
		"--timeout 30m",
	}

	for _, snippet := range expectedSnippets {
		if !strings.Contains(command, snippet) {
			t.Fatalf("expected helm command to contain %q, got:\n%s", snippet, command)
		}
	}
	if strings.Contains(command, "ingress.tls.source=secret") {
		t.Fatalf("expected external TLS termination, got:\n%s", command)
	}
	if strings.Contains(command, "webhook.global") {
		t.Fatalf("expected Optimus upgrade command not to include webhook overrides, got:\n%s", command)
	}
	if strings.Contains(command, "systemDefaultRegistry=registry.rancher.com") {
		t.Fatalf("expected Optimus upgrade to preserve the chart registry, got:\n%s", command)
	}
}

func TestBuildAutoHelmCommandUpgradePreservesChartHookImages(t *testing.T) {
	for _, repo := range []string{"optimus-rancher-latest", "optimus-rancher-alpha", "rancher-prime", "rancher-latest"} {
		t.Run(repo, func(t *testing.T) {
			command := buildAutoHelmCommand(
				rancherHelmOperationUpgrade, repo, "2.12.14-a6ee0ee-head", "admin",
				"stgregistry.suse.com/rancher/rancher", "v2.12.14-a6ee0ee-head",
				"stgregistry.suse.com/rancher/rancher-agent:v2.12.14-a6ee0ee-head", true,
			)
			// The chart pairs its own shell tag with its registry. For example,
			// v0.5.4-rc.2 is published in staging, not registry.rancher.com.
			if strings.Contains(command, "preUpgrade.image") {
				t.Fatalf("upgrade must preserve the chart's hook image defaults, got:\n%s", command)
			}
		})
	}
}

func TestRancherHelmCommandWithWebhookImageUsesScopedLiteralValues(t *testing.T) {
	command := buildAutoHelmCommand(
		rancherHelmOperationUpgrade,
		"optimus-rancher-alpha",
		"2.12.12-alpha7",
		"admin",
		"stgregistry.suse.com/rancher/rancher",
		"v2.12.12-alpha7",
		"stgregistry.suse.com/rancher/rancher-agent:v2.12.12-alpha7",
		true,
	)

	command, err := rancherHelmCommandWithWebhookImage(command, "stgregistry.suse.com/rancher/rancher-webhook:v0.8.9-rc.1")
	if err != nil {
		t.Fatalf("unexpected webhook override error: %v", err)
	}
	expected := `--set-literal 'webhook={"global":{"cattle":{"systemDefaultRegistry":"stgregistry.suse.com"}},"image":{"repository":"rancher/rancher-webhook","tag":"v0.8.9-rc.1"}}'`
	if !strings.Contains(command, expected) {
		t.Fatalf("expected scoped webhook values %q, got:\n%s", expected, command)
	}
	if strings.Contains(command, "--set systemDefaultRegistry=stgregistry.suse.com") {
		t.Fatalf("webhook override must not change the cluster-wide registry, got:\n%s", command)
	}
}

func TestRancherHelmCommandWithWebhookImageRejectsInvalidImage(t *testing.T) {
	_, err := rancherHelmCommandWithWebhookImage("helm upgrade rancher rancher-latest/rancher", "rancher/rancher-webhook")
	if err == nil || !strings.Contains(err.Error(), "image must include a tag") {
		t.Fatalf("expected an invalid tagged-image error, got %v", err)
	}
}

func TestRancherHelmCommandWithWebhookImageLeavesEmptyOverrideAlone(t *testing.T) {
	const command = "helm upgrade rancher rancher-latest/rancher"
	got, err := rancherHelmCommandWithWebhookImage(command, "  ")
	if err != nil {
		t.Fatalf("unexpected empty override error: %v", err)
	}
	if got != command {
		t.Fatalf("empty webhook override changed command: %q", got)
	}
}

func TestConfiguredRancherWebhookImagePrefersEnvironmentOverConfig(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	t.Setenv("RANCHER_WEBHOOK_IMAGE", "")
	viper.Set("rancher.webhook_image", "  stgregistry.suse.com/rancher/rancher-webhook:v0.12.1-rcs-0844.1  ")

	if got := configuredRancherWebhookImage(); got != "stgregistry.suse.com/rancher/rancher-webhook:v0.12.1-rcs-0844.1" {
		t.Fatalf("expected persisted webhook image, got %q", got)
	}

	t.Setenv("RANCHER_WEBHOOK_IMAGE", "  registry.example.test/rancher/rancher-webhook:v9.9.9  ")
	if got := configuredRancherWebhookImage(); got != "registry.example.test/rancher/rancher-webhook:v9.9.9" {
		t.Fatalf("expected environment webhook image to take precedence, got %q", got)
	}
	if got := configuredRancherInstallWebhookImage(); got != "stgregistry.suse.com/rancher/rancher-webhook:v0.12.1-rcs-0844.1" {
		t.Fatalf("expected initial-install override to remain scoped to persisted UI config, got %q", got)
	}
}

func TestPrepareManualRKE2PlanInjectsPersistedWebhookWithoutEnvironmentContamination(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	t.Setenv("RANCHER_WEBHOOK_IMAGE", "registry.example.test/rancher/rancher-webhook:v9.9.9")
	viper.Set("rancher.webhook_image", "stgregistry.suse.com/rancher/rancher-webhook:v0.12.1-rcs-0844.1")
	viper.Set("rancher.helm_commands", []string{"helm install rancher rancher-latest/rancher --namespace cattle-system --version 2.16.0-rcs-0844.1"})
	viper.Set("k8s.version", "v1.35.1+rke2r1")
	viper.Set("rke2.install_script_sha256", "test-checksum")

	previousClient := rancherRegistryHTTPClient
	rancherRegistryHTTPClient = &http.Client{Transport: rancherPlanRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Header: make(http.Header), Body: http.NoBody, Request: req}, nil
	})}
	t.Cleanup(func() { rancherRegistryHTTPClient = previousClient })

	plans, err := prepareManualRKE2Plans(1)
	if err != nil {
		t.Fatalf("expected manual RKE2 plan to accept persisted webhook override, got %v", err)
	}
	if len(plans) != 1 || len(plans[0].HelmCommands) != 1 {
		t.Fatalf("unexpected manual RKE2 plans: %#v", plans)
	}
	command := plans[0].HelmCommands[0]
	if !strings.Contains(command, `"tag":"v0.12.1-rcs-0844.1"`) || strings.Contains(command, `"tag":"v9.9.9"`) {
		t.Fatalf("manual initial install used the wrong webhook override:\n%s", command)
	}
}

func TestPrepareManualHostedPlanInjectsPersistedWebhookImage(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	t.Setenv("RANCHER_WEBHOOK_IMAGE", "")
	viper.Set("rancher.webhook_image", "stgregistry.suse.com/rancher/rancher-webhook:v0.12.1-rcs-0844.1")
	viper.Set("rancher.helm_commands", []string{"helm install rancher rancher-latest/rancher --namespace cattle-system --version 2.16.0-rcs-0844.1"})
	viper.Set("k3s.version", "v1.35.1+k3s1")
	viper.Set("k3s.install_script_sha256", "test-checksum")

	previousClient := rancherRegistryHTTPClient
	rancherRegistryHTTPClient = &http.Client{Transport: rancherPlanRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Header: make(http.Header), Body: http.NoBody, Request: req}, nil
	})}
	t.Cleanup(func() { rancherRegistryHTTPClient = previousClient })

	plans, err := prepareManualHostedTenantPlans(1)
	if err != nil {
		t.Fatalf("expected manual hosted plan to accept persisted webhook override, got %v", err)
	}
	if len(plans) != 1 || !strings.Contains(plans[0].HelmCommands[0], `"tag":"v0.12.1-rcs-0844.1"`) {
		t.Fatalf("manual hosted plan did not inject the webhook override: %#v", plans)
	}
}

func TestBuildAutoHelmCommandShellQuotesBootstrapPassword(t *testing.T) {
	password := `abc&Vfw8_Qr7*YVh1DE'with,comma\slash`
	command := buildAutoHelmCommand(
		rancherHelmOperationInstall,
		"rancher-latest",
		"2.14.1",
		password,
		"",
		"",
		"",
		true,
	)

	expected := `--set-string 'bootstrapPassword=abc&Vfw8_Qr7*YVh1DE'\''with\,comma\\slash'`
	if !strings.Contains(command, expected) {
		t.Fatalf("expected shell-quoted bootstrap password %q, got:\n%s", expected, command)
	}
	if strings.Contains(command, "--set bootstrapPassword=") {
		t.Fatalf("expected bootstrap password to use --set-string, got:\n%s", command)
	}
	if strings.Index(command, "--set-string 'bootstrapPassword=") > strings.Index(command, "--set tls=external") {
		t.Fatalf("expected bootstrap password before tls=external to remain part of the same helm command, got:\n%s", command)
	}
}

func TestShellQuoteHelmSetString(t *testing.T) {
	got := shellQuoteHelmSetString("bootstrapPassword", `a'b,c\d`)
	want := `'bootstrapPassword=a'\''b\,c\\d'`
	if got != want {
		t.Fatalf("shellQuoteHelmSetString() = %q, want %q", got, want)
	}
}

func TestNormalizeHelmImageSettingsLeavesOptimusAlphaOverridesDocShaped(t *testing.T) {
	settings := normalizeHelmImageSettings(
		"optimus-rancher-alpha",
		"stgregistry.suse.com/rancher/rancher",
		"v2.13.5-alpha6",
		"stgregistry.suse.com/rancher/rancher-agent:v2.13.5-alpha6",
		true,
	)

	if settings.clearSystemDefaultRegistry || settings.runtimeSystemDefaultRegistry != "" {
		t.Fatal("expected Optimus alpha command not to override system default registry")
	}
	if settings.imageRegistry != "stgregistry.suse.com" || settings.imageRepository != "rancher/rancher" || settings.imageTag != "v2.13.5-alpha6" {
		t.Fatalf("expected staging Rancher image fields, got registry=%q repository=%q tag=%q", settings.imageRegistry, settings.imageRepository, settings.imageTag)
	}
	if settings.agentImage != "stgregistry.suse.com/rancher/rancher-agent:v2.13.5-alpha6" {
		t.Fatalf("expected qualified agent image, got %q", settings.agentImage)
	}
}

func TestNormalizeHelmImageSettingsLeavesDefaultRegistryForChartDefaultAgent(t *testing.T) {
	settings := normalizeHelmImageSettings(
		"rancher-prime",
		"registry.rancher.com/rancher/rancher",
		"v2.13.4",
		"",
		true,
	)

	if settings.clearSystemDefaultRegistry || settings.runtimeSystemDefaultRegistry != "" {
		t.Fatal("expected no system default registry override")
	}
	if settings.imageRegistry != "registry.rancher.com" || settings.imageRepository != "rancher/rancher" || settings.imageTag != "v2.13.4" {
		t.Fatalf("expected Prime image fields, got registry=%q repository=%q tag=%q", settings.imageRegistry, settings.imageRepository, settings.imageTag)
	}
	if settings.agentImage != "" {
		t.Fatalf("expected empty agent image to be preserved, got %q", settings.agentImage)
	}
}

func TestValuesSupportTopLevelRancherImageFields(t *testing.T) {
	values := `
auditLog:
  image:
    repository: rancher/mirrored-bci-micro
    tag: 15.6.24.2
image:
  repository: rancher/rancher
  tag: ""
`

	if !valuesSupportTopLevelRancherImageFields(values) {
		t.Fatal("expected top-level Rancher image fields to be detected")
	}
}

func TestValuesSupportTopLevelRancherImageFieldsIgnoresNestedOnly(t *testing.T) {
	values := `
auditLog:
  image:
    repository: rancher/mirrored-bci-micro
    tag: 15.6.24.2
rancherImage: stgregistry.suse.com/rancher/rancher
`

	if valuesSupportTopLevelRancherImageFields(values) {
		t.Fatal("expected nested image fields not to count as Rancher image field support")
	}
}

func TestRequireResolvedRancherChartImageFieldSupportFailsClosed(t *testing.T) {
	binDir := t.TempDir()
	helmScript := `#!/bin/sh
printf '%s\n' 'Error: chart "2.15.1-deadbeef-head" matching 2.15.1-deadbeef-head not found' >&2
exit 1
`
	if err := os.WriteFile(filepath.Join(binDir, "helm"), []byte(helmScript), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	supported, err := requireResolvedRancherChartImageFieldSupport("rancher-latest", "2.15.1-deadbeef-head")
	if err == nil {
		t.Fatal("expected an unfetchable resolved chart to fail preflight")
	}
	if supported {
		t.Fatal("an unfetchable resolved chart cannot support image fields")
	}
	for _, want := range []string{
		"inspect resolved Rancher chart rancher-latest/rancher@2.15.1-deadbeef-head before use",
		"helm show values failed",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("expected error to contain %q, got %v", want, err)
		}
	}
}

func TestRancherHelmCommandForHAReplacesPlaceholder(t *testing.T) {
	command := buildAutoHelmCommand(
		rancherHelmOperationUpgrade,
		"rancher-alpha",
		"2.14.1-alpha6",
		"admin",
		"",
		"",
		"",
		false,
	)

	command = rancherHelmCommandForHA(command, "rancher.example.com")
	if !strings.Contains(command, "--set hostname=rancher.example.com") {
		t.Fatalf("expected hostname replacement, got:\n%s", command)
	}
	if strings.Contains(command, "--set hostname=placeholder") {
		t.Fatalf("expected placeholder to be replaced, got:\n%s", command)
	}
}
