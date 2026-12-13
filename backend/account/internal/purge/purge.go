// Package purge runs the background worker that hard-deletes accounts
// whose soft-delete grace period has elapsed.
package purge

import (
	"context"
	"log/slog"
	"time"

	"github.com/ZealHaven/Zeal-Account/backend/account/internal/service"
)

// purgeBatch caps how many accounts one tick removes.
const purgeBatch = 100

// Start purges once immediately, then on every tick until ctx is cancelled.
// A non-positive interval disables the worker. Callers run this in a goroutine.
func Start(ctx context.Context, log *slog.Logger, svc *service.Deletion, interval time.Duration) {
	if interval <= 0 {
		return
	}
	run := func() {
		n, err := svc.PurgeDue(ctx, purgeBatch)
		if err != nil {
			log.Error("purge due accounts", "err", err)
			return
		}
		log.Info("purge due accounts", "count", n)
	}
	run()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if ctx.Err() != nil {
				return
			}
			run()
		}
	}
}
