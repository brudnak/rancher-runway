package test

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/brudnak/ha-rancher-rke2/internal/cachelab"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
)

const issuePackageArchiveDirectory = "packages"
const issuePackageArchiveLimit = 64 << 20
const issuePackageArchiveTrailer = "\n\nRunway-Package-v1: "

var issuePackageArchiveSHAPattern = regexp.MustCompile(`^[a-f0-9]{40}$`)
var issuePackageArchiveIssueURL = regexp.MustCompile(`^https://github\.com/([A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9_.-]{1,100})/issues/([1-9][0-9]{0,9})/?$`)
var issuePackageArchiveIssueRef = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9_.-]{1,100}#[1-9][0-9]{0,9}$`)

type issuePackageArchiveFile struct {
	ID    string `json:"id"`
	Path  string `json:"path"`
	SHA   string `json:"sha"`
	Bytes int    `json:"bytes"`
	Name  string `json:"name,omitempty"`
	Issue string `json:"issue,omitempty"`
}

type issuePackageArchiveLabel struct {
	ID    string `json:"id"`
	SHA   string `json:"sha"`
	Name  string `json:"name"`
	Issue string `json:"issue,omitempty"`
}

func issuePackageArchiveTitle(title string) string {
	return strings.Join(strings.FieldsFunc(title, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control)
	}), " ")
}

func issuePackageArchiveIssue(rawURL string) string {
	address, _, _ := strings.Cut(rawURL, "#")
	if match := issuePackageArchiveIssueURL.FindStringSubmatch(address); match != nil {
		return match[1] + "#" + match[2]
	}
	return ""
}

func issuePackageArchiveCommit(label issuePackageArchiveLabel) string {
	// Keep user-authored titles out of GitHub's commit-message mention and
	// issue-closing syntax. Only these four display fields go into history.
	raw, _ := json.Marshal(label)
	return "Back up Runway issue package " + label.ID + issuePackageArchiveTrailer + base64.RawURLEncoding.EncodeToString(raw)
}

type issuePackageGitHubContent struct {
	Type         string `json:"type"`
	Path         string `json:"path"`
	SHA          string `json:"sha"`
	Size         int    `json:"size"`
	Encoding     string `json:"encoding"`
	Content      string `json:"content"`
	SubmoduleURL string `json:"submodule_git_url"`
	Target       string `json:"target"`
}

func issuePackageArchivePath(id string) (string, error) {
	if !cachelab.IDPattern.MatchString(id) {
		return "", errors.New("choose a valid archived package")
	}
	return issuePackageArchiveDirectory + "/" + id + ".runway-issue-package.json", nil
}

// Callers hold githubMu for the full explicit review/save/restore action, so a
// reconnect cannot rotate credentials or switch repositories mid-operation.
func issuePackageArchiveRepository(ctx context.Context, github *testLabService, repository string) (testLabRepo, error) {
	github.mu.Lock()
	connection := github.library.GitHub
	github.mu.Unlock()
	if repository == "" {
		repository = connection.Repository
	}
	if !connection.Connected || repository == "" {
		return testLabRepo{}, errors.New("connect GitHub in Test Lab and choose a private repository before using the archive")
	}
	repo, err := github.githubRepository(ctx, repository)
	if err != nil {
		return repo, err
	}
	if !strings.EqualFold(repo.FullName, repository) || repo.DefaultBranch == "" || len(repo.DefaultBranch) > 255 || strings.ContainsAny(repo.DefaultBranch, "\x00\r\n") {
		return repo, errors.New("the connected repository changed; verify its connection before archiving")
	}
	return repo, nil
}

