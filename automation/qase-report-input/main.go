package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
)

type options struct {
	mode            string
	enabled         string
	lane            string
	rancherVersion  string
	sourceRunURL    string
	rancherTestsRef string
	resultsManifest string
	workspace       string
	outputDir       string
	inputDir        string
	artifact        string
	reporterRoot    string
	githubOutput    string
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "qase-report-input:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	var opts options
	flags := flag.NewFlagSet("qase-report-input", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&opts.mode, "mode", "", "prepare or verify")
	// This is deliberately a string flag. GitHub workflows pass `-enabled true`,
	// which the standard bool flag parser otherwise interprets as a positional arg.
	flags.StringVar(&opts.enabled, "enabled", "false", "whether Qase input should be prepared")
	flags.StringVar(&opts.lane, "lane", "", "sign-off lane")
	flags.StringVar(&opts.rancherVersion, "rancher-version", "", "resolved Rancher version")
	flags.StringVar(&opts.sourceRunURL, "source-run-url", "", "source GitHub Actions run URL")
	flags.StringVar(&opts.rancherTestsRef, "rancher-tests-ref", "", "rancher/tests ref")
	flags.StringVar(&opts.resultsManifest, "results-manifest", "", "Rancher test result manifest")
	flags.StringVar(&opts.workspace, "workspace", "", "trusted workspace root")
	flags.StringVar(&opts.outputDir, "output-dir", "", "prepared artifact directory")
	flags.StringVar(&opts.inputDir, "input-dir", "", "prepared artifact directory")
	flags.StringVar(&opts.artifact, "artifact", "", "deprecated alias for -input-dir")
	flags.StringVar(&opts.reporterRoot, "reporter-root", "", "extracted rancher/tests root")
	flags.StringVar(&opts.githubOutput, "github-output", "", "optional GitHub output file")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments: %q", flags.Args())
	}

	switch opts.mode {
	case "prepare":
		enabled, err := strconv.ParseBool(opts.enabled)
		if err != nil {
			return fmt.Errorf("parse -enabled: %w", err)
		}
		return prepare(opts, enabled)
	case "verify":
		if opts.inputDir != "" && opts.artifact != "" && filepath.Clean(opts.inputDir) != filepath.Clean(opts.artifact) {
			return errors.New("-input-dir and -artifact identify different directories")
		}
		if opts.inputDir == "" {
			opts.inputDir = opts.artifact
		}
		return verify(opts)
	default:
		return fmt.Errorf("invalid -mode %q: expected prepare or verify", opts.mode)
	}
}
