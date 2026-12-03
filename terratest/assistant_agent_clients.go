package test

import (
	"os/exec"
	"path/filepath"
	"runtime"
)

func agentClientCommands(userDir string) map[string]string {
	appDirs := []string{}
	if runtime.GOOS == "darwin" {
		if userDir != "" {
			appDirs = append(appDirs, filepath.Join(userDir, "Applications"))
		}
		appDirs = append(appDirs, "/Applications")
	}
	commands := map[string]string{}
	for _, name := range []string{"codex", "claude"} {
		candidates := []string{name}
		if userDir != "" {
			candidates = append(candidates, filepath.Join(userDir, ".local", "bin", name))
		}
		if runtime.GOOS == "darwin" {
			candidates = append(candidates, "/opt/homebrew/bin/"+name, "/usr/local/bin/"+name)
		}
		if name == "codex" {
			for _, dir := range appDirs {
				// Use the launchers at stable bundle paths across app updates.
				candidates = append(candidates,
					filepath.Join(dir, "ChatGPT.app", "Contents", "Resources", "codex-cli", "bin", "codex"),
					filepath.Join(dir, "Codex.app", "Contents", "Resources", "codex"))
			}
		}
		if path := firstAgentExecutable(candidates); path != "" {
			commands[name] = path
		}
	}
	return commands
}

func firstAgentExecutable(candidates []string) string {
	for _, candidate := range candidates {
		if path, err := exec.LookPath(candidate); err == nil && filepath.IsAbs(path) {
			return path
		}
	}
	return ""
}
