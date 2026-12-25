package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"moku/internal/auth"
	"moku/internal/db"
	"moku/internal/push"
	"moku/internal/weather"
)

type fakeVerifier struct {
	tokens map[string]auth.Identity
	errs   map[string]error
}

func (f fakeVerifier) Verify(_ context.Context, raw string) (auth.Identity, error) {
	if err, ok := f.errs[raw]; ok {
		return auth.Identity{}, err
	}
	if id, ok := f.tokens[raw]; ok {
		return id, nil
	}
	return auth.Identity{}, auth.ErrUnauthenticated
}

func TestServerMultiUserIsolationAndAuth(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "moku.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	keys, err := push.GenerateKeys("mailto:test@example.com")
	if err != nil {
		t.Fatal(err)
	}

	srv := New(Config{
		Store: store,
		Verifier: fakeVerifier{
			tokens: map[string]auth.Identity{
				"tok-alice": {UID: "uid-a", Email: "alice@example.com", EmailVerified: true, Name: "Alice"},
				"tok-bob":   {UID: "uid-b", Email: "bob@example.com", EmailVerified: true, Name: "Bob"},
			},
			errs: map[string]error{
				"tok-unverified": auth.ErrEmailUnverified,
			},
		},
		Push: push.NewSender(keys),
		FirebaseClient: FirebaseClientConfig{
			ProjectID: "moku-test",
		},
		Logf: func(string, ...any) {},
	})

	// 1. Public /health and /api/config work without auth.
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/health = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/config", nil))
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte("vapidPublicKey")) {
		t.Fatalf("/api/config = %d body=%s", rec.Code, rec.Body.String())
	}

	// 2. Unverified email returns 403 email_not_verified.
	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.Header.Set("Authorization", "Bearer tok-unverified")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unverified = %d, want 403", rec.Code)
	}

	// 3. Alice updates settings (Taipei Daan, EN, cyber topic).
	body := `{"display_name":"Alice","lang":"en","text_size":2,"theme":"dark","brief_length":"compact","weather_enabled":true,"weather_places":[{"city":"台北市","district":"大安區"}],"push_enabled":true,"push_time":"07:15","topics":["cyber"]}`
	req = httptest.NewRequest(http.MethodPut, "/api/me/settings", bytes.NewBufferString(body))
	req.Header.Set("Authorization", "Bearer tok-alice")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("update settings = %d: %s", rec.Code, rec.Body.String())
	}

	// Seed weather + article for 2026-12-25.
	ctx := context.Background()
	_ = store.SaveWeatherDay(ctx, weather.DaySummary{
		Date: "2026-12-25", Place: "臺北市大安區", TempMin: 16, TempMax: 21, FeelsMin: 15, FeelsMax: 20, RainChance: 40, Conditions: []string{"多雲"},
	})
	artID, _ := store.UpsertArticle(ctx, db.Article{
		BriefDate: "2026-12-25", TopicID: "cyber", SourceName: "CISA KEV",
		Title: "CVE-2026-1234", URL: "https://nvd.nist.gov/vuln/detail/CVE-2026-1234",
		Excerpt: "Actively exploited.", PublishedAt: time.Now(),
	})
	_ = store.SaveSummary(ctx, artID, "en", "CVE-2026-1234", "Critical vulnerability actively exploited.", "ok")

	// Alice fetches brief and bookmarks article.
	req = httptest.NewRequest(http.MethodGet, "/api/brief?date=2026-12-25", nil)
	req.Header.Set("Authorization", "Bearer tok-alice")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("alice brief = %d: %s", rec.Code, rec.Body.String())
	}
	var brief briefResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &brief); err != nil {
		t.Fatal(err)
	}
	if len(brief.Weather) != 1 || brief.Weather[0].District != "大安區" || len(brief.Sections) != 1 || len(brief.Sections[0].Items) != 1 {
		t.Fatalf("unexpected alice brief: %+v", brief)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/bookmarks/1", nil)
	req.Header.Set("Authorization", "Bearer tok-alice")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("bookmark = %d", rec.Code)
	}

	// Bob's bookmarks must be empty (complete isolation).
	req = httptest.NewRequest(http.MethodGet, "/api/bookmarks", nil)
	req.Header.Set("Authorization", "Bearer tok-bob")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"bookmarks":[]`)) {
		t.Fatalf("bob bookmarks = %d: %s", rec.Code, rec.Body.String())
	}

	// Push subscribe accepts standard browser PushSubscription.toJSON() (with expirationTime: null)
	// and automatically turns push_enabled on for the user.
	subPayload := `{"endpoint":"https://web.push.apple.com/Q123","expirationTime":null,"keys":{"p256dh":"BOrTestKey","auth":"AuthSecret"}}`
	req = httptest.NewRequest(http.MethodPost, "/api/push/subscribe", bytes.NewBufferString(subPayload))
	req.Header.Set("Authorization", "Bearer tok-bob")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("push subscribe = %d: %s", rec.Code, rec.Body.String())
	}
	bobAfterSub, err := store.GetUser(ctx, "uid-b")
	if err != nil {
		t.Fatal(err)
	}
	if !bobAfterSub.PushEnabled || bobAfterSub.PushDevices != 1 {
		t.Fatalf("after subscribe: push_enabled=%v push_devices=%d, want true/1", bobAfterSub.PushEnabled, bobAfterSub.PushDevices)
	}

	// Unsubscribing the last device automatically turns push_enabled back off.
	unsubPayload := `{"endpoint":"https://web.push.apple.com/Q123"}`
	req = httptest.NewRequest(http.MethodDelete, "/api/push/subscribe", bytes.NewBufferString(unsubPayload))
	req.Header.Set("Authorization", "Bearer tok-bob")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("push unsubscribe = %d: %s", rec.Code, rec.Body.String())
	}
	bobAfterUnsub, err := store.GetUser(ctx, "uid-b")
	if err != nil {
		t.Fatal(err)
	}
	if bobAfterUnsub.PushEnabled || bobAfterUnsub.PushDevices != 0 {
		t.Fatalf("after unsubscribe: push_enabled=%v push_devices=%d, want false/0", bobAfterUnsub.PushEnabled, bobAfterUnsub.PushDevices)
	}
}
