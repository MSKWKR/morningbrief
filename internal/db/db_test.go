package db

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"moku/internal/weather"
)

func openTestDB(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "moku.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestMultiUserIsolationAndBookmarksSurvivePrune(t *testing.T) {
	ctx := context.Background()
	s := openTestDB(t)

	alice, err := s.EnsureUser(ctx, "uid-alice", "alice@example.com", "Alice")
	if err != nil {
		t.Fatal(err)
	}
	bob, err := s.EnsureUser(ctx, "uid-bob", "bob@example.com", "Bob")
	if err != nil {
		t.Fatal(err)
	}
	if alice.Lang != "zh-TW" || len(alice.Topics) != 3 {
		t.Fatalf("unexpected defaults: %+v", alice)
	}

	// Update Alice's settings; Bob must remain untouched.
	_, err = s.UpdateSettings(ctx, alice.UID, SettingsUpdate{
		DisplayName:    "Alice",
		Lang:           "en",
		TextSize:       2,
		Theme:          "dark",
		BriefLength:    "compact",
		WeatherEnabled: true,
		WeatherPlaces:  []Place{{City: "臺北市", District: "大安區"}},
		PushEnabled:    true,
		PushTime:       "06:45",
		Topics:         []string{"cyber", "tech"},
	})
	if err != nil {
		t.Fatal(err)
	}

	alice2, _ := s.GetUser(ctx, alice.UID)
	bob2, _ := s.GetUser(ctx, bob.UID)
	if alice2.Lang != "en" || len(alice2.Topics) != 2 || alice2.Topics[0] != "cyber" {
		t.Fatalf("alice update failed: %+v", alice2)
	}
	if bob2.Lang != "zh-TW" || bob2.WeatherPlaces[0].District != "內湖區" {
		t.Fatalf("bob interfered with: %+v", bob2)
	}

	// Active topic languages should map cyber->[en], tech->[en, zh-TW], taiwan->[zh-TW], world->[zh-TW].
	tl, err := s.ActiveTopicLanguages(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(tl["cyber"]) != 1 || tl["cyber"][0] != "en" {
		t.Fatalf("cyber langs = %v, want [en]", tl["cyber"])
	}
	if len(tl["tech"]) != 2 {
		t.Fatalf("tech langs = %v, want [en zh-TW]", tl["tech"])
	}

	// Insert article + localized summaries
	artID, err := s.UpsertArticle(ctx, Article{
		BriefDate:   "2026-10-01",
		TopicID:     "tech",
		SourceName:  "Hacker News",
		Title:       "Go 1.27 Released",
		URL:         "https://go.dev/blog/1.27",
		Excerpt:     "Short excerpt",
		PublishedAt: time.Date(2026, 10, 1, 5, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveSummary(ctx, artID, "en", "Go 1.27 Released", "English summary.", "ok"); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveSummary(ctx, artID, "zh-TW", "Go 1.27 正式發布", "繁體中文摘要。", "ok"); err != nil {
		t.Fatal(err)
	}

	// Alice marks read & saves bookmark; Bob sees unread & unsaved.
	if err := s.SetArticleRead(ctx, alice.UID, artID, true); err != nil {
		t.Fatal(err)
	}
	locAlice, err := s.GetLocalizedArticle(ctx, artID, "en")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveBookmark(ctx, alice.UID, locAlice); err != nil {
		t.Fatal(err)
	}

	aliceList, err := s.ListBriefArticles(ctx, alice.UID, "2026-10-01", "tech", "en", 5)
	if err != nil || len(aliceList) != 1 || !aliceList[0].IsRead || !aliceList[0].IsBookmarked || aliceList[0].Summary != "English summary." {
		t.Fatalf("alice list = %+v, err=%v", aliceList, err)
	}
	bobList, err := s.ListBriefArticles(ctx, bob.UID, "2026-10-01", "tech", "zh-TW", 5)
	if err != nil || len(bobList) != 1 || bobList[0].IsRead || bobList[0].IsBookmarked || bobList[0].Title != "Go 1.27 正式發布" {
		t.Fatalf("bob list = %+v, err=%v", bobList, err)
	}

	// Prune old articles; Alice's bookmark snapshot MUST survive!
	if err := s.SaveWeatherDay(ctx, weather.DaySummary{Date: "2026-10-01", Place: "臺北市內湖區"}); err != nil {
		t.Fatal(err)
	}
	pruned, err := s.PruneOlderThan(ctx, "2026-11-01")
	if err != nil || pruned < 2 {
		t.Fatalf("pruned = %d, err = %v", pruned, err)
	}
	bms, err := s.ListBookmarks(ctx, alice.UID)
	if err != nil || len(bms) != 1 || bms[0].Title != "Go 1.27 Released" {
		t.Fatalf("bookmarks after prune = %+v, err=%v", bms, err)
	}

	// Haiku usage counter
	if n, err := s.IncrementHaikuCalls(ctx, "2026-12-25"); err != nil || n != 1 {
		t.Fatalf("haiku count = %d, %v", n, err)
	}
	if n, err := s.IncrementHaikuCalls(ctx, "2026-12-25"); err != nil || n != 2 {
		t.Fatalf("haiku count = %d, %v", n, err)
	}

	// Atomic online backup
	backupPath := filepath.Join(t.TempDir(), "backup.db")
	if err := s.BackupTo(ctx, backupPath); err != nil {
		t.Fatalf("backup failed: %v", err)
	}
	info, err := os.Stat(backupPath)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("backup is accessible to other users: %v", info.Mode())
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := s.BackupTo(canceled, backupPath); !errors.Is(err, context.Canceled) {
		t.Fatalf("backup with canceled context: %v", err)
	}
	bStore, err := Open(backupPath)
	if err != nil {
		t.Fatalf("open backup: %v", err)
	}
	defer bStore.Close()
	if _, err := bStore.GetUser(ctx, alice.UID); err != nil {
		t.Fatalf("backup missing alice: %v", err)
	}
}
