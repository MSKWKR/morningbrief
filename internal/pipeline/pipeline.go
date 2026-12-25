// Package pipeline runs moku's 06:00 AM daily batch:
//  1. Fetches CWA weather forecasts for every distinct district enabled by users.
//  2. Fetches vetted English RSS/Atom/RDF feeds, CISA KEV, and Hacker News ONLY
//     for topics that have at least one active subscriber.
//  3. Summarizes (and translates for zh-TW) articles via Claude Haiku ONLY for
//     languages actively used by subscribers of each topic, cached centrally
//     per (article, language) and bounded by MOKU_HAIKU_DAILY_LIMIT.
package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"sort"
	"strings"
	"time"

	"moku/internal/catalog"
	"moku/internal/cwa"
	"moku/internal/db"
	"moku/internal/digest"
	"moku/internal/hn"
	"moku/internal/sanitize"
	"moku/internal/summarize"
	"moku/internal/weather"
)

const (
	maxArticlesPerTopic = 8
	feedWindow          = 24 * time.Hour
	feedPause           = time.Second
	hnTopLimit          = 60
	hnTakeLimit         = 5
)

// ArticleFetcher abstracts fetch.Fetcher for testability.
type ArticleFetcher interface {
	digest.DocFetcher
	Text(ctx context.Context, rawURL string) (string, error)
}

// HNLister abstracts hn.Client for testability.
type HNLister interface {
	TopStoryIDs(ctx context.Context) ([]int, error)
	Item(ctx context.Context, id int) (hn.Item, error)
}

// Summarizer abstracts summarize.Client for testability.
type Summarizer interface {
	SummarizeForLang(ctx context.Context, title, text, lang string) (summarize.LocalizedResult, error)
}

// CWAClient abstracts cwa.Client for testability.
type CWAClient interface {
	TownshipForecast(ctx context.Context, datasetID, district string) (*cwa.Location, []byte, error)
}

// Runner executes the daily weather + news pipeline.
type Runner struct {
	Store           *db.Store
	CWA             CWAClient // optional: nil skips weather fetch
	Fetcher         ArticleFetcher
	HN              HNLister
	Summarizer      Summarizer // optional: nil skips Haiku (keeps RSS excerpts)
	HaikuDailyLimit int
	RetentionDays   int
	Pause           time.Duration
	Logf            func(string, ...any)
}

// RunResult summarizes what a daily run accomplished.
type RunResult struct {
	Date           string
	WeatherFetched int
	ArticlesSaved  int
	Summaries      int
	HaikuLimitHit  bool
	Errors         []string
}

