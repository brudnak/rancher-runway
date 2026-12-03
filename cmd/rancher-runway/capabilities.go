package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/brudnak/ha-rancher-rke2/terratest/ui"
)

func runCapabilities(args []string, output io.Writer) error {
	flags := flag.NewFlagSet("capabilities", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	asJSON := flags.Bool("json", false, "print the versioned capability catalog as JSON")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return errors.New("usage: rancher-runway capabilities [-json]")
	}
	if *asJSON {
		_, err := io.WriteString(output, ui.RunwayCapabilitiesJSON)
		return err
	}

	var catalog struct {
		Home       struct{ Label, Description string }
		Workspaces []struct{ Label, Description string }
		Actions    []struct{ ID, Surface, Outcome string }
	}
	if err := json.Unmarshal([]byte(ui.RunwayCapabilitiesJSON), &catalog); err != nil {
		return err
	}
	fmt.Fprintln(output, "Workspaces")
	fmt.Fprintf(output, "  %-20s %s\n", catalog.Home.Label, catalog.Home.Description)
	for _, workspace := range catalog.Workspaces {
		fmt.Fprintf(output, "  %-20s %s\n", workspace.Label, workspace.Description)
	}
	fmt.Fprintln(output, "\nActions")
	for _, action := range catalog.Actions {
		fmt.Fprintf(output, "  %s (%s)  %s\n", action.ID, action.Surface, action.Outcome)
	}
	return nil
}
