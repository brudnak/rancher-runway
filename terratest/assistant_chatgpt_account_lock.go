//go:build darwin || linux || freebsd || openbsd || netbsd || dragonfly

package test

import (
	"context"
	"errors"
	"os"
	"syscall"
	"time"
)

// Separate Runway processes must not race a rotating refresh token in Keychain.
func lockChatGPTProfiles(ctx context.Context, path string) (func(), error) {
	return lockAssistantFile(ctx, path)
}

// Closing the descriptor releases this lock even if the process exits.
func lockAssistantFile(ctx context.Context, path string) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() { _ = f.Close() }, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			_ = f.Close()
			return nil, err
		}
		select {
		case <-ctx.Done():
			_ = f.Close()
			return nil, ctx.Err()
		case <-time.After(40 * time.Millisecond):
		}
	}
}