// RunDaily runs the full morning batch for `now` (in Asia/Taipei).
func (r *Runner) RunDaily(ctx context.Context, now time.Time) (RunResult, error) {
	logf := r.Logf
	if logf == nil {
		logf = log.Printf
	}
	tz, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		tz = time.FixedZone("CST", 8*3600)
	}
	today := now.In(tz)
	dateStr := today.Format("2006-01-02")
	res := RunResult{Date: dateStr}
	started := time.Now()
	_ = r.Store.RecordBriefRun(ctx, dateStr, "running", "", started, false)

	// 1. Weather for all active districts across users.
	if r.CWA != nil {
		places, err := r.Store.ActiveWeatherPlaces(ctx)
		if err != nil {
			res.Errors = append(res.Errors, "weather places: "+err.Error())
		} else {
			for _, p := range places {
				if ctx.Err() != nil {
					break
				}
				dsID, err := cwa.DatasetForCity(p.City)
				if err != nil {
					logf("pipeline: weather %s: %v", p.Key(), err)
					continue
				}
				wctx, cancel := context.WithTimeout(ctx, 30*time.Second)
				loc, _, err := r.CWA.TownshipForecast(wctx, dsID, p.District)
				cancel()
				if err != nil {
					logf("pipeline: weather %s: %v", p.Key(), err)
					res.Errors = append(res.Errors, "weather "+p.Key()+": "+err.Error())
					continue
				}
				sum := weather.Summarize(loc, today, p.Key())
				if len(sum.Periods) == 0 {
					logf("pipeline: weather %s: no periods for %s", p.Key(), dateStr)
					continue
				}
				if err := r.Store.SaveWeatherDay(ctx, sum); err != nil {
					logf("pipeline: save weather %s: %v", p.Key(), err)
					continue
				}
				res.WeatherFetched++
			}
		}
	}

	// 2. Fetch news only for topics with >= 1 active subscriber.
	topicLangs, err := r.Store.ActiveTopicLanguages(ctx)
	if err != nil {
		_ = r.Store.RecordBriefRun(ctx, dateStr, "error", err.Error(), started, true)
		return res, err
	}

	pause := r.Pause
	if pause == 0 {
		pause = feedPause
	}

	limit := r.HaikuDailyLimit
	if limit <= 0 {
		limit = 200
	}

	haikuFatal := false
	for _, topic := range catalog.Topics() {
		langs := topicLangs[topic.ID]
		if len(langs) == 0 || ctx.Err() != nil {
			continue
		}
		logf("pipeline: fetching topic %s (langs=%v)", topic.ID, langs)

		rawArticles := r.fetchTopic(ctx, topic, today, pause, logf)
		if len(rawArticles) > maxArticlesPerTopic {
			rawArticles = rawArticles[:maxArticlesPerTopic]
		}

		for _, a := range rawArticles {
			if ctx.Err() != nil {
				break
			}
			a.BriefDate = dateStr
			a.TopicID = topic.ID
			id, err := r.Store.UpsertArticle(ctx, a)
			if err != nil {
				logf("pipeline: upsert article: %v", err)
				continue
			}
			res.ArticlesSaved++

			if r.Summarizer == nil || haikuFatal {
				continue
			}

			// Determine which subscriber languages still need a cached summary.
			var missingLangs []string
			for _, lang := range langs {
				has, err := r.Store.HasSummary(ctx, id, lang)
				if err == nil && !has {
					missingLangs = append(missingLangs, lang)
				}
			}
			if len(missingLangs) == 0 {
				continue
			}

			// Fetch full article text once (plain HTTP, robots.txt & SSRF safe),
			// falling back cleanly to the RSS/KEV excerpt if blocked or thin.
			bodyText := r.resolveArticleText(ctx, a, logf)
			if strings.TrimSpace(bodyText) == "" {
				continue
			}

			for _, lang := range missingLangs {
				if ctx.Err() != nil || haikuFatal {
					break
				}
				used, err := r.Store.GetHaikuCalls(ctx, dateStr)
				if err != nil {
					logf("pipeline: haiku counter: %v", err)
					break
				}
				if used >= limit {
					if !res.HaikuLimitHit {
						logf("pipeline: reached MOKU_HAIKU_DAILY_LIMIT (%d); keeping RSS excerpts for remaining items", limit)
						res.HaikuLimitHit = true
					}
					break
				}

				if _, err := r.Store.IncrementHaikuCalls(ctx, dateStr); err != nil {
					logf("pipeline: increment haiku counter: %v", err)
				}
				sctx, cancel := context.WithTimeout(ctx, 60*time.Second)
				out, err := r.Summarizer.SummarizeForLang(sctx, a.Title, bodyText, lang)
				cancel()
				if err != nil {
					logf("pipeline: haiku (%s, %s): %v", topic.ID, lang, err)
					if summarize.IsFatal(err) {
						haikuFatal = true
						res.Errors = append(res.Errors, "haiku fatal: "+err.Error())
						break
					}
					// If full article body wasn't readable and we haven't tried excerpt, save fallback status.
					if errors.Is(err, summarize.ErrNotEnoughContent) && a.Excerpt != "" {
						_ = r.Store.SaveSummary(ctx, id, lang, a.Title, a.Excerpt, "excerpt")
					}
					continue
				}
				if err := r.Store.SaveSummary(ctx, id, lang, out.Title, out.Summary, "ok"); err != nil {
					logf("pipeline: save summary: %v", err)
					continue
				}
				res.Summaries++
			}
		}
	}

	status := "ok"
	notes := fmt.Sprintf("weather=%d articles=%d summaries=%d", res.WeatherFetched, res.ArticlesSaved, res.Summaries)
	if len(res.Errors) > 0 {
		status = "partial"
		notes += "; errors=" + strings.Join(res.Errors, " | ")
	}
	_ = r.Store.RecordBriefRun(ctx, dateStr, status, notes, started, true)
	logf("pipeline: finished %s (%s)", dateStr, notes)
	return res, nil
}

// Prune deletes weather_days and articles older than RetentionDays (default 30).
// User bookmarks are stored as snapshots and are never pruned.
func (r *Runner) Prune(ctx context.Context, now time.Time) (int64, error) {
	days := r.RetentionDays
	if days <= 0 {
		days = 30
	}
	tz, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		tz = time.FixedZone("CST", 8*3600)
	}
	cutoff := now.In(tz).AddDate(0, 0, -days).Format("2006-01-02")
	return r.Store.PruneOlderThan(ctx, cutoff)
}

