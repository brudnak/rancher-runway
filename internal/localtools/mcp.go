package localtools

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"

	"github.com/brudnak/ha-rancher-rke2/internal/buildinfo"
)

type MCPCommand struct {
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

const appExecutable = "Rancher Runway.app/Contents/MacOS/Rancher Runway"

// WailsBuildCheckout recognizes the bundle produced by make app.
func WailsBuildCheckout(executable string) (string, bool) {
	root, ok := strings.CutSuffix(executable, "/desktop/wails/build/bin/"+appExecutable)
	return root, ok && filepath.IsAbs(root) && filepath.Clean(root) == root
}

// MCPServerCommand returns a persistent launcher even if the panel itself
// was launched with go run or a temporary Go test executable.
func MCPServerCommand(executable, root string, useAppWorkspace bool) MCPCommand {
	checkout, buildOutput := WailsBuildCheckout(executable)
	if buildOutput && root == "" {
		root = checkout
	}
	args := []string{"mcp", "-repo", root}
	if useAppWorkspace && !buildOutput && filepath.Base(filepath.Dir(executable)) == "MacOS" {
		// A source-based app and a packaged app opened on an explicit
		// checkout must reconnect to that checkout from an unrelated cwd.
		config, err := os.UserConfigDir()
		if root == "" || err == nil && filepath.Clean(root) == filepath.Join(config, buildinfo.DesktopName, "workspace") {
			return MCPCommand{executable, []string{"mcp"}}
		}
	}
	name := filepath.Base(executable)
	temporary := strings.HasSuffix(name, ".test") || name == "rancher-runway-lifecycle"
	for _, part := range strings.Split(filepath.ToSlash(executable), "/") {
		if strings.HasPrefix(part, "go-build") && len(part) > len("go-build") && strings.Trim(part[len("go-build"):], "0123456789") == "" {
			temporary = true
		}
	}
	// A cached Go executable can also be named by its content hash.
	if hash, ok := strings.CutSuffix(name, "-d"); ok && len(hash) == 64 {
		if _, err := hex.DecodeString(hash); err == nil {
			temporary = true
		}
	}
	if temporary || buildOutput {
		if !buildOutput {
			checkout = root
		}
		goBin, err := Resolve("go")
		if err != nil {
			goBin = "go"
			if path := filepath.Join("/usr/local/go/bin", goBin); isExecutable(path) {
				goBin = path
			}
		}
		goArgs := []string{"-C", checkout, "run"}
		if buildinfo.MCPRegistrationName == "runway-preview" {
			goArgs = append(goArgs, "-tags", "runway_preview")
		}
		goArgs = append(goArgs, "./cmd/rancher-runway")
		return MCPCommand{goBin, append(goArgs, args...)}
	}
	return MCPCommand{executable, args}
}

func IsPackagedMCPApp(executable string) bool {
	const packagedExecutable = buildinfo.DesktopName + ".app/Contents/MacOS/Rancher Runway"
	if !strings.HasSuffix(executable, "/"+packagedExecutable) || !isExecutable(executable) {
		return false
	}
	marker := filepath.Join(filepath.Dir(executable), "..", "Resources", "runtime", ".rancher-runway-runtime-version")
	info, err := os.Stat(marker)
	return err == nil && info.Mode().IsRegular()
}

func isExecutable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0
}
