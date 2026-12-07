package main

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/brudnak/ha-rancher-rke2/internal/imagelookup"
)

const patchHeadInspectionConcurrency = 6

var gitRevisionRE = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)

func (c githubClient) resolveHeadTarget(ctx context.Context, requested semver) (semver, rancherImagePair, string, error) {
	var pair rancherImagePair
	var err error
	if requested.Commit == "" && requested.PatchSpecified {
		pair, err = c.resolvePatchHeadImagePair(ctx, requested)
	} else {
		registries := []string{"stgregistry.suse.com", "docker.io"}
		switch {
		case requested.Raw == "head":
			registries = []string{"docker.io"}
		case requested.PatchSpecified:
			registries = []string{"stgregistry.suse.com"}
		}
		pair, err = c.resolveHeadImagePair(ctx, requested.Raw, registries)
	}
	if err != nil {
		return semver{}, rancherImagePair{}, "", err
	}

	resolved := requested
	if requested.Commit == "" {
		resolved, err = canonicalHeadTarget(requested, pair.Server)
		if err != nil {
			return semver{}, rancherImagePair{}, "", err
		}
		if resolved.Raw != requested.Raw && !strings.EqualFold(imageReferenceTag(pair.Server.Reference), resolved.Raw) {
			exactPair, found, err := c.inspectHeadImagePair(ctx, pair.Registry, resolved.Raw)
			if err != nil {
				return semver{}, rancherImagePair{}, "", fmt.Errorf("inspect canonical Rancher head image pair %s in %s: %w", resolved.Raw, pair.Registry, err)
			}
			if !found {
				return semver{}, rancherImagePair{}, "", fmt.Errorf("Rancher head alias %s resolved to %s, but the matching server and agent image pair was not found in %s", requested.Raw, resolved.Raw, pair.Registry)
			}
			if pair.Server.Digest != "" && exactPair.Server.Digest != "" && pair.Server.Digest != exactPair.Server.Digest {
				return semver{}, rancherImagePair{}, "", fmt.Errorf("Rancher head alias %s moved while resolving its immutable tag: alias digest %s, exact tag digest %s", requested.Raw, pair.Server.Digest, exactPair.Server.Digest)
			}
			if pair.Agent.Digest != "" && exactPair.Agent.Digest != "" && pair.Agent.Digest != exactPair.Agent.Digest {
				return semver{}, rancherImagePair{}, "", fmt.Errorf("Rancher agent head alias %s moved while resolving its immutable tag: alias digest %s, exact tag digest %s", requested.Raw, pair.Agent.Digest, exactPair.Agent.Digest)
			}
			pair = exactPair
		}
	}

	if requested.PatchSpecified && !isRancherPrimeSource(pair.Server.Source) {
		return semver{}, rancherImagePair{}, "", fmt.Errorf("patch-qualified Rancher head %s did not declare the canonical Rancher Prime source", requested.Raw)
	}
	buildReference, err := publicRancherRevision(pair.Server)
	if err != nil {
		return semver{}, rancherImagePair{}, "", err
	}
	if resolved.Commit != "" && !revisionsMatch(resolved.Commit, buildReference) {
		return semver{}, rancherImagePair{}, "", fmt.Errorf("canonical Rancher head tag %s identifies commit %s, but image provenance identifies public revision %s", resolved.Raw, resolved.Commit, buildReference)
	}
	if !gitRevisionRE.MatchString(buildReference) {
		return semver{}, rancherImagePair{}, "", fmt.Errorf("could not determine a valid public Rancher source revision for %s", requested.Raw)
	}

	return resolved, pair, strings.ToLower(buildReference), nil
}

type discoveredHeadInspection struct {
	tag        string
	pair       rancherImagePair
	completeAt time.Time
	found      bool
	err        error
	lookupErr  bool
}