func (r *Runner) fetchTopic(ctx context.Context, topic catalog.Topic, now time.Time, pause time.Duration, logf func(string, ...any)) []db.Article {
	var out []db.Article
	seen := map[string]bool{}
	add := func(a db.Article) {
		if a.URL == "" || a.Title == "" || seen[a.URL] {
			return
		}
		seen[a.URL] = true
		out = append(out, a)
	}

	// CISA KEV first for Cybersecurity
	if topic.IncludeKEV && r.Fetcher != nil {
		kev, err := digest.KEV(ctx, r.Fetcher, now)
		if err != nil {
			logf("pipeline: KEV: %v", err)
		} else {
			for _, e := range kev.Entries {
				meta, _ := json.Marshal(map[string]any{"cve": e.CVE, "ransomware": e.Ransomware})
				title := fmt.Sprintf("%s: %s %s — %s", e.CVE, e.Vendor, e.Product, e.Name)
				add(db.Article{
					SourceName:  "CISA KEV",
					Title:       title,
					URL:         e.URL,
					Excerpt:     e.Description,
					PublishedAt: now,
					MetaJSON:    string(meta),
				})
			}
		}
	}

	// Hacker News top 24h stories for Tech & AI
	if topic.IncludeHN && r.HN != nil {
		for _, a := range r.fetchHN(ctx, now, logf) {
			add(a)
		}
	}

	// Vetted RSS / Atom / RDF feeds
	if len(topic.Feeds) > 0 && r.Fetcher != nil {
		heads, err := digest.Headlines(ctx, r.Fetcher, topic.Feeds, digest.Options{
			Now:    now,
			MaxAge: feedWindow,
			Pause:  pause,
			Logf:   logf,
		})
		if err != nil {
			logf("pipeline: %s feeds: %v", topic.ID, err)
		} else {
			for _, h := range heads {
				add(db.Article{
					SourceName:  h.Source,
					Title:       h.Title,
					URL:         h.URL,
					Excerpt:     h.Summary,
					PublishedAt: h.Published,
				})
			}
		}
	}

	return out
}

var oldYearRe = regexp.MustCompile(`\((19\d\d|20[01]\d|202[0-4])\)|\b(19\d\d|20[01]\d|202[0-4])/\d{2}/`)

func (r *Runner) fetchHN(ctx context.Context, now time.Time, logf func(string, ...any)) []db.Article {
	ids, err := r.HN.TopStoryIDs(ctx)
	if err != nil {
		logf("pipeline: hn top ids: %v", err)
		return nil
	}
	if len(ids) > hnTopLimit {
		ids = ids[:hnTopLimit]
	}
	cutoff := now.Add(-feedWindow).Unix()
	var items []hn.Item
	for _, id := range ids {
		if ctx.Err() != nil {
			break
		}
		it, err := r.HN.Item(ctx, id)
		if err != nil || !hn.Qualifies(it) || it.URL == "" || it.Time < cutoff {
			continue
		}
		if oldYearRe.MatchString(it.Title) || oldYearRe.MatchString(it.URL) {
			continue
		}
		items = append(items, it)
	}
	sort.SliceStable(items, func(a, b int) bool { return items[a].Score > items[b].Score })
	if len(items) > hnTakeLimit {
		items = items[:hnTakeLimit]
	}
	var out []db.Article
	for _, it := range items {
		title := sanitize.OneLine(it.Title, 200)
		if title == "" {
			continue
		}
		out = append(out, db.Article{
			SourceName:  "Hacker News",
			Title:       title,
			URL:         it.URL,
			PublishedAt: time.Unix(it.Time, 0).UTC(),
		})
	}
	return out
}

func (r *Runner) resolveArticleText(ctx context.Context, a db.Article, logf func(string, ...any)) string {
	// CISA KEV already has a clean structured description; no need to fetch NVD HTML.
	if a.SourceName == "CISA KEV" && a.Excerpt != "" {
		return a.Title + "\n\n" + a.Excerpt
	}
	if r.Fetcher != nil {
		fctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		text, err := r.Fetcher.Text(fctx, a.URL)
		cancel()
		if err == nil && len([]rune(strings.TrimSpace(text))) >= 180 {
			return text
		}
		if err != nil {
			logf("pipeline: article fetch fallback (%s): %v", a.SourceName, err)
		}
	}
	return a.Excerpt
}
