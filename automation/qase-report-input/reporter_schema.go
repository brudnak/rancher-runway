package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type schemaSuite struct {
	Projects []string     `json:"projects"`
	Suite    string       `json:"suite"`
	Cases    []schemaCase `json:"cases"`
}

type schemaCase struct {
	Title       string            `json:"title"`
	CustomField map[string]string `json:"custom_field"`
}

func generateSchemas(reporterRoot string, leavesByPackage map[string][]string) error {
	if strings.TrimSpace(reporterRoot) == "" {
		return errors.New("-reporter-root is required for an enabled report")
	}
	rootAbs, err := filepath.Abs(reporterRoot)
	if err != nil {
		return fmt.Errorf("resolve reporter root: %w", err)
	}
	rootResolved, err := filepath.EvalSymlinks(rootAbs)
	if err != nil {
		return fmt.Errorf("resolve reporter root symlinks: %w", err)
	}
	info, err := os.Stat(rootResolved)
	if err != nil || !info.IsDir() {
		return errors.New("reporter root is not a directory")
	}
	// reporter-v2 derives package paths by splitting on the compile-time source
	// root basename. Its current implementation therefore requires this name.
	if filepath.Base(rootResolved) != "tests" {
		return fmt.Errorf("reporter root basename must be %q for reporter-v2 compatibility", "tests")
	}

	packages := make([]string, 0, len(leavesByPackage))
	for pkg := range leavesByPackage {
		packages = append(packages, pkg)
	}
	sort.Strings(packages)
	for _, pkg := range packages {
		relativePackage, ok := allowedPackages[pkg]
		if !ok {
			return fmt.Errorf("cannot generate schema for package %q", pkg)
		}
		packageDir := filepath.Join(rootResolved, filepath.FromSlash(relativePackage))
		packageResolved, err := filepath.EvalSymlinks(packageDir)
		if err != nil {
			return fmt.Errorf("resolve reporter package %q: %w", pkg, err)
		}
		if !isWithin(rootResolved, packageResolved) {
			return fmt.Errorf("reporter package %q escapes reporter root", pkg)
		}
		info, err := os.Stat(packageResolved)
		if err != nil || !info.IsDir() {
			return fmt.Errorf("reporter package %q is not a directory", pkg)
		}

		schemaDir := filepath.Join(packageResolved, "schemas")
		if err := ensurePlainDirectory(schemaDir); err != nil {
			return fmt.Errorf("prepare schema directory for %q: %w", pkg, err)
		}
		cases := make([]schemaCase, 0, len(leavesByPackage[pkg]))
		for _, leaf := range leavesByPackage[pkg] {
			cases = append(cases, schemaCase{
				Title:       leaf,
				CustomField: map[string]string{"15": leaf},
			})
		}
		schema := []schemaSuite{{Projects: []string{projectID}, Suite: "Rancher Runway", Cases: cases}}
		data, err := json.MarshalIndent(schema, "", "  ")
		if err != nil {
			return fmt.Errorf("marshal schema for %q: %w", pkg, err)
		}
		data = append(data, '\n')
		if err := atomicWrite(filepath.Join(schemaDir, "runway_schemas.yaml"), data, 0o644); err != nil {
			return fmt.Errorf("write schema for %q: %w", pkg, err)
		}
	}
	return nil
}
