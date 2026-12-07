// Package runwayagent connects MCP and CLI clients to the local Runway workspace.
package runwayagent

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/brudnak/ha-rancher-rke2/internal/buildinfo"
	"github.com/brudnak/ha-rancher-rke2/internal/localtools"
	"github.com/brudnak/ha-rancher-rke2/internal/runwaymcp"
	panel "github.com/brudnak/ha-rancher-rke2/terratest"
)

func Run(args []string, resolve func(string) (string, error), in io.Reader, out io.Writer) error {
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	root := fs.String("repo", "", "Runway workspace root")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if args[0] == "agent-host" {
		if *root == "" || fs.NArg() != 0 {
			return errors.New("agent-host requires -repo")
		}
		if os.Getenv("RANCHER_RUNWAY_AGENT_STARTUP_PIPE") == "1" {
			startup := os.NewFile(3, "runway-startup")
			if startup == nil {
				return errors.New("missing startup pipe")
			}
			defer startup.Close()
			out = startup
			_ = os.Unsetenv("RANCHER_RUNWAY_AGENT_STARTUP_PIPE")
		}
		err := serveHost(*root, out)
		if err != nil {
			fmt.Fprintln(out, err)
		}
		return err
	}
	var initRoot, initReader sync.Once
	var dir string
	var rootErr, readerErr error
	var reader runwaymcp.Caller
	call := func(ctx context.Context, name string, raw json.RawMessage) (any, error) {
		initRoot.Do(func() {
			dir, rootErr = resolve(*root)
			if rootErr == nil {
				dir, rootErr = filepath.Abs(dir)
			}
		})
		if rootErr != nil {
			return nil, rootErr
		}
		switch name {
		case "prepare_environment", "start_environment", "discard_plan", "get_plan":
			return callHost(ctx, dir, name, raw)
		}
		initReader.Do(func() { reader, readerErr = panel.NewAgentReader(dir) })
		if readerErr != nil {
			return nil, readerErr
		}
		return reader(ctx, name, raw)
	}
	if args[0] == "mcp" {
		if fs.NArg() == 1 && fs.Arg(0) == "config" {
			executable, err := os.Executable()
			if err != nil {
				return err
			}
			workspace := *root
			appDefault := workspace == "" && filepath.Base(filepath.Dir(executable)) == "MacOS"
			if !appDefault {
				workspace, err = resolve(workspace)
				if err != nil {
					return err
				}
				workspace, err = filepath.Abs(workspace)
				if err != nil {
					return err
				}
			}
			entry := localtools.MCPServerCommand(executable, workspace, appDefault)
			encoder := json.NewEncoder(out)
			encoder.SetIndent("", "  ")
			return encoder.Encode(map[string]any{"mcpServers": map[string]any{buildinfo.MCPRegistrationName: entry}})
		}
		if fs.NArg() != 0 {
			return errors.New("usage: mcp [-repo directory] [config]")
		}
		return runwaymcp.Serve(context.Background(), in, out, call)
	}
	if fs.NArg() < 1 || fs.NArg() > 2 {
		return errors.New("usage: agent [-repo directory] TOOL ['{...}']; start with discover")
	}
	if fs.Arg(0) == "tools" {
		schemas, err := runwaymcp.ToolSchemas(fs.Arg(1))
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(schemas)
	}
	raw := json.RawMessage(fs.Arg(1))
	value, err := runwaymcp.Call(context.Background(), call, fs.Arg(0), raw)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(value)
}

func Main(args []string, resolve func(string) (string, error)) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "agent", "agent-host", "mcp":
	default:
		return false
	}
	if err := Run(args, resolve, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	return true
}
