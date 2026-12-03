package test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestAgentConnectionFindsInstalledClientOutsidePath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX executable permissions")
	}
	userDir := t.TempDir()
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	makeExecutable := func(path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	claude := filepath.Join(userDir, ".local", "bin", "claude")
	makeExecutable(claude)
	if got := agentClientCommands(userDir)["claude"]; got != claude {
		t.Fatalf("want native Claude install %q, got %q", claude, got)
	}
	if runtime.GOOS == "darwin" {
		codex := filepath.Join(userDir, "Applications", "ChatGPT.app", "Contents", "Resources", "codex-cli", "bin", "codex")
		makeExecutable(codex)
		// A separately installed CLI takes precedence over the app bundle.
		// Skip the fallback assertion on systems that already provide that CLI.
		standalone := firstAgentExecutable([]string{"/opt/homebrew/bin/codex", "/usr/local/bin/codex"})
		if got := agentClientCommands(userDir)["codex"]; standalone == "" && got != codex {
			t.Fatalf("want bundled Codex %q, got %q", codex, got)
		}
	}
	preferred := filepath.Join(bin, "claude")
	makeExecutable(preferred)
	if got := agentClientCommands(userDir)["claude"]; got != preferred {
		t.Fatalf("want PATH-provided client %q, got %q", preferred, got)
	}
	if got := firstAgentExecutable([]string{filepath.Join(bin, "missing"), bin}); got != "" {
		t.Fatalf("advertised unavailable executable %q", got)
	}
}
