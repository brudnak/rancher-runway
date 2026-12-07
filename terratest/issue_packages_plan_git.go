package test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type issuePackageGitConnection struct {
	Repository string `json:"repository"`
	Branch     string `json:"branch"`
	WebURL     string `json:"webUrl"`
}

type issuePackageGitHistory struct {
	At        time.Time `json:"at"`
	Operation string    `json:"operation"`
	Status    string    `json:"status"`
	Summary   string    `json:"summary"`
	Commit    string    `json:"commit,omitempty"`
	URL       string    `json:"url,omitempty"`
}

type issuePackageGitCommit struct {
	Commit  string `json:"commit"`
	Subject string `json:"subject"`
	At      string `json:"at"`
	URL     string `json:"url"`
}

type issuePackageGitSaved struct {
	Connection   issuePackageGitConnection       `json:"connection"`
	Explicit     bool                            `json:"explicit,omitempty"`
	Disabled     bool                            `json:"disabled,omitempty"`
	SourcePath   string                          `json:"sourcePath,omitempty"`
	Baselines    map[string]string               `json:"baselines,omitempty"`
	Pending      map[string]string               `json:"pending,omitempty"`
	PendingHead  string                          `json:"pendingHead,omitempty"`
	LocalHistory []issuePackageGitHistory        `json:"localHistory"`
	GitHistory   []issuePackageGitCommit         `json:"gitHistory"`
	CheckedAt    *time.Time                      `json:"checkedAt,omitempty"`
	CheckStatus  string                          `json:"checkStatus,omitempty"`
	CheckMessage string                          `json:"checkMessage,omitempty"`
	Previous     map[string]issuePackageGitSaved `json:"previous,omitempty"`
}

type issuePackageGitState struct {
	Version             int                             `json:"version"`
	DefaultConnection   issuePackageGitConnection       `json:"defaultConnection"`
	DefaultCheckedAt    *time.Time                      `json:"defaultCheckedAt,omitempty"`
	DefaultCheckStatus  string                          `json:"defaultCheckStatus,omitempty"`
	DefaultCheckMessage string                          `json:"defaultCheckMessage,omitempty"`
	OnboardingDismissed bool                            `json:"onboardingDismissed,omitempty"`
	Packages            map[string]issuePackageGitSaved `json:"packages"`
}

// Git is an optional, explicitly reviewed product action. This implementation
// never uses a shell and never operates in the user's working repository.
type issuePackageGitService struct {
	mu       sync.Mutex
	packages *issuePackageService
	runner   issuePackageGitRunner
	reviews  map[string]issuePackageGitPreview
	now      func() time.Time
}

var issuePackageGitServices sync.Map

func (s *issuePackageService) handleIssuePackagePlanGit(ctx context.Context, req issuePackageRequest) (any, error) {
	value, _ := issuePackageGitServices.LoadOrStore(s, &issuePackageGitService{packages: s, runner: runIssuePackageGit, reviews: map[string]issuePackageGitPreview{}, now: time.Now})
	g := value.(*issuePackageGitService)
	g.mu.Lock()
	defer g.mu.Unlock()
	switch req.Action {
	case "plan-git-onboarding":
		return g.onboarding(req.ID)
	case "plan-git-onboarding-dismiss":
		return g.dismissOnboarding(req)
	case "plan-git-status":
		return g.status(req.ID)
	case "plan-git-link":
		return g.link(req)
	case "plan-git-unlink":
		return g.unlink(req.ID)
	case "plan-git-preview":
		return g.preview(req)
	case "plan-git-execute":
		return g.execute(ctx, req)
	case "plan-git-import":
		return g.importMarkdown(req)
	}
	return nil, fmt.Errorf("unknown test plan repository action")
}

var issuePackageGitName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,99}$`)
var issuePackageGitBranch = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,149}$`)

