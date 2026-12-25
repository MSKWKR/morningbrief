// Package scheduler runs moku's Asia/Taipei timed tasks inside the server:
//   - 03:00 daily: prune articles and weather history older than 30 days
//   - 06:00 daily: run the weather + news + Haiku batch pipeline
//   - every minute: deliver per-user Web Push notifications matching push_time
package scheduler

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync/atomic"
	"time"

	"moku/internal/advice"
	"moku/internal/catalog"
	"moku/internal/db"
	"moku/internal/pipeline"
	"moku/internal/push"
	"moku/internal/weather"
)

// Scheduler coordinates daily batch fetches, retention pruning, and per-user push notifications.
type Scheduler struct {
	Store    *db.Store
	Pipeline *pipeline.Runner
	Push     *push.Sender
	FetchAt  string // "HH:MM" Asia/Taipei, default "06:00"
	PruneAt  string // "HH:MM" Asia/Taipei, default "03:00"
	Logf     func(string, ...any)

	lastFetchDate string
	lastPruneDate string
	pushInFlight  atomic.Bool
}

// Run blocks until ctx is cancelled, ticking on every Asia/Taipei minute.
func (s *Scheduler) Run(ctx context.Context) {
	logf := s.Logf
	if logf == nil {
		logf = log.Printf
	}
	tz, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		tz = time.FixedZone("CST", 8*3600)
	}
	if s.FetchAt == "" {
		s.FetchAt = "06:00"
	}
	if s.PruneAt == "" {
		s.PruneAt = "03:00"
	}

	logf("scheduler: started (Asia/Taipei, fetch=%s, prune=%s)", s.FetchAt, s.PruneAt)
	s.tick(ctx, time.Now().In(tz), logf)

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case t := <-ticker.C:
			s.tick(ctx, t.In(tz), logf)
		}
	}
}

func (s *Scheduler) tick(ctx context.Context, now time.Time, logf func(string, ...any)) {
	today := now.Format("2006-01-02")
	hhmm := now.Format("15:04")

	if hhmm == s.PruneAt && s.lastPruneDate != today {
		s.lastPruneDate = today
		go func() {
			pctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			defer cancel()
			if n, err := s.Pipeline.Prune(pctx, now); err != nil {
				logf("scheduler: prune error: %v", err)
			} else {
				logf("scheduler: pruned %d old record(s)", n)
			}
		}()
	}

	if hhmm == s.FetchAt && s.lastFetchDate != today {
		s.lastFetchDate = today
		go func() {
			fctx, cancel := context.WithTimeout(ctx, 25*time.Minute)
			defer cancel()
			if _, err := s.Pipeline.RunDaily(fctx, now); err != nil {
				logf("scheduler: daily pipeline error: %v", err)
			}
		}()
	}

	if s.Push != nil && s.pushInFlight.CompareAndSwap(false, true) {
		go func() {
			defer s.pushInFlight.Store(false)
			pctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			defer cancel()
			s.sendDueNotifications(pctx, today, hhmm, logf)
		}()
	}
}

func (s *Scheduler) sendDueNotifications(ctx context.Context, today, hhmm string, logf func(string, ...any)) {
	users, err := s.Store.ListDuePushUsers(ctx, hhmm, today)
	if err != nil {
		logf("scheduler: list due push users: %v", err)
		return
	}
	for _, u := range users {
		if ctx.Err() != nil {
			return
		}
		payload := s.buildNotificationPayload(ctx, u, today)
		subs, err := s.Store.ListPushSubscriptions(ctx, u.UID)
		if err != nil {
			continue
		}
		for _, sub := range subs {
			if ctx.Err() != nil {
				return
			}
			if sub.LastSentDate == today {
				continue
			}
			sctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			err := s.Push.Send(sctx, push.Subscription{
				Endpoint: sub.Endpoint,
				P256dh:   sub.P256dh,
				Auth:     sub.Auth,
			}, payload)
			cancel()
			if errors.Is(err, push.ErrSubscriptionGone) {
				_ = s.Store.DeletePushSubscriptionByEndpoint(ctx, sub.Endpoint)
				logf("scheduler: removed expired push subscription for %s", u.UID)
				continue
			}
			if err != nil {
				logf("scheduler: push to %s failed: %v", u.UID, err)
				continue
			}
			_ = s.Store.MarkPushSent(ctx, sub.ID, today)
		}
	}
}

func (s *Scheduler) buildNotificationPayload(ctx context.Context, u db.User, today string) push.Payload {
	// Count stories ready for this user today.
	perTopic := catalog.MaxItemsForLength(u.BriefLength)
	totalStories := 0
	for _, tid := range u.Topics {
		items, err := s.Store.ListBriefArticles(ctx, u.UID, today, tid, u.Lang, perTopic)
		if err == nil {
			totalStories += len(items)
		}
	}

	weatherSnippet := ""
	if u.WeatherEnabled && len(u.WeatherPlaces) > 0 {
		p := u.WeatherPlaces[0]
		if sum, err := s.Store.GetWeatherDay(ctx, p.Key(), today); err == nil {
			hist, _ := s.Store.GetWeatherHistory(ctx, p.Key(), today, 7)
			adv := advice.BuildLocalized(sum, hist, u.Lang)
			_ = adv
			cond := ""
			if len(sum.Conditions) > 0 {
				cond = " " + sum.Conditions[0]
			}
			weatherSnippet = fmt.Sprintf("%s %s°C%s", p.District, weather.TempRange(sum.TempMin, sum.TempMax), cond)
		}
	}

	if u.Lang == "en" {
		body := fmt.Sprintf("%d stories ready for your morning read.", totalStories)
		if weatherSnippet != "" {
			body = fmt.Sprintf("%s — %d stories ready.", weatherSnippet, totalStories)
		}
		return push.Payload{
			Title: "moku — Morning Brief",
			Body:  body,
			URL:   "/",
			Tag:   "moku-" + today,
		}
	}

	body := fmt.Sprintf("今日 %d 則早報已為您整理完成。", totalStories)
	if weatherSnippet != "" {
		body = fmt.Sprintf("%s｜%d 則早報已就緒", weatherSnippet, totalStories)
	}
	return push.Payload{
		Title: "moku 今日早報",
		Body:  body,
		URL:   "/",
		Tag:   "moku-" + today,
	}
}
