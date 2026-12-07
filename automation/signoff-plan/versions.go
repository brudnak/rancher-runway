package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	alphaVersionRE      = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)-alpha(\d+)$`)
	prereleaseVersionRE = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)-(?:alpha|rc)(\d+)$`)
	rcsVersionRE        = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)-rcs-[0-9A-Za-z]+(?:\.(\d+))?$`)
	releaseVersionRE    = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)$`)
	headVersionRE       = regexp.MustCompile(`^v?(\d+)\.(\d+)(?:\.(\d+))?-head$`)
	headCommitVersionRE = regexp.MustCompile(`^v?(\d+)\.(\d+)(?:\.(\d+))?-([0-9a-fA-F]{7,40})-head$`)
)

type semver struct {
	Major          int
	Minor          int
	Patch          int
	Alpha          int
	Raw            string
	Kind           string
	PatchSpecified bool
	Commit         string
}

func normalizeReleaseLine(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if strings.HasPrefix(value, "v") {
		return value
	}
	return "v" + value
}

func semverLess(a, b semver) bool {
	if a.Major != b.Major {
		return a.Major < b.Major
	}
	if a.Minor != b.Minor {
		return a.Minor < b.Minor
	}
	if a.Patch != b.Patch {
		return a.Patch < b.Patch
	}
	return a.Alpha < b.Alpha
}

func parseAlphaVersion(value string) (semver, error) {
	match := alphaVersionRE.FindStringSubmatch(strings.TrimSpace(value))
	if len(match) != 5 {
		return semver{}, fmt.Errorf("target Rancher version must be an alpha tag like v2.14.1-alpha6")
	}
	parsed, err := parseVersionParts(value, match)
	parsed.Kind = "alpha"
	return parsed, err
}

func parsePrereleaseVersion(value string) (semver, error) {
	trimmed := strings.TrimSpace(value)
	match := prereleaseVersionRE.FindStringSubmatch(trimmed)
	if len(match) != 5 {
		match = rcsVersionRE.FindStringSubmatch(trimmed)
	}
	if len(match) != 5 {
		return semver{}, fmt.Errorf("target Rancher version must be an alpha, RC, or RCS tag like v2.14.1-alpha6, v2.15.0-rc2, v2.16.0-rcs-0844.1, or v2.15.1-rcs-c936")
	}
	parsed, err := parseVersionParts(value, match)
	if err != nil {
		return semver{}, err
	}
	switch {
	case strings.Contains(trimmed, "-alpha"):
		parsed.Kind = "alpha"
	case strings.Contains(trimmed, "-rcs-"):
		parsed.Kind = "rcs"
	default:
		parsed.Kind = "rc"
	}
	return parsed, nil
}

func parseTargetVersion(value string) (semver, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "head" {
		return semver{Raw: "head", Kind: "head"}, nil
	}

	if match := headCommitVersionRE.FindStringSubmatch(trimmed); len(match) == 5 {
		major, err := strconv.Atoi(match[1])
		if err != nil {
			return semver{}, err
		}
		minor, err := strconv.Atoi(match[2])
		if err != nil {
			return semver{}, err
		}
		patch := 0
		patchSpecified := match[3] != ""
		if patchSpecified {
			patch, err = strconv.Atoi(match[3])
			if err != nil {
				return semver{}, err
			}
		}
		return semver{
			Major:          major,
			Minor:          minor,
			Patch:          patch,
			Raw:            normalizeTag(trimmed),
			Kind:           "head",
			PatchSpecified: patchSpecified,
			Commit:         strings.ToLower(match[4]),
		}, nil
	}

	if match := headVersionRE.FindStringSubmatch(trimmed); len(match) == 4 {
		major, err := strconv.Atoi(match[1])
		if err != nil {
			return semver{}, err
		}
		minor, err := strconv.Atoi(match[2])
		if err != nil {
			return semver{}, err
		}
		patch := 0
		patchSpecified := match[3] != ""
		if patchSpecified {
			patch, err = strconv.Atoi(match[3])
			if err != nil {
				return semver{}, err
			}
		}
		return semver{
			Major:          major,
			Minor:          minor,
			Patch:          patch,
			Raw:            normalizeTag(trimmed),
			Kind:           "head",
			PatchSpecified: patchSpecified,
		}, nil
	}

	parsed, err := parsePrereleaseVersion(trimmed)
	if err == nil {
		return parsed, nil
	}
	return semver{}, fmt.Errorf("target Rancher version must be head, a versioned head, a commit-specific head, an alpha, an RC, or an RCS tag; got %q", value)
}

func parseReleaseVersion(value string) (semver, error) {
	match := releaseVersionRE.FindStringSubmatch(strings.TrimSpace(value))
	if len(match) != 4 {
		return semver{}, fmt.Errorf("not a release version: %s", value)
	}
	parsed, err := parseVersionParts(value, match)
	parsed.Kind = "release"
	return parsed, err
}

func parseVersionParts(raw string, match []string) (semver, error) {
	major, err := strconv.Atoi(match[1])
	if err != nil {
		return semver{}, err
	}
	minor, err := strconv.Atoi(match[2])
	if err != nil {
		return semver{}, err
	}
	patch, err := strconv.Atoi(match[3])
	if err != nil {
		return semver{}, err
	}
	alpha := 0
	if len(match) > 4 && match[4] != "" {
		alpha, err = strconv.Atoi(match[4])
		if err != nil {
			return semver{}, err
		}
	}
	return semver{Major: major, Minor: minor, Patch: patch, Alpha: alpha, Raw: normalizeTag(raw), PatchSpecified: true}, nil
}

func normalizeTag(version string) string {
	version = strings.TrimSpace(version)
	if version == "" {
		return ""
	}
	if version == "head" {
		return "head"
	}
	return "v" + strings.TrimPrefix(version, "v")
}

func normalizeOptionalTag(version string) string {
	return normalizeTag(version)
}
