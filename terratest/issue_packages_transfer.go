package test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/brudnak/ha-rancher-rke2/internal/cachelab"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const issuePackageBundleFormat = "rancher-runway/issue-package"
const issuePackageBundleVersion = 1

type issuePackageBundledArtifact struct {
	Name      string `json:"name"`
	MediaType string `json:"mediaType"`
	SHA256    string `json:"sha256"`
	Data      string `json:"data"`
}
type issuePackageBundle struct {
	Format     string                        `json:"format"`
	Version    int                           `json:"version"`
	ExportedAt time.Time                     `json:"exportedAt"`
	Package    issuePackage                  `json:"package"`
	Artifacts  []issuePackageBundledArtifact `json:"artifacts"`
}
type issuePackageImportPreview struct {
	ReviewToken string   `json:"reviewToken"`
	Title       string   `json:"title"`
	IssueURL    string   `json:"issueUrl"`
	FixURL      string   `json:"fixUrl"`
	FixTitle    string   `json:"fixTitle"`
	Cases       int      `json:"cases"`
	Sessions    int      `json:"sessions"`
	Artifacts   int      `json:"artifacts"`
	Bytes       int64    `json:"bytes"`
	Warnings    []string `json:"warnings"`
}

func (b *issuePackageBundle) UnmarshalJSON(raw []byte) error {
	if len(raw) > issuePackageTotalLimit {
		return errors.New("package bundle exceeds 64 MiB")
	}
	if err := issuePackageRejectDuplicateKeys(raw); err != nil {
		return err
	}
	type plain issuePackageBundle
	var value plain
	if err := decodeIssuePackage(raw, &value); err != nil {
		return err
	}
	*b = issuePackageBundle(value)
	return nil
}

func issuePackageRejectDuplicateKeys(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	var visit func() error
	visit = func() error {
		token, err := d.Token()
		if err != nil {
			return err
		}
		delim, ok := token.(json.Delim)
		if !ok {
			return nil
		}
		switch delim {
		case '{':
			keys := map[string]bool{}
			for d.More() {
				token, err := d.Token()
				if err != nil {
					return err
				}
				key, ok := token.(string)
				if !ok || keys[key] {
					return errors.New("package JSON has duplicate or invalid fields")
				}
				keys[key] = true
				if err = visit(); err != nil {
					return err
				}
			}
		case '[':
			for d.More() {
				if err := visit(); err != nil {
					return err
				}
			}
		default:
			return errors.New("unexpected JSON delimiter")
		}
		_, err = d.Token()
		return err
	}
	if err := visit(); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("unexpected extra package JSON")
	}
	return nil
}

