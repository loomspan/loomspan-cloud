package main

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"
)

func TestRetentionCommand(t *testing.T) {
	tick := time.Date(2026, 9, 1, 12, 5, 0, 0, time.UTC)
	for _, tc := range []struct {
		name                     string
		start, finish, wantDelay time.Duration
		admitted, cancel         bool
	}{
		{"normal before next tick", -time.Minute, -time.Second, 0, true, false},
		{"crossed tick", -time.Minute, 3 * time.Second, 12 * time.Second, true, false},
		{"pod starts after tick", 2 * time.Second, 3 * time.Second, 12 * time.Second, true, false},
		{"after deadline", -time.Minute, 11 * time.Second, 0, true, false},
		{"overlap", -time.Minute, time.Second, 0, false, false},
		{"canceled after tick", -time.Minute, time.Second, 14 * time.Second, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			now := tick.Add(tc.start)
			var delay time.Duration
			got := runScheduledRetention(ctx, func() time.Time { return now }, func(d time.Duration) { delay = d },
				func(ctx context.Context, _ *slog.Logger) (bool, error) {
					now = tick.Add(tc.finish)
					if tc.cancel {
						stop()
					}
					return tc.admitted, ctx.Err()
				})
			if delay != tc.wantDelay || errors.Is(got, context.Canceled) != tc.cancel {
				t.Fatalf("delay=%s error=%v; want %s, canceled=%v", delay, got, tc.wantDelay, tc.cancel)
			}
		})
	}
}
