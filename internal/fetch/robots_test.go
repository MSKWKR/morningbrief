package fetch

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"sync/atomic"
	"testing"
	"time"
)

func TestRobotsCacheTTLExpirationAndCap(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte("User-agent: *\nAllow: /\n"))
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 25, 6, 0, 0, 0, time.UTC)
	f := New(WithDialPolicy(func(netip.AddrPort) error { return nil }))
	f.now = func() time.Time { return now }

	u, err := url.Parse(srv.URL + "/article")
	if err != nil {
		t.Fatal(err)
	}

	ok, err := f.allowed(context.Background(), u)
	if err != nil || !ok {
		t.Fatalf("first allowed = (%v, %v)", ok, err)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits = %d, want 1", hits.Load())
	}

	// Second call within TTL uses cache.
	ok, err = f.allowed(context.Background(), u)
	if err != nil || !ok || hits.Load() != 1 {
		t.Fatalf("cached allowed = (%v, %v), hits = %d", ok, err, hits.Load())
	}

	// After TTL expires, robots.txt is re-fetched.
	now = now.Add(robotsCacheTTL + time.Minute)
	ok, err = f.allowed(context.Background(), u)
	if err != nil || !ok || hits.Load() != 2 {
		t.Fatalf("post-TTL allowed = (%v, %v), hits = %d", ok, err, hits.Load())
	}

	// Pre-fill cache to maxRobotsEntries and ensure inserting a new entry does not exceed cap.
	f.mu.Lock()
	f.robots = map[string]robotsEntry{}
	for i := range maxRobotsEntries {
		f.robots[fmt.Sprintf("https://host-%d.example", i)] = robotsEntry{
			fetchedAt: now.Add(-time.Duration(i) * time.Minute),
		}
	}
	f.mu.Unlock()

	_, err = f.allowed(context.Background(), u)
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	size := len(f.robots)
	f.mu.Unlock()
	if size > maxRobotsEntries {
		t.Fatalf("robots cache size = %d, want <= %d", size, maxRobotsEntries)
	}
}
