package test

import (
	"strings"
	"testing"

	"github.com/spf13/viper"
)

func TestManualRKE2VersionValidation(t *testing.T) {
	for _, tc := range []struct {
		name    string
		version string
		want    string
	}{
		{"missing", "  ", "set k8s.version"},
		{"malformed", "1.35", "k8s.version is invalid: RKE2 version must look like"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			viper.Set("k8s.version", tc.version)
			if _, err := getRequestedRKE2Versions(1); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q in validation error, got %v", tc.want, err)
			}
		})
	}
}

func TestManualRKE2PlanMatchesChecksumToNormalizedVersion(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.Set("rancher.helm_commands", []string{"helm install rancher rancher-latest/rancher"})
	viper.Set("k8s.version", "1.35.1+rke2r1")
	viper.Set("rke2.install_script_sha256", "test-checksum")

	plans, err := prepareManualRKE2Plans(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 1 || plans[0].RecommendedRKE2Version != "v1.35.1+rke2r1" || plans[0].InstallerSHA256 != "test-checksum" {
		t.Fatalf("expected normalized version with its configured checksum, got %#v", plans)
	}
	if _, err := rke2ChecksumForVersion("v1.35.2+rke2r1"); err == nil {
		t.Fatal("scalar checksum must only apply to its configured RKE2 version")
	}
}

func TestClassifyRancherVersionAllowsPlainHead(t *testing.T) {
	buildType, minorLine, err := classifyRancherVersion("head")
	if err != nil {
		t.Fatalf("expected plain head to be valid, got error: %v", err)
	}
	if buildType != "head" || minorLine != "" {
		t.Fatalf("expected plain head classification, got buildType=%q minorLine=%q", buildType, minorLine)
	}
}

func TestRequestedHeadSelectorIgnoresCase(t *testing.T) {
	for _, input := range []string{"head", "Head", "HEAD", " hEaD ", "vHead", "VHEAD"} {
		for _, key := range []string{"rancher.version", "rancher.versions"} {
			t.Run(key+"/"+input, func(t *testing.T) {
				viper.Reset()
				t.Cleanup(viper.Reset)
				if key == "rancher.versions" {
					viper.Set(key, []string{input})
				} else {
					viper.Set(key, input)
				}
				versions, err := getRequestedRancherVersions(1)
				if err != nil {
					t.Fatal(err)
				}
				buildType, minorLine, err := classifyRancherVersionOrImage(versions[0])
				if err != nil {
					t.Fatalf("head selector %q was rejected: %v", input, err)
				}
				if versions[0] != "head" || buildType != "head" || minorLine != "" {
					t.Fatalf("unexpected head resolution: versions=%v build=%q minor=%q", versions, buildType, minorLine)
				}
				_, distro, _ := chooseRancherSourceCandidates("auto", buildType)
				image, tag, agent, _ := resolveImageSettings(versions[0], buildType, distro)
				if image != "" || tag != "head" || agent != "" {
					t.Fatalf("expected Docker Hub head defaults, got image=%q tag=%q agent=%q", image, tag, agent)
				}
			})
		}
	}
}

func TestClassifyRancherVersionAllowsCommitHeads(t *testing.T) {
	for _, test := range []struct {
		version   string
		minorLine string
	}{
		{version: "2.13-a2770149753c8e4a48aec2c1e2598bb30cbb2652-head", minorLine: "2.13"},
		{version: "2.14.5-a2770149753c8e4a48aec2c1e2598bb30cbb2652-head", minorLine: "2.14"},
		{version: "2.15.1-1f680e71accf728c75478ff6b728d59c9f9a7b8b-head", minorLine: "2.15"},
	} {
		t.Run(test.version, func(t *testing.T) {
			buildType, minorLine, err := classifyRancherVersion(test.version)
			if err != nil {
				t.Fatalf("expected commit head to be valid, got error: %v", err)
			}
			if buildType != "head" || minorLine != test.minorLine {
				t.Fatalf("expected commit head classification for its minor line, got buildType=%q minorLine=%q", buildType, minorLine)
			}
		})
	}
}

func TestClassifyRancherVersionAllowsPatchHeadAlias(t *testing.T) {
	buildType, minorLine, err := classifyRancherVersion("2.15.1-head")
	if err != nil {
		t.Fatalf("expected patch-qualified head selector to be valid, got error: %v", err)
	}
	if buildType != "head" || minorLine != "2.15" {
		t.Fatalf("expected patch-qualified head classification, got buildType=%q minorLine=%q", buildType, minorLine)
	}
}

func TestPrimeDistroAllowsPatchHeadAndExactCustomHead(t *testing.T) {
	if err := validateRequestedRancherDistro("prime", "head", "2.15.1-head", false); err != nil {
		t.Fatalf("expected mutable patch-qualified Prime head to be accepted: %v", err)
	}
	if err := validateRequestedRancherDistro("prime", "head", "2.14.5-a2770149753c8e4a48aec2c1e2598bb30cbb2652-head", false); err != nil {
		t.Fatalf("expected patch-qualified Prime head to be accepted: %v", err)
	}
	if err := validateRequestedRancherDistro("prime", "head", "stgregistry.suse.com/rancher/rancher:v2.14-head", true); err != nil {
		t.Fatalf("expected an exact custom head image to be accepted: %v", err)
	}
	if err := validateRequestedRancherDistro("prime", "head", "2.14-head", false); err == nil {
		t.Fatal("expected an unqualified bare head tag to remain ambiguous for Prime")
	}
	if err := validateRequestedRancherDistro("community", "head", "2.15.1-head", false); err == nil || !strings.Contains(err.Error(), "Prime staging build") {
		t.Fatalf("expected a patch-qualified Prime head to reject community distro, got %v", err)
	}
}

func TestAutoDistroInfersPrimeForPatchQualifiedHead(t *testing.T) {
	primeHead := "2.14.5-a2770149753c8e4a48aec2c1e2598bb30cbb2652-head"
	if got, inferred := effectiveRequestedRancherDistro("auto", primeHead); got != "prime" || !inferred {
		t.Fatalf("expected %s to infer Prime, got distro=%q inferred=%t", primeHead, got, inferred)
	}
	if got, inferred := effectiveRequestedRancherDistro("auto", "2.15.1-head"); got != "prime" || !inferred {
		t.Fatalf("expected mutable patch-qualified head to infer Prime, got distro=%q inferred=%t", got, inferred)
	}
	communityHead := "2.15-a2770149753c8e4a48aec2c1e2598bb30cbb2652-head"
	if got, inferred := effectiveRequestedRancherDistro("auto", communityHead); got != "auto" || inferred {
		t.Fatalf("expected %s to remain auto, got distro=%q inferred=%t", communityHead, got, inferred)
	}
	if got, inferred := effectiveRequestedRancherDistro("community", primeHead); got != "community" || inferred {
		t.Fatalf("explicit community distro was overridden: distro=%q inferred=%t", got, inferred)
	}
}

func TestClassifyRancherVersionAllowsRCSServerBuild(t *testing.T) {
	tests := []struct {
		name          string
		version       string
		wantMinorLine string
	}{
		{name: "numeric build id", version: "2.16.0-rcs-0844.1", wantMinorLine: "2.16"},
		{name: "hex build id", version: "2.15.0-rcs-e20f.1", wantMinorLine: "2.15"},
		{name: "compact build", version: "2.15.1-rcs-c936", wantMinorLine: "2.15"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buildType, minorLine, err := classifyRancherVersion(tt.version)
			if err != nil {
				t.Fatalf("expected RCS build to be valid, got error: %v", err)
			}
			if buildType != "rcs" || minorLine != tt.wantMinorLine {
				t.Fatalf("expected RCS build classification for %s, got buildType=%q minorLine=%q", tt.wantMinorLine, buildType, minorLine)
			}
		})
	}
}

