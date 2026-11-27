// SPDX-License-Identifier: GPL-3.0-or-later

package collector

import (
	"context"
	"log/slog"
	"time"

	"gamewe-collector/internal/settings"
)

// RetentionDelay is how long after the start the first daily deletion of
// old events runs (the start, the migration and the first reload are done).
const RetentionDelay = 10 * time.Minute

// Retention deletes the events older than hlstats_Options
// gamewe_event_keep_days (0: nothing) once a day in the running collector,
// RetentionDelay after the start and then every 24 hours, with the deletion
// of gamewe db purge (database.Purge: chunks of 20,000 rows on MariaDB). It
// runs in its own goroutine, one run after the other, under the job lock;
// the events keep being written meanwhile.
type Retention struct {
	Set   *settings.Live
	Purge func(ctx context.Context, before time.Time) (rows int64, err error)
	// Lock takes the job lock (database.JobLock); nil: none (tests).
	Lock func(ctx context.Context) (release func(), err error)
	Log  *slog.Logger
	Now  func() time.Time // tests

	delay, every time.Duration // tests; 0: RetentionDelay, 24h
}

// Run runs Once after the delay and then every 24 hours until ctx is done.
func (r *Retention) Run(ctx context.Context) {
	delay, every := r.delay, r.every
	if delay <= 0 {
		delay = RetentionDelay
	}
	if every <= 0 {
		every = 24 * time.Hour
	}
	t := time.NewTimer(delay)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		r.Once(ctx)
		t.Reset(every)
	}
}

// Once deletes the events older than gamewe_event_keep_days and logs the
// result; errors are logged, the next run tries again.
func (r *Retention) Once(ctx context.Context) {
	days := r.Set.Get().EventKeepDays
	if days <= 0 {
		r.Log.Debug("events: automatic deletion off (gamewe_event_keep_days 0)")
		return
	}
	now := time.Now
	if r.Now != nil {
		now = r.Now
	}
	start := now()
	before := start.AddDate(0, 0, -days)
	release := func() {}
	if r.Lock != nil {
		var err error
		if release, err = r.Lock(ctx); err != nil {
			if ctx.Err() == nil {
				r.Log.Error("events: deleting old events skipped", "err", err)
			}
			return
		}
	}
	defer release()
	n, err := r.Purge(ctx, before)
	if err != nil {
		if ctx.Err() == nil {
			r.Log.Error("events: deleting old events stopped, the next run continues", "rows", n, "days", days, "err", err)
		}
		return
	}
	r.Log.Info("events: old events deleted", "rows", n, "days", days, "before", before.UTC().Format(time.DateTime), "took", now().Sub(start).Round(time.Millisecond).String())
}
