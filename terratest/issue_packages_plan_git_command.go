package test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type issuePackageGitCommand struct {
	Directory string   `json:"directory"`
	Args      []string `json:"args"`
	Display   string   `json:"display"`
	Condition string   `json:"condition,omitempty"`
	step      string
}

type issuePackageGitRunResult struct {
	Output   string
	ExitCode int
}

type issuePackageGitRunner func(context.Context, string, []string) (issuePackageGitRunResult, error)

func issuePackageGitQuote(value string) string {
	if regexp.MustCompile(`^[A-Za-z0-9_./:=@+-]+$`).MatchString(value) {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func (g *issuePackageGitService) command(dir, step string, args ...string) issuePackageGitCommand {
	// These settings also apply to clone: repository hooks, submodules, local
	// protocols and file-system monitor commands cannot execute through this flow.
	prefix := []string{"-c", "core.hooksPath=" + filepath.Join(g.storageRoot(), "disabled-hooks"), "-c", "core.fsmonitor=false", "-c", "submodule.recurse=false", "-c", "protocol.file.allow=never", "-c", "protocol.ext.allow=never", "-c", "init.templateDir="}
	prefix = append(prefix, issuePackageGitIdentityArgs()...)
	args = append(prefix, args...)
	display := []string{"git"}
	for _, arg := range args {
		display = append(display, issuePackageGitQuote(arg))
	}
	return issuePackageGitCommand{Directory: dir, Args: args, Display: strings.Join(display, " "), step: step}
}

type issuePackageGitOutput struct {
	mu   sync.Mutex
	data []byte
}

func (w *issuePackageGitOutput) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	remaining := (64 << 10) - len(w.data)
	if remaining > len(p) {
		remaining = len(p)
	}
	if remaining > 0 {
		w.data = append(w.data, p[:remaining]...)
	}
	return len(p), nil
}

func runIssuePackageGit(ctx context.Context, dir string, args []string) (issuePackageGitRunResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	// Do not inherit a caller's GIT_DIR, index, trace sink, or injected config.
	for _, value := range os.Environ() {
		key, _, _ := strings.Cut(value, "=")
		if !strings.HasPrefix(key, "GIT_") {
			cmd.Env = append(cmd.Env, value)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull, "GIT_CEILING_DIRECTORIES="+dir, "GIT_SSH_COMMAND=ssh -o BatchMode=yes -o StrictHostKeyChecking=yes")
	output := &issuePackageGitOutput{}
	cmd.Stdout = output
	cmd.Stderr = output
	cmd.WaitDelay = 3 * time.Second
	err := cmd.Run()
	result := issuePackageGitRunResult{Output: string(output.data)}
	if ctx.Err() != nil {
		return result, fmt.Errorf("repository command timed out or was cancelled")
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		result.ExitCode = exitErr.ExitCode()
		return result, nil
	}
	if err != nil {
		return result, fmt.Errorf("Git could not start; check that Git is installed and local credentials are configured")
	}
	return result, nil
}

// Read only identity values from ordinary local config. Includes, aliases,
// filters, URL rewrites, executable helpers and conditional config are ignored.
func issuePackageGitIdentityArgs() []string {
	values := map[string]string{}
	home, err := os.UserHomeDir()
	if err == nil {
		configRoot := os.Getenv("XDG_CONFIG_HOME")
		if configRoot == "" {
			configRoot = filepath.Join(home, ".config")
		}
		for _, file := range []string{filepath.Join(configRoot, "git", "config"), filepath.Join(home, ".gitconfig")} {
			raw, err := issuePackageReadBounded(file, 256<<10)
			if err != nil {
				continue
			}
			section := ""
			scanner := bufio.NewScanner(bytes.NewReader(raw))
			for scanner.Scan() {
				line := strings.TrimSpace(scanner.Text())
				if strings.HasPrefix(line, "[") {
					section = strings.ToLower(line)
					continue
				}
				if section != "[user]" {
					continue
				}
				key, value, ok := strings.Cut(line, "=")
				key = strings.ToLower(strings.TrimSpace(key))
				if !ok || (key != "name" && key != "email") {
					continue
				}
				value = strings.TrimSpace(value)
				if strings.HasPrefix(value, "\"") {
					decoded, err := strconv.Unquote(value)
					if err != nil {
						continue
					}
					value = decoded
				} else {
					for _, marker := range []string{" #", " ;"} {
						if i := strings.Index(value, marker); i >= 0 {
							value = strings.TrimSpace(value[:i])
						}
					}
				}
				if packageText(value, 240, true) && !strings.ContainsAny(value, "\r\n") {
					values[key] = value
				}
			}
		}
	}
	args := []string{}
	for _, key := range []string{"name", "email"} {
		if values[key] != "" {
			args = append(args, "-c", "user."+key+"="+values[key])
		}
	}
	switch runtime.GOOS {
	case "darwin":
		args = append(args, "-c", "credential.helper=osxkeychain")
	case "windows":
		args = append(args, "-c", "credential.helper=manager")
	default:
		args = append(args, "-c", "credential.helper=cache")
	}
	if gh, err := exec.LookPath("gh"); err == nil {
		if absolute, err := filepath.Abs(gh); err == nil {
			args = append(args, "-c", "credential.helper=!"+issuePackageGitQuote(absolute)+" auth git-credential")
		}
	}
	return args
}
