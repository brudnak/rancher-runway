package localtools

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
)

type MCPCommand struct {
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

// MCPServerCommand returns a persistent launcher even if the panel itself
// was launched with go run or a temporary Go test executable.
func MCPServerCommand(executable, root string, useAppWorkspace bool) MCPCommand {
	args := []string{"mcp", "-repo", root}
	if useAppWorkspace && filepath.Base(filepath.Dir(executable)) == "MacOS" {
		// A source-based app and a packaged app opened on an explicit
		// checkout must reconnect to that checkout from an unrelated cwd.
		config, err := os.UserConfigDir()
		if root == "" || err == nil && filepath.Clean(root) == filepath.Join(config, "Rancher Runway", "workspace") {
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
	if temporary {
		goBin, err := Resolve("go")
		if err != nil {
			goBin = "go"
			if path := filepath.Join("/usr/local/go/bin", goBin); isExecutable(path) {
				goBin = path
			}
		}
		return MCPCommand{goBin, append([]string{"-C", root, "run", "./cmd/rancher-runway"}, args...)}
	}
	return MCPCommand{executable, args}
}

func isExecutable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0
}
