package test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/brudnak/ha-rancher-rke2/internal/buildinfo"
	"github.com/brudnak/ha-rancher-rke2/internal/localtools"
)

func agentRegistrationRequest(h http.Handler, token, method, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/assistant/connection", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Control-Panel-Token", token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAgentRegistrationHTTP(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses a POSIX CLI")
	}
	root := t.TempDir()
	bin := filepath.Join(root, "mock cli")
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("RUNWAY_CLIENT_FIXTURE", root)
	t.Setenv("CODEX_HOME", filepath.Join(root, "codex-profile"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(root, "claude-profile"))
	t.Setenv("TMPDIR", root)
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(bin, "codex"), []byte(`#!/bin/sh
case "$*" in
  'mcp get runway --json')
    if test -f "$RUNWAY_CLIENT_FIXTURE/broken"; then printf '%s\n' 'private-config-sentinel' >&2; exit 2; fi
    if test -f "$CODEX_HOME/entry"; then cat "$CODEX_HOME/entry"; else printf "%s\n" "Error: No MCP server named 'runway' found." >&2; exit 1; fi ;;
  'mcp add runway -- '*)
    printf '%s\n' "$@" >> "$RUNWAY_CLIENT_FIXTURE/codex-log"
    pwd > "$RUNWAY_CLIENT_FIXTURE/cwd"
    cp "$RUNWAY_CLIENT_FIXTURE/codex-entry" "$CODEX_HOME/entry";;
  *) exit 3 ;;
esac
`))
	write(filepath.Join(bin, "claude"), []byte(`#!/bin/sh
case "$*" in
  'mcp add --scope user --transport stdio runway -- '*)
    if test -f "$CLAUDE_CONFIG_DIR/.claude.json"; then echo 'MCP server runway already exists in user config' >&2; exit 1; fi
    printf '%s\n' "$@" >> "$RUNWAY_CLIENT_FIXTURE/claude-log"
    cp "$RUNWAY_CLIENT_FIXTURE/claude-entry" "$CLAUDE_CONFIG_DIR/.claude.json";;
  *) printf '%s\n' 'unexpected command' >> "$RUNWAY_CLIENT_FIXTURE/unexpected"; exit 3 ;;
esac
`))
	p := &localControlPanel{repoRoot: filepath.Join(root, "space and 'quotes'"), token: "private"}
	h := p.handler()
	rec := agentRegistrationRequest(h, p.token, http.MethodGet, "")
	var launch localtools.MCPCommand
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &launch) != nil || launch.Command == "" {
		t.Fatalf("could not load launcher: %s", rec.Body.String())
	}
	if rec := agentRegistrationRequest(h, "", http.MethodPost, `{"client":"codex"}`); rec.Code != 401 {
		t.Fatalf("unauthorized request = %d", rec.Code)
	}
	for _, req := range []string{`{"client":"other"}`, `{"client":"codex","command":"override"}`, `{"client":"codex"}{}`, strings.Repeat(" ", 2000) + `{"client":"codex"}`} {
		if rec := agentRegistrationRequest(h, p.token, http.MethodPost, req); rec.Code != 400 {
			t.Fatalf("invalid request = %d", rec.Code)
		}
	}
	transport := agentRow{"type": "stdio", "command": launch.Command, "args": launch.Args}
	codex, _ := json.Marshal(agentRow{"name": "runway", "enabled": true, "transport": transport})
	claude, _ := json.Marshal(agentRow{"mcpServers": agentRow{"runway": transport}})
	write(filepath.Join(root, "codex-entry"), codex)
	write(filepath.Join(root, "claude-entry"), claude)
	for _, client := range []string{"codex", "claude"} {
		body := `{"client":"` + client + `"}`
		results := make(chan string, 2)
		var wg sync.WaitGroup
		for range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				resp := agentRegistrationRequest(h, p.token, http.MethodPost, body)
				var reply struct{ Status string }
				if resp.Code != http.StatusOK || json.Unmarshal(resp.Body.Bytes(), &reply) != nil {
					results <- resp.Body.String()
					return
				}
				results <- reply.Status
			}()
		}
		wg.Wait()
		close(results)
		seen := map[string]int{}
		for status := range results {
			seen[status]++
		}
		if seen["connected"] != 1 || seen["already_connected"] != 1 {
			t.Fatalf("%s concurrent registration = %#v", client, seen)
		}
		flags := []string{"mcp", "add", "runway", "--"}
		path := filepath.Join(os.Getenv("CODEX_HOME"), "entry")
		conflict := []byte(`{"name":"runway","enabled":true,"transport":{"type":"stdio","command":"private-config-sentinel"}}`)
		if client == "claude" {
			flags = []string{"mcp", "add", "--scope", "user", "--transport", "stdio", "runway", "--"}
			path = filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), ".claude.json")
			conflict = []byte(`{"mcpServers":{"runway":{"type":"http","url":"private-config-sentinel"}}}`)
		}
		log, err := os.ReadFile(filepath.Join(root, client+"-log"))
		if err != nil {
			t.Fatal(err)
		}
		want := append(append(flags, launch.Command), launch.Args...)
		if got := strings.Split(strings.TrimSpace(string(log)), "\n"); !slices.Equal(got, want) {
			t.Fatalf("%s add arguments = %#v, want %#v", client, got, want)
		}
		write(path, conflict)
		res := agentRegistrationRequest(h, p.token, http.MethodPost, body)
		if res.Code != 409 || strings.Contains(res.Body.String(), "private-config-sentinel") {
			t.Fatalf("%s conflict: %d %s", client, res.Code, res.Body.String())
		}
		after, _ := os.ReadFile(path)
		if !bytes.Equal(conflict, after) {
			t.Fatal("pre-existing client entry was replaced")
		}
	}
	write(filepath.Join(root, "broken"), nil)
	res := agentRegistrationRequest(h, p.token, http.MethodPost, `{"client":"codex"}`)
	if res.Code != 502 || strings.Contains(res.Body.String(), "private-config-sentinel") {
		t.Fatalf("unexpected CLI failure response: %d %s", res.Code, res.Body.String())
	}
	if _, err := os.Stat(filepath.Join(root, "unexpected")); !os.IsNotExist(err) {
		t.Fatal("Claude received an inspection command")
	}
	cwd, _ := os.ReadFile(filepath.Join(root, "cwd"))
	if dir := strings.TrimSpace(string(cwd)); dir == "" || dir == p.repoRoot {
		t.Fatalf("used project working directory %q", dir)
	}
}

