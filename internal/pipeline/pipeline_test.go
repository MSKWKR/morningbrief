package pipeline

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"moku/internal/db"
	"moku/internal/fetch"
	"moku/internal/hn"
	"moku/internal/summarize"
)

type stubFetcher struct {
	docs     map[string][]byte
	articles map[string]string
}

func (f *stubFetcher) Doc(_ context.Context, u string, _ fetch.DocKind) ([]byte, error) {
	if b, ok := f.docs[u]; ok {
		return b, nil
	}
	return nil, fmt.Errorf("404 %s", u)
}

func (f *stubFetcher) Text(_ context.Context, u string) (string, error) {
	if s, ok := f.articles[u]; ok {
		return s, nil
	}
	return "", fetch.ErrDisallowedByRobots
}

type stubHN struct {
	ids   []int
	items map[int]hn.Item
}

func (s stubHN) TopStoryIDs(_ context.Context) ([]int, error) { return s.ids, nil }
func (s stubHN) Item(_ context.Context, id int) (hn.Item, error) {
	if it, ok := s.items[id]; ok {
		return it, nil
	}
	return hn.Item{}, fmt.Errorf("not found %d", id)
}

type stubSummarizer struct {
	calls  []string
	bodies []string
}

func (s *stubSummarizer) SummarizeForLang(_ context.Context, title, body, lang string) (summarize.LocalizedResult, error) {
	s.calls = append(s.calls, lang+":"+title)
	s.bodies = append(s.bodies, body)
	if lang == "zh-TW" {
		return summarize.LocalizedResult{Title: "翻譯：" + title, Summary: "繁體中文摘要。"}, nil
	}
	return summarize.LocalizedResult{Title: title, Summary: "English summary."}, nil
}