func TestPrereleaseChartClassification(t *testing.T) {
	if !isExactStagingPrereleaseChart("optimus-rancher-alpha") {
		t.Fatal("expected optimus alpha charts to be staging prerelease charts")
	}

	if !isExactStagingPrereleaseChart("optimus-rancher-latest") {
		t.Fatal("expected optimus latest charts to be staging prerelease charts")
	}

	if !isExactCommunityPrereleaseChart("rancher-alpha") {
		t.Fatal("expected rancher-alpha charts to be community prerelease charts")
	}

	if !isExactCommunityPrereleaseChart("rancher-latest") {
		t.Fatal("expected rancher-latest charts to be community prerelease charts")
	}

	if isExactCommunityPrereleaseChart("rancher-prime") || isExactStagingPrereleaseChart("rancher-prime") {
		t.Fatal("expected rancher-prime to use embedded Prime chart image settings")
	}
}

func TestChooseRancherSourceCandidatesAutoPrefersPrimeAndStagingBeforeCommunity(t *testing.T) {
	candidates, _, _ := chooseRancherSourceCandidates("auto", "alpha")
	want := []string{"rancher-prime", "optimus-rancher-alpha", "optimus-rancher-latest", "rancher-alpha", "rancher-latest"}
	if strings.Join(candidates, ",") != strings.Join(want, ",") {
		t.Fatalf("expected %v, got %v", want, candidates)
	}
}

