package test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var issuePackageGitSHA = regexp.MustCompile(`^(?:[a-f0-9]{40}|[a-f0-9]{64})$`)

func (g *issuePackageGitService) execute(ctx context.Context, req issuePackageRequest) (map[string]any, error) {
	p, ok := g.reviews[req.ReviewToken]
	if !ok || req.Confirm != "execute" || p.packageID != req.ID || g.now().After(p.ExpiresAt) {
		return nil, fmt.Errorf("review these repository commands again before approving them")
	}
	delete(g.reviews, req.ReviewToken)
	if p.Kind == "check" {
		return g.executeCheck(ctx, p)
	}
	pkg, err := g.packages.get(req.ID)
	if err != nil {
		return nil, err
	}
	if pkg.Revision != p.revision {
		return nil, fmt.Errorf("the plan changed after review: %w", errIssuePackageConflict)
	}
	if p.Kind == "save" {
		files, err := g.planFiles(req.ID, p.Repository, p.Branch)
		if err != nil {
			return nil, err
		}
		a, _ := json.Marshal(files)
		b, _ := json.Marshal(p.contents)
		if !bytes.Equal(a, b) {
			return nil, fmt.Errorf("the Markdown or folder changed after review; review the new files before saving: %w", errIssuePackageConflict)
		}
	}
	if err = issuePackageGitSafeDirectory(g.packages.root, ".plan-git/checkouts"); err != nil {
		return nil, err
	}
	if err = issuePackageGitCheckPath(g.packages.root, filepath.Join(".plan-git", "checkouts", filepath.Base(p.CheckoutPath)), p.existing); err != nil {
		return nil, err
	}
	if err = issuePackageGitSafeDirectory(g.packages.root, ".plan-git/disabled-hooks"); err != nil {
		return nil, err
	}
	if entries, err := os.ReadDir(filepath.Join(g.storageRoot(), "disabled-hooks")); err != nil || len(entries) != 0 {
		return nil, fmt.Errorf("disabled hooks directory must remain empty")
	}
	state, err := g.loadState()
	if err != nil {
		return nil, err
	}
	connection := issuePackageGitConnection{Repository: p.Repository, Branch: p.Branch, WebURL: p.WebURL}
	linked, _, _ := issuePackageGitEffective(state, req.ID)
	if linked != connection {
		return nil, fmt.Errorf("the linked repository changed after review; review the current connection instead")
	}
	saved := issuePackageGitActivate(state.Packages[req.ID], connection)
	entry := issuePackageGitHistory{At: g.now().UTC(), Operation: p.Kind, Status: "failed", Summary: "Repository operation stopped before completion"}
	finish := func(runErr error) (map[string]any, error) {
		if runErr != nil {
			entry.Summary = runErr.Error()
		} else {
			entry.Status = "completed"
			entry.Summary = map[string]string{"save": "Reviewed test plan saved to GitHub", "pull": "Repository pulled; choose Markdown files to import"}[p.Kind]
			if p.Kind == "save" {
				if saved.Baselines == nil {
					saved.Baselines = map[string]string{}
				}
				for name, content := range p.contents {
					saved.Baselines[name] = issuePackageDigest(content)
				}
				saved.Pending = nil
				saved.PendingHead = ""
			}
		}
		saved.LocalHistory = append([]issuePackageGitHistory{entry}, saved.LocalHistory...)
		if len(saved.LocalHistory) > 100 {
			saved.LocalHistory = saved.LocalHistory[:100]
		}
		state.Packages[req.ID] = saved
		if persistErr := g.saveState(state); persistErr != nil {
			return nil, fmt.Errorf("repository operation finished, but its local history could not be saved: %w", persistErr)
		}
		if runErr != nil {
			return nil, runErr
		}
		out, err := g.status(req.ID)
		if err == nil {
			out["message"] = entry.Summary
		}
		return out, err
	}
	changed := false
	wrote := false
	for _, command := range p.Commands {
		if command.step == "push" {
			current, err := g.packages.get(req.ID)
			if err != nil || current.Revision != p.revision {
				return finish(fmt.Errorf("the plan changed before push; review the current plan before publishing"))
			}
		}
		if command.step == "commit" && !changed {
			continue
		}
		if command.step == "add" && !wrote {
			// A concurrent plan edit during pull must not publish an older review.
			current, err := g.packages.get(req.ID)
			if err != nil || current.Revision != p.revision {
				return finish(fmt.Errorf("the plan changed while pulling; review the current plan before saving"))
			}
			if err := issuePackageGitCheckBaseline(p.CheckoutPath, p.contents, p.baselines, p.pending); err != nil {
				return finish(err)
			}
			if err := issuePackageGitWriteFiles(p.CheckoutPath, p.contents); err != nil {
				return finish(err)
			}
			saved.Pending = map[string]string{}
			for name, content := range p.contents {
				saved.Pending[name] = issuePackageDigest(content)
			}
			state.Packages[req.ID] = saved
			if err := g.saveState(state); err != nil {
				return finish(fmt.Errorf("could not secure pending repository recovery: %w", err))
			}
			wrote = true
		}
		if command.step != "clone" {
			if err := issuePackageGitCheckConfig(p.CheckoutPath); err != nil {
				return finish(err)
			}
		}
		output, err := g.runner(ctx, command.Directory, command.Args)
		if err != nil {
			return finish(fmt.Errorf("%s could not finish: %w", command.step, err))
		}
		if command.step == "changed" && output.ExitCode == 1 {
			changed = true
			continue
		}
		if output.ExitCode != 0 {
			safe, _ := redactIssuePackageLog([]byte(output.Output), nil)
			if len(safe) > 2000 {
				safe = safe[:2000]
			}
			return finish(fmt.Errorf("%s stopped (exit %d): %s", command.step, output.ExitCode, strings.TrimSpace(string(safe))))
		}
		switch command.step {
		case "clean":
			if err := issuePackageGitCheckPending(p.CheckoutPath, output.Output, p.pending); err != nil {
				return finish(fmt.Errorf("the managed checkout has unfinished changes; inspect %s before retrying", p.CheckoutPath))
			}
		case "remote":
			remote, err := issuePackageGitRemote(strings.TrimSpace(output.Output), p.Branch)
			if err != nil || remote.Repository != p.Repository {
				return finish(fmt.Errorf("the managed checkout remote changed; no pull or push was attempted"))
			}
		case "branch":
			if strings.TrimSpace(output.Output) != p.Branch {
				return finish(fmt.Errorf("the managed checkout branch changed; no pull or push was attempted"))
			}
		case "staged":
			for _, name := range strings.Split(output.Output, "\x00") {
				if name != "" {
					if _, owned := p.contents[name]; !owned {
						return finish(fmt.Errorf("unreviewed files were staged; no commit or push was attempted"))
					}
				}
			}
		case "head":
			commit := strings.TrimSpace(output.Output)
			if !issuePackageGitSHA.MatchString(commit) {
				return finish(fmt.Errorf("repository returned an invalid commit identity"))
			}
			entry.Commit = commit
			entry.URL = p.WebURL + "/commit/" + commit
		case "local-head":
			commit := strings.TrimSpace(output.Output)
			if !issuePackageGitSHA.MatchString(commit) {
				return finish(fmt.Errorf("repository returned an invalid local commit identity"))
			}
			saved.PendingHead = commit
		case "history":
			saved.GitHistory = issuePackageGitParseHistory(output.Output, p.WebURL)
		}
	}
	return finish(nil)
}

func issuePackageGitParseHistory(raw, web string) []issuePackageGitCommit {
	out := []issuePackageGitCommit{}
	parts := strings.Split(raw, "\x00")
	for i := 0; i+2 < len(parts) && len(out) < 20; i += 3 {
		sha := strings.TrimSpace(parts[i])
		if !issuePackageGitSHA.MatchString(sha) {
			continue
		}
		subject := strings.TrimSpace(parts[i+2])
		if len(subject) > 1000 {
			subject = subject[:1000]
		}
		out = append(out, issuePackageGitCommit{Commit: sha, At: strings.TrimSpace(parts[i+1]), Subject: subject, URL: web + "/commit/" + sha})
	}
	return out
}
