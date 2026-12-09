package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestNativeWorkspacePickerKeyboard(t *testing.T) {
	dir := t.TempDir()
	executable := filepath.Join(dir, "picker-smoke")
	moduleCache := os.Getenv("SWIFT_MODULECACHE_PATH")
	if moduleCache == "" {
		moduleCache = filepath.Join(dir, "modules")
	}
	build := exec.Command("xcrun", "--sdk", "macosx", "swiftc", "-parse-as-library",
		"-module-cache-path", moduleCache, "-o", executable,
		"../macos/WorkspacePicker.swift", "../macos/tests/WorkspacePickerSmoke.swift")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("compile native picker smoke test: %v\n%s", err, output)
	}
	if output, err := exec.Command(executable).CombinedOutput(); err != nil {
		t.Fatalf("native picker keyboard flow: %v\n%s", err, output)
	}
}
