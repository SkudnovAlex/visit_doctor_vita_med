package scheduler

import (
	"context"
	"testing"
	"time"
)

func clock(t *testing.T, value string) time.Time {
	t.Helper()
	v, err := time.Parse("15:04", value)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func TestWorkingHoursBoundaries(t *testing.T) {
	location, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, start, end, now string
		delay                 time.Duration
	}{
		{"before", "08:00", "20:00", "2026-12-02T07:59:59+03:00", time.Second},
		{"opening", "08:00", "20:00", "2026-12-02T08:00:00+03:00", 0},
		{"during", "08:00", "20:00", "2026-12-02T19:59:59+03:00", 0},
		{"closing", "08:00", "20:00", "2026-12-02T20:00:00+03:00", 12 * time.Hour},
		{"after", "08:00", "20:00", "2026-12-02T23:00:00+03:00", 9 * time.Hour},
		{"timezone", "08:00", "20:00", "2026-12-02T05:00:00Z", 0},
		{"overnight before", "22:00", "06:00", "2026-12-02T21:00:00+03:00", time.Hour},
		{"overnight start", "22:00", "06:00", "2026-12-02T22:00:00+03:00", 0},
		{"overnight late", "22:00", "06:00", "2026-12-02T23:00:00+03:00", 0},
		{"overnight early", "22:00", "06:00", "2026-12-02T05:59:59+03:00", 0},
		{"overnight end", "22:00", "06:00", "2026-12-02T06:00:00+03:00", 16 * time.Hour},
		{"all day", "00:00", "00:00", "2026-12-02T23:59:59+03:00", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now, err := time.Parse(time.RFC3339, tc.now)
			if err != nil {
				t.Fatal(err)
			}
			settings := Settings{WorkStart: clock(t, tc.start), WorkEnd: clock(t, tc.end), Location: location}
			if delay := settings.untilOpen(now); delay != tc.delay {
				t.Fatalf("delay=%s expected=%s", delay, tc.delay)
			}
		})
	}
}

func TestRunWaitsOutsideWorkHoursAndCancels(t *testing.T) {
	now := time.Now().UTC()
	settings := Settings{Interval: time.Millisecond, WorkStart: now.Add(2 * time.Hour), WorkEnd: now.Add(3 * time.Hour), Location: time.UTC}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	calls := 0
	Run(ctx, settings, func(context.Context) error { calls++; return nil })
	if calls != 0 {
		t.Fatalf("ran outside working hours: %d", calls)
	}
}
