package test

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/brudnak/ha-rancher-rke2/internal/imagelookup"
)

var setupBuildIdentityPattern = regexp.MustCompile(`^(?:v?(2\.[0-9]+)\.([0-9]+)-([0-9a-f]{7,40})(?:-head)?|([0-9a-f]{7,40}))$`)

type setupBuildIdentity struct {
	line   string
	patch  string
	commit string
}

func parseSetupBuildIdentity(text string) (setupBuildIdentity, bool) {
	if len(text) > 127 {
		return setupBuildIdentity{}, false
	}
	parts := setupBuildIdentityPattern.FindStringSubmatch(strings.ToLower(strings.TrimSpace(text)))
	if parts == nil {
		return setupBuildIdentity{}, false
	}
	if parts[4] != "" {
		return setupBuildIdentity{commit: parts[4]}, true
	}
	return setupBuildIdentity{line: parts[1], patch: parts[2], commit: parts[3]}, true
}

func (id setupBuildIdentity) matches(build setupIndexedBuild) bool {
	tag, ok := parseSetupBuildIdentity(build.Version)
	if !ok || tag.line == "" || id.line != "" && (id.line != tag.line || id.patch != tag.patch) {
		return false
	}
	// Reports often abbreviate the commit to seven characters. Surface every
	// matching tag, including collisions; image verification follows selection.
	return strings.HasPrefix(tag.commit, id.commit) || strings.HasPrefix(id.commit, tag.commit)
}

func (s *setupBuildIndex) findIdentity(ctx context.Context, id setupBuildIdentity, refresh bool) (setupBuildIndexResponse, error) {
	result := setupBuildIndexResponse{Builds: []setupIndexedBuild{}, Warnings: []string{}, SourceURL: setupIndexSource}
	lines := []string{id.line}
	if id.line == "" {
		entry, stale, err := s.fetch(ctx, "README.md", refresh)
		if err != nil {
			return result, err
		}
		paths, err := setupHeadReportPaths(entry.data)
		if err != nil {
			return result, err
		}
		result.FetchedAt, result.Stale = entry.at, stale
		lines = nil
		for _, path := range paths {
			line := strings.TrimPrefix(setupReportPath.FindStringSubmatch(path)[1], "v")
			if !slices.Contains(lines, line) {
				lines = append(lines, line)
			}
		}
	}

	// Keep discovery bounded to the catalog's release lines and their dated
	// history documents. Opening a result is what reads its individual report.
	var workers sync.WaitGroup
	limit := make(chan struct{}, 4)
	pages := make([]setupBuildIndexResponse, len(lines))
	failures := make([]error, len(lines))
	for i, line := range lines {
		workers.Go(func() {
			select {
			case limit <- struct{}{}:
				defer func() { <-limit }()
			case <-ctx.Done():
				failures[i] = ctx.Err()
				return
			}
			pages[i], failures[i] = s.history(ctx, line, refresh)
		})
	}
	workers.Wait()

	for i, page := range pages {
		if failures[i] != nil {
			result.Warnings = append(result.Warnings, lines[i]+": "+failures[i].Error())
			continue
		}
		if result.FetchedAt.IsZero() || page.FetchedAt.Before(result.FetchedAt) {
			result.FetchedAt = page.FetchedAt
		}
		result.Stale = result.Stale || page.Stale
		for _, build := range page.Builds {
			if id.matches(build) {
				result.Builds = append(result.Builds, build)
			}
		}
	}
	if len(result.Warnings) == len(lines) {
		return result, fmt.Errorf("could not search build history: %w", failures[0])
	}
	slices.SortStableFunc(result.Builds, func(a, b setupIndexedBuild) int {
		if dateOrder := strings.Compare(b.Created, a.Created); dateOrder != 0 {
			return dateOrder
		}
		return imagelookup.NaturalCompare(b.Line, a.Line)
	})
	return result, nil
}
