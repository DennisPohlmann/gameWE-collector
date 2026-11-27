// SPDX-License-Identifier: GPL-3.0-or-later

package collector

import (
	"context"
	"errors"
	"io"
	"log/slog"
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
	r.Now, r.Loc = func() time.Time { return now }, time.UTC
	r.Once(context.Background())
	if want := time.Date(2026, 10, 28, 0, 0, 0, 0, time.UTC); !got.Equal(want) || !held || *locks != 0 {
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

// The deletion runs once per night at the time of the daily awards (also
// with them off), not at the start, and not twice for the same night.
func TestPurgeDue(t *testing.T) {
	loc := time.UTC
	start := time.Date(2026, 11, 27, 12, 0, 0, 0, loc)
	j := &Jobs{Awards: AwardsConfig{At: Schedule{Loc: loc}}, Retention: &Retention{}, lastPurge: start}
	for _, c := range []struct {
		at   time.Time
		want bool
	}{
		{start.Add(time.Hour), false},                    // the same day: not at start
		{time.Date(2026, 11, 28, 0, 0, 5, 0, loc), true}, // the night
		{time.Date(2026, 11, 28, 0, 0, 15, 0, loc), false},
		{time.Date(2026, 11, 28, 23, 0, 0, 0, loc), false},
		{time.Date(2026, 11, 30, 3, 0, 0, 0, loc), true}, // stopped over a night: once
		{time.Date(2026, 11, 30, 4, 0, 0, 0, loc), false},
	} {
		if got := j.purgeDue(c.at); got != c.want {
			t.Errorf("%v: due %v, want %v", c.at, got, c.want)
		}
	}
	j.Retention = nil
	if j.purgeDue(time.Date(2026, 12, 5, 0, 1, 0, 0, loc)) {
		t.Error("due without Retention")
	}
}

// With 1 day, yesterday stays whole in the zone of the awards, also when the
// deletion runs before the awards of yesterday at 03:00.
func TestRetentionKeepsWholeDays(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip(err)
	}
	var got time.Time
	r, _ := retentionWith(1, func(_ context.Context, before time.Time) (int64, error) { got = before; return 0, nil })
	r.Loc = berlin
	r.Now = func() time.Time { return time.Date(2026, 11, 28, 3, 0, 5, 0, berlin) }
	r.Once(context.Background())
	if want := time.Date(2026, 11, 27, 0, 0, 0, 0, berlin); !got.Equal(want) {
		t.Errorf("before %v, want %v (yesterday 00:00 Berlin)", got, want)
	}
}
