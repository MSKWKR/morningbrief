package scheduler

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"moku/internal/db"
	"moku/internal/push"
)

func TestTickRunsPushAsynchronouslyWithInFlightGuard(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "moku.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	keys, err := push.GenerateKeys("")
	if err != nil {
		t.Fatal(err)
	}

	s := &Scheduler{
		Store:   store,
		Push:    push.NewSender(keys),
		FetchAt: "06:00",
		PruneAt: "03:00",
		Logf:    func(string, ...any) {},
	}

	// Pre-set pushInFlight to verify tick returns immediately and skips overlapping dispatch.
	s.pushInFlight.Store(true)
	start := time.Now()
	now := time.Date(2026, 12, 25, 7, 0, 0, 0, time.UTC)
	s.tick(context.Background(), now, func(string, ...any) {})
	if time.Since(start) > 100*time.Millisecond {
		t.Fatalf("tick blocked unexpectedly: %v", time.Since(start))
	}

	// Release guard and ensure normal async dispatch completes and clears pushInFlight.
	s.pushInFlight.Store(false)
	s.tick(context.Background(), now, func(string, ...any) {})
	deadline := time.Now().Add(2 * time.Second)
	for s.pushInFlight.Load() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if s.pushInFlight.Load() {
		t.Fatal("pushInFlight remained true after async push finished")
	}
}