func TestAgentRegistrationInstalledClients(t *testing.T) {
	if os.Getenv("RUNWAY_TEST_MCP_REGISTRATION") != "1" {
		t.Skip("opt in to real client CLI integration using temporary profiles")
	}
	userDir, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	clients := agentClientCommands(userDir)
	for _, client := range []string{"codex", "claude"} {
		t.Run(client, func(t *testing.T) {
			if clients[client] == "" {
				t.Skip("client unavailable")
			}
			profile := t.TempDir()
			t.Setenv("CLAUDE_CONFIG_DIR", profile)
			t.Setenv("CODEX_HOME", profile)
			p := &localControlPanel{repoRoot: filepath.Join(profile, "source checkout"), token: "private"}
			for _, want := range []string{"connected", "already_connected"} {
				res := agentRegistrationRequest(p.handler(), p.token, http.MethodPost, `{"client":"`+client+`"}`)
				var got struct{ Status string }
				if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &got) != nil || got.Status != want {
					t.Fatalf("wanted %s, got %d %s", want, res.Code, res.Body.String())
				}
			}
		})
	}
}

func TestConnectCodexMigratesGeneratedBuildEntry(t *testing.T) {
	profile := t.TempDir()
	t.Setenv("CODEX_HOME", profile)
	checkout := filepath.Join(profile, "QA checkout")
	bundleExe := "Rancher Runway.app/Contents/MacOS/Rancher Runway"
	installed := filepath.Join(profile, "Applications", buildinfo.DesktopName+".app", "Contents", "MacOS", "Rancher Runway")
	marker := filepath.Join(filepath.Dir(installed), "../Resources/runtime/.rancher-runway-runtime-version")
	for _, path := range []string{installed, marker} {
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("2.0.0"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	build := filepath.Join(checkout, "desktop/wails/build/bin", bundleExe)
	args := []string{"mcp", "-repo", checkout}
	entry := agentClientEntry{Type: "stdio", Command: build, Args: args}
	launch := localtools.MCPCommand{Command: installed, Args: []string{"mcp"}}
	config := "[mcp_servers.runway]\ncommand = '" + build + "'\nargs = ['mcp', '-repo', '" + checkout + "']\n"
	save := func(value string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(profile, "config.toml"), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	save(config)
	if !agentClientConfigured("codex", profile, localtools.MCPCommand{Command: build, Args: args}) {
		t.Fatal("existing Codex launcher should appear as configured")
	}
	if agentClientConfigured("codex", profile, launch) {
		t.Fatal("a different launcher was reported as configured")
	}
	if !canMigrateCodexRunway(profile, entry, launch) {
		t.Fatal("release could not migrate the generated checkout entry")
	}
	if canMigrateCodexRunway(profile, entry, localtools.MCPCommand{Command: installed, Args: []string{"mcp", "-repo", profile}}) {
		t.Fatal("migrated to a different explicit checkout")
	}
	for _, extra := range []string{"enabled_tools = []", "enabled = false", "env = { X = 'custom' }"} {
		save(config + extra + "\n")
		if canMigrateCodexRunway(profile, entry, launch) {
			t.Fatalf("migrated a customized profile with %s", extra)
		}
	}
	entry.Command = "/usr/local/go/bin/go"
	entry.Args = append([]string{"-C", checkout, "run", "./cmd/rancher-runway"}, args...)
	quotedArgs, err := json.Marshal(entry.Args)
	if err != nil {
		t.Fatal(err)
	}
	save("[mcp_servers.runway]\ncommand = '" + entry.Command + "'\nargs = " + string(quotedArgs) + "\n")
	if !canMigrateCodexRunway(profile, entry, launch) {
		t.Fatal("release could not migrate a generated Go launcher")
	}

	if os.Getenv("RUNWAY_TEST_MCP_REGISTRATION") == "1" {
		userDir, err := os.UserHomeDir()
		if err != nil {
			t.Fatal(err)
		}
		if bin := agentClientCommands(userDir)["codex"]; bin != "" {
			for _, want := range []string{"connected", "already_connected"} {
				got, err := connectAgentClient(t.Context(), "codex", userDir, bin, launch)
				if err != nil || got != want {
					t.Fatalf("Codex migration returned %q, %v; want %q", got, err, want)
				}
			}
		}
	}
}
