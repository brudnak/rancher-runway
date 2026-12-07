package runwayagent

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/brudnak/ha-rancher-rke2/internal/buildinfo"
	"github.com/brudnak/ha-rancher-rke2/internal/localtools"
)

func TestConfigRegistersOnlyThisBuild(t *testing.T) {
	root := t.TempDir()
	var out bytes.Buffer
	if err := Run([]string{"mcp", "-repo", root, "config"}, func(path string) (string, error) {
		return path, nil
	}, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Servers map[string]localtools.MCPCommand `json:"mcpServers"`
	}
	if err := json.Unmarshal(out.Bytes(), &cfg); err != nil {
		t.Fatal(err)
	}
	want := "runway"
	if buildinfo.DesktopName == "Rancher Runway Preview" {
		want = "runway-preview"
	}
	if len(cfg.Servers) != 1 || cfg.Servers[want].Command == "" {
		t.Fatalf("unexpected MCP servers: %v", cfg.Servers)
	}
}
