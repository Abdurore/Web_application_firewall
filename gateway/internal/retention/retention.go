// Package retention deletes old events so the database does not grow forever
// (and so we keep personal data such as IP addresses no longer than needed).
package retention

import (
	"context"
	"log/slog"
	"time"
)

// Deleter is the one store method retention needs.
type Deleter interface {
	DeleteOlderThan(ctx context.Context, t time.Time) (int64, error)
}

// Run deletes events older than `days` once at start, then every `every`, until ctx is cancelled.
func Run(ctx context.Context, st Deleter, days int, every time.Duration, log *slog.Logger) {
	keep := time.Duration(days) * 24 * time.Hour
	sweep := func() {
		cctx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		n, err := st.DeleteOlderThan(cctx, time.Now().Add(-keep))
		if err != nil {
			log.Error("retention sweep failed", "error", err.Error())
			return
		}
		log.Info("retention sweep", "deleted", n, "older_than_days", days)
	}
	sweep()
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			sweep()
		}
	}
}
