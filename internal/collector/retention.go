// SPDX-License-Identifier: GPL-3.0-or-later

package collector

import (
	"context"
	"log/slog"
	"time"

	"gamewe-collector/internal/settings"
)

// Retention deletes the events older than hlstats_Options
// gamewe_event_keep_days (0: nothing) with the deletion of gamewe db purge
// (database.Purge: chunks of 20,000 rows), under the job lock. Jobs runs it
// every night after the daily awards (Jobs.Retention).
type Retention struct {
	Set   *settings.Live
	Purge func(ctx context.Context, before time.Time) (rows int64, err error)
	// Lock takes the job lock (database.JobLock); nil: none (tests).
	Lock func(ctx context.Context) (release func(), err error)
	Log  *slog.Logger
	Now  func() time.Time // tests
	// Loc is the zone of the days kept (the daily awards'); nil: the server's.
	Loc *time.Location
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
	// Midnight N days back: today and N whole days stay, whatever ran first.
	loc := r.Loc
	if loc == nil {
		loc = time.Local
	}
	y, m, d := start.In(loc).Date()
	before := time.Date(y, m, d-days, 0, 0, 0, 0, loc)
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
