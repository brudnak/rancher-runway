package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func containedRegularFile(workspace, name string) (string, error) {
	if strings.TrimSpace(name) == "" {
		return "", errors.New("path is empty")
	}
	workspaceAbs, err := filepath.Abs(workspace)
	if err != nil {
		return "", fmt.Errorf("resolve workspace: %w", err)
	}
	workspaceResolved, err := filepath.EvalSymlinks(workspaceAbs)
	if err != nil {
		return "", fmt.Errorf("resolve workspace symlinks: %w", err)
	}
	info, err := os.Stat(workspaceResolved)
	if err != nil || !info.IsDir() {
		return "", errors.New("workspace is not a directory")
	}

	candidate := name
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(workspaceAbs, candidate)
	}
	candidate, err = filepath.Abs(candidate)
	if err != nil {
		return "", fmt.Errorf("resolve path: %w", err)
	}
	if !isWithin(workspaceAbs, candidate) {
		return "", errors.New("path escapes workspace")
	}
	candidateResolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", fmt.Errorf("resolve path symlinks: %w", err)
	}
	if !isWithin(workspaceResolved, candidateResolved) {
		return "", errors.New("resolved path escapes workspace")
	}
	info, err = os.Stat(candidateResolved)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("path is not a regular file")
	}
	return candidateResolved, nil
}

func isWithin(root, candidate string) bool {
	rel, err := filepath.Rel(root, candidate)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func ensurePlainDirectory(path string) error {
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return errors.New("existing schema path is not a plain directory")
		}
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	return os.Mkdir(path, 0o755)
}

func writeArtifact(outputDir string, metadataData, resultsData []byte) error {
	if info, err := os.Lstat(outputDir); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return errors.New("output directory is not a plain directory")
		}
	} else if os.IsNotExist(err) {
		if err := os.MkdirAll(outputDir, 0o755); err != nil {
			return fmt.Errorf("create output directory: %w", err)
		}
	} else {
		return fmt.Errorf("inspect output directory: %w", err)
	}
	if err := atomicWrite(filepath.Join(outputDir, resultsName), resultsData, 0o600); err != nil {
		return err
	}
	if err := atomicWrite(filepath.Join(outputDir, metadataName), metadataData, 0o600); err != nil {
		return err
	}
	return nil
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return fmt.Errorf("refusing to replace non-regular file %q", path)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".qase-report-input-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(mode); err != nil {
		temporary.Close()
		return err
	}
	if _, err := temporary.Write(data); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return err
	}
	return nil
}

func readRegularNoSymlink(path string, maximum int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, errors.New("input is not a plain regular file")
	}
	if info.Size() > maximum {
		return nil, fmt.Errorf("input exceeds %d bytes", maximum)
	}
	return os.ReadFile(path)
}

func writeGitHubOutputs(path string, meta metadata) error {
	if path == "" {
		return nil
	}
	values := map[string]string{
		"enabled":       strconv.FormatBool(meta.Enabled),
		"result_count":  strconv.Itoa(meta.ResultCount),
		"source_url":    meta.SourceURL,
		"test_run_name": meta.Title,
		"title":         meta.Title,
	}
	keys := []string{"enabled", "test_run_name", "title", "source_url", "result_count"}
	var output strings.Builder
	for _, key := range keys {
		value := values[key]
		if strings.ContainsAny(value, "\r\n") {
			return fmt.Errorf("unsafe newline in GitHub output %q", key)
		}
		fmt.Fprintf(&output, "%s=%s\n", key, value)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open GitHub output: %w", err)
	}
	if _, err := io.WriteString(file, output.String()); err != nil {
		file.Close()
		return fmt.Errorf("write GitHub output: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close GitHub output: %w", err)
	}
	return nil
}
