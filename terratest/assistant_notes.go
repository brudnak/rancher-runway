package test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/brudnak/ha-rancher-rke2/internal/buildinfo"
)

const assistantNoteLimit = 50
const assistantNoteChars = 1000

type assistantNote struct {
	ID        string    `json:"id"`
	Text      string    `json:"text"`
	Revision  string    `json:"revision"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type assistantNotesFile struct {
	Version int             `json:"version"`
	Notes   []assistantNote `json:"notes"`
}

type assistantNotesResult struct {
	Notes    []assistantNote `json:"notes"`
	Total    int             `json:"total"`
	Limit    int             `json:"limit"`
	MaxChars int             `json:"maxChars"`
}

// A user's notes are independent of chat, provider, and checkout. The root is
// internal so a request cannot choose a filesystem path.
type assistantNotes struct{ root string }

func (s assistantNotes) directory() (string, error) {
	if s.root != "" {
		return s.root, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, buildinfo.DesktopName, "Assistant"), nil
}

var assistantNoteID = regexp.MustCompile(`^[0-9a-f]{32}$`)
var assistantNoteKey = regexp.MustCompile(`\b(?:sk-(?:proj-|ant-)?[A-Za-z0-9_-]{16,}|AIza[A-Za-z0-9_-]{35}|AKIA[A-Z0-9]{16}|github_pat_[A-Za-z0-9_]{20,})\b`)

func assistantNoteText(text string) (string, error) {
	text = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"))
	if text == "" || utf8.RuneCountInString(text) > assistantNoteChars {
		return "", assistantError(400, "Write a note between 1 and 1,000 characters.")
	}
	if strings.ContainsFunc(text, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) {
		return "", assistantError(400, "Remove control characters from the note.")
	}
	if _, credential := redactIssuePackageLog([]byte(text), nil); credential || assistantNoteKey.MatchString(text) {
		return "", assistantError(400, "Remove credentials from the note before saving.")
	}
	return text, nil
}

func readAssistantNotes(dir string) (assistantNotesFile, error) {
	var store assistantNotesFile
	b, err := testLabPrivateRead(filepath.Join(dir, "notes.json"), 1<<20)
	if errors.Is(err, os.ErrNotExist) {
		return assistantNotesFile{Version: 1, Notes: []assistantNote{}}, nil
	}
	if err != nil {
		return store, err
	}
	if !utf8.Valid(b) || json.Unmarshal(b, &store) != nil || store.Version != 1 || store.Notes == nil || len(store.Notes) > assistantNoteLimit {
		return store, assistantError(500, "The saved notes file could not be read. Its contents were preserved.")
	}
	ids := make(map[string]bool, len(store.Notes))
	for _, n := range store.Notes {
		if ids[n.ID] || !assistantNoteID.MatchString(n.ID) || !assistantNoteID.MatchString(n.Revision) || n.UpdatedAt.IsZero() || n.Text == "" || utf8.RuneCountInString(n.Text) > assistantNoteChars {
			return store, assistantError(500, "The saved notes file contains an invalid record. Its contents were preserved.")
		}
		ids[n.ID] = true
	}
	return store, nil
}

func (s assistantNotes) action(ctx context.Context, req assistantRequest) (assistantNotesResult, error) {
	var result assistantNotesResult
	dir, err := s.directory()
	if err != nil {
		return result, err
	}
	if req.Action == "notes-list" {
		if utf8.RuneCountInString(req.Query) > assistantNoteChars {
			return result, assistantError(400, "Use a shorter note search.")
		}
		store, err := readAssistantNotes(dir)
		if err != nil {
			return result, err
		}
		return store.list(req.Query), nil
	}
	if req.Action != "notes-save" && req.Action != "notes-delete" {
		return result, assistantError(400, "Unknown notes action.")
	}
	if req.ID == "" && (req.Revision != "" || req.Action == "notes-delete") || req.ID != "" && (!assistantNoteID.MatchString(req.ID) || !assistantNoteID.MatchString(req.Revision)) {
		return result, assistantError(400, "Choose a saved note with its current revision.")
	}
	if req.Action == "notes-save" {
		req.Text, err = assistantNoteText(req.Text)
		if err != nil {
			return result, err
		}
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return result, err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return result, errors.New("invalid assistant directory")
	}
	if err = os.Chmod(dir, 0700); err != nil {
		return result, err
	}

	// Atomic replacement makes reads lock-free. Serialize the full read/compare/write
	// operation across processes so unrelated simultaneous edits both survive.
	lockCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	unlock, err := lockAssistantFile(lockCtx, filepath.Join(dir, "notes.lock"))
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return result, assistantError(http.StatusServiceUnavailable, "Another window is saving notes. Try again.")
		}
		return result, err
	}
	defer unlock()
	store, err := readAssistantNotes(dir)
	if err != nil {
		return result, err
	}
	changed, err := store.apply(req)
	if err != nil {
		return result, err
	}
	if changed {
		data, err := json.Marshal(store)
		if err != nil {
			return result, err
		}
		if err = testLabAtomicFile(dir, "notes.json", data); err != nil {
			return result, err
		}
	}
	return store.list(""), nil
}

func (s *assistantNotesFile) apply(req assistantRequest) (bool, error) {
	index := slices.IndexFunc(s.Notes, func(n assistantNote) bool { return n.ID == req.ID })
	if req.ID != "" {
		if index < 0 {
			if req.Action == "notes-delete" {
				return false, nil
			} // A retried delete already succeeded.
			return false, assistantError(409, "This note was deleted. Refresh your notes before saving.")
		}
		if req.Action == "notes-save" && s.Notes[index].Text == req.Text {
			return false, nil
		}
		if s.Notes[index].Revision != req.Revision {
			return false, assistantError(409, "This note changed in another window. Refresh and review it before saving.")
		}
	}
	if req.Action == "notes-delete" {
		s.Notes = slices.Delete(s.Notes, index, index+1)
		return true, nil
	}
	// Preserve capitalization and formatting. Whitespace differences alone are
	// insufficient to create a second copy of the same note.
	compact := strings.Join(strings.Fields(req.Text), " ")
	for i, n := range s.Notes {
		if i != index && strings.Join(strings.Fields(n.Text), " ") == compact {
			if index < 0 {
				return false, nil
			}
			return false, assistantError(409, "Another saved note already contains this text.")
		}
	}
	if index < 0 && len(s.Notes) >= assistantNoteLimit {
		return false, assistantError(409, "All 50 notes are in use. Edit or delete a note to make room.")
	}
	rev, err := randomConfirmationToken()
	if err != nil {
		return false, err
	}
	n := assistantNote{ID: req.ID, Revision: rev, Text: req.Text, UpdatedAt: time.Now().UTC()}
	if index >= 0 {
		s.Notes[index] = n
		return true, nil
	}
	n.ID, err = randomConfirmationToken()
	if err != nil {
		return false, err
	}
	s.Notes = append(s.Notes, n)
	return true, nil
}

func (s assistantNotesFile) list(query string) assistantNotesResult {
	result := assistantNotesResult{Notes: []assistantNote{}, Total: len(s.Notes), Limit: assistantNoteLimit, MaxChars: assistantNoteChars}
	words := strings.Fields(strings.ToLower(query))
	for _, n := range s.Notes {
		text := strings.ToLower(n.Text)
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) }) {
			result.Notes = append(result.Notes, n)
		}
	}
	slices.SortFunc(result.Notes, func(a, b assistantNote) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	return result
}
