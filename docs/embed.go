// Package guides provides Runway's shipped user guides to offline clients.
package guides

import "embed"

//go:embed README.md desktop-guide.md advanced-usage.md issue-readiness.md my-work.md issue-packages.md test-lab.md aws-cost-history.md assistant.md
var Files embed.FS
