package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
)

const defaultWebhook = "rancher/rancher-webhook"

var webhookBuildRE = regexp.MustCompile(`(?m)^\s*webhookVersion:\s*["']?([^"'\s]+)["']?\s*$`)

func (c githubClient) webhookBuild(ctx context.Context, tag string) (string, error) {
	url := fmt.Sprintf("%s/%s/%s/build.yaml", c.rawBase(), rancherRepo, tag)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	c.addHeaders(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("build.yaml request failed: %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		return "", err
	}
	return parseWebhookBuild(string(body))
}

func (c githubClient) resolveWebhookImage(ctx context.Context, tag string) (string, error) {
	var failures []string
	for _, repository := range webhookImageCandidates(tag) {
		image := repository + ":" + tag
		registry, repo, _, err := parseImage(image)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", image, err))
			continue
		}
		found, err := c.registryImageTagExists(ctx, registry, repo, tag)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", image, err))
			continue
		}
		if found {
			return image, nil
		}
		failures = append(failures, image+": tag not found")
	}

	return "", fmt.Errorf("webhook image tag %s was not found in candidate registries: %s", tag, strings.Join(failures, "; "))
}

func webhookImageCandidates(tag string) []string {
	if isPrereleaseWebhookTag(tag) {
		return []string{
			"stgregistry.suse.com/" + defaultWebhook,
			"registry.rancher.com/" + defaultWebhook,
			"registry.suse.com/" + defaultWebhook,
			"docker.io/" + defaultWebhook,
		}
	}
	return []string{
		"registry.suse.com/" + defaultWebhook,
		"registry.rancher.com/" + defaultWebhook,
		"stgregistry.suse.com/" + defaultWebhook,
		"docker.io/" + defaultWebhook,
	}
}

func isPrereleaseWebhookTag(tag string) bool {
	tag = strings.TrimSpace(tag)
	tag = strings.TrimPrefix(tag, "v")
	return strings.Contains(tag, "-")
}

func (c githubClient) validateWebhookImage(ctx context.Context, image, expectedTag string) error {
	registry, repository, tag, err := parseImage(image)
	if err != nil {
		return err
	}
	if tag != expectedTag {
		return fmt.Errorf("webhook image %s uses tag %s, expected %s from Rancher build.yaml", image, tag, expectedTag)
	}
	found, err := c.registryImageTagExists(ctx, registry, repository, tag)
	if err != nil {
		return fmt.Errorf("validate webhook image %s: %w", image, err)
	}
	if !found {
		return fmt.Errorf("webhook image %s was not found in registry", image)
	}
	return nil
}

func parseWebhookBuild(buildYAML string) (string, error) {
	match := webhookBuildRE.FindStringSubmatch(buildYAML)
	if len(match) != 2 {
		return "", errors.New("webhookVersion not found in build.yaml")
	}
	return strings.TrimSpace(match[1]), nil
}

func webhookTagFromBuild(build string) (string, error) {
	build = strings.TrimSpace(build)
	if build == "" {
		return "", errors.New("empty webhook build")
	}
	idx := strings.LastIndex(build, "+up")
	if idx < 0 || idx+3 >= len(build) {
		return "", fmt.Errorf("expected build format like 109.0.1+up0.10.1-rc.5")
	}
	version := strings.TrimSpace(build[idx+3:])
	if version == "" {
		return "", fmt.Errorf("empty +up version in %q", build)
	}
	return "v" + strings.TrimPrefix(version, "v"), nil
}

func parseImage(image string) (registry, repository, tag string, err error) {
	image = strings.TrimSpace(image)
	if image == "" {
		return "", "", "", errors.New("webhook image must not be empty")
	}

	slash := strings.IndexByte(image, '/')
	if slash < 0 {
		return "", "", "", fmt.Errorf("webhook image must include a registry and repository: %s", image)
	}
	registry = image[:slash]
	remainder := image[slash+1:]
	colon := strings.LastIndexByte(remainder, ':')
	if colon < 0 || colon == len(remainder)-1 {
		return "", "", "", fmt.Errorf("webhook image must include a tag: %s", image)
	}
	repository = remainder[:colon]
	tag = remainder[colon+1:]
	if registry == "" || repository == "" || tag == "" {
		return "", "", "", fmt.Errorf("invalid webhook image: %s", image)
	}
	return registry, repository, tag, nil
}

func resolveSigningPolicy(input, registry string) (string, error) {
	input = normalizePolicyInput(input)
	switch input {
	case "required", "report-only", "skip":
		return input, nil
	case "auto":
		return "report-only", nil
	default:
		return "", fmt.Errorf("unsupported signing policy %q", input)
	}
}

func normalizePolicyInput(input string) string {
	input = strings.ToLower(strings.TrimSpace(input))
	if input == "" {
		return "auto"
	}
	return input
}