func (c githubClient) resolvePatchHeadImagePair(ctx context.Context, requested semver) (rancherImagePair, error) {
	const registry = "stgregistry.suse.com"

	lister := c.listImageTags
	if lister == nil {
		lister = listOCIImageTags
	}
	// Record only repositories that list each candidate, in server preference order.
	repositoriesByTag := make(map[string][]string)
	for _, repository := range imagelookup.RancherServerRepositories() {
		listed, err := lister(ctx, registry, repository)
		if registryNotFound(err) {
			continue
		}
		if err != nil {
			return rancherImagePair{}, fmt.Errorf("list Rancher head tags in %s/%s: %w", registry, repository, err)
		}
		for _, tag := range listed {
			parsed, err := parseTargetVersion(tag)
			if err != nil || parsed.Kind != "head" || parsed.Commit == "" || !parsed.PatchSpecified || parsed.Major != requested.Major || parsed.Minor != requested.Minor || parsed.Patch != requested.Patch {
				continue
			}
			repositoriesByTag[tag] = append(repositoriesByTag[tag], repository)
		}
	}

	jobs := make(chan string, len(repositoriesByTag))
	results := make(chan discoveredHeadInspection, len(repositoriesByTag))
	workerCount := min(patchHeadInspectionConcurrency, len(repositoriesByTag))
	var workers sync.WaitGroup
	for range workerCount {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for tag := range jobs {
				server, found, err := c.inspectHeadServer(ctx, registry, tag, repositoriesByTag[tag])
				if err != nil {
					results <- discoveredHeadInspection{tag: tag, err: err, lookupErr: true}
					continue
				}
				if !found {
					results <- discoveredHeadInspection{tag: tag}
					continue
				}
				if server.Created.IsZero() {
					results <- discoveredHeadInspection{tag: tag, err: fmt.Errorf("server image %s did not declare an OCI creation time", server.Reference)}
					continue
				}
				canonical, err := canonicalHeadTarget(requested, server)
				if err != nil {
					results <- discoveredHeadInspection{tag: tag, err: err}
					continue
				}
				if !strings.EqualFold(canonical.Raw, normalizeTag(tag)) {
					results <- discoveredHeadInspection{tag: tag, err: fmt.Errorf("discovered Rancher head tag %s declared unexpected canonical tag %s", tag, canonical.Raw)}
					continue
				}
				if !isRancherPrimeSource(server.Source) {
					results <- discoveredHeadInspection{tag: tag, err: fmt.Errorf("patch-qualified Rancher head %s did not declare the canonical Rancher Prime source", tag)}
					continue
				}
				buildReference, err := publicRancherRevision(server)
				if err != nil || !revisionsMatch(canonical.Commit, buildReference) {
					if err != nil {
						results <- discoveredHeadInspection{tag: tag, err: err}
					} else {
						results <- discoveredHeadInspection{tag: tag, err: fmt.Errorf("canonical Rancher head tag %s identifies commit %s, but image provenance identifies public revision %s", canonical.Raw, canonical.Commit, buildReference)}
					}
					continue
				}

				agentReference := registry + "/rancher/rancher-agent:" + tag
				agent, agentFound, err := c.inspectRancherImage(ctx, agentReference)
				if err != nil {
					results <- discoveredHeadInspection{tag: tag, err: err, lookupErr: true}
					continue
				}
				if !agentFound {
					results <- discoveredHeadInspection{tag: tag}
					continue
				}
				if agent.Created.IsZero() {
					results <- discoveredHeadInspection{tag: tag, err: fmt.Errorf("agent image %s did not declare an OCI creation time", agentReference)}
					continue
				}
				pair := rancherImagePair{Registry: registry, Server: server, Agent: agent}
				if err := validateHeadImagePair(tag, pair); err != nil {
					results <- discoveredHeadInspection{tag: tag, err: err}
					continue
				}
				completeAt := server.Created
				if agent.Created.After(completeAt) {
					completeAt = agent.Created
				}
				results <- discoveredHeadInspection{tag: tag, pair: pair, completeAt: completeAt, found: true}
			}
		}()
	}
	for tag := range repositoriesByTag {
		jobs <- tag
	}
	close(jobs)
	workers.Wait()
	close(results)

	inspections := make([]discoveredHeadInspection, 0, len(repositoriesByTag))
	for inspection := range results {
		inspections = append(inspections, inspection)
	}
	sort.Slice(inspections, func(i, j int) bool { return inspections[i].tag < inspections[j].tag })

	var candidates []discoveredHeadInspection
	var invalid []string
	for _, inspection := range inspections {
		if inspection.err != nil {
			if inspection.lookupErr {
				return rancherImagePair{}, fmt.Errorf("could not safely resolve %s from %s because image inspection failed: %w", requested.Raw, registry, inspection.err)
			}
			invalid = append(invalid, inspection.tag+": "+inspection.err.Error())
			continue
		}
		if !inspection.found {
			continue
		}
		candidates = append(candidates, inspection)
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].completeAt.Equal(candidates[j].completeAt) {
			return candidates[i].tag > candidates[j].tag
		}
		return candidates[i].completeAt.After(candidates[j].completeAt)
	})
	if len(candidates) > 0 {
		return candidates[0].pair, nil
	}

	detail := ""
	if len(invalid) > 0 {
		if len(invalid) > 5 {
			invalid = append(invalid[:5], fmt.Sprintf("and %d more", len(invalid)-5))
		}
		detail = ": " + strings.Join(invalid, "; ")
	}
	return rancherImagePair{}, fmt.Errorf("no complete immutable Rancher head image pair for %s was found in %s%s", requested.Raw, registry, detail)
}

func (c githubClient) resolveHeadImagePair(ctx context.Context, tag string, registries []string) (rancherImagePair, error) {
	repositories := imagelookup.RancherServerRepositories()
	var misses []string
	for _, registry := range registries {
		pair, found, err := c.inspectHeadImagePair(ctx, registry, tag)
		if err != nil {
			return rancherImagePair{}, fmt.Errorf("inspect Rancher head image pair %s in %s: %w", tag, registry, err)
		}
		if found {
			return pair, nil
		}
		if pair.Server.Reference != "" {
			misses = append(misses, fmt.Sprintf("%s found, matching %s/rancher/rancher-agent:%s missing", pair.Server.Reference, registry, tag))
		} else {
			misses = append(misses, fmt.Sprintf("%s (server tag missing in %s)", registry, strings.Join(repositories, ", ")))
		}
	}
	return rancherImagePair{}, fmt.Errorf("Rancher head tag %s was not found as a matching server and agent image pair in checked registries: %s", tag, strings.Join(misses, ", "))
}
