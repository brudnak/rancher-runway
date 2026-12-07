package test

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func issuePackageGitSafeRelative(value string) bool {
	if value == "" || len(value) > 2048 || strings.ContainsAny(value, "\\\x00\r\n") || path.IsAbs(value) || path.Clean(value) != value {
		return false
	}
	for _, part := range strings.Split(value, "/") {
		if part == "." || part == ".." || part == ".git" || strings.HasPrefix(part, "-") {
			return false
		}
	}
	return true
}

func issuePackageGitCheckPath(base, relative string, required bool) error {
	if !issuePackageGitSafeRelative(filepath.ToSlash(relative)) {
		return fmt.Errorf("unsafe managed repository path")
	}
	current := base
	if info, err := os.Lstat(current); err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("managed repository directory is unavailable or is a link")
	}
	pieces := strings.Split(relative, string(filepath.Separator))
	for i, part := range pieces {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if os.IsNotExist(err) && !required {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("repository paths cannot pass through symbolic links")
		}
		if i < len(pieces)-1 && !info.IsDir() {
			return fmt.Errorf("repository parent is not a directory")
		}
	}
	return nil
}

func issuePackageGitSafeDirectory(base, relative string) error {
	if err := issuePackageGitCheckPath(base, filepath.FromSlash(relative), false); err != nil {
		return err
	}
	return os.MkdirAll(filepath.Join(base, filepath.FromSlash(relative)), 0700)
}

// Only clone-created configuration is allowed inside this managed checkout.
// In particular .gitattributes cannot activate a configured filter executable.
func issuePackageGitCheckConfig(checkout string) error {
	gitDir := filepath.Join(checkout, ".git")
	info, err := os.Lstat(gitDir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("managed Git metadata is unavailable or is a link")
	}
	raw, err := issuePackageReadBounded(filepath.Join(gitDir, "config"), 128<<10)
	if err != nil {
		return fmt.Errorf("managed Git configuration is unavailable")
	}
	section := ""
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			section = strings.ToLower(line)
			if section != "[core]" && section != "[remote \"origin\"]" && !strings.HasPrefix(section, "[branch \"") {
				return fmt.Errorf("managed checkout contains unsupported Git configuration; no repository command was run")
			}
			continue
		}
		key, _, ok := strings.Cut(line, "=")
		key = strings.ToLower(strings.TrimSpace(key))
		if !ok {
			return fmt.Errorf("managed checkout contains unsupported Git configuration")
		}
		allowed := false
		switch {
		case section == "[core]":
			allowed = packageEnum(key, "repositoryformatversion", "filemode", "bare", "logallrefupdates", "ignorecase", "precomposeunicode")
		case section == "[remote \"origin\"]":
			allowed = packageEnum(key, "url", "fetch")
		case strings.HasPrefix(section, "[branch \""):
			allowed = packageEnum(key, "remote", "merge")
		}
		if !allowed {
			return fmt.Errorf("managed checkout contains unsupported Git configuration; no repository command was run")
		}
	}
	if scanner.Err() != nil {
		return fmt.Errorf("managed Git configuration exceeds its line limit")
	}
	return nil
}

func issuePackageGitCheckBaseline(checkout string, desired map[string][]byte, baselines, pending map[string]string) error {
	for name, content := range desired {
		if err := issuePackageGitCheckPath(checkout, filepath.FromSlash(name), false); err != nil {
			return err
		}
		current, err := issuePackageReadBounded(filepath.Join(checkout, filepath.FromSlash(name)), 8<<20)
		exists := err == nil
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		currentDigest := ""
		if exists {
			currentDigest = issuePackageDigest(current)
		}
		// Identical content needs no overwrite and is safe even on a first save.
		if exists && currentDigest == issuePackageDigest(content) {
			continue
		}
		if exists && pending[name] != "" && currentDigest == pending[name] {
			continue
		}
		baseline, known := baselines[name]
		if (!known && exists) || (known && currentDigest != baseline) {
			return fmt.Errorf("repository Markdown changed at %s; pull and import the current file before reviewing a save", name)
		}
	}
	return nil
}

func issuePackageGitCheckPending(checkout, porcelain string, pending map[string]string) error {
	for _, record := range strings.Split(porcelain, "\x00") {
		if record == "" {
			continue
		}
		if len(record) < 4 || record[2] != ' ' || strings.ContainsAny(record[:2], "RCDU!") {
			return fmt.Errorf("unowned checkout changes")
		}
		name := record[3:]
		digest, owned := pending[name]
		if !owned || !issuePackageGitSafeRelative(name) {
			return fmt.Errorf("unowned checkout changes")
		}
		if err := issuePackageGitCheckPath(checkout, filepath.FromSlash(name), true); err != nil {
			return err
		}
		raw, err := issuePackageReadBounded(filepath.Join(checkout, filepath.FromSlash(name)), 8<<20)
		if err != nil || issuePackageDigest(raw) != digest {
			return fmt.Errorf("pending repository writing changed outside Runway")
		}
	}
	return nil
}