func issuePackageDigest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func validateIssuePackageBundle(bundle *issuePackageBundle) (map[string][]byte, []string, error) {
	artifacts := map[string][]byte{}
	warnings := []string{}
	if bundle == nil || bundle.Format != issuePackageBundleFormat || bundle.Version != issuePackageBundleVersion || bundle.ExportedAt.IsZero() {
		return nil, nil, errors.New("choose a Runway Issue Package bundle (format version 1)")
	}
	raw, err := json.Marshal(bundle)
	if err != nil || len(raw) > issuePackageTotalLimit {
		return nil, nil, errors.New("package bundle exceeds 64 MiB")
	}
	if err = validateIssuePackage(bundle.Package); err != nil {
		return nil, nil, err
	}
	declared := map[string]issuePackageArtifact{}
	for _, session := range bundle.Package.Sessions {
		if session.Status == "active" {
			warnings = append(warnings, "Active session “"+session.Name+"” will import as completed and inconclusive; no tests will run.")
		}
		for _, e := range session.Evidence {
			if err := validateIssuePackageEvidenceMetadata(e); err != nil {
				return nil, nil, err
			}
			if e.Artifact != nil {
				declared[e.Artifact.Name] = *e.Artifact
			}
		}
	}
	for _, artifact := range bundle.Artifacts {
		metadata, exists := declared[artifact.Name]
		if !exists || !validPackageArtifactName(artifact.Name) || artifacts[artifact.Name] != nil || metadata.MediaType != artifact.MediaType || metadata.SHA256 != artifact.SHA256 {
			return nil, nil, errors.New("bundle artifact is duplicated, undeclared, or does not match its evidence")
		}
		if len(artifact.Data) > base64.StdEncoding.EncodedLen(issuePackageArtifactLimit) {
			return nil, nil, errors.New("bundle artifact exceeds 32 MiB")
		}
		data, err := base64.StdEncoding.Strict().DecodeString(artifact.Data)
		if err != nil || int64(len(data)) != metadata.Bytes || len(data) > issuePackageArtifactLimit || issuePackageDigest(data) != metadata.SHA256 {
			return nil, nil, errors.New("bundle artifact failed size or SHA-256 validation")
		}
		if (artifact.MediaType == "text/plain" && (!strings.HasSuffix(artifact.Name, ".log") || !utf8.Valid(data))) || (artifact.MediaType == "application/vnd.sqlite3" && (!strings.HasSuffix(artifact.Name, ".db") || len(data) < 16 || string(data[:16]) != "SQLite format 3\x00")) {
			return nil, nil, errors.New("bundle artifact content does not match its declared format")
		}
		artifacts[artifact.Name] = data
	}
	missing := 0
	for name := range declared {
		if _, ok := artifacts[name]; !ok {
			missing++
		}
	}
	if missing > 0 {
		warnings = append(warnings, fmt.Sprintf("%d evidence files were omitted; their metadata will be preserved without file contents.", missing))
	}
	warnings = append(warnings, "Import creates a separate local package. Source cluster IDs are preserved as historical metadata; no credentials or live connections are restored.")
	return artifacts, warnings, nil
}

// Strict allowlists prevent portable metadata from introducing hidden credentials
// or local paths into a package. Author-written prose remains unchanged.
func validateIssuePackageEvidenceMetadata(e issuePackageEvidence) error {
	raw := bytes.TrimSpace(e.Metadata)
	if len(raw) == 0 || raw[0] != '{' {
		return errors.New("evidence metadata must be an object")
	}
	if err := issuePackageRejectDuplicateKeys(e.Metadata); err != nil {
		return err
	}
	switch e.Kind {
	case "test-run":
		var value issuePackageTestRunMetadata
		return decodeIssuePackage(e.Metadata, &value)
	case "cache-snapshot":
		var value issuePackageCacheMetadata
		return decodeIssuePackage(e.Metadata, &value)
	case "pod-logs":
		return validateIssuePackageLogMetadata(e.Metadata)
	case "note":
		var value map[string]json.RawMessage
		if err := decodeIssuePackage(e.Metadata, &value); err != nil || value == nil || len(value) > 0 {
			return errors.New("note evidence metadata must be an empty object")
		}
		return nil
	}
	return errors.New("unknown evidence kind")
}

