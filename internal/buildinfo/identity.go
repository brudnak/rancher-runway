//go:build !runway_preview

package buildinfo

// Desktop identity also selects the local Runway data and credentials for this build.
const (
	MCPRegistrationName = "runway"
	DesktopName         = "Rancher Runway"
	DesktopBundleID     = "com.brudnak.rancher-runway"
	KeychainSuffix      = ""
)
