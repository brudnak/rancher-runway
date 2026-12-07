package test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/brudnak/ha-rancher-rke2/internal/buildinfo"
	"github.com/brudnak/ha-rancher-rke2/internal/localtools"
	"github.com/pelletier/go-toml/v2"
)

var errAgentNameTaken = errors.New("A different or customized server named " + buildinfo.MCPRegistrationName + " already exists. Review that entry in your AI client's MCP settings.")
var errAgentClientConfig = errors.New("Runway could not verify the client's MCP settings. Check the client configuration and try again.")

func (p *localControlPanel) registerAgentClient(w http.ResponseWriter, r *http.Request) {
	if !p.authorized(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if contentType != "application/json" {
		http.Error(w, "Send a JSON client selection.", http.StatusUnsupportedMediaType)
		return
	}
	var body struct {
		Client string `json:"client"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil || decoder.Decode(&struct{}{}) != io.EOF || (body.Client != "codex" && body.Client != "claude") {
		http.Error(w, "Choose Codex or Claude Code.", http.StatusBadRequest)
		return
	}
	userDir, err := os.UserHomeDir()
	if err != nil {
		http.Error(w, "Could not locate the local AI client profile.", http.StatusInternalServerError)
		return
	}
	bin := agentClientCommands(userDir)[body.Client]
	if bin == "" {
		http.Error(w, "The selected AI client's CLI is unavailable.", http.StatusServiceUnavailable)
		return
	}
	launch, err := p.localMCPCommand()
	if err != nil {
		http.Error(w, "Could not locate Runway.", http.StatusInternalServerError)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	status, err := connectAgentClient(ctx, body.Client, userDir, bin, launch)
	switch {
	case ctx.Err() != nil:
		http.Error(w, "The AI client did not finish in time. Try connecting again.", http.StatusGatewayTimeout)
	case errors.Is(err, errAgentNameTaken):
		http.Error(w, errAgentNameTaken.Error(), http.StatusConflict)
	case err != nil:
		http.Error(w, errAgentClientConfig.Error(), http.StatusBadGateway)
	default:
		writeJSON(w, agentRow{"status": status})
	}
}

type agentClientEntry struct {
	Type    string            `json:"type" toml:"type"`
	Command string            `json:"command" toml:"command"`
	Args    []string          `json:"args" toml:"args"`
	Env     map[string]string `json:"env" toml:"env"`
	EnvVars []string          `json:"env_vars" toml:"env_vars"`
	Cwd     string            `json:"cwd" toml:"cwd"`
	Enabled *bool             `json:"enabled" toml:"enabled"`
	URL     string            `json:"url" toml:"url"`
}

func (entry agentClientEntry) matches(launch localtools.MCPCommand) bool {
	return entry.plainStdio() && entry.Command == launch.Command && slices.Equal(entry.Args, launch.Args)
}

func (entry agentClientEntry) plainStdio() bool {
	return entry.Type == "stdio" && entry.URL == "" && (entry.Enabled == nil || *entry.Enabled) && len(entry.Env) == 0 && len(entry.EnvVars) == 0 && entry.Cwd == ""
}

// Bound stdout and stderr even for a client with unusual configuration. The
// API only returns our own messages; client output can include credentials.
type agentRegistrationOutput struct {
	buf       bytes.Buffer
	oversized bool
}

func (out *agentRegistrationOutput) Write(data []byte) (int, error) {
	window := min(64<<10-out.buf.Len(), len(data))
	_, _ = out.buf.Write(data[:window])
	out.oversized = out.oversized || window < len(data)
	return len(data), nil
}

func agentProfilePaths(client, userDir string) (dir, file string) {
	if client == "claude" {
		if dir = os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
			return dir, filepath.Join(dir, ".claude.json")
		}
		return filepath.Join(userDir, ".claude"), filepath.Join(userDir, ".claude.json")
	}
	dir = os.Getenv("CODEX_HOME")
	if dir == "" {
		dir = filepath.Join(userDir, ".codex")
	}
	return dir, filepath.Join(dir, "config.toml")
}

// Reading the saved registration does not start a client or probe any MCP server.
func agentClientConfigured(client, userDir string, launch localtools.MCPCommand) bool {
	_, file := agentProfilePaths(client, userDir)
	if !filepath.IsAbs(file) {
		return false
	}
	entry, ok := savedRegistration(client, file)
	if entry.Type == "" {
		entry.Type = "stdio"
	}
	return ok && entry.matches(launch)
}

// Other registrations may use different transports or client-specific schemas.
func savedRegistration(client, file string) (agentClientEntry, bool) {
	path, err := filepath.EvalSymlinks(file)
	if err != nil {
		return agentClientEntry{}, false
	}
	raw, err := issuePackageReadBounded(path, 16<<20)
	if err != nil {
		return agentClientEntry{}, false
	}
	var profile struct {
		Servers map[string]any `toml:"mcp_servers" json:"mcpServers"`
	}
	if client == "codex" {
		err = toml.Unmarshal(raw, &profile)
	} else {
		err = json.Unmarshal(raw, &profile)
	}
	settings, ok := profile.Servers[buildinfo.MCPRegistrationName].(map[string]any)
	if err != nil || !ok {
		return agentClientEntry{}, false
	}
	data, err := json.Marshal(settings)
	var entry agentClientEntry
	if err != nil || json.Unmarshal(data, &entry) != nil {
		return agentClientEntry{}, false
	}
	return entry, true
}

func connectAgentClient(ctx context.Context, client, userDir, bin string, launch localtools.MCPCommand) (string, error) {
	// Independent windows serialize registration beside the client's profile.
	profileDir, profileFile := agentProfilePaths(client, userDir)
	if !filepath.IsAbs(profileDir) {
		return "", errAgentClientConfig
	}
	if err := os.MkdirAll(profileDir, 0700); err != nil {
		return "", err
	}
	unlock, err := lockAssistantFile(ctx, filepath.Join(profileDir, ".runway-mcp-registration.lock"))
	if err != nil {
		return "", err
	}
	defer unlock()
	// Ignore checkout-local MCP entries and hooks when changing a user profile.
	dir, err := os.MkdirTemp("", "runway-client-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	run := func(args ...string) (string, string, error) {
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "NO_COLOR=1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1")
		cmd.WaitDelay = time.Second
		var out, diagnostic agentRegistrationOutput
		cmd.Stdout, cmd.Stderr = &out, &diagnostic
		err := cmd.Run()
		if out.oversized || diagnostic.oversized {
			return "", "", errAgentClientConfig
		}
		return strings.TrimSpace(out.buf.String()), strings.TrimSpace(diagnostic.buf.String()), err
	}
	if client == "claude" {
		// Claude's add is create-only. Its get/list commands can execute an
		// existing entry for a health probe, so never use them for preflight.
		args := []string{"mcp", "add", "--scope", "user", "--transport", "stdio", buildinfo.MCPRegistrationName, "--", launch.Command}
		_, _, addErr := run(append(args, launch.Args...)...)
		entry, ok := savedRegistration(client, profileFile)
		if !ok {
			return "", errAgentClientConfig
		}
		if !entry.matches(launch) {
			return "", errAgentNameTaken
		}
		if addErr != nil {
			return "already_connected", nil
		}
		return "connected", nil
	}
	// Codex add replaces the whole entry. Only migrate a plain Runway build
	// entry when the user connects from the installed release.
	check := func() (bool, error) {
		out, diagnostic, err := run("mcp", "get", buildinfo.MCPRegistrationName, "--json")
		if err != nil {
			if diagnostic == "Error: No MCP server named '"+buildinfo.MCPRegistrationName+"' found." {
				return false, nil
			}
			return false, errAgentClientConfig
		}
		var existing struct {
			Name      string
			Enabled   *bool
			Transport agentClientEntry
		}
		if json.Unmarshal([]byte(out), &existing) != nil || existing.Name != buildinfo.MCPRegistrationName || existing.Enabled == nil {
			return false, errAgentClientConfig
		}
		if *existing.Enabled {
			if existing.Transport.matches(launch) {
				return true, nil
			}
			if canMigrateCodexRunway(profileDir, existing.Transport, launch) {
				return false, nil
			}
		}
		return false, errAgentNameTaken
	}
	exists, err := check()
	if err != nil {
		return "", err
	}
	if exists {
		return "already_connected", nil
	}
	args := []string{"mcp", "add", buildinfo.MCPRegistrationName, "--", launch.Command}
	if _, _, err = run(append(args, launch.Args...)...); err != nil {
		return "", errAgentClientConfig
	}
	if ok, err := check(); err != nil || !ok {
		return "", errAgentClientConfig
	}
	return "connected", nil
}

func canMigrateCodexRunway(profileDir string, entry agentClientEntry, launch localtools.MCPCommand) bool {
	if buildinfo.MCPRegistrationName != "runway" || !entry.plainStdio() || !localtools.IsPackagedMCPApp(launch.Command) {
		return false
	}
	checkout, buildOutput := localtools.WailsBuildCheckout(entry.Command)
	serverArgs := entry.Args
	if !buildOutput {
		if filepath.Base(entry.Command) != "go" || len(entry.Args) != 7 {
			return false
		}
		checkout = entry.Args[1]
		if !filepath.IsAbs(checkout) || filepath.Clean(checkout) != checkout ||
			!slices.Equal(entry.Args[:4], []string{"-C", checkout, "run", "./cmd/rancher-runway"}) {
			return false
		}
		serverArgs = entry.Args[4:]
	}
	workspaceArgs := []string{"mcp", "-repo", checkout}
	if !slices.Equal(serverArgs, workspaceArgs) && !slices.Equal(serverArgs, []string{"mcp"}) {
		return false
	}
	if !slices.Equal(launch.Args, []string{"mcp"}) && !slices.Equal(launch.Args, workspaceArgs) {
		return false
	}
	// The client's get command omits some profile settings. Only replace the
	// exact two fields Runway originally registered, including their values.
	data, err := os.ReadFile(filepath.Join(profileDir, "config.toml"))
	var profile struct {
		Servers map[string]map[string]any `toml:"mcp_servers"`
	}
	if err != nil || toml.Unmarshal(data, &profile) != nil {
		return false
	}
	saved := profile.Servers[buildinfo.MCPRegistrationName]
	args, ok := saved["args"].([]any)
	if !ok || len(saved) != 2 || saved["command"] != entry.Command || len(args) != len(entry.Args) {
		return false
	}
	for i, arg := range args {
		if arg != entry.Args[i] {
			return false
		}
	}
	return true
}