func TestPipelineOnlyFetchesSubscribedTopicsAndRespectsLimit(t *testing.T) {
	ctx := context.Background()
	store, err := db.Open(filepath.Join(t.TempDir(), "moku.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	// Alice subscribes to taiwan in EN; Bob subscribes to taiwan in zh-TW.
	// Neither subscribes to sports, so sports must NOT be fetched or summarized.
	_, _ = store.EnsureUser(ctx, "u1", "a@example.com", "Alice")
	_, _ = store.UpdateSettings(ctx, "u1", db.SettingsUpdate{
		DisplayName: "Alice", Lang: "en", TextSize: 1, Theme: "auto", BriefLength: "standard",
		WeatherEnabled: false, PushEnabled: false, PushTime: "07:00", Topics: []string{"taiwan"},
	})
	_, _ = store.EnsureUser(ctx, "u2", "b@example.com", "Bob")
	_, _ = store.UpdateSettings(ctx, "u2", db.SettingsUpdate{
		DisplayName: "Bob", Lang: "zh-TW", TextSize: 1, Theme: "auto", BriefLength: "standard",
		WeatherEnabled: false, PushEnabled: false, PushTime: "07:00", Topics: []string{"taiwan"},
	})

	now := time.Date(2026, 12, 25, 6, 0, 0, 0, time.FixedZone("CST", 8*3600))
	pub := now.Add(-2 * time.Hour).Format(time.RFC3339)
	ttRDF := fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"
         xmlns:dc="http://purl.org/dc/elements/1.1/"
         xmlns="http://purl.org/rss/1.0/">
  <item>
    <title>Taiwan Semiconductor Expansion</title>
    <link>https://www.taipeitimes.com/News/front/archives/2026/12/25/1001</link>
    <description>TSMC announced a new packaging facility in southern Taiwan.</description>
    <dc:date>%s</dc:date>
  </item>
  <item>
    <title>Baseball Championship</title>
    <link>https://www.taipeitimes.com/News/sport/archives/2026/12/25/1002</link>
    <description>Sports story that should not appear in taiwan topic.</description>
    <dc:date>%s</dc:date>
  </item>
</rdf:RDF>`, pub, pub)

	sum := &stubSummarizer{}
	r := &Runner{
		Store: store,
		Fetcher: &stubFetcher{
			docs: map[string][]byte{
				"https://www.taipeitimes.com/xml/index.rss": []byte(ttRDF),
			},
		},
		HN:              stubHN{},
		Summarizer:      sum,
		HaikuDailyLimit: 10,
		Pause:           time.Millisecond,
		Logf:            func(string, ...any) {},
	}

	res, err := r.RunDaily(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if res.ArticlesSaved != 1 || res.Summaries != 2 {
		t.Fatalf("unexpected run result: %+v (calls=%v)", res, sum.calls)
	}

	// Re-running on the same day must use the shared cache (0 new Haiku calls).
	prevCalls := len(sum.calls)
	res2, err := r.RunDaily(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(sum.calls) != prevCalls || res2.Summaries != 0 {
		t.Fatalf("expected cached summaries on re-run, got calls=%d new=%d", len(sum.calls), res2.Summaries)
	}
}

func TestFetchHNSanitizesTitles(t *testing.T) {
	now := time.Date(2026, 12, 25, 6, 0, 0, 0, time.UTC)
	r := &Runner{
		HN: stubHN{
			ids: []int{1},
			items: map[int]hn.Item{
				1: {
					ID:    1,
					Type:  "story",
					Title: "Show HN:\u200b <script>alert(1)</script>\nNew\tTool",
					URL:   "https://example.com/tool",
					Score: 100,
					Time:  now.Add(-time.Hour).Unix(),
				},
			},
		},
	}
	arts := r.fetchHN(context.Background(), now, func(string, ...any) {})
	if len(arts) != 1 {
		t.Fatalf("got %d articles, want 1", len(arts))
	}
	if got := arts[0].Title; got != "Show HN: scriptalert(1)/script New Tool" {
		t.Fatalf("unsanitized HN title: %q", got)
	}
}

func TestBusinessHeadlineReplacesUntranslatedFallback(t *testing.T) {
	ctx := context.Background()
	store, err := db.Open(filepath.Join(t.TempDir(), "moku.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	user, err := store.EnsureUser(ctx, "reader", "reader@example.com", "Reader")
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.UpdateSettings(ctx, user.UID, db.SettingsUpdate{
		Lang: "zh-TW", TextSize: 1, Theme: "auto", BriefLength: "standard",
		PushTime: "07:00", Topics: []string{"business"},
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 25, 6, 0, 0, 0, time.FixedZone("CST", 8*3600))
	article := db.Article{
		BriefDate: "2026-12-25", TopicID: "business", SourceName: "BBC Business",
		Title: "Central bank leaves rates unchanged", URL: "https://www.bbc.com/news/business/1001",
		Excerpt: "The central bank left interest rates unchanged.", PublishedAt: now.Add(-time.Hour),
	}
	id, err := store.UpsertArticle(ctx, article)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveSummary(ctx, id, "zh-TW", article.Title, article.Excerpt, "excerpt"); err != nil {
		t.Fatal(err)
	}
	feed := fmt.Sprintf(`<rss version="2.0"><channel><item><title>%s</title>
<link>%s</link><pubDate>%s</pubDate></item></channel></rss>`,
		article.Title, article.URL, article.PublishedAt.Format(time.RFC1123Z))
	sum := &stubSummarizer{}
	runner := &Runner{
		Store: store,
		Fetcher: &stubFetcher{docs: map[string][]byte{
			"https://feeds.bbci.co.uk/news/business/rss.xml": []byte(feed),
		}},
		Summarizer: sum, Pause: time.Millisecond, HaikuDailyLimit: 1,
		Logf: func(string, ...any) {},
	}
	result, err := runner.RunDaily(ctx, now)
	if err != nil || result.Summaries != 1 || len(sum.bodies) != 1 || sum.bodies[0] != "" {
		t.Fatalf("expected one translation of the headline, got %+v, calls=%v, err=%v", result, sum.calls, err)
	}
	got, err := store.GetLocalizedArticle(ctx, id, "zh-TW")
	if err != nil || got.Title == article.Title || got.Summary != "繁體中文摘要。" {
		t.Fatalf("expected the new translation, got %+v, err=%v", got, err)
	}
}
