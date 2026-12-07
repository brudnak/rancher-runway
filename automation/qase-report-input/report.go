package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	projectID       = "RM"
	metadataName    = "metadata.json"
	resultsName     = "results.json"
	maxJSONLineSize = 16 << 20
	maxResultEvents = 100000
)

var (
	commitHeadVersionRE = regexp.MustCompile(`^([0-9]+\.[0-9]+(?:\.[0-9]+)?)-([0-9A-Fa-f]{7,40})-head$`)
	safeVersionRE       = regexp.MustCompile(`^[0-9]+\.[0-9]+[0-9A-Za-z._+-]*$`)

	allowedPackages = map[string]string{
		"github.com/rancher/tests/validation/charts":          "validation/charts",
		"github.com/rancher/tests/validation/configmaps":      "validation/configmaps",
		"github.com/rancher/tests/validation/nodeannotations": "validation/nodeannotations",
		"github.com/rancher/tests/validation/schemas":         "validation/schemas",
		"github.com/rancher/tests/validation/steve/vai":       "validation/steve/vai",
	}

	friendlyLanes = map[string]string{
		"framework-regression":          "Frameworks Regression",
		"webhook-candidate-on-previous": "Webhook on Previous",
		"webhook-fresh-install":         "Webhook Fresh Install",
		"webhook-upgrade":               "Webhook Upgrade",
	}
)

type manifest struct {
	Repo           string           `json:"repo"`
	Ref            string           `json:"ref"`
	Lane           string           `json:"lane"`
	RancherVersion string           `json:"rancher_version"`
	Results        []manifestResult `json:"results"`
}

type manifestResult struct {
	Suite      string `json:"suite"`
	Package    string `json:"package"`
	TestRun    string `json:"test_run"`
	JUnit      string `json:"junit"`
	GoJSON     string `json:"go_json"`
	Conclusion string `json:"conclusion"`
}

type metadata struct {
	Enabled         bool   `json:"enabled"`
	Title           string `json:"title"`
	Lane            string `json:"lane"`
	Version         string `json:"version"`
	SourceURL       string `json:"source_url"`
	RancherTestsRef string `json:"rancher_tests_ref"`
	Project         string `json:"project"`
	ResultCount     int    `json:"result_count"`
}

func prepare(opts options, enabled bool) error {
	if strings.TrimSpace(opts.outputDir) == "" {
		return errors.New("-output-dir is required")
	}

	meta := metadata{Enabled: false, Project: projectID}
	var events []resultEvent
	if enabled {
		if strings.TrimSpace(opts.resultsManifest) == "" || strings.TrimSpace(opts.workspace) == "" {
			return errors.New("-results-manifest and -workspace are required when enabled")
		}
		friendlyLane, ok := friendlyLanes[opts.lane]
		if !ok {
			return fmt.Errorf("unsupported lane %q", opts.lane)
		}
		normalizedVersion, err := normalizeVersion(opts.rancherVersion)
		if err != nil {
			return err
		}
		if err := validateSourceURL(opts.sourceRunURL); err != nil {
			return err
		}
		if err := validateSingleLine("rancher/tests ref", opts.rancherTestsRef, 256); err != nil {
			return err
		}

		resultManifest, err := readManifest(opts.resultsManifest)
		if err != nil {
			return err
		}
		if len(resultManifest.Results) == 0 {
			return errors.New("results manifest contains no results")
		}
		if resultManifest.Lane != "" && resultManifest.Lane != opts.lane {
			return fmt.Errorf("results manifest lane %q does not match %q", resultManifest.Lane, opts.lane)
		}
		if resultManifest.Ref != "" && resultManifest.Ref != opts.rancherTestsRef {
			return fmt.Errorf("results manifest ref %q does not match %q", resultManifest.Ref, opts.rancherTestsRef)
		}

		seenPaths := make(map[string]struct{})
		for i, result := range resultManifest.Results {
			if result.Conclusion != "success" {
				return fmt.Errorf("manifest result %d has conclusion %q; all results must be success", i, result.Conclusion)
			}
			path, err := containedRegularFile(opts.workspace, result.GoJSON)
			if err != nil {
				return fmt.Errorf("manifest result %d go_json: %w", i, err)
			}
			if _, exists := seenPaths[path]; exists {
				return fmt.Errorf("manifest result %d repeats go_json file %q", i, result.GoJSON)
			}
			seenPaths[path] = struct{}{}
			parsed, err := readAndSanitizeEvents(path)
			if err != nil {
				return fmt.Errorf("manifest result %d: %w", i, err)
			}
			events = append(events, parsed...)
			if len(events) > maxResultEvents {
				return fmt.Errorf("more than %d reportable result events", maxResultEvents)
			}
		}

		// reporter-v2 indexes results globally by the final slash-delimited test
		// name. Nested tests can legitimately reuse a dynamic leaf (for example,
		// the same Pod_<name> beneath several VAI checks). Validate the complete
		// stream first, then omit every identity behind an ambiguous leaf. Keeping
		// any one of them would let reporter-v2 silently attach an arbitrary result
		// to that name.
		if _, err := validateEventLifecycles(events, true); err != nil {
			return err
		}
		var omittedLeaves []string
		events, omittedLeaves = omitAmbiguousReporterLeaves(events)
		if len(omittedLeaves) != 0 {
			fmt.Fprintf(os.Stderr, "qase-report-input: omitted %d ambiguous reporter-v2 leaf name(s)\n",
				len(omittedLeaves))
		}

		count, _, err := validateEventSet(events, true)
		if err != nil {
			return err
		}
		meta = metadata{
			Enabled:         true,
			Title:           fmt.Sprintf("[frameworks][%s][%s]", normalizedVersion, friendlyLane),
			Lane:            opts.lane,
			Version:         strings.TrimSpace(opts.rancherVersion),
			SourceURL:       opts.sourceRunURL,
			RancherTestsRef: opts.rancherTestsRef,
			Project:         projectID,
			ResultCount:     count,
		}
	}

	resultsData, err := marshalEvents(events)
	if err != nil {
		return err
	}
	metadataData, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal metadata: %w", err)
	}
	metadataData = append(metadataData, '\n')
	return writeArtifact(opts.outputDir, metadataData, resultsData)
}

