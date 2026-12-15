package test

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/brudnak/ha-rancher-rke2/internal/linodeinventory"
	"github.com/brudnak/ha-rancher-rke2/terratest/settings"
	"github.com/gruntwork-io/terratest/modules/terraform"
	"github.com/spf13/viper"
)

func TestHaSetup(t *testing.T) {
	requireExplicitLifecycleTest(t, "TestHaSetup")
	setupConfig(t)
	if err := validateDeploymentType(); err != nil {
		t.Fatalf("Deployment config preflight failed: %v", err)
	}
	if isLinodeDockerDeployment() {
		runLinodeDockerSetup(t)
		return
	}
	// Both setup paths resolve images before provisioning. Load profile values
	// once so rejected credentials cannot be restored after the Docker Hub check.
	if err := prepareRancherSetupCredentials(http.DefaultClient); err != nil {
		t.Fatalf("Credential preflight failed before Rancher image resolution: %v", err)
	}
	if isHostedTenantK3SDeployment() {
		runHostedTenantSetup(t)
		return
	}
	runHARKE2Setup(t)
}

func runHARKE2Setup(t *testing.T) {
	resolvedPlans, err := resolveRancherSetup()
	if err != nil {
		t.Fatalf("Rancher setup canceled or failed: %v", err)
	}

	totalHAs := viper.GetInt("total_has")
	if totalHAs < 1 {
		t.Fatal("total_has must be at least 1")
	}
	downstreamPlans, err := setupLinodeDownstreamPlans(t.Context(), totalHAs, linodeinventory.Client{})
	if err != nil {
		t.Fatalf("Downstream config preflight failed before provisioning infrastructure: %v", err)
	}
	if err := settings.ValidateAWSPrefixConfig(); err != nil {
		t.Fatalf("AWS prefix preflight failed: %v", err)
	}
	if err := settings.ValidateAWSPemKeyNameConfig(); err != nil {
		t.Fatalf("AWS EC2 key pair preflight failed: %v", err)
	}
	if err := settings.ValidateOwnerConfig(); err != nil {
		t.Fatalf("Owner preflight failed: %v", err)
	}
	if err := settings.ValidateCustomHostnameConfig(totalHAs); err != nil {
		t.Fatalf("Custom Rancher URL preflight failed: %v", err)
	}

	helmCommands := viper.GetStringSlice("rancher.helm_commands")
	if len(helmCommands) != totalHAs {
		t.Fatalf("Number of Helm commands (%d) does not match the number of HA instances (%d). Please ensure you have exactly %d Helm commands in your configuration.",
			len(helmCommands), totalHAs, totalHAs)
	}
	if err := validateRancherHelmCommandsUseExternalTLS(helmCommands); err != nil {
		t.Fatalf("Rancher Helm command preflight failed before provisioning infrastructure: %v", err)
	}
	if err := settings.ValidateRKE2IngressControllerConfig(); err != nil {
		t.Fatalf("RKE2 ingress controller preflight failed before provisioning infrastructure: %v", err)
	}
	if err := validateResolvedRKE2IngressControllerVersions(resolvedPlans, settings.CurrentRKE2IngressController()); err != nil {
		t.Fatalf("RKE2 ingress controller preflight failed before provisioning infrastructure: %v", err)
	}

	if err := validateLocalToolingPreflight(helmCommands); err != nil {
		t.Fatalf("Local tooling preflight failed before provisioning infrastructure: %v", err)
	}

	if err := validateWebhookImagePreflight(); err != nil {
		t.Fatalf("Webhook image preflight failed before provisioning infrastructure: %v", err)
	}

	if err := validateConfiguredAWSEC2KeyPair(); err != nil {
		t.Fatalf("AWS EC2 key pair preflight failed before provisioning infrastructure: %v", err)
	}

	if err := validatePinnedRKE2InstallerChecksum(resolvedPlans); err != nil {
		t.Fatalf("RKE2 installer checksum preflight failed before provisioning infrastructure: %v", err)
	}

	for i, plan := range resolvedPlans {
		if err := writeRancherResolutionArtifact("install", i+1, plan); err != nil {
			t.Fatalf("Failed to write Rancher install resolution artifact: %v", err)
		}
	}

	terraformOptions := getTerraformOptions(t, totalHAs)
	terraform.InitAndApply(t, terraformOptions)

	outputs := getTerraformOutputs(t, terraformOptions)
	if len(outputs) == 0 {
		t.Fatal("No outputs received from terraform")
	}

	var wg sync.WaitGroup
	var setupErr error
	var setupErrMutex sync.Mutex

	for i := 1; i <= totalHAs; i++ {
		wg.Add(1)
		instanceNum := i

		go func(instanceNum int) {
			defer wg.Done()

			log.Printf("Starting setup for HA instance %d", instanceNum)

			t.Run(fmt.Sprintf("HA%d", instanceNum), func(subT *testing.T) {
				var resolvedPlan *RancherResolvedPlan
				if len(resolvedPlans) >= instanceNum {
					resolvedPlan = resolvedPlans[instanceNum-1]
				}
				if err := setupHAInstance(subT, instanceNum, outputs, resolvedPlan); err != nil {
					setupErrMutex.Lock()
					setupErr = fmt.Errorf("HA instance %d setup failed: %s", instanceNum, err.Error())
					setupErrMutex.Unlock()
					subT.Fail()
				}
			})
		}(instanceNum)
	}

	wg.Wait()

	if setupErr != nil {
		t.Fatalf("Error during parallel HA setup: %v", setupErr)
	}

	logHASummary(totalHAs, outputs, resolvedPlans)
	if len(downstreamPlans) > 0 && !t.Failed() {
		log.Print("[ready] Checking management Rancher readiness. Configured Linode downstreams are queued.")
		waitForConfiguredHAsReady(t, totalHAs, outputs)
		log.Print("[downstream] Management Rancher is ready. Starting configured Linode downstreams.")
		provisionConfiguredLinodeDownstreamPlans(t, downstreamPlans, linodeAccessToken())
	}
}

