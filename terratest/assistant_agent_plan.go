package test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"

	"github.com/brudnak/ha-rancher-rke2/internal/imagelookup"
	"github.com/brudnak/ha-rancher-rke2/terratest/settings"
	"github.com/spf13/viper"
)

type agentReviewState struct {
	mu         sync.Mutex
	current    string
	viewed     string
	lastReview string
	lastStart  map[string]string
}

// AgentPlan uses the same editor, admission check, and single-use review ID
// as the desktop. Only typed plan fields are exposed to the external client.
func (s *ControlPanelServer) AgentPlan(ctx context.Context, name string, raw json.RawMessage) (any, error) {
	var a agentArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, err
	}
	s.agentPlans.mu.Lock()
	defer s.agentPlans.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if name == "start_environment" && a.ReviewID != "" && a.ReviewID == s.agentPlans.lastReview {
		return s.agentPlans.lastStart, nil
	}
	if name != "prepare_environment" && (a.ReviewID == "" || a.ReviewID != s.agentPlans.current) {
		return nil, errors.New("review ID expired or unknown")
	}
	p := s.panel
	editor := p.setupEditor
	switch name {
	case "get_plan":
		editor.mu.Lock()
		defer editor.mu.Unlock()
		if a.ReviewID == "" || editor.reviewID != a.ReviewID {
			return nil, errors.New("review ID expired or unknown")
		}
		out := agentRow{"phase": editor.phase, "reviewId": a.ReviewID}
		if editor.resolveErr != "" {
			out["error"] = agentSafeError(editor.resolveErr)
		}
		if editor.phase == phaseReview {
			s.agentPlans.viewed = a.ReviewID
			plans := []agentRow{}
			for _, plan := range editor.plans {
				row := agentRow{"server": plan.RancherImage + ":" + plan.RancherImageTag, "serverDigest": plan.RancherImageDigest, "agent": plan.AgentImage, "agentDigest": plan.AgentImageDigest, "chart": plan.ChartVersion, "kubernetes": plan.RecommendedRKE2Version}
				if strings.HasPrefix(plan.SystemChartPreflight, "Warning: ") {
					row["systemChartPreflight"] = plan.SystemChartPreflight
				}
				plans = append(plans, row)
			}
			out["plans"] = plans
			out["target"] = "AWS HA"
			viperConfigMu.RLock()
			out["serverCount"] = settings.CurrentRKE2ServerCount()
			out["region"] = viper.GetString("tf_vars.aws_region")
			viperConfigMu.RUnlock()
			out["gpuWorker"] = false
			out["downstreamCount"] = 0
		}
		return out, nil
	case "prepare_environment":
		version := a.Tag
		if a.Server != "" || a.Agent != "" {
			if version != "" {
				return nil, errors.New("choose either a tag or a pinned pair")
			}
			if err := agentImagePair(a.Server, a.Agent); err != nil {
				return nil, err
			}
			version = a.Server
		} else if !imagelookup.ReadinessHeadPattern.MatchString(version) {
			return nil, errors.New("supply head, a release-line head, or a pinned Rancher pair")
		}
		// Keep infrastructure settings from the workspace; explicitly prepare one
		// management instance with no optional downstream or GPU.
		viperConfigMu.RLock()
		saved := settings.CurrentEditablePreflightConfig()
		hostname := settings.CurrentCustomHostnamePrefix()
		viperConfigMu.RUnlock()
		if a.Tag != "" {
			// Freeze moving tags before submitting them. The isolated worker
			// subsequently reads this exact pair from its config snapshot.
			var pair *preferredRancherImageResolution
			var err error
			if imagelookup.IsPatchHeadAliasRancherVersion(a.Tag) {
				_, pair, err = resolvePatchHeadStagingBundle(a.Tag)
			} else {
				registries := saved.PreferredImageRegistries
				if len(registries) == 0 {
					registries = []string{"docker.io"}
				}
				pair, err = resolvePreferredRancherImageSettings(a.Tag, registries)
			}
			if err != nil {
				return nil, err
			}
			if pair == nil {
				return nil, errors.New("no verified image pair for the requested head")
			}
			serverTag, _, _ := strings.Cut(pair.RancherImageTag, "@")
			agentTag, _, _ := strings.Cut(pair.AgentImage, "@")
			version = pair.RancherImage + ":" + serverTag + "@" + pair.RancherProvenance.Digest
			a.Agent = agentTag + "@" + pair.AgentProvenance.Digest
			if err := agentImagePair(version, a.Agent); err != nil {
				return nil, err
			}
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		req := settings.PreflightConfigUpdate{
			Mode:                     "auto",
			DeploymentType:           deploymentTypeHARKE2,
			Versions:                 []string{version},
			Distro:                   saved.Distro,
			PreferredImageRegistries: saved.PreferredImageRegistries,
			BootstrapPassword:        saved.BootstrapPassword,
			WebhookImage:             saved.WebhookImage,
			PreloadImages:            saved.PreloadImages,
			ServerCount:              saved.ServerCount,
			GPUWorkerProfile:         saved.GPUWorker.Profile,
			GPUWorkerAMI:             saved.GPUWorker.AMI,
			GPUWorkerSubnetID:        saved.GPUWorker.SubnetID,
			UserFirstName:            saved.UserFirstName,
			UserLastName:             saved.UserLastName,
			TFVars:                   saved.TFVars,
			CustomHostnameEnabled:    hostname != "",
			CustomHostnameInput:      hostname,
		}
		if a.Agent != "" {
			req.AgentImages = []string{a.Agent}
		}
		body, err := json.Marshal(req)
		if err != nil {
			return nil, err
		}
		reply, err := p.agentEditorPost(ctx, "submit", "application/json", body)
		if err == nil {
			s.agentPlans.current = reply["reviewId"]
			s.agentPlans.viewed = ""
		}
		return reply, err
	case "start_environment", "discard_plan":
		action := "cancel"
		if name == "start_environment" {
			if s.agentPlans.viewed != a.ReviewID {
				return nil, errors.New("read the resolved plan with get_plan and obtain approval before starting it")
			}
			action = "continue"
		}
		values := url.Values{"action": {action}, "reviewId": {a.ReviewID}}
		if a.ReviewID == "" {
			return nil, errors.New("reviewId is required")
		}
		reply, err := p.agentEditorPost(ctx, "respond", "application/x-www-form-urlencoded", []byte(values.Encode()))
		if err == nil {
			s.agentPlans.current = ""
			if name == "start_environment" {
				s.agentPlans.lastReview = a.ReviewID
				s.agentPlans.lastStart = reply
			}
		}
		return reply, err
	default:
		return nil, errors.New("unknown plan action")
	}
}
func (p *localControlPanel) agentEditorPost(ctx context.Context, route, kind string, body []byte) (map[string]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, controlPanelSetupEditorBasePath+"/"+route+"?token="+url.QueryEscape(p.token), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", kind)
	w := httptest.NewRecorder()
	p.server.Handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		return nil, fmt.Errorf("Setup: %s", agentSafeError(w.Body.String()))
	}
	var reply map[string]string
	if err = json.Unmarshal(w.Body.Bytes(), &reply); err != nil {
		return nil, err
	}
	if reply["status"] == "already_running" {
		return nil, errors.New("Setup already has a plan in progress")
	}
	return reply, nil
}

// AgentHostBusy protects a pending review and active jobs during idle shutdown.
func (s *ControlPanelServer) AgentHostBusy() bool {
	s.panel.setupEditor.mu.Lock()
	pending := s.panel.setupEditor.submitted
	s.panel.setupEditor.mu.Unlock()
	return pending || s.LifecycleRunning() || s.panel.workers.Active() > 0
}
func LockAgentHost(ctx context.Context, path string) (func(), error) {
	return lockAssistantFile(ctx, path)
}

func agentSafeError(message string) string {
	viperConfigMu.RLock()
	secrets := []string{viper.GetString("rancher.bootstrap_password"), viper.GetString("hosted_tenant.rds_password"), viper.GetString("linode.root_password")}
	viperConfigMu.RUnlock()
	clean, _ := redactIssuePackageLog([]byte(message), secrets)
	return strings.TrimSpace(string(clean))
}
