package test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/brudnak/ha-rancher-rke2/internal/buildinfo"
)

const chatGPTKeychainService = "com.brudnak.rancher-runway.assistant.chatgpt"

type chatGPTProfile struct {
	PlanDisabled bool   `json:"planDisabled,omitempty"`
	ID           string `json:"id"`
	ClientID     string `json:"clientId"`
	Subject      string `json:"subject"`
	Email        string `json:"email,omitempty"`
}

func (p chatGPTProfile) label() string {
	label := p.Email
	if label == "" {
		label = "ChatGPT account"
	}
	return label + " · " + p.ID[:min(8, len(p.ID))]
}
func chatGPTProfileID(clientID string) string {
	hash := sha256.Sum256([]byte(clientID))
	return hex.EncodeToString(hash[:16])
}

type chatGPTIndex struct {
	Host     string           `json:"host"`
	Active   string           `json:"active,omitempty"`
	Profiles []chatGPTProfile `json:"profiles,omitempty"`
}

func (index chatGPTIndex) profile(id string) chatGPTProfile {
	for _, profile := range index.Profiles {
		if profile.ID == id {
			return profile
		}
	}
	return chatGPTProfile{}
}

func (s *assistantChatGPT) directory() (string, error) {
	if s.root != "" {
		return s.root, nil
	}
	root, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, buildinfo.DesktopName, "Assistant", "ChatGPT"), nil
}
func (s *assistantChatGPT) index() (chatGPTIndex, error) {
	var index chatGPTIndex
	dir, err := s.directory()
	if err != nil {
		return index, err
	}
	b, err := testLabPrivateRead(filepath.Join(dir, "accounts.json"), 256<<10)
	if errors.Is(err, os.ErrNotExist) {
		return index, nil
	}
	if err != nil || json.Unmarshal(b, &index) != nil || index.Host == "" {
		return index, errors.New("Could not read the local ChatGPT account list")
	}
	return index, nil
}
func (s *assistantChatGPT) saveIndex(index chatGPTIndex) error {
	dir, err := s.directory()
	if err != nil {
		return err
	}
	raw, err := json.Marshal(index)
	if err != nil {
		return err
	}
	if err = writePrivateConfigAtomically(filepath.Join(dir, "accounts.json"), raw); err != nil {
		return errors.New("Could not save the ChatGPT account list on this computer")
	}
	return nil
}
func (s *assistantChatGPT) lockProfiles(ctx context.Context) (func(), error) {
	dir, err := s.directory()
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, errors.New("Could not open Runway’s local ChatGPT settings")
	}
	return lockChatGPTProfiles(ctx, filepath.Join(dir, "accounts.lock"))
}

func (s *assistantChatGPT) persistentTokens() bool {
	return runtime.GOOS == "darwin" || s.keyring != nil
}
func (s *assistantChatGPT) credentials(ctx context.Context, action, id string, value chatGPTTokenSet) (chatGPTTokenSet, bool, error) {
	var empty chatGPTTokenSet
	if !s.persistentTokens() {
		if s.volatile == nil {
			s.volatile = make(map[string]chatGPTTokenSet)
		}
		switch action {
		case "delete":
			delete(s.volatile, id)
		case "write":
			s.volatile[id] = value
		}
		v, ok := s.volatile[id]
		return v, ok, nil
	}
	store := s.keyring
	if store == nil {
		store = runwayKeychainCredential
	}
	if action == "read" || action == "exists" {
		has, err := store(ctx, chatGPTKeychainService, "exists", id, "")
		if err != nil || has == "" || action == "exists" {
			return empty, has != "", err
		}
	}
	payload := ""
	if action == "write" {
		b, err := json.Marshal(value)
		if err != nil {
			return empty, false, err
		}
		payload = string(b)
	}
	str, err := store(ctx, chatGPTKeychainService, action, id, payload)
	if err != nil {
		return empty, false, err
	}
	if action == "read" {
		var result chatGPTTokenSet
		if json.Unmarshal([]byte(str), &result) != nil || result.AccessToken == "" {
			return empty, false, errors.New("The saved ChatGPT connection could not be read. Sign in again")
		}
		return result, true, nil
	}
	return empty, action == "write", nil
}

func (s *assistantChatGPT) storeVerified(ctx context.Context, profile chatGPTProfile, tok chatGPTTokenSet) error {
	unlock, err := s.lockProfiles(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	index, err := s.index()
	if err != nil {
		return err
	}
	prior := index.profile(profile.ID)
	if prior.ID != "" && (prior.Subject != profile.Subject || prior.ClientID != profile.ClientID) {
		return errors.New("ChatGPT returned a different account for this saved connection")
	}
	// Write the new credential before publishing it as the selected connection.
	if _, _, err = s.credentials(ctx, "write", profile.ID, tok); err != nil {
		return err
	}
	index.Profiles = slices.DeleteFunc(index.Profiles, func(p chatGPTProfile) bool { return p.ID == profile.ID })
	index.Profiles = append(index.Profiles, profile)
	index.Active = profile.ID
	if err = s.saveIndex(index); err != nil && prior.ID == "" {
		_, _, _ = s.credentials(ctx, "delete", profile.ID, chatGPTTokenSet{})
	}
	return err
}