func issuePackageListArchive(ctx context.Context, github *testLabService, repo testLabRepo) ([]issuePackageArchiveFile, error) {
	var entries []issuePackageGitHubContent
	endpoint := "/repos/" + repo.FullName + "/contents/" + issuePackageArchiveDirectory + "?ref=" + url.QueryEscape(repo.DefaultBranch)
	if err := issuePackageArchiveAPI(ctx, github, http.MethodGet, endpoint, nil, &entries); err != nil {
		var response *testLabGitHubError
		if errors.As(err, &response) && response.Code == 404 {
			return []issuePackageArchiveFile{}, nil
		}
		return nil, err
	}
	if len(entries) >= 1000 {
		return nil, errors.New("archive listing reached GitHub's 1,000-file limit; restore a known package ID or use a smaller dedicated archive")
	}
	result := []issuePackageArchiveFile{}
	for _, entry := range entries {
		filename := strings.TrimPrefix(entry.Path, issuePackageArchiveDirectory+"/")
		id := strings.TrimSuffix(filename, ".runway-issue-package.json")
		path, err := issuePackageArchivePath(id)
		if err != nil || entry.Path != path || entry.Type != "file" || entry.Target != "" || entry.SubmoduleURL != "" || !issuePackageArchiveSHAPattern.MatchString(entry.SHA) || entry.Size < 0 || entry.Size > issuePackageArchiveLimit {
			continue
		}
		result = append(result, issuePackageArchiveFile{ID: id, Path: path, SHA: entry.SHA, Bytes: entry.Size})
	}
	if len(result) > 0 {
		issuePackageLabelArchive(ctx, github, repo, result)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return result, nil
}

// A single short history lookup can label many files. History may be missing,
// rate limited or stale; the contents listing remains sufficient for restore.
func issuePackageLabelArchive(ctx context.Context, github *testLabService, repo testLabRepo, files []issuePackageArchiveFile) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var commits []struct {
		Commit struct{ Message string }
	}
	endpoint := "/repos/" + repo.FullName + "/commits?path=" + issuePackageArchiveDirectory + "&per_page=100&sha=" + url.QueryEscape(repo.DefaultBranch)
	if err := issuePackageArchiveAPI(ctx, github, http.MethodGet, endpoint, nil, &commits); err != nil {
		return
	}
	byID := make(map[string]*issuePackageArchiveFile, len(files))
	for i := range files {
		byID[files[i].ID] = &files[i]
	}
	for _, commit := range commits {
		subject, trailer, ok := strings.Cut(commit.Commit.Message, issuePackageArchiveTrailer)
		if !ok || len(trailer) > 4096 {
			continue
		}
		raw, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(trailer))
		var label issuePackageArchiveLabel
		if err != nil || json.Unmarshal(raw, &label) != nil || subject != "Back up Runway issue package "+label.ID {
			continue
		}
		file := byID[label.ID]
		if file == nil || file.SHA != label.SHA || !packageText(label.Name, 240, true) || (label.Issue != "" && !issuePackageArchiveIssueRef.MatchString(label.Issue)) {
			continue
		}
		file.Name, file.Issue = issuePackageArchiveTitle(label.Name), label.Issue
		delete(byID, label.ID)
	}
}

func issuePackageReadArchive(ctx context.Context, github *testLabService, repo testLabRepo, id string) ([]byte, issuePackageArchiveFile, error) {
	path, err := issuePackageArchivePath(id)
	if err != nil {
		return nil, issuePackageArchiveFile{}, err
	}
	var content issuePackageGitHubContent
	endpoint := "/repos/" + repo.FullName + "/contents/" + path + "?ref=" + url.QueryEscape(repo.DefaultBranch)
	if err = issuePackageArchiveAPI(ctx, github, http.MethodGet, endpoint, nil, &content); err != nil {
		return nil, issuePackageArchiveFile{}, err
	}
	if content.Type != "file" || content.Path != path || content.Target != "" || content.SubmoduleURL != "" || !issuePackageArchiveSHAPattern.MatchString(content.SHA) || content.Size < 0 || content.Size > issuePackageArchiveLimit {
		return nil, issuePackageArchiveFile{}, errors.New("GitHub archive is not a supported package file (maximum 64 MiB)")
	}
	record := issuePackageArchiveFile{ID: id, Path: path, SHA: content.SHA, Bytes: content.Size}
	if content.Encoding != "base64" {
		// GitHub's contents API omits file content above 1 MiB. Fetch the exact
		// immutable blob from the same verified repository, never a download URL.
		if content.Encoding != "none" {
			return nil, record, errors.New("GitHub archive uses an unsupported encoding")
		}
		var blob issuePackageGitHubContent
		if err = issuePackageArchiveAPI(ctx, github, http.MethodGet, "/repos/"+repo.FullName+"/git/blobs/"+content.SHA, nil, &blob); err != nil {
			return nil, record, err
		}
		if blob.SHA != content.SHA || blob.Size != content.Size || blob.Encoding != "base64" {
			return nil, record, errors.New("GitHub archive blob did not match the reviewed file")
		}
		content.Content = blob.Content
	}
	if len(content.Content) > base64.StdEncoding.EncodedLen(issuePackageArchiveLimit)+issuePackageArchiveLimit/32 {
		return nil, record, errors.New("GitHub archive exceeds the size limit")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(strings.ReplaceAll(content.Content, "\n", ""), "\r", ""))
	if err != nil || len(raw) != content.Size || issuePackageGitBlobSHA(raw) != content.SHA {
		return nil, record, errors.New("GitHub archive content did not match its recorded identity")
	}
	return raw, record, nil
}