func TestChooseRancherSourceCandidatesAutoHeadPrefersCommunity(t *testing.T) {
	candidates, distro, _ := chooseRancherSourceCandidates("auto", "head")
	want := []string{"rancher-latest", "optimus-rancher-latest", "rancher-prime"}
	if strings.Join(candidates, ",") != strings.Join(want, ",") {
		t.Fatalf("expected %v, got %v", want, candidates)
	}
	if distro != "community" {
		t.Fatalf("expected head to resolve as community, got %q", distro)
	}
}

func TestChooseRancherSourceCandidatesAutoReleasePrefersPrimeBeforeCommunity(t *testing.T) {
	candidates, _, _ := chooseRancherSourceCandidates("auto", "release")
	want := []string{"rancher-prime", "optimus-rancher-latest", "rancher-latest"}
	if strings.Join(candidates, ",") != strings.Join(want, ",") {
		t.Fatalf("expected %v, got %v", want, candidates)
	}
}

func TestChooseRancherSourceCandidatesPrimeHeadAllowsLifecycleFallbacks(t *testing.T) {
	candidates, distro, explanation := chooseRancherSourceCandidates("prime", "head")
	want := []string{"rancher-prime", "rancher-latest", "optimus-rancher-latest"}
	if strings.Join(candidates, ",") != strings.Join(want, ",") {
		t.Fatalf("expected %v, got %v", want, candidates)
	}
	if distro != "prime" {
		t.Fatalf("expected Prime image semantics, got %q", distro)
	}
	if len(explanation) == 0 || !strings.Contains(explanation[0], "fallback") {
		t.Fatalf("expected lifecycle fallback explanation, got %v", explanation)
	}

	releaseCandidates, _, _ := chooseRancherSourceCandidates("prime", "release")
	if len(releaseCandidates) != 1 || releaseCandidates[0] != "rancher-prime" {
		t.Fatalf("released Prime resolution must remain strict, got %v", releaseCandidates)
	}
}

func TestRancherModeInfersAutoFromVersionsWithoutHelmCommands(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)

	viper.Set("rancher.versions", []string{"2.14-head"})

	if mode := rancherMode(); mode != "auto" {
		t.Fatalf("expected auto mode for Rancher versions without Helm commands, got %q", mode)
	}
}

func TestRancherModeKeepsManualDefaultForHelmCommands(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)

	viper.Set("rancher.helm_commands", []string{"helm install rancher rancher-latest/rancher"})

	if mode := rancherMode(); mode != "manual" {
		t.Fatalf("expected manual mode for Helm commands without explicit mode, got %q", mode)
	}
}