func issuePackageGitRemote(raw, branch string) (issuePackageGitConnection, error) {
	raw = strings.TrimSpace(raw)
	remotePath, scheme := "", "https"
	switch {
	case strings.HasPrefix(raw, "git@github.com:"):
		remotePath = strings.TrimPrefix(raw, "git@github.com:")
		scheme = "ssh"
	case strings.Contains(raw, "://"):
		u, err := url.Parse(raw)
		if err != nil || u.Host != "github.com" || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" {
			return issuePackageGitConnection{}, fmt.Errorf("use a github.com HTTPS or SSH repository URL without credentials or query parameters")
		}
		if u.Scheme == "https" && u.User == nil {
			scheme = "https"
		} else if u.Scheme == "ssh" && u.User != nil && u.User.Username() == "git" {
			if _, present := u.User.Password(); present {
				return issuePackageGitConnection{}, fmt.Errorf("repository URLs cannot contain credentials")
			}
			scheme = "ssh"
		} else {
			return issuePackageGitConnection{}, fmt.Errorf("use HTTPS or SSH with the git user and existing local credentials")
		}
		remotePath = strings.TrimPrefix(u.Path, "/")
	default:
		remotePath = raw
	}
	remotePath = strings.TrimSuffix(strings.TrimSuffix(remotePath, "/"), ".git")
	parts := strings.Split(remotePath, "/")
	if len(parts) != 2 || !issuePackageGitName.MatchString(parts[0]) || !issuePackageGitName.MatchString(parts[1]) || strings.HasSuffix(parts[0], ".") || strings.HasSuffix(parts[1], ".") {
		return issuePackageGitConnection{}, fmt.Errorf("choose a GitHub repository as owner/repository or its HTTPS/SSH URL")
	}
	if branch == "" {
		branch = "main"
	}
	if !issuePackageGitBranch.MatchString(branch) || strings.Contains(branch, "..") || strings.Contains(branch, "//") || strings.HasSuffix(branch, "/") || strings.HasSuffix(branch, ".") {
		return issuePackageGitConnection{}, fmt.Errorf("choose a valid branch name")
	}
	for _, part := range strings.Split(branch, "/") {
		if strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return issuePackageGitConnection{}, fmt.Errorf("choose a valid branch name")
		}
	}
	web := "https://github.com/" + remotePath
	remote := web + ".git"
	if scheme == "ssh" {
		remote = "git@github.com:" + remotePath + ".git"
	}
	return issuePackageGitConnection{Repository: remote, Branch: branch, WebURL: web}, nil
}

func (g *issuePackageGitService) storageRoot() string {
	return filepath.Join(g.packages.root, ".plan-git")
}

func (g *issuePackageGitService) checkout(c issuePackageGitConnection) string {
	return filepath.Join(g.storageRoot(), "checkouts", issuePackageDigest([]byte(c.Repository + "\n" + c.Branch))[:24])
}

func (g *issuePackageGitService) loadState() (issuePackageGitState, error) {
	state := issuePackageGitState{Version: 1, Packages: map[string]issuePackageGitSaved{}}
	if err := issuePackageGitCheckPath(g.packages.root, filepath.Join(".plan-git", "state.json"), true); err != nil {
		if os.IsNotExist(err) {
			return state, nil
		}
		return state, err
	}
	raw, err := issuePackageReadBounded(filepath.Join(g.storageRoot(), "state.json"), 2<<20)
	if os.IsNotExist(err) {
		return state, nil
	}
	if err != nil {
		return state, err
	}
	if err = decodeIssuePackage(raw, &state); err != nil || state.Version != 1 || state.Packages == nil {
		return state, fmt.Errorf("saved repository history is invalid; its file was preserved")
	}
	return state, nil
}

func (g *issuePackageGitService) saveState(state issuePackageGitState) error {
	if err := issuePackageGitSafeDirectory(g.packages.root, ".plan-git"); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	if len(raw) > 2<<20 {
		return fmt.Errorf("repository history exceeds its storage limit")
	}
	return writePrivateConfigAtomically(filepath.Join(g.storageRoot(), "state.json"), raw)
}

func (g *issuePackageGitService) status(id string) (map[string]any, error) {
	if id != "" {
		if _, err := g.packages.get(id); err != nil {
			return nil, err
		}
	}
	state, err := g.loadState()
	if err != nil {
		return nil, err
	}
	c, scope, linkScope := issuePackageGitEffective(state, id)
	out := map[string]any{"connection": nil, "connectionScope": scope, "linkScope": linkScope, "localHistory": []issuePackageGitHistory{}, "gitHistory": []issuePackageGitCommit{}, "markdownFiles": []issuePackageGitFile{}, "checkedAt": nil, "checkStatus": "not-checked", "checkMessage": "Read access has not been checked."}
	saved := issuePackageGitActivate(state.Packages[id], c)
	if saved.LocalHistory != nil {
		out["localHistory"] = saved.LocalHistory
	}
	out["gitHistory"] = issuePackageGitAllHistory(saved)
	if c.Repository == "" {
		return out, nil
	}
	if _, err := issuePackageGitRemote(c.Repository, c.Branch); err != nil {
		return nil, err
	}
	out["connection"] = c
	checkedAt, checkStatus, checkMessage := saved.CheckedAt, saved.CheckStatus, saved.CheckMessage
	if scope == "default" {
		checkedAt, checkStatus, checkMessage = state.DefaultCheckedAt, state.DefaultCheckStatus, state.DefaultCheckMessage
	}
	if checkedAt != nil {
		out["checkedAt"] = checkedAt
	}
	if checkStatus != "" {
		out["checkStatus"] = checkStatus
		out["checkMessage"] = checkMessage
	}
	files := []issuePackageGitFile{}
	err = issuePackageGitCheckPath(g.packages.root, filepath.Join(".plan-git", "checkouts", filepath.Base(g.checkout(c))), true)
	if err == nil {
		files, err = issuePackageGitMarkdownFiles(g.checkout(c))
	}
	if err != nil && !os.IsNotExist(err) {
		out["warning"] = "Repository files could not be listed: " + err.Error()
	} else if err == nil {
		out["markdownFiles"] = files
	}
	return out, nil
}
