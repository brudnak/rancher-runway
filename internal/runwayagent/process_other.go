//go:build !darwin && !linux

package runwayagent

import (
	"os"
	"os/exec"
)

func ownedDirectory(os.FileInfo) bool { return false }
func detach(*exec.Cmd)                {}
