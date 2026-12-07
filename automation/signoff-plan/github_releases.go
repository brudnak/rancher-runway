package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

const rancherRepo = "rancher/rancher"

var errNoRecentAlpha = errors.New("no recent Rancher alpha release found")

type release struct {
	TagName     string `json:"tag_name"`
	Prerelease  bool   `json:"prerelease"`
	PublishedAt string `json:"published_at"`
}

type githubClient struct {
	token            string
	httpClient       *http.Client
	apiBaseURL       string
	rawBaseURL       string
	registryBaseURLs map[string]string
	inspectImage     rancherImageInspector
	listImageTags    rancherImageTagLister
}

func (c githubClient) latestAlpha(ctx context.Context) (string, error) {
	releases, err := c.releases(ctx)
	if err != nil {
		return "", err
	}

	for _, release := range releases {
		if release.Prerelease && alphaVersionRE.MatchString(release.TagName) {
			return normalizeTag(release.TagName), nil
		}
	}

	return "", fmt.Errorf("no alpha release found in recent %s releases", rancherRepo)
}

func (c githubClient) latestAlphasPerLine(ctx context.Context, maxAge time.Duration) ([]string, error) {
	releases, err := c.releases(ctx)
	if err != nil {
		return nil, err
	}

	cutoff := time.Now().UTC().Add(-maxAge)
	targets := latestAlphasPerLineFromReleases(releases, cutoff)
	if len(targets) == 0 {
		return nil, fmt.Errorf("%w in recent %s releases", errNoRecentAlpha, rancherRepo)
	}
	return targets, nil
}

func latestAlphasPerLineFromReleases(releases []release, cutoff time.Time) []string {
	byLine := map[string]semver{}
	for _, release := range releases {
		if !release.Prerelease {
			continue
		}
		parsed, err := parseAlphaVersion(release.TagName)
		if err != nil {
			continue
		}
		if release.PublishedAt != "" {
			publishedAt, err := time.Parse(time.RFC3339, release.PublishedAt)
			if err != nil {
				continue
			}
			if publishedAt.Before(cutoff) {
				continue
			}
		}
		line := fmt.Sprintf("v%d.%d", parsed.Major, parsed.Minor)
		if current, ok := byLine[line]; !ok || semverLess(current, parsed) {
			byLine[line] = parsed
		}
	}
	if len(byLine) == 0 {
		return nil
	}

	lines := make([]string, 0, len(byLine))
	for line := range byLine {
		lines = append(lines, line)
	}
	sort.Slice(lines, func(i, j int) bool {
		return semverLess(byLine[lines[j]], byLine[lines[i]])
	})

	targets := make([]string, 0, len(lines))
	for _, line := range lines {
		targets = append(targets, normalizeTag(byLine[line].Raw))
	}
	return targets
}

func (c githubClient) resolvePreviousRelease(ctx context.Context, target semver) (string, error) {
	if target.PatchSpecified && target.Patch > 0 {
		candidate := fmt.Sprintf("v%d.%d.%d", target.Major, target.Minor, target.Patch-1)
		if ok, err := c.releaseExists(ctx, candidate); err != nil {
			return "", err
		} else if ok {
			return candidate, nil
		}
	}

	releases, err := c.releases(ctx)
	if err != nil {
		return "", err
	}

	var candidates []semver
	for _, release := range releases {
		parsed, err := parseReleaseVersion(release.TagName)
		if err != nil {
			continue
		}
		if parsed.Major != target.Major {
			continue
		}
		if parsed.Minor > target.Minor {
			continue
		}
		if parsed.Minor == target.Minor && target.PatchSpecified && parsed.Patch >= target.Patch {
			continue
		}
		candidates = append(candidates, parsed)
	}
	if len(candidates) == 0 {
		return "", fmt.Errorf("no previous Rancher release found for %s", target.Raw)
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].Minor != candidates[j].Minor {
			return candidates[i].Minor > candidates[j].Minor
		}
		return candidates[i].Patch > candidates[j].Patch
	})

	return normalizeTag(candidates[0].Raw), nil
}

func (c githubClient) releaseExists(ctx context.Context, tag string) (bool, error) {
	url := fmt.Sprintf("%s/repos/%s/releases/tags/%s", c.apiBase(), rancherRepo, tag)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false, err
	}
	c.addHeaders(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return false, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return false, fmt.Errorf("GitHub release lookup failed for %s: %s: %s", tag, resp.Status, strings.TrimSpace(string(body)))
	}
	return true, nil
}

func (c githubClient) releases(ctx context.Context) ([]release, error) {
	url := fmt.Sprintf("%s/repos/%s/releases?per_page=100", c.apiBase(), rancherRepo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	c.addHeaders(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("GitHub releases request failed: %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}

	var releases []release
	if err := json.NewDecoder(resp.Body).Decode(&releases); err != nil {
		return nil, err
	}
	return releases, nil
}

func (c githubClient) addHeaders(req *http.Request) {
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "rancher-runway-signoff-plan")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
}

func (c githubClient) apiBase() string {
	if c.apiBaseURL != "" {
		return strings.TrimRight(c.apiBaseURL, "/")
	}
	return "https://api.github.com"
}

func (c githubClient) rawBase() string {
	if c.rawBaseURL != "" {
		return strings.TrimRight(c.rawBaseURL, "/")
	}
	return "https://raw.githubusercontent.com"
}
