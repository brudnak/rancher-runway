package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/brudnak/ha-rancher-rke2/internal/imagelookup"
	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
)

var imageVersionLineRE = regexp.MustCompile(`(?i)(?:^|-)v?(\d+)\.(\d+)(?:$|[.-])`)

var fullGitRevisionRE = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)

type rancherImageMetadata struct {
	Reference          string
	Digest             string
	Source             string
	Revision           string
	OSSRevision        string
	Version            string
	CanonicalReference string
	Created            time.Time
}

type rancherImageInspector func(context.Context, string) (rancherImageMetadata, bool, error)
type rancherImageTagLister func(context.Context, string, string) ([]string, error)

type rancherImagePair struct {
	Registry string
	Server   rancherImageMetadata
	Agent    rancherImageMetadata
}

func (c githubClient) inspectRancherImage(ctx context.Context, reference string) (rancherImageMetadata, bool, error) {
	inspector := c.inspectImage
	if inspector == nil {
		inspector = inspectOCIImage
	}
	image, found, err := inspector(ctx, reference)
	if err != nil {
		return rancherImageMetadata{}, false, fmt.Errorf("inspect %s: %w", reference, err)
	}
	image.Reference = reference
	return image, found, nil
}

func (c githubClient) inspectHeadServer(ctx context.Context, registry, tag string, repositories []string) (rancherImageMetadata, bool, error) {
	for _, repository := range repositories {
		server, found, err := c.inspectRancherImage(ctx, registry+"/"+repository+":"+tag)
		if err != nil || found {
			return server, found, err
		}
	}
	return rancherImageMetadata{}, false, nil
}

func (c githubClient) inspectHeadImagePair(ctx context.Context, registry, tag string) (rancherImagePair, bool, error) {
	server, found, err := c.inspectHeadServer(ctx, registry, tag, imagelookup.RancherServerRepositories())
	if err != nil || !found {
		return rancherImagePair{}, false, err
	}
	agentReference := registry + "/rancher/rancher-agent:" + tag
	agent, found, err := c.inspectRancherImage(ctx, agentReference)
	if err != nil || !found {
		return rancherImagePair{Registry: registry, Server: server}, false, err
	}

	pair := rancherImagePair{Registry: registry, Server: server, Agent: agent}
	if err := validateHeadImagePair(tag, pair); err != nil {
		return rancherImagePair{}, false, err
	}
	return pair, true, nil
}

func listOCIImageTags(ctx context.Context, registry, repository string) ([]string, error) {
	repo, err := name.NewRepository(registry+"/"+repository, name.WeakValidation)
	if err != nil {
		return nil, err
	}
	return remote.List(repo, remote.WithContext(ctx), remote.WithAuth(authn.Anonymous))
}

func validateHeadImagePair(requestedTag string, pair rancherImagePair) error {
	serverCanonicalTag := imageReferenceTag(pair.Server.CanonicalReference)
	agentCanonicalTag := imageReferenceTag(pair.Agent.CanonicalReference)
	if serverCanonicalTag == "" || agentCanonicalTag == "" {
		return fmt.Errorf("Rancher head image pair %s did not declare canonical server and agent org.opensuse.reference labels", requestedTag)
	}
	if !strings.EqualFold(serverCanonicalTag, agentCanonicalTag) {
		return fmt.Errorf("Rancher head image pair %s has mismatched canonical tags: server %s, agent %s", requestedTag, serverCanonicalTag, agentCanonicalTag)
	}
	serverCanonicalRepository := imageReferenceRepository(pair.Server.CanonicalReference)
	agentCanonicalRepository := imageReferenceRepository(pair.Agent.CanonicalReference)
	if !imagelookup.IsRancherServerRepository(serverCanonicalRepository) || agentCanonicalRepository != "rancher/rancher-agent" {
		return fmt.Errorf("Rancher head image pair %s has unexpected canonical repositories: server %s, agent %s", requestedTag, serverCanonicalRepository, agentCanonicalRepository)
	}
	if serverCanonicalRepository != imageReferenceRepository(pair.Server.Reference) {
		return fmt.Errorf("server image %s declares a different canonical repository %s", pair.Server.Reference, serverCanonicalRepository)
	}

	requested, err := parseTargetVersion(requestedTag)
	if err != nil {
		return err
	}
	canonical, err := parseTargetVersion(serverCanonicalTag)
	if err != nil || canonical.Kind != "head" || canonical.Commit == "" {
		return fmt.Errorf("Rancher head image pair %s declared invalid canonical tag %s", requestedTag, serverCanonicalTag)
	}
	if requested.Commit != "" && !strings.EqualFold(requested.Raw, canonical.Raw) {
		return fmt.Errorf("Rancher head image pair %s resolves to unexpected canonical tag %s", requestedTag, canonical.Raw)
	}
	return nil
}

func registryNotFound(err error) bool {
	var registryError *transport.Error
	return errors.As(err, &registryError) && registryError.StatusCode == http.StatusNotFound
}

