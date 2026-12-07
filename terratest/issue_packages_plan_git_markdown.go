package test

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/brudnak/ha-rancher-rke2/internal/cachelab"
)

type issuePackageGitFile struct {
	Path  string `json:"path"`
	Bytes int    `json:"bytes"`
}

func (g *issuePackageGitService) planFiles(id, repository, branch string) (map[string][]byte, error) {
	folder, err := g.packages.preparePlanFolder(id)
	if err != nil {
		return nil, err
	}
	if folder.Warning != "" {
		return nil, fmt.Errorf("local Markdown has edits to review before Git save: %s", folder.Warning)
	}
	files := map[string][]byte{}
	state, err := g.loadState()
	if err != nil {
		return nil, err
	}
	connection, _, _ := issuePackageGitEffective(state, id)
	saved := issuePackageGitActivate(state.Packages[id], connection)
	source := ""
	if saved.Connection.Repository == repository && saved.Connection.Branch == branch {
		source = saved.SourcePath
	}
	if source != "" && (!issuePackageGitSafeRelative(source) || !strings.EqualFold(path.Ext(source), ".md")) {
		return nil, fmt.Errorf("saved repository source path is invalid")
	}
	for name, raw := range folder.Contents {
		if strings.EqualFold(path.Ext(name), ".md") {
			relative := path.Join(folder.RelativePath, name)
			if source != "" {
				relative = source
			}
			if !issuePackageGitSafeRelative(relative) {
				return nil, fmt.Errorf("test plan folder has an unsafe Markdown path")
			}
			files[relative] = append([]byte{}, raw...)
		}
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("this plan has no Markdown files to save")
	}
	return files, nil
}

func (g *issuePackageGitService) importMarkdown(req issuePackageRequest) (map[string]any, error) {
	if req.ID != "" {
		if _, err := g.packages.get(req.ID); err != nil {
			return nil, err
		}
	}
	state, err := g.loadState()
	if err != nil {
		return nil, err
	}
	c, _, _ := issuePackageGitEffective(state, req.ID)
	if c.Repository == "" {
		return nil, fmt.Errorf("link and pull a repository before importing its Markdown")
	}
	// Search results bind their cached file to the connection shown to the user.
	// A changed default must never import a different repository's same path.
	if req.ID == "" && req.Repository == "" {
		return nil, fmt.Errorf("choose a repository search result before importing")
	}
	if req.Repository != "" {
		requested, err := issuePackageGitRemote(req.Repository, req.GitBranch)
		if err != nil || requested != c {
			return nil, fmt.Errorf("the linked repository changed; refresh the search results before importing")
		}
	}
	saved := issuePackageGitActivate(state.Packages[req.ID], c)
	if !issuePackageGitSafeRelative(req.GitPath) || !strings.EqualFold(path.Ext(req.GitPath), ".md") {
		return nil, fmt.Errorf("choose a Markdown file from the pulled repository")
	}
	if _, err := issuePackageGitRemote(c.Repository, c.Branch); err != nil {
		return nil, err
	}
	checkout := g.checkout(c)
	if err = issuePackageGitCheckPath(g.packages.root, filepath.Join(".plan-git", "checkouts", filepath.Base(checkout)), true); err != nil {
		return nil, err
	}
	if err = issuePackageGitCheckPath(checkout, filepath.FromSlash(req.GitPath), true); err != nil {
		return nil, err
	}
	raw, err := issuePackageReadBounded(filepath.Join(checkout, filepath.FromSlash(req.GitPath)), 1<<20)
	if err != nil {
		return nil, err
	}
	plan, err := parseIssuePackagePlanMarkdown(raw)
	if err != nil {
		return nil, err
	}
	environment, hasEnvironment, err := parseIssuePackagePlanMarkdownEnvironment(raw)
	if err != nil {
		return nil, err
	}
	now := g.now().UTC()
	pkg := issuePackage{ID: cachelab.ID(), Revision: cachelab.ID(), Title: plan.Title, IssueURL: plan.IssueURL, IssueTitle: plan.IssueTitle, FixURL: plan.FixURL, FixTitle: plan.FixTitle, Summary: plan.Summary, Status: "planning", Cases: generatedPackageCases(plan.Cases), Sessions: []issuePackageSession{}, CreatedAt: now, UpdatedAt: now}
	pkg, err = g.packages.importPackage(pkg, nil)
	if err != nil {
		return nil, err
	}
	warnings := []string{}
	if hasEnvironment {
		if err := g.packages.rememberPlanEnvironment(pkg.ID, pkg.Revision, environment); err != nil {
			warnings = append(warnings, "Imported environment metadata could not be saved: "+err.Error())
		}
	}
	saved.LocalHistory = append([]issuePackageGitHistory{{At: now, Operation: "import", Status: "completed", Summary: "Imported " + req.GitPath + " as a new test plan"}}, saved.LocalHistory...)
	if len(saved.LocalHistory) > 100 {
		saved.LocalHistory = saved.LocalHistory[:100]
	}
	if req.ID != "" {
		state.Packages[req.ID] = saved
	}
	state.Packages[pkg.ID] = issuePackageGitSaved{Connection: c, Explicit: true, SourcePath: req.GitPath, Baselines: map[string]string{req.GitPath: issuePackageDigest(raw)}, GitHistory: saved.GitHistory, LocalHistory: []issuePackageGitHistory{{At: now, Operation: "import", Status: "completed", Summary: "Imported from " + req.GitPath}}}
	if err = g.saveState(state); err != nil {
		warnings = append(warnings, "The plan was imported, but repository history could not be updated.")
	}
	return map[string]any{"package": pkg, "library": g.packages.packageLibrarySnapshot(), "message": "Markdown imported as a new test plan", "warning": strings.Join(warnings, " ")}, nil
}

func issuePackageGitWriteFiles(checkout string, files map[string][]byte) error {
	for name, raw := range files {
		if !issuePackageGitSafeRelative(name) || !strings.EqualFold(path.Ext(name), ".md") {
			return fmt.Errorf("only reviewed Markdown files can be written")
		}
		if err := issuePackageGitCheckPath(checkout, filepath.FromSlash(name), false); err != nil {
			return err
		}
		if parent := path.Dir(name); parent != "." {
			if err := issuePackageGitSafeDirectory(checkout, parent); err != nil {
				return err
			}
		}
		if err := writePrivateConfigAtomically(filepath.Join(checkout, filepath.FromSlash(name)), raw); err != nil {
			return err
		}
	}
	return nil
}

func issuePackageGitMarkdownFiles(checkout string) ([]issuePackageGitFile, error) {
	out := []issuePackageGitFile{}
	visited, total := 0, 0
	info, err := os.Lstat(checkout)
	if err != nil {
		return out, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("managed checkout is not a regular directory")
	}
	err = filepath.WalkDir(checkout, func(file string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		visited++
		if visited > 20000 {
			return fmt.Errorf("repository has too many files to list")
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.EqualFold(filepath.Ext(d.Name()), ".md") {
			return nil
		}
		relative, err := filepath.Rel(checkout, file)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if !issuePackageGitSafeRelative(relative) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() > 1<<20 {
			return nil
		}
		total += int(info.Size())
		if len(out) >= 2000 || total > 16<<20 {
			return fmt.Errorf("repository Markdown exceeds the listing limit")
		}
		out = append(out, issuePackageGitFile{Path: relative, Bytes: int(info.Size())})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, err
}