func issuePackageGitBlobSHA(raw []byte) string {
	digest := sha1.New() // GitHub's SHA-1 blob identity; transport authorization uses TLS.
	fmt.Fprintf(digest, "blob %d\x00", len(raw))
	digest.Write(raw)
	return hex.EncodeToString(digest.Sum(nil))
}

func issuePackageWriteArchive(ctx context.Context, github *testLabService, repo testLabRepo, id, expectedSHA string, pkg issuePackage, raw []byte) (issuePackageArchiveFile, error) {
	path, err := issuePackageArchivePath(id)
	if err != nil {
		return issuePackageArchiveFile{}, err
	}
	if len(raw) == 0 || len(raw) > issuePackageArchiveLimit {
		return issuePackageArchiveFile{}, errors.New("GitHub backups support packages up to 64 MiB; use a local export for a larger package")
	}
	if expectedSHA != "" && !issuePackageArchiveSHAPattern.MatchString(expectedSHA) {
		return issuePackageArchiveFile{}, errors.New("review the remote package before saving")
	}
	currentRaw, current, err := issuePackageReadArchive(ctx, github, repo, id)
	if err != nil {
		var response *testLabGitHubError
		if !errors.As(err, &response) || response.Code != 404 {
			return issuePackageArchiveFile{}, err
		}
		current = issuePackageArchiveFile{}
	}
	if current.SHA != "" {
		if _, err := issuePackageDecodeArchive(currentRaw, id); err != nil {
			return issuePackageArchiveFile{}, err
		}
	}
	if current.SHA != expectedSHA {
		return issuePackageArchiveFile{}, errors.New("the remote package changed; review the backup again before replacing it")
	}
	sha := issuePackageGitBlobSHA(raw)
	label := issuePackageArchiveLabel{ID: id, SHA: sha, Name: issuePackageArchiveTitle(pkg.Title), Issue: issuePackageArchiveIssue(pkg.IssueURL)}
	body := map[string]any{"message": issuePackageArchiveCommit(label), "content": base64.StdEncoding.EncodeToString(raw), "branch": repo.DefaultBranch}
	if expectedSHA != "" {
		body["sha"] = expectedSHA
	}
	var result struct {
		Content issuePackageGitHubContent `json:"content"`
	}
	if err = issuePackageArchiveAPI(ctx, github, http.MethodPut, "/repos/"+repo.FullName+"/contents/"+path, body, &result); err != nil {
		return issuePackageArchiveFile{}, err
	}
	if result.Content.Path != path || result.Content.SHA != sha {
		return issuePackageArchiveFile{}, errors.New("GitHub accepted the backup but returned an unexpected identity; refresh the archive before retrying")
	}
	return issuePackageArchiveFile{ID: id, Path: path, SHA: result.Content.SHA, Bytes: len(raw)}, nil
}

