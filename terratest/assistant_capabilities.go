package test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/brudnak/ha-rancher-rke2/internal/buildinfo"
	"github.com/brudnak/ha-rancher-rke2/internal/localtools"
	"github.com/brudnak/ha-rancher-rke2/terratest/ui"
)

// Use the same data layout as the readers, including workspace overrides.
func (p *localControlPanel) agentConnectionStatus(ctx context.Context) (agentRow, error) {
	data, err := filepath.Abs(durableDataDir())
	if err != nil {
		return nil, err
	}
	out := agentRow{
		"status": "connected", "version": buildinfo.Current().Version,
		"workspaceRoot": p.repoRoot, "dataDirectory": data,
		"workspaceKind": "custom", "localLifecycle": p.agentLifecycleActivity(),
	}
	if costs, err := savedAWSCostSummary(ctx); err == nil {
		out["savedAWSCosts"] = costs
	} else {
		out["savedAWSCosts"] = agentRow{"available": false, "summary": "The saved AWS cleanup estimates could not be read."}
	}
	if config, err := os.UserConfigDir(); err == nil && filepath.Clean(p.repoRoot) == filepath.Join(config, buildinfo.DesktopName, "workspace") {
		out["workspaceKind"] = "installed app workspace"
	} else if fileExists(filepath.Join(p.repoRoot, "cmd", "rancher-runway", "main.go")) {
		out["workspaceKind"] = "source checkout"
	}
	if exe, err := os.Executable(); err == nil {
		out["serverExecutable"] = exe
		installed := "/Applications/" + buildinfo.DesktopName + ".app/Contents/MacOS/Rancher Runway"
		if localtools.IsPackagedMCPApp(exe) {
			installed = exe
		}
		if localtools.IsPackagedMCPApp(installed) {
			marker := filepath.Join(filepath.Dir(installed), "../Resources/runtime/.rancher-runway-runtime-version")
			if raw, err := issuePackageReadBounded(marker, 256); err == nil {
				version := strings.TrimPrefix(strings.TrimSpace(string(raw)), "v")
				if version != "" && version != out["version"] {
					out["installedApp"] = agentRow{"version": version, "executable": installed,
						"hint": "This session uses a different build. To use the installed release, select its launcher in AI connections and restart the MCP client."}
				}
			}
		}
	}
	return out, nil
}

// Run records can outlive both a worker and its infrastructure. Read the
// lifecycle journal without loading logs, contacting providers or marking stale jobs.
func (p *localControlPanel) agentLifecycleActivity() agentRow {
	raw, err := issuePackageReadBounded(p.lifecycleStatePath(), 32<<20)
	var states map[panelOperationName]*struct {
		Running bool
		PID     int
		RunID   string
	}
	if !os.IsNotExist(err) && (err != nil || json.Unmarshal(raw, &states) != nil || states == nil) {
		return agentRow{"status": "unknown", "summary": "The local lifecycle journal could not be read."}
	}
	var names []string
	for key, state := range states {
		if state != nil && state.Running {
			if isProvisioningPanelOperation(key) && key == panelOperationBase(key) && state.RunID != "" && states[panelOperationForRun(key, state.RunID)] != nil {
				continue
			}
			names = append(names, string(key))
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		return agentRow{"status": "idle", "summary": "No local lifecycle operation is recorded as running."}
	}
	status := "unverified"
	operations := []agentRow{}
	for _, name := range names {
		key := panelOperationName(name)
		s := states[key]
		base := panelOperationBase(key)
		worker := "unverified"
		if processAlive(s.PID) {
			status, worker = "running", "running"
		}
		operations = append(operations, agentRow{"operation": base, "runId": s.RunID, "worker": worker})
	}
	return agentRow{"status": status, "operations": operations}
}

func (p *localControlPanel) localMCPCommand() (localtools.MCPCommand, error) {
	executable, err := os.Executable()
	if err != nil {
		return localtools.MCPCommand{}, err
	}
	return localtools.MCPServerCommand(executable, p.repoRoot, true), nil
}

// Readiness means a local client can launch this workspace's MCP command.
// This check runs when rendering the page, before a client is configured.
func (p *localControlPanel) localMCPReady() bool {
	launch, err := p.localMCPCommand()
	if err != nil {
		return false
	}
	if _, err := localtools.Resolve(launch.Command); err != nil {
		return false
	}
	if len(launch.Args) > 0 && launch.Args[0] == "-C" {
		return fileExists(filepath.Join(p.repoRoot, "cmd", "rancher-runway", "main.go"))
	}
	return true
}

func (p *localControlPanel) handleAssistantCapabilities(w http.ResponseWriter, r *http.Request) {
	if !p.authorizedLocalBrowserRead(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = io.WriteString(w, ui.RunwayCapabilitiesJSON)
}

// Offer the executable that owns this workspace. Source-based panels can be
// started by a temporary Go test binary, so use the checkout command there.
func (p *localControlPanel) handleAgentConnection(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodPost {
		p.registerAgentClient(w, r)
		return
	}
	if !p.authorizedLocalBrowserRead(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "GET or POST required", http.StatusMethodNotAllowed)
		return
	}
	launch, err := p.localMCPCommand()
	if err != nil {
		http.Error(w, "could not locate Runway", 500)
		return
	}
	userDir, _ := os.UserHomeDir()
	clients := agentClientCommands(userDir)
	configured := map[string]bool{}
	for name := range clients {
		configured[name] = agentClientConfigured(name, userDir, launch)
	}
	writeJSON(w, map[string]any{"command": launch.Command, "args": launch.Args, "registrationName": buildinfo.MCPRegistrationName, "clients": clients, "configuredClients": configured})
}
