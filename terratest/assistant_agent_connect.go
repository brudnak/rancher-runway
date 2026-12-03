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

	"github.com/brudnak/ha-rancher-rke2/internal/localtools"
)

var errAgentNameTaken = errors.New("A different or customized server named runway already exists. Review that entry in your AI client's MCP settings.")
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
	Type    string            `json:"type"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
	EnvVars []string          `json:"env_vars"`
	Cwd     string            `json:"cwd"`
}

func (entry agentClientEntry) matches(launch localtools.MCPCommand) bool {
	return entry.Type == "stdio" && entry.Command == launch.Command && slices.Equal(entry.Args, launch.Args) && len(entry.Env) == 0 && len(entry.EnvVars) == 0 && entry.Cwd == ""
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

func connectAgentClient(ctx context.Context, client, userDir, bin string, launch localtools.MCPCommand) (string, error) {
	// Put the advisory lock beside the actual client profile so independent
	// Runway windows and workspaces serialize their check/add operation.
	profileDir := os.Getenv("CODEX_HOME")
	if profileDir == "" {
		profileDir = filepath.Join(userDir, ".codex")
	}
	claudeFile := ""
	if client == "claude" {
		profileDir = os.Getenv("CLAUDE_CONFIG_DIR")
		if profileDir == "" {
			profileDir = filepath.Join(userDir, ".claude")
			claudeFile = filepath.Join(userDir, ".claude.json")
		} else {
			claudeFile = filepath.Join(profileDir, ".claude.json")
		}
	}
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
		args := []string{"mcp", "add", "--scope", "user", "--transport", "stdio", "runway", "--", launch.Command}
		_, _, addErr := run(append(args, launch.Args...)...)
		file, err := os.Open(claudeFile)
		if err != nil {
			return "", errAgentClientConfig
		}
		defer file.Close()
		var cfg struct {
			Servers struct {
				Runway *agentClientEntry `json:"runway"`
			} `json:"mcpServers"`
		}
		if json.NewDecoder(io.LimitReader(file, 16<<20)).Decode(&cfg) != nil || cfg.Servers.Runway == nil {
			return "", errAgentClientConfig
		}
		if !cfg.Servers.Runway.matches(launch) {
			return "", errAgentNameTaken
		}
		if addErr != nil {
			return "already_connected", nil
		}
		return "connected", nil
	}
	// Codex add may replace an existing name. Only its explicit missing-name
	// reply permits a write; an unreadable or malformed profile fails closed.
	check := func() (bool, error) {
		out, diagnostic, err := run("mcp", "get", "runway", "--json")
		if err != nil {
			if diagnostic == "Error: No MCP server named 'runway' found." {
				return false, nil
			}
			return false, errAgentClientConfig
		}
		var existing struct {
			Name      string
			Enabled   *bool
			Transport agentClientEntry
		}
		if json.Unmarshal([]byte(out), &existing) != nil || existing.Name != "runway" || existing.Enabled == nil {
			return false, errAgentClientConfig
		}
		if !*existing.Enabled || !existing.Transport.matches(launch) {
			return false, errAgentNameTaken
		}
		return true, nil
	}
	exists, err := check()
	if err != nil {
		return "", err
	}
	if exists {
		return "already_connected", nil
	}
	args := []string{"mcp", "add", "runway", "--", launch.Command}
	if _, _, err = run(append(args, launch.Args...)...); err != nil {
		return "", errAgentClientConfig
	}
	if ok, err := check(); err != nil || !ok {
		return "", errAgentClientConfig
	}
	return "connected", nil
}