func (s *issuePackageService) buildBundle(id string, includeNotes bool, names []string) (issuePackageBundle, error) {
	pkg, err := s.get(id)
	if err != nil {
		return issuePackageBundle{}, err
	}
	if !includeNotes {
		pkg.Notes = ""
	}
	// Current collectors sanitize commands when recording them. Imported and
	// older packages may predate that boundary, so sanitize the export copy too.
	// Keep the preserved local record intact; a private backup uses this same path.
	for i := range pkg.Sessions {
		session := &pkg.Sessions[i]
		session.Environment.HelmCommand = sanitizeIssuePackageHelmCommand(session.Environment.HelmCommand)
		if session.Baseline != nil {
			session.Baseline.Environment.HelmCommand = sanitizeIssuePackageHelmCommand(session.Baseline.Environment.HelmCommand)
		}
	}
	bundle := issuePackageBundle{Format: issuePackageBundleFormat, Version: 1, ExportedAt: time.Now().UTC(), Package: pkg, Artifacts: []issuePackageBundledArtifact{}}
	declared := map[string]issuePackageArtifact{}
	for _, session := range pkg.Sessions {
		for _, e := range session.Evidence {
			if e.Artifact != nil {
				declared[e.Artifact.Name] = *e.Artifact
			}
		}
	}
	selected := map[string]bool{}
	for _, name := range names {
		if selected[name] {
			return bundle, errors.New("an artifact was selected more than once")
		}
		selected[name] = true
		metadata, ok := declared[name]
		if !ok {
			return bundle, errors.New("selected artifact no longer belongs to this package")
		}
		path, err := s.artifactPath(pkg.ID, name)
		if err != nil {
			return bundle, err
		}
		raw, err := issuePackageReadBounded(path, issuePackageArtifactLimit)
		if err != nil {
			return bundle, err
		}
		if int64(len(raw)) != metadata.Bytes || issuePackageDigest(raw) != metadata.SHA256 {
			return bundle, errors.New("saved evidence changed; inspect the artifact before exporting")
		}
		bundle.Artifacts = append(bundle.Artifacts, issuePackageBundledArtifact{Name: name, MediaType: metadata.MediaType, SHA256: metadata.SHA256, Data: base64.StdEncoding.EncodeToString(raw)})
	}
	for i := range bundle.Package.Sessions {
		for j := range bundle.Package.Sessions[i].Evidence {
			artifact := bundle.Package.Sessions[i].Evidence[j].Artifact
			if artifact != nil {
				artifact.Omitted = !selected[artifact.Name]
			}
		}
	}
	sort.Slice(bundle.Artifacts, func(i, j int) bool { return bundle.Artifacts[i].Name < bundle.Artifacts[j].Name })
	if _, _, err := validateIssuePackageBundle(&bundle); err != nil {
		return bundle, err
	}
	return bundle, nil
}

func issuePackageBundleFingerprint(bundle issuePackageBundle) string {
	// Export time is descriptive, not package content; revision and all selected
	// evidence bytes remain covered so a changed plan cannot reuse a review.
	bundle.ExportedAt = time.Time{}
	raw, _ := json.Marshal(bundle)
	return issuePackageDigest(raw)
}

type issuePackageReview struct {
	Purpose     string `json:"purpose"`
	Fingerprint string `json:"fingerprint"`
	ExpiresAt   int64  `json:"expiresAt"`
}

