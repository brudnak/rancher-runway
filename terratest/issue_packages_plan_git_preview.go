package test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/brudnak/ha-rancher-rke2/internal/cachelab"
)

type issuePackageGitPreview struct {
	ReviewToken         string                   `json:"reviewToken"`
	Digest              string                   `json:"digest"`
	Kind                string                   `json:"kind"`
	Repository          string                   `json:"repository"`
	Branch              string                   `json:"branch"`
	WebURL              string                   `json:"webUrl"`
	CheckoutPath        string                   `json:"checkoutPath"`
	ExpiresAt           time.Time                `json:"expiresAt"`
	Commands            []issuePackageGitCommand `json:"commands"`
	Files               []issuePackageGitFile    `json:"files"`
	Warnings            []string                 `json:"warnings"`
	packageID, revision string
	contents            map[string][]byte
	baselines           map[string]string
	pending             map[string]string
	existing            bool
}

func (g *issuePackageGitService) preview(req issuePackageRequest) (issuePackageGitPreview, error) {
	var zero issuePackageGitPreview
	pkg, err := g.packages.get(req.ID)
	if err != nil {
		return zero, err
	}
	if req.Revision != "" && req.Revision != pkg.Revision {
		return zero, errIssuePackageConflict
	}
	if req.Kind != "save" && req.Kind != "pull" && req.Kind != "check" {
		return zero, fmt.Errorf("choose save, pull, or check")
	}
	c, err := issuePackageGitRemote(req.Repository, req.GitBranch)
	if err != nil {
		return zero, err
	}
	state, err := g.loadState()
	if err != nil {
		return zero, err
	}
	linked, _, _ := issuePackageGitEffective(state, pkg.ID)
	if linked != c {
		return zero, fmt.Errorf("link this repository and branch before reviewing repository actions")
	}
	if req.Kind == "check" {
		return g.previewCheck(pkg, c)
	}
	checkout := g.checkout(c)
	if err := issuePackageGitCheckPath(g.packages.root, filepath.Join(".plan-git", "checkouts", filepath.Base(checkout)), false); err != nil {
		return zero, err
	}
	existing := false
	if info, err := os.Lstat(checkout); err == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return zero, fmt.Errorf("managed checkout is not a regular directory")
		}
		existing = true
	} else if !os.IsNotExist(err) {
		return zero, err
	}
	p := issuePackageGitPreview{ReviewToken: cachelab.ID(), Kind: req.Kind, Repository: c.Repository, Branch: c.Branch, WebURL: c.WebURL, CheckoutPath: checkout, ExpiresAt: g.now().Add(10 * time.Minute).UTC(), Files: []issuePackageGitFile{}, Warnings: []string{"Uses existing local Git credentials. Private repositories remain private; repository visibility is not changed.", "A failed pull or conflict stops the operation. No force push or automatic conflict resolution is used."}, packageID: pkg.ID, revision: pkg.Revision, contents: map[string][]byte{}, existing: existing}
	if !existing {
		p.Commands = append(p.Commands, g.command(filepath.Dir(checkout), "clone", "clone", "--no-recurse-submodules", "--single-branch", "--branch", c.Branch, "--", c.Repository, checkout))
	}
	p.Commands = append(p.Commands, g.command(checkout, "clean", "status", "--porcelain=v1", "-z", "--untracked-files=all"), g.command(checkout, "remote", "remote", "get-url", "origin"), g.command(checkout, "branch", "symbolic-ref", "--short", "HEAD"), g.command(checkout, "pull", "pull", "--ff-only", "--no-rebase", "origin", c.Branch))
	if p.Kind == "save" {
		p.contents, err = g.planFiles(pkg.ID, c.Repository, c.Branch)
		if err != nil {
			return zero, err
		}
		saved := issuePackageGitActivate(state.Packages[pkg.ID], c)
		p.baselines = map[string]string{}
		p.pending = map[string]string{}
		if saved.Connection.Repository == c.Repository && saved.Connection.Branch == c.Branch {
			for name, digest := range saved.Baselines {
				p.baselines[name] = digest
			}
			for name, digest := range saved.Pending {
				p.pending[name] = digest
			}
		}
		paths := []string{}
		for name, raw := range p.contents {
			paths = append(paths, name)
			p.Files = append(p.Files, issuePackageGitFile{Path: name, Bytes: len(raw)})
		}
		sort.Strings(paths)
		sort.Slice(p.Files, func(i, j int) bool { return p.Files[i].Path < p.Files[j].Path })
		message := strings.TrimSpace(req.GitMessage)
		if message == "" {
			message = "Update test plan"
		}
		if !packageText(message, 240, true) || strings.ContainsAny(message, "\r\n") {
			return zero, fmt.Errorf("use a commit message of up to 240 bytes on one line")
		}
		p.Commands = append(p.Commands, g.command(checkout, "add", append([]string{"add", "--"}, paths...)...), g.command(checkout, "staged", "diff", "--cached", "--name-only", "-z"), g.command(checkout, "changed", "diff", "--cached", "--quiet", "--exit-code"))
		commit := g.command(checkout, "commit", "commit", "-m", message)
		commit.Condition = "Only when the reviewed Markdown changed"
		p.Commands = append(p.Commands, commit, g.command(checkout, "local-head", "rev-parse", "HEAD"), g.command(checkout, "push", "push", "origin", "HEAD:refs/heads/"+c.Branch))
	}
	historyArgs := []string{"log", "-20", "--format=%H%x00%aI%x00%s%x00"}
	if p.Kind == "save" {
		historyArgs = append(historyArgs, "--")
		for _, file := range p.Files {
			historyArgs = append(historyArgs, file.Path)
		}
	}
	p.Commands = append(p.Commands, g.command(checkout, "head", "rev-parse", "--verify", "HEAD"), g.command(checkout, "history", historyArgs...))
	raw, _ := json.Marshal(struct {
		Preview   issuePackageGitPreview
		Revision  string
		Contents  map[string][]byte
		Baselines map[string]string
		Pending   map[string]string
	}{p, p.revision, p.contents, p.baselines, p.pending})
	p.Digest = issuePackageDigest(raw)
	for token, review := range g.reviews {
		if review.ExpiresAt.Before(g.now()) {
			delete(g.reviews, token)
		}
	}
	if len(g.reviews) >= 100 {
		return zero, fmt.Errorf("too many pending repository reviews; let an earlier review expire")
	}
	g.reviews[p.ReviewToken] = p
	return p, nil
}
