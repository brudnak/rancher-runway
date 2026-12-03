package runwaymcp

import (
	"context"
	"encoding/json"
	"strconv"
	"sync"
	"time"

	"github.com/brudnak/ha-rancher-rke2/internal/prbuild"
)

func validProgressToken(token json.RawMessage) bool {
	if len(token) == 0 || token[0] == '"' {
		return true
	}
	_, err := strconv.ParseInt(string(token), 10, 64)
	return err == nil
}

// Forward the readiness engine’s observations to clients that requested progress.
// Parallel registry reads can report many updates at once, so send at most two per second.
func withToolProgress(ctx context.Context, token json.RawMessage, version string, send func(object)) (context.Context, func()) {
	if len(token) == 0 {
		return ctx, func() {}
	}
	var mu sync.Mutex
	var last time.Time
	count := 0
	finished := false
	job := prbuild.WithProgress(ctx, func(p prbuild.Progress) {
		mu.Lock()
		defer mu.Unlock()
		if finished || ctx.Err() != nil || p.At.Sub(last) < 500*time.Millisecond {
			return
		}
		last = p.At
		count++
		params := object{"progressToken": token, "progress": count}
		if version >= "2025-03-26" {
			params["message"] = p.Message
		}
		send(object{"jsonrpc": "2.0", "method": "notifications/progress", "params": params})
	})
	return job, func() {
		mu.Lock()
		finished = true
		mu.Unlock()
	}
}
