package test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/brudnak/ha-rancher-rke2/internal/buildinfo"
)

var keychainIdentifier = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,160}$`)

// Both identifiers are app-defined. The credential is supplied over stdin so
// it never appears in process arguments. "exists" reads metadata only.
func runwayKeychainCredential(ctx context.Context, service, action, id, value string) (string, error) {
	if runtime.GOOS != "darwin" {
		return "", errors.New("saved credentials require macOS Keychain; leave Remember off to use this session")
	}
	scopedService := service + buildinfo.KeychainSuffix
	if !keychainIdentifier.MatchString(scopedService) || !keychainIdentifier.MatchString(id) {
		return "", errors.New("invalid Keychain identifier")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	args := []string{"find-generic-password", "-s", scopedService, "-a", id}
	switch action {
	case "exists":
	case "read":
		args = append(args, "-w")
	case "delete":
		args[0] = "delete-generic-password"
	case "write":
		cmd := exec.CommandContext(ctx, "/usr/bin/security", "-i")
		encoded := base64.StdEncoding.EncodeToString([]byte(value))
		cmd.Stdin = strings.NewReader(fmt.Sprintf("add-generic-password -U -s %s -a %s -w %s\n", scopedService, id, encoded))
		if err := cmd.Run(); err != nil {
			return "", errors.New("Keychain could not save the credential")
		}
		got, err := runwayKeychainCredential(ctx, service, "read", id, "")
		if err != nil || got != value {
			return "", errors.New("Keychain did not save the credential")
		}
		return "", nil
	default:
		return "", errors.New("invalid Keychain operation")
	}
	data, err := exec.CommandContext(ctx, "/usr/bin/security", args...).Output()
	if err != nil {
		var exit *exec.ExitError
		if (action == "delete" || action == "exists") && errors.As(err, &exit) && exit.ExitCode() == 44 {
			return "", nil
		}
		return "", errors.New("Keychain credential unavailable; reconnect or enter the configuration again")
	}
	switch action {
	case "exists":
		return "present", nil
	case "delete":
		return "", nil
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(data)))
	if err != nil {
		return "", errors.New("Keychain credential is unreadable")
	}
	return string(decoded), nil
}
