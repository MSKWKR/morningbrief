package fetch

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/temoto/robotstxt"
)

const (
	robotsAgent      = "morningbrief"
	maxRobotsBytes   = 512 << 10
	robotsCacheTTL   = 12 * time.Hour
	maxRobotsEntries = 256
)

type robotsEntry struct {
	data      *robotstxt.RobotsData
	fetchedAt time.Time
}

// ErrDisallowedByRobots is returned when robots.txt forbids fetching the URL.
var ErrDisallowedByRobots = errors.New("fetch: disallowed by robots.txt")

// allowed reports whether u may be fetched. Failures to obtain robots.txt
// mean "disallow" (RFC 9309 2.3.1.4); 4xx means allow all and 5xx disallow
// all, as implemented by robotstxt.FromStatusAndBytes. The one exception is a
// dial refused by the address policy: that is returned as ErrBlockedAddress so
// SSRF attempts are reported accurately (the article is still not requested).
func (f *Fetcher) allowed(ctx context.Context, u *url.URL) (bool, error) {
	key := u.Scheme + "://" + u.Host
	now := f.now()
	f.mu.Lock()
	entry, ok := f.robots[key]
	if ok && now.Sub(entry.fetchedAt) >= robotsCacheTTL {
		delete(f.robots, key)
		ok = false
	}
	f.mu.Unlock()
	if !ok {
		rd, err := f.fetchRobots(ctx, key)
		if err != nil {
			return false, err // blocked address: not cached
		}
		if ctx.Err() != nil {
			return false, nil // do not cache a result caused by cancellation
		}
		entry = robotsEntry{data: rd, fetchedAt: f.now()}
		f.mu.Lock()
		if len(f.robots) >= maxRobotsEntries {
			// Evict expired entries first; if still at capacity, evict the oldest entry.
			oldestKey := ""
			var oldestTime time.Time
			for k, v := range f.robots {
				if entry.fetchedAt.Sub(v.fetchedAt) >= robotsCacheTTL {
					delete(f.robots, k)
					continue
				}
				if oldestKey == "" || v.fetchedAt.Before(oldestTime) {
					oldestKey = k
					oldestTime = v.fetchedAt
				}
			}
			if len(f.robots) >= maxRobotsEntries && oldestKey != "" {
				delete(f.robots, oldestKey)
			}
		}
		f.robots[key] = entry
		f.mu.Unlock()
	}
	if entry.data == nil {
		return false, nil
	}
	return entry.data.TestAgent(u.RequestURI(), robotsAgent), nil
}

func (f *Fetcher) fetchRobots(ctx context.Context, origin string) (*robotstxt.RobotsData, error) {
	ctx, cancel := context.WithTimeout(ctx, f.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+"/robots.txt", nil)
	if err != nil {
		return nil, nil
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := f.client.Do(req)
	if err != nil {
		if errors.Is(err, ErrBlockedAddress) {
			return nil, err
		}
		return nil, nil
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxRobotsBytes))
	if err != nil {
		return nil, nil
	}
	rd, err := robotstxt.FromStatusAndBytes(resp.StatusCode, body)
	if err != nil {
		return nil, nil
	}
	return rd, nil
}