func verify(opts options) error {
	if strings.TrimSpace(opts.inputDir) == "" {
		return errors.New("-input-dir is required")
	}
	metadataPath := filepath.Join(opts.inputDir, metadataName)
	resultsPath := filepath.Join(opts.inputDir, resultsName)
	metadataData, err := readRegularNoSymlink(metadataPath, 64<<10)
	if err != nil {
		return fmt.Errorf("read metadata: %w", err)
	}
	resultsData, err := readRegularNoSymlink(resultsPath, 128<<20)
	if err != nil {
		return fmt.Errorf("read results: %w", err)
	}

	var meta metadata
	if err := strictUnmarshalObject(metadataData, &meta); err != nil {
		return fmt.Errorf("decode metadata: %w", err)
	}
	if meta.Project != projectID {
		return fmt.Errorf("metadata project must be %q", projectID)
	}

	if !meta.Enabled {
		if meta != (metadata{Project: projectID}) {
			return errors.New("disabled metadata contains non-canonical report fields")
		}
		if len(resultsData) != 0 {
			return errors.New("disabled report must contain an empty results.json")
		}
		return writeGitHubOutputs(opts.githubOutput, meta)
	}

	friendlyLane, ok := friendlyLanes[meta.Lane]
	if !ok {
		return fmt.Errorf("metadata has unsupported lane %q", meta.Lane)
	}
	normalizedVersion, err := normalizeVersion(meta.Version)
	if err != nil {
		return fmt.Errorf("metadata: %w", err)
	}
	expectedTitle := fmt.Sprintf("[frameworks][%s][%s]", normalizedVersion, friendlyLane)
	if meta.Title != expectedTitle {
		return fmt.Errorf("metadata title %q does not match %q", meta.Title, expectedTitle)
	}
	if err := validateSourceURL(meta.SourceURL); err != nil {
		return fmt.Errorf("metadata: %w", err)
	}
	if err := validateSingleLine("rancher/tests ref", meta.RancherTestsRef, 256); err != nil {
		return fmt.Errorf("metadata: %w", err)
	}

	events, err := decodeSanitizedEvents(resultsData)
	if err != nil {
		return err
	}
	count, leavesByPackage, err := validateEventSet(events, true)
	if err != nil {
		return err
	}
	if meta.ResultCount != count {
		return fmt.Errorf("metadata result_count is %d, validated results contain %d", meta.ResultCount, count)
	}
	if err := generateSchemas(opts.reporterRoot, leavesByPackage); err != nil {
		return err
	}
	return writeGitHubOutputs(opts.githubOutput, meta)
}

func readManifest(path string) (manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return manifest{}, fmt.Errorf("read results manifest: %w", err)
	}
	if len(data) > 1<<20 {
		return manifest{}, errors.New("results manifest exceeds 1 MiB")
	}
	var result manifest
	if err := strictUnmarshalObject(data, &result); err != nil {
		return manifest{}, fmt.Errorf("decode results manifest: %w", err)
	}
	return result, nil
}

func normalizeVersion(value string) (string, error) {
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(value, "v")
	if matches := commitHeadVersionRE.FindStringSubmatch(value); matches != nil {
		value = matches[1] + "." + strings.ToLower(matches[2])
	} else {
		value = strings.TrimSuffix(value, "-head")
	}
	if len(value) == 0 || len(value) > 128 || !safeVersionRE.MatchString(value) {
		return "", fmt.Errorf("invalid Rancher version %q", value)
	}
	return value, nil
}

func validateSourceURL(value string) error {
	if err := validateSingleLine("source run URL", value, 2048); err != nil {
		return err
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
		return fmt.Errorf("source run URL must be an absolute HTTPS URL without user information")
	}
	return nil
}

func validateSingleLine(name, value string, maxLength int) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%s is empty", name)
	}
	if len(value) > maxLength {
		return fmt.Errorf("%s exceeds %d bytes", name, maxLength)
	}
	for _, character := range value {
		if character == '\r' || character == '\n' || character == 0 || character < 0x20 || character == 0x7f {
			return fmt.Errorf("%s contains control characters", name)
		}
	}
	return nil
}