func (p *localControlPanel) signIssuePackageReview(purpose, fingerprint string) string {
	raw, _ := json.Marshal(issuePackageReview{purpose, fingerprint, time.Now().Add(15 * time.Minute).Unix()})
	mac := hmac.New(sha256.New, []byte(p.token))
	mac.Write(raw)
	return base64.RawURLEncoding.EncodeToString(raw) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
func (p *localControlPanel) checkIssuePackageReview(token, purpose, fingerprint string) error {
	fail := errors.New("the package review expired or its content changed; preview it again")
	pieces := strings.Split(token, ".")
	if len(pieces) != 2 || len(token) > 2048 {
		return fail
	}
	raw, err := base64.RawURLEncoding.DecodeString(pieces[0])
	if err != nil {
		return fail
	}
	signature, err := base64.RawURLEncoding.DecodeString(pieces[1])
	if err != nil {
		return fail
	}
	mac := hmac.New(sha256.New, []byte(p.token))
	mac.Write(raw)
	if !hmac.Equal(mac.Sum(nil), signature) {
		return fail
	}
	var review issuePackageReview
	if json.Unmarshal(raw, &review) != nil || review.Purpose != purpose || review.Fingerprint != fingerprint || review.ExpiresAt < time.Now().Unix() {
		return fail
	}
	return nil
}

func (p *localControlPanel) previewIssuePackageImport(bundle *issuePackageBundle) (issuePackageImportPreview, error) {
	data, warnings, err := validateIssuePackageBundle(bundle)
	if err != nil {
		return issuePackageImportPreview{}, err
	}
	preview := issuePackageImportPreview{Title: bundle.Package.Title, IssueURL: bundle.Package.IssueURL, FixURL: bundle.Package.FixURL, FixTitle: bundle.Package.FixTitle, Cases: len(bundle.Package.Cases), Sessions: len(bundle.Package.Sessions), Artifacts: len(data), Warnings: warnings}
	for _, raw := range data {
		preview.Bytes += int64(len(raw))
	}
	// For import even the descriptive export timestamp is part of reviewed input.
	raw, _ := json.Marshal(bundle)
	preview.ReviewToken = p.signIssuePackageReview("import", issuePackageDigest(raw))
	return preview, nil
}

func (p *localControlPanel) handleIssuePackageTransfer(ctx context.Context, s *issuePackageService, req issuePackageRequest) (any, error) {
	switch req.Action {
	case "report", "case-report":
		pkg, err := s.get(req.ID)
		if err != nil {
			return nil, err
		}
		var markdown string
		if req.Action == "case-report" {
			markdown, err = issuePackageCaseMarkdown(pkg, req.SessionID, req.CaseID)
		} else {
			markdown, err = issuePackageMarkdown(pkg, req.SessionID, req.IncludeNotes)
		}
		return map[string]any{"markdown": markdown}, err
	case "export":
		bundle, err := s.buildBundle(req.ID, req.IncludeNotes, req.ArtifactNames)
		if err != nil {
			return nil, err
		}
		if req.Revision != "" && req.Revision != bundle.Package.Revision {
			return nil, errors.New("the package changed; reopen it and review your selections before exporting")
		}
		raw, err := json.MarshalIndent(bundle, "", "  ")
		if err != nil || len(raw) > issuePackageTotalLimit {
			return nil, errors.New("export exceeds 64 MiB; select fewer artifacts")
		}
		report, err := issuePackageMarkdown(bundle.Package, "", req.IncludeNotes)
		if err != nil {
			return nil, err
		}
		return s.saveIssuePackageExport(bundle.Package.Title, raw, []byte(report))
	case "import-preview":
		return p.previewIssuePackageImport(req.Bundle)
	case "import":
		if req.Confirm != typedConfirmationPhrase {
			return nil, errors.New("type confirm to import this package as a new copy")
		}
		data, _, err := validateIssuePackageBundle(req.Bundle)
		if err != nil {
			return nil, err
		}
		raw, _ := json.Marshal(req.Bundle)
		if err = p.checkIssuePackageReview(req.ReviewToken, "import", issuePackageDigest(raw)); err != nil {
			return nil, err
		}
		pkg, err := s.importPackage(req.Bundle.Package, data)
		if err != nil {
			return nil, err
		}
		return map[string]any{"package": pkg}, nil
	case "archive-inspect", "archive-backup", "archive-list", "archive-load", "archive-create":
		return p.issuePackageArchiveAction(ctx, s, req)
	}
	return nil, errors.New("unknown Issue Package action")
}

func (s *issuePackageService) saveIssuePackageExport(title string, bundle, report []byte) (any, error) {
	directory := s.exportRoot
	if directory == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		directory = filepath.Join(home, "Downloads")
	}
	if err := os.MkdirAll(directory, 0755); err != nil {
		return nil, err
	}
	prefix := cachelab.ID()[:8] + "-" + cachelab.FileLabel(title)
	names := []string{prefix + ".runway-issue-package.json", prefix + "-report.md"}
	written := []string{}
	success := false
	defer func() {
		if !success {
			for _, path := range written {
				_ = os.Remove(path)
			}
		}
	}()
	for i, raw := range [][]byte{bundle, report} {
		path := filepath.Join(directory, names[i])
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, err
		}
		written = append(written, path)
		_, err = file.Write(raw)
		if err == nil {
			err = file.Sync()
		}
		closeErr := file.Close()
		if err == nil {
			err = closeErr
		}
		if err != nil {
			return nil, err
		}
	}
	success = true
	return map[string]any{"filename": names[0], "path": written[0], "reportFilename": names[1], "reportPath": written[1]}, nil
}
