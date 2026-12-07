package prbuild

import (
	"strings"

	"github.com/brudnak/ha-rancher-rke2/internal/imagelookup"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/types"
)

func platformMatches(selected, requested string) bool {
	if selected == requested {
		return true
	}
	variant, ok := strings.CutPrefix(selected, requested+"/")
	return ok && strings.Count(requested, "/") == 1 && variant != "" && !strings.Contains(variant, "/")
}

func prBuildPlatformIdentity(response imagelookup.InspectResponse, requested string) (string, string) {
	platform, digest := response.SelectedPlatform, response.SelectedManifestDigest
	// An empty selected platform alongside a resolved digest is an explicit unknown.
	if platform == "" && digest == "" {
		platform, digest = legacyImageIdentity(response, requested)
	}
	_, err := v1.NewHash(digest)
	if err != nil || (types.MediaType(response.MediaType).IsIndex() && digest == response.Digest) ||
		!platformMatches(platform, requested) ||
		(response.Platform != "" && !platformMatches(platform, response.Platform)) {
		return "", ""
	}
	return platform, digest
}

func legacyImageIdentity(response imagelookup.InspectResponse, requested string) (string, string) {
	config := response.Config
	if config.OS == "" || config.Architecture == "" {
		return "", ""
	}
	platform := v1.Platform{OS: config.OS, Architecture: config.Architecture, Variant: config.Variant}
	mediaType := types.MediaType(response.MediaType)
	if mediaType.IsImage() && len(response.Platforms) == 0 {
		return platform.String(), response.Digest
	}
	if !mediaType.IsIndex() {
		return "", ""
	}

	// Older indexes don't identify the resolved leaf. Only a single eligible direct
	// image descriptor with corroborating config can establish that identity.
	var selected *imagelookup.Platform
	for i := range response.Platforms {
		entry := &response.Platforms[i]
		if entry.OS == "" || entry.Architecture == "" {
			return "", ""
		}
		candidate := v1.Platform{OS: entry.OS, Architecture: entry.Architecture, Variant: entry.Variant}
		if !platformMatches(candidate.String(), requested) {
			continue
		}
		if selected != nil || !types.MediaType(entry.MediaType).IsImage() {
			return "", ""
		}
		selected = entry
	}
	if selected == nil || selected.OS != config.OS || selected.Architecture != config.Architecture ||
		(config.Variant != "" && selected.Variant != "" && config.Variant != selected.Variant) {
		return "", ""
	}
	if selected.Variant != "" {
		platform.Variant = selected.Variant
	}
	return platform.String(), selected.Digest
}
