//go:build runway_preview

package test

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPreviewUsesSeparateUserLibraries(t *testing.T) {
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	preview := filepath.Join(config, "Rancher Runway Preview")
	for _, tc := range []struct {
		name string
		path func() (string, error)
		want string
	}{
		{"test templates", (&testLabService{}).configDirectory, filepath.Join(preview, "Test Lab", "configs")},
		{"assistant notes", (assistantNotes{}).directory, filepath.Join(preview, "Assistant")},
		{"assistant accounts", (&assistantChatGPT{}).directory, filepath.Join(preview, "Assistant", "ChatGPT")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.path()
			if err != nil || got != tc.want {
				t.Fatalf("directory = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}
