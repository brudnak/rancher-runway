package localtools

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/brudnak/ha-rancher-rke2/internal/buildinfo"
)

func TestMCPLauncherPreservesWorkspaceOnReconnect(t *testing.T) {
	const root = "/tmp/QA checkout"
	const app = "/Applications/Rancher Runway.app/Contents/MacOS/Rancher Runway"
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	managed := filepath.Join(config, buildinfo.DesktopName, "workspace")
	goRun := []string{"-C", root, "run"}
	if buildinfo.MCPRegistrationName == "runway-preview" {
		goRun = append(goRun, "-tags", "runway_preview")
	}
	goRun = append(goRun, "./cmd/rancher-runway", "mcp", "-repo")
	for _, tc := range []struct {
		exe, root string
		auto      bool
		args      []string
	}{
		{app, managed, true, []string{"mcp"}},
		{app, root, true, []string{"mcp", "-repo", root}},
		{app, managed, false, []string{"mcp", "-repo", managed}},
		{root + "/desktop/wails/build/bin/" + appExecutable, "", true, append(slices.Clone(goRun), root)},
		{root + "/desktop/wails/build/bin/" + appExecutable, managed, true, append(slices.Clone(goRun), managed)},
		{"/usr/local/bin/rancher-runway", root, true, []string{"mcp", "-repo", root}},
		{"/tmp/go-build1234/b001/exe/rancher-runway", root, true, append(slices.Clone(goRun), root)},
	} {
		r := MCPServerCommand(tc.exe, tc.root, tc.auto)
		if !slices.Equal(r.Args, tc.args) || r.Command == "" {
			t.Error(r, tc)
		}
	}
}