func TestHACleanup(t *testing.T) {
	requireExplicitLifecycleTest(t, "TestHACleanup")
	setupConfig(t)
	if err := validateScopedCleanupTarget(); err != nil {
		t.Fatalf("Cleanup target preflight failed: %v", err)
	}
	defer cleanupBootstrapTerraformLocalFiles()
	defer cleanupTerraformNonStateFiles()

	totalHAs := configuredRancherInstanceCount()
	downstreamDeleteTimeout := durationFromEnv("LINODE_DOWNSTREAM_DELETE_TIMEOUT", 20*time.Minute)
	var costEstimate *cleanupCostEstimate
	if _, err := runCleanupDestroyPhases(
		func() error {
			ctx, cancel := context.WithTimeout(context.Background(), downstreamDeleteTimeout)
			defer cancel()
			if err := cleanupDeployedDownstreamsForRun(ctx, os.Getenv(runIDEnv), operationCommand); err != nil {
				return err
			}
			return cleanupRecordedLinodeDownstreams(downstreamDeleteTimeout)
		},
		func() error {
			if err := validateSecretEnvironment(); err != nil {
				return fmt.Errorf("Secret environment preflight failed before cleanup: %w", err)
			}

			terraformOptions := getTerraformOptions(t, totalHAs)
			// Cleanup may run after the checkout moved, so keep the recorded backend without migrating state.
			terraformOptions.Reconfigure = true
			if _, err := terraform.InitE(t, terraformOptions); err != nil {
				return fmt.Errorf("Terraform init failed before cleanup: %w", err)
			}

			outputs, outputsErr := getTerraformOutputsE(t, terraformOptions)
			if isLinodeDockerDeployment() {
				log.Printf("[cleanup] Skipping AWS runtime cost estimate for Linode Docker Rancher run")
			} else if outputsErr != nil {
				log.Printf("[cleanup] Terraform outputs unavailable before destroy, likely no infrastructure was applied yet: %v", outputsErr)
				var estimateErr error
				costEstimate, estimateErr = estimateCurrentRunCostFromRecordedAWSResources()
				if estimateErr != nil {
					log.Printf("[cleanup] Could not estimate AWS cost from recorded resources before destroy: %v", estimateErr)
				}
			} else {
				var estimateErr error
				costEstimate, estimateErr = estimateCurrentRunCost(totalHAs, outputs)
				if estimateErr != nil {
					log.Printf("[cleanup] Could not estimate AWS cost before destroy: %v", estimateErr)
				}
			}
			if _, err := terraform.DestroyE(t, terraformOptions); err != nil {
				return fmt.Errorf("Terraform destroy failed: %w", err)
			}
			return nil
		},
		func() {
			if isLinodeDockerDeployment() {
				log.Printf("[cleanup] Linode Docker run destroyed; no local HA kubeconfigs to remove")
			} else if isHostedTenantK3SDeployment() {
				cleanupHostedTenantInstances(totalHAs)
			} else {
				for i := 1; i <= totalHAs; i++ {
					cleanupHAInstance(i)
				}
			}
			cleanupTerraformFiles()
			cleanupAutomationOutput()
		},
	); err != nil {
		t.Fatal(err)
	}

	if costEstimate != nil {
		logCleanupCostEstimate(costEstimate)
		logPersistCleanupCostEstimate(costEstimate)
	}
}

func TestHAControlPanel(t *testing.T) {
	requireExplicitLifecycleTest(t, "TestHAControlPanel")
	runHAControlPanelTest(t)
}
