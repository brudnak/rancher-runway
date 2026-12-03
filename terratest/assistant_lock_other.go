//go:build !darwin && !linux && !freebsd && !openbsd && !netbsd && !dragonfly && !windows

package test

import (
	"context"
	"errors"
)

func lockAssistantFile(context.Context, string) (func(), error) {
	return nil, errors.New("this platform does not support persistent assistant file locking")
}
