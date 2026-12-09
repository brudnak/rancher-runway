package main

import (
	"os"

	"github.com/brudnak/ha-rancher-rke2/internal/buildinfo"
	"github.com/brudnak/ha-rancher-rke2/internal/runwayagent"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
)

func main() {
	if runwayagent.Main(os.Args[1:], func(root string) (string, error) {
		hydrateDesktopEnvironment()
		if root != "" {
			return walkToRepoRoot(root)
		}
		return resolveDesktopRepoRoot()
	}) {
		return
	}
	app := NewApp()

	err := wails.Run(&options.App{
		Title:     buildinfo.DesktopName,
		Width:     1440,
		Height:    1000,
		MinWidth:  980,
		MinHeight: 720,
		AssetServer: &assetserver.Options{
			Handler: app,
		},
		Bind:             desktopPickerBindings(),
		BackgroundColour: &options.RGBA{R: 15, G: 18, B: 24, A: 1},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: buildinfo.DesktopBundleID,
		},
		Mac: &mac.Options{
			Preferences: &mac.Preferences{
				FullscreenEnabled: mac.Enabled,
				TabFocusesLinks:   mac.Enabled,
			},
		},
		OnStartup:     app.startup,
		OnBeforeClose: app.beforeClose,
		OnShutdown:    app.shutdown,
	})
	if err != nil {
		println("Error:", err.Error())
	}
}
