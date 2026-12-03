package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/brudnak/ha-rancher-rke2/terratest/ui"
)

func TestCapabilitiesOffline(t *testing.T) {
	t.Chdir(t.TempDir())
	var out bytes.Buffer
	if err := runCapabilities([]string{"-json"}, &out); err != nil || out.String() != ui.RunwayCapabilitiesJSON || !json.Valid(out.Bytes()) {
		t.Fatalf("embedded catalog was unavailable outside the checkout: %v", err)
	}
	out.Reset()
	if err := runCapabilities(nil, &out); err != nil || !strings.Contains(out.String(), "My Work") || !strings.Contains(out.String(), "prepare_fix_environment") {
		t.Fatalf("catalog summary missing: %v", err)
	}
	if err := runCapabilities([]string{"apply"}, &out); err == nil {
		t.Fatal("accepted an execution argument to discovery")
	}
}
