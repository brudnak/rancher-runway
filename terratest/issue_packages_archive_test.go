package test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/brudnak/ha-rancher-rke2/internal/cachelab"
	"io"
	"net/http"
	"strings"
	"testing"
)

type packageArchiveTransport func(*http.Request) (*http.Response, error)

func (f packageArchiveTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type packageArchiveMock struct {
	private, archived, conflict, redirect bool
	files                                 map[string][]byte
	puts, posts, requests                 int
	shaOverride                           string
	history                               []string
	historyStatus                         int
	historyReads, contentReads, blobReads int
}

func issuePackageArchiveMockService(t *testing.T) (*testLabService, *packageArchiveMock) {
	t.Helper()
	service, err := newTestLabService(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service.library.GitHub = testLabGitHub{Connected: true, Repository: "fixture/private-archive"}
	service.credential = testLabCredential{AccessToken: "mock-archive-token"}
	mock := &packageArchiveMock{private: true, files: map[string][]byte{}}
	respond := func(status int, body any) *http.Response {
		raw, _ := json.Marshal(body)
		return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(raw))}
	}
	service.client = &http.Client{Transport: packageArchiveTransport(func(req *http.Request) (*http.Response, error) {
		mock.requests++
		if req.URL.Scheme != "https" || req.URL.Host != "api.github.com" || req.Header.Get("Authorization") != "Bearer mock-archive-token" {
			t.Fatalf("request escaped trusted API: %s", req.URL)
		}
		if req.Method == http.MethodDelete {
			t.Fatal("archive attempted remote deletion")
		}
		if req.URL.Path == "/repos/fixture/private-archive" {
			return respond(200, testLabRepo{FullName: "fixture/private-archive", Private: mock.private, Archived: mock.archived, DefaultBranch: "main"}), nil
		}
		if req.URL.Path == "/user/repos" && req.Method == http.MethodPost {
			mock.posts++
			var body map[string]any
			_ = json.NewDecoder(req.Body).Decode(&body)
			if body["private"] != true || body["auto_init"] != true {
				t.Fatal("archive repo creation not private and initialized")
			}
			return respond(201, testLabRepo{FullName: "fixture/" + body["name"].(string), Private: true, DefaultBranch: "main"}), nil
		}
		if strings.Contains(req.URL.Path, "/git/blobs/") {
			mock.blobReads++
			sha := req.URL.Path[strings.LastIndex(req.URL.Path, "/")+1:]
			for _, raw := range mock.files {
				if issuePackageGitBlobSHA(raw) == sha {
					return respond(200, issuePackageGitHubContent{SHA: sha, Size: len(raw), Encoding: "base64", Content: base64.StdEncoding.EncodeToString(raw)}), nil
				}
			}
			return respond(404, nil), nil
		}
		if req.URL.Path == "/repos/fixture/private-archive/commits" {
			mock.historyReads++
			if req.Method != http.MethodGet || req.URL.Query().Get("path") != "packages" || req.URL.Query().Get("sha") != "main" || req.URL.Query().Get("per_page") != "100" {
				t.Fatal("history lookup was not bounded to the archive directory and branch")
			}
			if mock.historyStatus != 0 {
				return respond(mock.historyStatus, nil), nil
			}
			rows := []any{}
			for _, message := range mock.history {
				rows = append(rows, map[string]any{"commit": map[string]string{"message": message}})
			}
			return respond(200, rows), nil
		}
		prefix := "/repos/fixture/private-archive/contents/"
		if !strings.HasPrefix(req.URL.Path, prefix) {
			t.Fatalf("unexpected archive endpoint %s", req.URL)
		}
		path := strings.TrimPrefix(req.URL.Path, prefix)
		if mock.redirect {
			response := respond(302, nil)
			response.Header.Set("Location", "https://not-github.example.test/steal")
			return response, nil
		}
		if path == issuePackageArchiveDirectory && req.Method == http.MethodGet {
			rows := []issuePackageGitHubContent{}
			for name, raw := range mock.files {
				rows = append(rows, issuePackageGitHubContent{Type: "file", Path: name, SHA: issuePackageGitBlobSHA(raw), Size: len(raw)})
			}
			rows = append(rows, issuePackageGitHubContent{Type: "file", Path: ".github/workflows/ignored.yml", SHA: strings.Repeat("a", 40)})
			return respond(200, rows), nil
		}
		if !strings.HasPrefix(path, issuePackageArchiveDirectory+"/") {
			t.Fatal("archive used a path outside packages")
		}
		if req.Method == http.MethodGet {
			mock.contentReads++
			raw, exists := mock.files[path]
			if !exists {
				return respond(404, nil), nil
			}
			sha := issuePackageGitBlobSHA(raw)
			if mock.shaOverride != "" {
				sha = mock.shaOverride
			}
			content := issuePackageGitHubContent{Type: "file", Path: path, SHA: sha, Size: len(raw), Encoding: "base64", Content: base64.StdEncoding.EncodeToString(raw)}
			if len(raw) > 1<<20 {
				content.Encoding = "none"
				content.Content = ""
			}
			return respond(200, content), nil
		}
		if req.Method == http.MethodPut {
			mock.puts++
			var body struct{ Content, SHA, Branch, Message string }
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			current, exists := mock.files[path]
			if mock.conflict || (exists && body.SHA != issuePackageGitBlobSHA(current)) || (!exists && body.SHA != "") {
				return respond(409, nil), nil
			}
			if body.Branch != "main" {
				t.Fatal("backup branch not pinned")
			}
			raw, err := base64.StdEncoding.DecodeString(body.Content)
			if err != nil {
				t.Fatal(err)
			}
			mock.files[path] = raw
			mock.history = append([]string{body.Message}, mock.history...)
			return respond(201, map[string]any{"content": issuePackageGitHubContent{Type: "file", Path: path, SHA: issuePackageGitBlobSHA(raw), Size: len(raw)}}), nil
		}
		return nil, fmt.Errorf("unexpected method %s", req.Method)
	})}
	return service, mock
}

