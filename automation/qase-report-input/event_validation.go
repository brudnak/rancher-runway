package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

type resultState struct {
	run      bool
	terminal string
}

func validateResultIdentity(event resultEvent) error {
	if _, ok := allowedPackages[event.Package]; !ok {
		return fmt.Errorf("package %q is not an allowed Runway issue package", event.Package)
	}
	if !strings.Contains(event.Test, "/") {
		return fmt.Errorf("test %q is not a subtest", event.Test)
	}
	if err := validateSingleLine("test name", event.Test, 2048); err != nil {
		return err
	}
	if leafName(event.Test) == "" {
		return fmt.Errorf("test %q has an empty reporter-v2 leaf name", event.Test)
	}
	return nil
}

func validateEventSet(events []resultEvent, requireTerminal bool) (int, map[string][]string, error) {
	terminalCount, err := validateEventLifecycles(events, requireTerminal)
	if err != nil {
		return 0, nil, err
	}

	leaves := make(map[string]string)
	leavesByPackageSet := make(map[string]map[string]struct{})
	for _, event := range events {
		identity := event.Package + "\x00" + event.Test
		leaf := leafName(event.Test)
		if prior, exists := leaves[leaf]; exists && prior != identity {
			return 0, nil, fmt.Errorf("reporter-v2 leaf name collision for %q between %q and %q", leaf, prior, identity)
		}
		leaves[leaf] = identity

		if event.Action == "pass" || event.Action == "skip" {
			if leavesByPackageSet[event.Package] == nil {
				leavesByPackageSet[event.Package] = make(map[string]struct{})
			}
			leavesByPackageSet[event.Package][leaf] = struct{}{}
		}
	}

	leavesByPackage := make(map[string][]string, len(leavesByPackageSet))
	for pkg, values := range leavesByPackageSet {
		for leaf := range values {
			leavesByPackage[pkg] = append(leavesByPackage[pkg], leaf)
		}
		sort.Strings(leavesByPackage[pkg])
	}
	return terminalCount, leavesByPackage, nil
}

func validateEventLifecycles(events []resultEvent, requireTerminal bool) (int, error) {
	states := make(map[string]resultState)
	terminalCount := 0

	for _, event := range events {
		identity := event.Package + "\x00" + event.Test
		state := states[identity]
		switch event.Action {
		case "run":
			if state.run {
				return 0, fmt.Errorf("duplicate run event for %q", event.Test)
			}
			if state.terminal != "" {
				return 0, fmt.Errorf("run event follows terminal event for %q", event.Test)
			}
			state.run = true
		case "pass", "skip":
			if !state.run {
				return 0, fmt.Errorf("terminal event has no preceding run for %q", event.Test)
			}
			if state.terminal != "" {
				return 0, fmt.Errorf("duplicate terminal event for %q", event.Test)
			}
			state.terminal = event.Action
			terminalCount++
		default:
			return 0, fmt.Errorf("forbidden result action %q", event.Action)
		}
		states[identity] = state
	}

	for identity, state := range states {
		if state.run && state.terminal == "" {
			return 0, fmt.Errorf("run event has no terminal event for %q", identity)
		}
	}
	if requireTerminal && terminalCount == 0 {
		return 0, errors.New("report contains no terminal pass or skip results")
	}
	return terminalCount, nil
}

func omitAmbiguousReporterLeaves(events []resultEvent) ([]resultEvent, []string) {
	identitiesByLeaf := make(map[string]map[string]struct{})
	for _, event := range events {
		leaf := leafName(event.Test)
		if identitiesByLeaf[leaf] == nil {
			identitiesByLeaf[leaf] = make(map[string]struct{})
		}
		identity := event.Package + "\x00" + event.Test
		identitiesByLeaf[leaf][identity] = struct{}{}
	}

	ambiguous := make(map[string]struct{})
	var omittedLeaves []string
	for leaf, identities := range identitiesByLeaf {
		if len(identities) > 1 {
			ambiguous[leaf] = struct{}{}
			omittedLeaves = append(omittedLeaves, leaf)
		}
	}
	sort.Strings(omittedLeaves)
	if len(omittedLeaves) == 0 {
		return events, nil
	}

	filtered := make([]resultEvent, 0, len(events))
	for _, event := range events {
		if _, omit := ambiguous[leafName(event.Test)]; !omit {
			filtered = append(filtered, event)
		}
	}
	return filtered, omittedLeaves
}

func leafName(test string) string {
	parts := strings.Split(test, "/")
	return parts[len(parts)-1]
}