// Large explicitly selected evidence stays on GitHub's fixed API host. The
// regular Test Lab helper has an 8 MiB response cap, so archives use the same
// credential helper with a separate bounded envelope and no redirect handling.
func issuePackageArchiveAPI(ctx context.Context, github *testLabService, method, endpoint string, body, out any) error {
	if method != http.MethodGet && method != http.MethodPut && method != http.MethodPost {
		return errors.New("unsupported archive API method")
	}
	if !strings.HasPrefix(endpoint, "/repos/") && !strings.HasPrefix(endpoint, "/user/repos") {
		return errors.New("invalid archive API path")
	}
	if strings.Contains(endpoint, "://") || strings.ContainsAny(endpoint, "\x00\r\n") {
		return errors.New("invalid archive API path")
	}
	token, err := github.githubToken(ctx)
	if err != nil {
		return err
	}
	var raw []byte
	if body != nil {
		raw, err = json.Marshal(body)
		if err != nil {
			return err
		}
		if len(raw) > 96<<20 {
			return errors.New("archive request exceeds 96 MiB")
		}
	}
	request, err := http.NewRequestWithContext(ctx, method, "https://api.github.com"+endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Accept", "application/vnd.github+json")
	if strings.Contains(endpoint, "/contents/"+issuePackageArchiveDirectory+"/") {
		request.Header.Set("Accept", "application/vnd.github.object+json")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if method == http.MethodGet && strings.Contains(endpoint, "/contents/"+issuePackageArchiveDirectory+"?") {
		request.Header.Set("Accept", "application/vnd.github+json")
	}
	// Never follow a credential-bearing request to an unverified destination.
	client := *github.client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return errors.New("GitHub archive request failed; check the connection")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return &testLabGitHubError{Code: response.StatusCode}
	}
	if out != nil && response.StatusCode != 204 {
		limit := int64(96 << 20)
		if strings.Contains(endpoint, "/commits?") {
			limit = 2 << 20
		}
		raw, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
		if err != nil || int64(len(raw)) > limit || json.Unmarshal(raw, out) != nil {
			return errors.New("GitHub returned an unreadable or oversized archive response")
		}
	}
	return nil
}

func issuePackageArchiveReviewFingerprint(bundle issuePackageBundle, repo testLabRepo, sha string) string {
	raw, _ := json.Marshal(struct {
		Bundle                  string
		Repository, Branch, SHA string
	}{issuePackageBundleFingerprint(bundle), strings.ToLower(repo.FullName), repo.DefaultBranch, sha})
	return issuePackageDigest(raw)
}

func (p *localControlPanel) issuePackageArchiveAction(ctx context.Context, s *issuePackageService, req issuePackageRequest) (any, error) {
	github, err := p.testLabService()
	if err != nil {
		return nil, err
	}
	github.githubMu.Lock()
	defer github.githubMu.Unlock()
	if req.Action == "archive-create" {
		if req.Confirm != typedConfirmationPhrase {
			return nil, errors.New("type confirm to create a dedicated private archive repository")
		}
		if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,99}$`).MatchString(req.Repository) {
			return nil, errors.New("enter a new repository name using letters, numbers, dots, dashes, or underscores")
		}
		github.mu.Lock()
		connected := github.library.GitHub.Connected
		github.mu.Unlock()
		if !connected {
			return nil, errors.New("connect GitHub in Test Lab before creating an archive repository")
		}
		var created testLabRepo
		if err := issuePackageArchiveAPI(ctx, github, http.MethodPost, "/user/repos", map[string]any{"name": req.Repository, "private": true, "auto_init": true, "description": "Private Runway Issue Package archive"}, &created); err != nil {
			return nil, err
		}
		if !created.Private || created.Archived || !testLabRepoPattern.MatchString(created.FullName) {
			return nil, errors.New("GitHub created a repository with unexpected settings; review it in GitHub before continuing")
		}
		return map[string]any{"repository": created.FullName, "url": "https://github.com/" + created.FullName, "message": "Private repository created. Grant the Runway GitHub App access if requested, then inspect a backup."}, nil
	}
	repo, err := issuePackageArchiveRepository(ctx, github, req.Repository)
	if err != nil {
		return nil, err
	}
	switch req.Action {
	case "archive-list":
		files, err := issuePackageListArchive(ctx, github, repo)
		if err != nil {
			return nil, err
		}
		return map[string]any{"repository": repo.FullName, "items": files}, nil
	case "archive-load":
		raw, remote, err := issuePackageReadArchive(ctx, github, repo, req.SourceID)
		if err != nil {
			return nil, err
		}
		if req.RemoteSHA != "" && req.RemoteSHA != remote.SHA {
			return nil, errors.New("the archived package changed; refresh the archive list and review it again")
		}
		bundle, err := issuePackageDecodeArchive(raw, req.SourceID)
		if err != nil {
			return nil, err
		}
		preview, err := p.previewIssuePackageImport(&bundle)
		if err != nil {
			return nil, err
		}
		return map[string]any{"bundle": bundle, "preview": preview, "sha": remote.SHA, "repository": repo.FullName, "issue": issuePackageArchiveIssue(preview.IssueURL)}, nil
	case "archive-inspect", "archive-backup":
		bundle, err := s.buildBundle(req.ID, req.IncludeNotes, req.ArtifactNames)
		if err != nil {
			return nil, err
		}
		id := bundle.Package.OriginID
		if id == "" {
			id = bundle.Package.ID
		}
		raw, err := json.MarshalIndent(bundle, "", "  ")
		if err != nil || len(raw) > issuePackageArchiveLimit {
			return nil, errors.New("GitHub backup exceeds 64 MiB; select fewer evidence files")
		}
		if req.Action == "archive-inspect" {
			remoteRaw, remote, err := issuePackageReadArchive(ctx, github, repo, id)
			if err != nil {
				var response *testLabGitHubError
				if !errors.As(err, &response) || response.Code != 404 {
					return nil, err
				}
				remote = issuePackageArchiveFile{}
			}
			if remote.SHA != "" {
				if _, err := issuePackageDecodeArchive(remoteRaw, id); err != nil {
					return nil, err
				}
			}
			fingerprint := issuePackageArchiveReviewFingerprint(bundle, repo, remote.SHA)
			return map[string]any{"repository": repo.FullName, "remoteSha": remote.SHA, "reviewToken": p.signIssuePackageReview("backup", fingerprint), "exists": remote.SHA != "", "bytes": len(raw), "id": id}, nil
		}
		if err = p.checkIssuePackageReview(req.ReviewToken, "backup", issuePackageArchiveReviewFingerprint(bundle, repo, req.RemoteSHA)); err != nil {
			return nil, err
		}
		// Recheck the local revision immediately before publishing; a review never
		// replaces newer local work even when only omitted private notes changed.
		latest, err := s.get(req.ID)
		if err != nil {
			return nil, err
		}
		if latest.Revision != bundle.Package.Revision {
			return nil, errIssuePackageConflict
		}
		remote, err := issuePackageWriteArchive(ctx, github, repo, id, req.RemoteSHA, bundle.Package, raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"repository": repo.FullName, "path": remote.Path, "url": "https://github.com/" + repo.FullName + "/blob/" + url.PathEscape(repo.DefaultBranch) + "/" + remote.Path, "sha": remote.SHA, "savedAt": time.Now().UTC()}, nil
	}
	return nil, errors.New("unknown package archive action")
}

func issuePackageDecodeArchive(raw []byte, id string) (issuePackageBundle, error) {
	var bundle issuePackageBundle
	if err := json.Unmarshal(raw, &bundle); err != nil {
		return bundle, errors.New("the remote file is not a supported Runway package; it was preserved")
	}
	origin := bundle.Package.OriginID
	if origin == "" {
		origin = bundle.Package.ID
	}
	if origin != id {
		return bundle, errors.New("the remote package identity does not match its filename; it was preserved")
	}
	if _, _, err := validateIssuePackageBundle(&bundle); err != nil {
		return bundle, fmt.Errorf("the remote package is invalid and was preserved: %w", err)
	}
	return bundle, nil
}