func TestIssuePackageArchiveBackupRestoreAndPrivacy(t *testing.T) {
	p, s, pkg := issuePackageTransferFixture(t)
	github, mock := issuePackageArchiveMockService(t)
	p.testLab = github
	call := func(req issuePackageRequest) any {
		t.Helper()
		result, err := p.handleIssuePackageTransfer(context.Background(), s, req)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	req := issuePackageRequest{Action: "archive-inspect", ID: pkg.ID, Repository: "fixture/private-archive"}
	inspection := call(req).(map[string]any)
	if inspection["exists"] != false || mock.puts != 0 {
		t.Fatal("inspect mutated remote state")
	}
	req.Action = "archive-backup"
	req.ReviewToken = inspection["reviewToken"].(string)
	result := call(req).(map[string]any)
	if mock.puts != 1 || result["sha"] == "" {
		t.Fatal("backup did not produce verified remote identity")
	}
	path, _ := issuePackageArchivePath(pkg.ID)
	if bytes.Contains(mock.files[path], []byte("private-note-marker")) || bytes.Contains(mock.files[path], []byte("Saved local test result")) {
		t.Fatal("default archive included private notes or artifact bytes")
	}
	if _, err := p.handleIssuePackageTransfer(context.Background(), s, req); err == nil {
		t.Fatal("stale remote review overwrote a newer backup")
	}
	list := call(issuePackageRequest{Action: "archive-list", Repository: req.Repository}).(map[string]any)
	items := list["items"].([]issuePackageArchiveFile)
	if len(items) != 1 || items[0].Name != pkg.Title || items[0].SHA != result["sha"] {
		t.Fatalf("unexpected archived package: %+v", items)
	}
	loaded := call(issuePackageRequest{Action: "archive-load", Repository: req.Repository, SourceID: pkg.ID, RemoteSHA: result["sha"].(string)}).(map[string]any)
	bundle := loaded["bundle"].(issuePackageBundle)
	preview := loaded["preview"].(issuePackageImportPreview)
	before, _ := s.list()
	if len(before) != 1 {
		t.Fatal("archive-load wrote local package without confirmation")
	}
	imported := call(issuePackageRequest{Action: "import", Bundle: &bundle, ReviewToken: preview.ReviewToken, Confirm: typedConfirmationPhrase}).(map[string]any)["package"].(issuePackage)
	if imported.OriginID != pkg.ID || imported.ID == pkg.ID {
		t.Fatal("remote restore overwrote original identity")
	}
	// A private repository can change visibility between review and backup.
	req.Action = "archive-inspect"
	inspection = call(req).(map[string]any)
	req.Action = "archive-backup"
	req.ReviewToken = inspection["reviewToken"].(string)
	req.RemoteSHA = inspection["remoteSha"].(string)
	mock.private = false
	if _, err := p.handleIssuePackageTransfer(context.Background(), s, req); err == nil {
		t.Fatal("backup to public repository accepted")
	}
	if mock.puts != 1 {
		t.Fatal("privacy failure still wrote remote data")
	}
}

func TestIssuePackageArchiveDiscoverabilityOnFirstRestore(t *testing.T) {
	p, s, pkg := issuePackageTransferFixture(t)
	github, mock := issuePackageArchiveMockService(t)
	p.testLab = github
	pkg.OriginID = cachelab.ID() // A previously imported package has a new local ID.
	pkg.Title = "Fixes #9 for @tester · 多言語"
	pkg.IssueURL = "https://github.com/rancher/rancher/issues/102#issuecomment-77"
	if err := s.saveLocked(pkg); err != nil {
		t.Fatal(err)
	}
	req := issuePackageRequest{Action: "archive-inspect", ID: pkg.ID, Repository: "fixture/private-archive"}
	review, err := p.handleIssuePackageTransfer(context.Background(), s, req)
	if err != nil {
		t.Fatal(err)
	}
	req.Action, req.ReviewToken = "archive-backup", review.(map[string]any)["reviewToken"].(string)
	backup, err := p.handleIssuePackageTransfer(context.Background(), s, req)
	if err != nil {
		t.Fatal(err)
	}
	sha := backup.(map[string]any)["sha"].(string)
	if len(mock.files) != 1 || len(mock.history) != 1 || strings.Contains(mock.history[0], "@tester") {
		t.Fatal("expected one backup with metadata that cannot trigger mentions")
	}
	_, trailer, _ := strings.Cut(mock.history[0], issuePackageArchiveTrailer)
	raw, err := base64.RawURLEncoding.DecodeString(trailer)
	var fields map[string]string
	if err != nil || json.Unmarshal(raw, &fields) != nil || len(fields) != 4 || fields["id"] != pkg.OriginID || fields["sha"] != sha || fields["name"] != pkg.Title || fields["issue"] != "rancher/rancher#102" {
		t.Fatalf("unexpected commit metadata: %s", raw)
	}
	oldID := cachelab.ID()
	oldPath, _ := issuePackageArchivePath(oldID)
	legacy, err := s.buildBundle(pkg.ID, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	legacy.Package.ID, legacy.Package.OriginID, legacy.Package.Title = oldID, "", "Legacy investigation"
	legacyRaw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	// Valid JSON above the inline-content limit. Browsing should not read it.
	mock.files[oldPath] = append(bytes.Repeat([]byte(" "), 1<<20), legacyRaw...)
	mock.history = append([]string{
		"Back up Runway issue package " + oldID, // An older writer.
		issuePackageArchiveCommit(issuePackageArchiveLabel{ID: oldID, SHA: sha, Name: "Superseded label"}),
		issuePackageArchiveCommit(issuePackageArchiveLabel{ID: oldID, SHA: issuePackageGitBlobSHA(mock.files[oldPath]), Name: "Unrecognized issue", Issue: "https://example.test/private"}),
	}, mock.history...)

	// Browse and preview on a different installation with an empty local library.
	fresh, err := newIssuePackageService(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	reads := mock.contentReads
	list := func() map[string]issuePackageArchiveFile {
		t.Helper()
		result, err := p.handleIssuePackageTransfer(context.Background(), fresh, issuePackageRequest{Action: "archive-list", Repository: req.Repository})
		if err != nil {
			t.Fatal(err)
		}
		items := map[string]issuePackageArchiveFile{}
		for _, file := range result.(map[string]any)["items"].([]issuePackageArchiveFile) {
			items[file.ID] = file
		}
		return items
	}
	items := list()
	if len(items) != 2 || items[pkg.OriginID].Name != pkg.Title || items[pkg.OriginID].Issue != fields["issue"] || items[oldID].Name != "" || items[oldID].Path != oldPath {
		t.Fatalf("fresh archive listing: %+v", items)
	}
	mock.historyStatus = 403
	items = list()
	if len(items) != 2 || items[pkg.OriginID].Name != "" || items[pkg.OriginID].SHA != sha || mock.contentReads != reads || mock.blobReads != 0 || mock.historyReads != 2 || mock.puts != 1 {
		t.Fatalf("history denial must leave a browsable archive with no package downloads: %+v", items)
	}
	load := issuePackageRequest{Action: "archive-load", Repository: req.Repository, SourceID: oldID, RemoteSHA: items[oldID].SHA}
	result, err := p.handleIssuePackageTransfer(context.Background(), fresh, load)
	if err != nil || result.(map[string]any)["preview"].(issuePackageImportPreview).Title != legacy.Package.Title || result.(map[string]any)["issue"] != fields["issue"] || mock.blobReads != 1 {
		t.Fatalf("failed to review the selected backup: %v", err)
	}
	load.RemoteSHA = strings.Repeat("0", 40)
	if _, err := p.handleIssuePackageTransfer(context.Background(), fresh, load); err == nil {
		t.Fatal("review accepted a different file revision")
	}
}

func TestIssuePackageArchiveRejectsStaleLocalAndRemoteConflicts(t *testing.T) {
	p, s, pkg := issuePackageTransferFixture(t)
	github, mock := issuePackageArchiveMockService(t)
	p.testLab = github
	req := issuePackageRequest{Action: "archive-inspect", ID: pkg.ID, Repository: "fixture/private-archive"}
	value, err := p.handleIssuePackageTransfer(context.Background(), s, req)
	if err != nil {
		t.Fatal(err)
	}
	inspection := value.(map[string]any)
	req.Action = "archive-backup"
	req.ReviewToken = inspection["reviewToken"].(string)
	pkg.Revision = cachelab.ID()
	pkg.Title = "Changed after review"
	if err = s.saveLocked(pkg); err != nil {
		t.Fatal(err)
	}
	if _, err = p.handleIssuePackageTransfer(context.Background(), s, req); err == nil || mock.puts != 0 {
		t.Fatal("stale local revision was uploaded")
	}
	req.Action = "archive-inspect"
	value, err = p.handleIssuePackageTransfer(context.Background(), s, req)
	if err != nil {
		t.Fatal(err)
	}
	inspection = value.(map[string]any)
	req.Action = "archive-backup"
	req.ReviewToken = inspection["reviewToken"].(string)
	mock.conflict = true
	if _, err = p.handleIssuePackageTransfer(context.Background(), s, req); err == nil {
		t.Fatal("remote compare-and-swap failure hidden")
	}
	restored, err := s.get(pkg.ID)
	if err != nil || restored.Title != pkg.Title || restored.Revision != pkg.Revision {
		t.Fatal("remote failure changed local package")
	}
	mock.conflict = false
	req.ArtifactNames = []string{pkg.Sessions[0].Evidence[0].Artifact.Name}
	if _, err = p.handleIssuePackageTransfer(context.Background(), s, req); err == nil {
		t.Fatal("artifact inclusion changed after review")
	}
}

func TestIssuePackageArchiveFixedPathsLargeBlobAndRedirectGuard(t *testing.T) {
	github, mock := issuePackageArchiveMockService(t)
	repo := testLabRepo{FullName: "fixture/private-archive", Private: true, DefaultBranch: "main"}
	id := cachelab.ID()
	path, _ := issuePackageArchivePath(id)
	mock.files[path] = []byte(strings.Repeat("a", (1<<20)+100))
	raw, record, err := issuePackageReadArchive(context.Background(), github, repo, id)
	if err != nil || len(raw) != (1<<20)+100 || record.SHA != issuePackageGitBlobSHA(raw) {
		t.Fatalf("large immutable blob: %v", err)
	}
	for _, invalid := range []string{"../secrets", ".github/workflows/run", "", strings.Repeat("a", 25)} {
		count := mock.requests
		if _, _, err = issuePackageReadArchive(context.Background(), github, repo, invalid); err == nil || mock.requests != count {
			t.Fatal("invalid path reached GitHub")
		}
	}
	mock.files[path] = []byte("small blob")
	mock.shaOverride = strings.Repeat("0", 40)
	if _, _, err = issuePackageReadArchive(context.Background(), github, repo, id); err == nil {
		t.Fatal("corrupt remote content identity accepted")
	}
	mock.shaOverride = ""
	mock.redirect = true
	if _, _, err = issuePackageReadArchive(context.Background(), github, repo, id); err == nil {
		t.Fatal("credential-bearing redirect accepted")
	}
}

func TestIssuePackageArchiveCreateIsExplicitAndPrivate(t *testing.T) {
	p, s, _ := issuePackageTransferFixture(t)
	github, mock := issuePackageArchiveMockService(t)
	p.testLab = github
	req := issuePackageRequest{Action: "archive-create", Repository: "package-backup"}
	if _, err := p.handleIssuePackageTransfer(context.Background(), s, req); err == nil || mock.posts != 0 {
		t.Fatal("repository created without confirmation")
	}
	req.Confirm = typedConfirmationPhrase
	if _, err := p.handleIssuePackageTransfer(context.Background(), s, req); err != nil || mock.posts != 1 {
		t.Fatal("private repo creation failed", err)
	}
	req.Repository = "other/existing"
	if _, err := p.handleIssuePackageTransfer(context.Background(), s, req); err == nil || mock.posts != 1 {
		t.Fatal("creation accepted existing repository path")
	}
}

func TestIssuePackageArchivePreservesUnrecognizedRemoteFile(t *testing.T) {
	p, s, pkg := issuePackageTransferFixture(t)
	github, mock := issuePackageArchiveMockService(t)
	p.testLab = github
	path, _ := issuePackageArchivePath(pkg.ID)
	existing := []byte(`{"important":"not a Runway package"}`)
	mock.files[path] = existing
	req := issuePackageRequest{Action: "archive-inspect", ID: pkg.ID, Repository: "fixture/private-archive"}
	if _, err := p.handleIssuePackageTransfer(context.Background(), s, req); err == nil || !strings.Contains(err.Error(), "preserved") {
		t.Fatal("unrecognized remote file was accepted for replacement", err)
	}
	if mock.puts != 0 || !bytes.Equal(mock.files[path], existing) {
		t.Fatal("remote file changed")
	}
	bundle, err := s.buildBundle(pkg.ID, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	bundle.Package.ID = cachelab.ID()
	raw, _ := json.Marshal(bundle)
	mock.files[path] = raw
	if _, err := p.handleIssuePackageTransfer(context.Background(), s, req); err == nil {
		t.Fatal("different package at same path accepted")
	}
}