func inspectOCIImage(ctx context.Context, reference string) (rancherImageMetadata, bool, error) {
	parsed, err := name.ParseReference(reference, name.WeakValidation)
	if err != nil {
		return rancherImageMetadata{}, false, err
	}
	image, err := remote.Image(
		parsed,
		remote.WithContext(ctx),
		remote.WithAuth(authn.Anonymous),
		remote.WithPlatform(v1.Platform{OS: "linux", Architecture: "amd64"}),
	)
	if err != nil {
		if registryNotFound(err) {
			return rancherImageMetadata{Reference: reference}, false, nil
		}
		return rancherImageMetadata{}, false, err
	}
	digest, err := image.Digest()
	if err != nil {
		return rancherImageMetadata{}, false, fmt.Errorf("read image digest: %w", err)
	}
	config, err := image.ConfigFile()
	if err != nil {
		return rancherImageMetadata{}, false, fmt.Errorf("read image config: %w", err)
	}
	labels := config.Config.Labels
	return rancherImageMetadata{
		Reference:          reference,
		Digest:             digest.String(),
		Source:             strings.TrimSpace(labels["org.opencontainers.image.source"]),
		Revision:           strings.ToLower(strings.TrimSpace(labels["org.opencontainers.image.revision"])),
		OSSRevision:        strings.ToLower(strings.TrimSpace(labels["org.opencontainers.image.oss.revision"])),
		Version:            strings.TrimSpace(labels["org.opencontainers.image.version"]),
		CanonicalReference: strings.TrimSpace(labels["org.opensuse.reference"]),
		Created:            config.Created.Time,
	}, true, nil
}

func canonicalHeadTarget(requested semver, metadata rancherImageMetadata) (semver, error) {
	if tag := imageReferenceTag(metadata.CanonicalReference); tag != "" {
		resolved, err := parseTargetVersion(tag)
		if err == nil && resolved.Kind == "head" && resolved.Commit != "" {
			if requested.Major != 0 && (resolved.Major != requested.Major || resolved.Minor != requested.Minor) {
				return semver{}, fmt.Errorf("Rancher head alias %s resolved to a different release line in OCI metadata: %s", requested.Raw, tag)
			}
			if requested.PatchSpecified && (!resolved.PatchSpecified || resolved.Patch != requested.Patch) {
				return semver{}, fmt.Errorf("Rancher head alias %s resolved to a different patch in OCI metadata: %s", requested.Raw, tag)
			}
			return resolved, nil
		}
	}

	revision, err := publicRancherRevision(metadata)
	if err != nil {
		return semver{}, err
	}
	if isRancherPrimeSource(metadata.Source) {
		return semver{}, fmt.Errorf("Prime Rancher head alias %s did not declare an exact patch-qualified org.opensuse.reference", requested.Raw)
	}

	major, minor := requested.Major, requested.Minor
	if major == 0 {
		match := imageVersionLineRE.FindStringSubmatch(metadata.Version)
		if len(match) != 3 {
			return semver{}, fmt.Errorf("plain Rancher head image did not declare an exact head tag or recognizable release line")
		}
		major, err = strconv.Atoi(match[1])
		if err != nil {
			return semver{}, err
		}
		minor, err = strconv.Atoi(match[2])
		if err != nil {
			return semver{}, err
		}
	}
	return parseTargetVersion(fmt.Sprintf("v%d.%d-%s-head", major, minor, revision))
}

func publicRancherRevision(metadata rancherImageMetadata) (string, error) {
	revision := metadata.Revision
	label := "org.opencontainers.image.revision"
	switch {
	case isRancherPrimeSource(metadata.Source):
		revision = metadata.OSSRevision
		label = "org.opencontainers.image.oss.revision"
	case isRancherCommunitySource(metadata.Source):
	default:
		return "", fmt.Errorf("Rancher image %s declared unsupported org.opencontainers.image.source %q", metadata.Reference, metadata.Source)
	}
	revision = strings.ToLower(strings.TrimSpace(revision))
	if !fullGitRevisionRE.MatchString(revision) {
		return "", fmt.Errorf("Rancher image %s did not declare a valid %s", metadata.Reference, label)
	}
	return revision, nil
}

func isRancherPrimeSource(source string) bool {
	return strings.EqualFold(normalizeRancherSource(source), "https://github.com/rancher/rancher-prime")
}

func isRancherCommunitySource(source string) bool {
	return strings.EqualFold(normalizeRancherSource(source), "https://github.com/rancher/rancher")
}

func normalizeRancherSource(source string) string {
	source = strings.TrimSpace(source)
	source = strings.TrimSuffix(source, "/")
	source = strings.TrimSuffix(source, ".git")
	return source
}

func imageReferenceTag(reference string) string {
	reference = strings.TrimSpace(reference)
	colon := strings.LastIndexByte(reference, ':')
	slash := strings.LastIndexByte(reference, '/')
	if colon <= slash || colon == len(reference)-1 {
		return ""
	}
	return reference[colon+1:]
}

func imageReferenceRepository(reference string) string {
	parsed, err := name.ParseReference(strings.TrimSpace(reference), name.WeakValidation)
	if err != nil {
		return ""
	}
	return parsed.Context().RepositoryStr()
}

func revisionsMatch(a, b string) bool {
	a = strings.ToLower(strings.TrimSpace(a))
	b = strings.ToLower(strings.TrimSpace(b))
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}
