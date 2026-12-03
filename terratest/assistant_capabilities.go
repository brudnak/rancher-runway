package test

import (
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/brudnak/ha-rancher-rke2/internal/buildinfo"
	"github.com/brudnak/ha-rancher-rke2/internal/localtools"
	"github.com/brudnak/ha-rancher-rke2/terratest/ui"
)

// Use the same data layout as the readers, including workspace overrides.
func (p *localControlPanel) agentConnectionStatus() (agentRow, error) {
	data, err := filepath.Abs(durableDataDir())
	if err != nil {
		return nil, err
	}
	return agentRow{
		"status": "connected", "version": buildinfo.Current().Version,
		"workspaceRoot": p.repoRoot, "dataDirectory": data,
	}, nil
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
	writeJSON(w, map[string]any{"command": launch.Command, "args": launch.Args, "clients": agentClientCommands(userDir)})
}
