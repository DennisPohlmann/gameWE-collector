// SPDX-License-Identifier: GPL-3.0-or-later

package collector

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"gamewe-collector/internal/settings"
)

func retentionWith(days int, purge func(context.Context, time.Time) (int64, error)) (*Retention, *int) {
	s := settings.Defaults()
	s.EventKeepDays = days
	locks := new(int)
	r := &Retention{Set: settings.NewLive(s), Purge: purge, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Lock: func(context.Context) (func(), error) { *locks++; return func() { *locks-- }, nil }}
	return r, locks
}

func TestRetentionOnce(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	var got time.Time
	var held bool
	var r *Retention
	var locks *int
	r, locks = retentionWith(30, func(_ context.Context, before time.Time) (int64, error) {
		got, held = before, *locks == 1
		return 5, nil
	})
	r.Now = func() time.Time { return now }
	r.Once(context.Background())
	if want := now.AddDate(0, 0, -30); !got.Equal(want) || !held || *locks != 0 {
		t.Errorf("before %v (want %v), lock held %v, locks left %d", got, want, held, *locks)
	}
}

func TestRetentionOff(t *testing.T) {
	r, locks := retentionWith(0, func(context.Context, time.Time) (int64, error) {
		t.Error("purge called with gamewe_event_keep_days 0")
		return 0, nil
	})
	r.Once(context.Background())
	if *locks != 0 {
		t.Error("lock taken while off")
	}
}

func TestRetentionErrors(t *testing.T) {
	r, locks := retentionWith(30, func(context.Context, time.Time) (int64, error) { return 3, errors.New("boom") })
	r.Once(context.Background()) // logged, lock released
	if *locks != 0 {
		t.Error("lock not released after an error")
	}
	r.Lock = func(context.Context) (func(), error) { return nil, errors.New("busy") }
	r.Purge = func(context.Context, time.Time) (int64, error) { t.Error("purge without the lock"); return 0, nil }
	r.Once(context.Background())
}

// Run purges after the delay, then every interval, one run after the other,
// and stops with ctx.
func TestRetentionRun(t *testing.T) {
	var runs, busy atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	r, _ := retentionWith(30, func(context.Context, time.Time) (int64, error) {
		if busy.Add(1) != 1 {
			t.Error("two runs at the same time")
		}
		time.Sleep(2 * time.Millisecond)
		busy.Add(-1)
		if runs.Add(1) == 3 {
			cancel()
		}
		return 0, nil
	})
	r.Lock = nil
	r.delay, r.every = time.Millisecond, time.Millisecond
	done := make(chan struct{})
	go func() { r.Run(ctx); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop")
	}
	if n := runs.Load(); n != 3 {
		t.Errorf("%d runs, want 3", n)
	}
}
