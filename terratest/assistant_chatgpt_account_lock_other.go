//go:build !darwin && !linux && !freebsd && !openbsd && !netbsd && !dragonfly

package test

import "context"

// These hosts keep tokens in the current Runway process.
func lockChatGPTProfiles(context.Context, string) (func(), error) { return func() {}, nil }
