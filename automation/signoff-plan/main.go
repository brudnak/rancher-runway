package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"
)

func main() {
	var targetVersion string
	var previousVersion string
	var webhookImage string
	var signingPolicy string
	var outputPath string
	var runID string
	var stateKeyRoot string
	var awsBasePrefix string
	var ledgerPath string
	var targetsPath string
	var latestAlpha bool
	var latestAlphaPerLine bool
	var ignoreLedger bool
	var maxAgeDays int

	flag.StringVar(&targetVersion, "rancher-version", "", "target Rancher head, patch head, commit head, alpha, RC, or RCS tag, for example v2.14-head, v2.15.1-head, v2.14.5-{SHA}-head, or v2.15.1-rcs-c936")
	flag.StringVar(&previousVersion, "previous-rancher-version", "", "previous Rancher release tag; resolved automatically when omitted")
	flag.StringVar(&webhookImage, "webhook-image", "", "candidate webhook image; when omitted, probes staging SUSE, Prime, public SUSE, then Docker Hub for the target webhook tag")
	flag.StringVar(&signingPolicy, "signing-policy", "auto", "required, report-only, skip, or auto")
	flag.StringVar(&outputPath, "output", "", "optional JSON output path")
	flag.StringVar(&runID, "run-id", os.Getenv("GITHUB_RUN_ID"), "workflow run id used to generate per-lane Terraform state keys")
	flag.StringVar(&stateKeyRoot, "state-key-root", "rancher-runway/signoff", "root prefix for generated Terraform state keys")
	flag.StringVar(&awsBasePrefix, "aws-base-prefix", os.Getenv("AWS_PREFIX"), "optional owner/base AWS prefix to include in generated sign-off resource prefixes")
	flag.StringVar(&ledgerPath, "ledger", "signoff-ledger.json", "sign-off ledger path used to skip already successful lanes")
	flag.StringVar(&targetsPath, "targets", "signoff-targets.json", "repo-owned target list used when no target version or latest-alpha flag is set")
	flag.BoolVar(&latestAlpha, "latest-alpha", false, "resolve the latest Rancher alpha from GitHub releases")
	flag.BoolVar(&latestAlphaPerLine, "latest-alpha-per-line", false, "resolve the latest Rancher alpha per vX.Y release line from GitHub releases")
	flag.BoolVar(&ignoreLedger, "ignore-ledger", false, "ignore sign-off ledger entries when rendering lanes")
	flag.IntVar(&maxAgeDays, "max-age-days", 30, "maximum alpha release age in days for -latest-alpha-per-line")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	client := githubClient{
		token: os.Getenv("GH_TOKEN"),
		httpClient: &http.Client{
			Timeout: 20 * time.Second,
		},
		inspectImage: inspectOCIImage,
	}
	ledger, err := readLedger(ledgerPath)
	if err != nil {
		fatalf("read ledger: %v", err)
	}

	if latestAlpha && latestAlphaPerLine {
		fatalf("set only one of -latest-alpha or -latest-alpha-per-line")
	}

	if targetVersion == "" && !latestAlpha && !latestAlphaPerLine {
		targets, err := readTargetList(targetsPath)
		if err != nil {
			fatalf("read target list: %v", err)
		}
		if len(targets.Targets) == 0 {
			writeJSON(planSet{
				Mode:  "targets",
				Plans: []plan{},
				ResolutionNotes: []string{
					fmt.Sprintf("No enabled sign-off targets were found in %s.", targetsPath),
				},
				GeneratedAt: time.Now().UTC().Format(time.RFC3339),
			}, outputPath)
			return
		}

		plans := make([]plan, 0, len(targets.Targets))
		for _, target := range targets.Targets {
			p, err := buildPlan(
				ctx,
				client,
				target.RancherVersion,
				firstNonEmpty(target.PreviousRancherVersion, previousVersion),
				firstNonEmpty(target.WebhookImage, webhookImage),
				firstNonEmpty(target.SigningPolicy, signingPolicy),
				runID,
				stateKeyRoot,
				awsBasePrefix,
			)
			if err != nil {
				fatalf("build sign-off plan for %s: %v", target.RancherVersion, err)
			}
			if !ignoreLedger {
				p = applyLedgerSkips(p, ledger)
			}
			plans = append(plans, p)
		}
		writeJSON(planSet{
			Mode:        "targets",
			Plans:       plans,
			GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		}, outputPath)
		return
	}

	if latestAlphaPerLine {
		targets, err := client.latestAlphasPerLine(ctx, time.Duration(maxAgeDays)*24*time.Hour)
		if err != nil {
			if errors.Is(err, errNoRecentAlpha) {
				writeJSON(planSet{
					Mode:       "latest-alpha-per-line",
					MaxAgeDays: maxAgeDays,
					Plans:      []plan{},
					ResolutionNotes: []string{
						fmt.Sprintf("No Rancher alpha releases were found in the last %d day(s); no sign-off lanes were planned.", maxAgeDays),
					},
					GeneratedAt: time.Now().UTC().Format(time.RFC3339),
				}, outputPath)
				return
			}
			fatalf("resolve latest alpha per line: %v", err)
		}
		plans := make([]plan, 0, len(targets))
		for _, version := range targets {
			p, err := buildPlan(ctx, client, version, previousVersion, webhookImage, signingPolicy, runID, stateKeyRoot, awsBasePrefix)
			if err != nil {
				fatalf("build sign-off plan for %s: %v", version, err)
			}
			if !ignoreLedger {
				p = applyLedgerSkips(p, ledger)
			}
			plans = append(plans, p)
		}
		writeJSON(planSet{
			Mode:        "latest-alpha-per-line",
			MaxAgeDays:  maxAgeDays,
			Plans:       plans,
			GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		}, outputPath)
		return
	}

	if latestAlpha {
		version, err := client.latestAlpha(ctx)
		if err != nil {
			fatalf("resolve latest alpha: %v", err)
		}
		targetVersion = version
	}

	if targetVersion == "" {
		fatalf("set -rancher-version, -latest-alpha, or -latest-alpha-per-line")
	}

	p, err := buildPlan(ctx, client, targetVersion, previousVersion, webhookImage, signingPolicy, runID, stateKeyRoot, awsBasePrefix)
	if err != nil {
		fatalf("build sign-off plan: %v", err)
	}
	if !ignoreLedger {
		p = applyLedgerSkips(p, ledger)
	}

	writeJSON(p, outputPath)
}

func writeJSON(value interface{}, outputPath string) {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		fatalf("render plan JSON: %v", err)
	}
	data = append(data, '\n')

	if outputPath != "" {
		if err := os.WriteFile(outputPath, data, 0o644); err != nil {
			fatalf("write %s: %v", outputPath, err)
		}
	}

	if _, err := os.Stdout.Write(data); err != nil {
		fatalf("write stdout: %v", err)
	}
}

func fatalf(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
