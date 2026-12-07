//go:build runway_preview

package buildinfo

// Desktop identity also selects the local Runway data and credentials for this build.
const (
	MCPRegistrationName = "runway-preview"
	DesktopName         = "Rancher Runway Preview"
	DesktopBundleID     = "com.brudnak.rancher-runway.preview"
	KeychainSuffix      = ".preview"
)
