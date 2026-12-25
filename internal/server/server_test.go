package server

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"moku/internal/auth"
	"moku/internal/db"
	"moku/internal/push"
	"moku/internal/weather"
)

func makeValidPushKeys(t *testing.T) (string, string) {
	t.Helper()
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	authSecret := make([]byte, 16)
	_, _ = rand.Read(authSecret)
	return base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes()),
		base64.RawURLEncoding.EncodeToString(authSecret)
}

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
	p256dh, authKey := makeValidPushKeys(t)
	subPayload := fmt.Sprintf(`{"endpoint":"https://web.push.apple.com/Q123","expirationTime":null,"keys":{"p256dh":%q,"auth":%q}}`, p256dh, authKey)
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

	unsubPayload := `{"endpoint":"https://web.push.apple.com/Q123"}`
	newP256dh, newAuthKey := makeValidPushKeys(t)
	updatedPayload := fmt.Sprintf(`{"endpoint":"https://web.push.apple.com/Q123","keys":{"p256dh":%q,"auth":%q}}`, newP256dh, newAuthKey)
	for _, attempt := range []struct {
		method, token, body string
		status              int
	}{
		{http.MethodPost, "tok-alice", updatedPayload, http.StatusConflict},
		{http.MethodDelete, "tok-alice", unsubPayload, http.StatusOK},
		{http.MethodPost, "tok-bob", updatedPayload, http.StatusOK},
	} {
		req = httptest.NewRequest(attempt.method, "/api/push/subscribe", strings.NewReader(attempt.body))
		req.Header.Set("Authorization", "Bearer "+attempt.token)
		rec = httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != attempt.status {
			t.Fatalf("%s with %s = %d, want %d: %s", attempt.method, attempt.token, rec.Code, attempt.status, rec.Body.String())
		}
		subs, err := store.ListPushSubscriptions(ctx, "uid-b")
		if err != nil || len(subs) != 1 {
			t.Fatalf("expected one device for Bob, got %d (err=%v)", len(subs), err)
		}
		wantKey := p256dh
		if attempt.token == "tok-bob" {
			wantKey = newP256dh
		}
		if subs[0].P256dh != wantKey {
			t.Fatal("stored key did not match the owner's latest registration")
		}
	}

	// Unsubscribing the last device automatically turns push_enabled back off.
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

func TestServerSecurityHardening(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "moku.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	keys, err := push.GenerateKeys("")
	if err != nil {
		t.Fatal(err)
	}
	staticFS := fstest.MapFS{
		"index.html":        {Data: []byte("<html>moku</html>")},
		"assets/app-123.js": {Data: []byte("console.log('ok')")},
	}

	srv := New(Config{
		Store: store,
		Verifier: fakeVerifier{
			tokens: map[string]auth.Identity{
				"tok-alice": {UID: "uid-a", Email: "alice@example.com", EmailVerified: true, Name: "Alice"},
			},
		},
		Push:     push.NewSender(keys),
		StaticFS: staticFS,
		Logf:     func(string, ...any) {},
	})

	// 1. Security headers and no-store on authenticated API.
	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.Header.Set("Authorization", "Bearer tok-alice")
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("/api/me = %d", rec.Code)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("missing frame-ancestors in CSP: %q", csp)
	}
	if rec.Header().Get("Permissions-Policy") == "" {
		t.Fatal("missing Permissions-Policy header")
	}
	if rec.Header().Get("Strict-Transport-Security") != "" {
		t.Fatal("sent HSTS for an untrusted forwarded HTTPS header")
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "private, no-store" {
		t.Fatalf("Cache-Control = %q, want private, no-store", cc)
	}
	if vary := rec.Header().Get("Vary"); vary != "Authorization" {
		t.Fatalf("Vary = %q, want Authorization", vary)
	}

	// 2. /assets/ directory listing must return 404, while real asset succeeds.
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("/assets/ = %d, want 404", rec.Code)
	}
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/app-123.js", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/assets/app-123.js = %d, want 200", rec.Code)
	}

	// 3. Origin header with invalid scheme rejected on POST.
	req = httptest.NewRequest(http.MethodPost, "/api/push/test", nil)
	req.Header.Set("Authorization", "Bearer tok-alice")
	req.Header.Set("Origin", "null")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("Origin: null = %d, want 403", rec.Code)
	}

	// 4. Push subscribe rejects SSRF endpoints, malformed keys, and enforces device cap.
	p256dh, authKey := makeValidPushKeys(t)
	badEndpoints := []string{
		"https://127.0.0.1/push",
		"https://evil.example.com/push",
		"https://fcm.googleapis.com:8443/fcm/send/x",
	}
	for _, ep := range badEndpoints {
		body := fmt.Sprintf(`{"endpoint":%q,"keys":{"p256dh":%q,"auth":%q}}`, ep, p256dh, authKey)
		req = httptest.NewRequest(http.MethodPost, "/api/push/subscribe", bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer tok-alice")
		rec = httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("endpoint %q = %d, want 400", ep, rec.Code)
		}
	}

	// Malformed keys rejected.
	req = httptest.NewRequest(http.MethodPost, "/api/push/subscribe",
		bytes.NewBufferString(`{"endpoint":"https://web.push.apple.com/Q1","keys":{"p256dh":"bad","auth":"bad"}}`))
	req.Header.Set("Authorization", "Bearer tok-alice")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad keys = %d, want 400", rec.Code)
	}

	// Device cap enforced (maxPushSubsPerUser = 10).
	for i := range maxPushSubsPerUser {
		body := fmt.Sprintf(`{"endpoint":"https://web.push.apple.com/dev-%d","keys":{"p256dh":%q,"auth":%q}}`, i, p256dh, authKey)
		req = httptest.NewRequest(http.MethodPost, "/api/push/subscribe", bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer tok-alice")
		rec = httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("device %d subscribe = %d: %s", i, rec.Code, rec.Body.String())
		}
	}
	// Updating an existing endpoint still works at the cap.
	body := fmt.Sprintf(`{"endpoint":"https://web.push.apple.com/dev-0","keys":{"p256dh":%q,"auth":%q}}`, p256dh, authKey)
	req = httptest.NewRequest(http.MethodPost, "/api/push/subscribe", bytes.NewBufferString(body))
	req.Header.Set("Authorization", "Bearer tok-alice")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("updating existing device at cap = %d, want 200", rec.Code)
	}
	// Adding an 11th distinct device fails.
	body = fmt.Sprintf(`{"endpoint":"https://web.push.apple.com/dev-overflow","keys":{"p256dh":%q,"auth":%q}}`, p256dh, authKey)
	req = httptest.NewRequest(http.MethodPost, "/api/push/subscribe", bytes.NewBufferString(body))
	req.Header.Set("Authorization", "Bearer tok-alice")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("11th device subscribe = %d, want 400", rec.Code)
	}

	// 5. POST /api/push/test is rate-limited per UID.
	now := time.Date(2026, 12, 25, 8, 0, 0, 0, time.UTC)
	srv.nowFunc = func() time.Time { return now }
	// First call passes rate limit (fails with 400 no_devices for uid-b since bob has none).
	srv.cfg.Verifier = fakeVerifier{
		tokens: map[string]auth.Identity{
			"tok-bob": {UID: "uid-b", Email: "bob@example.com", EmailVerified: true, Name: "Bob"},
		},
	}
	req = httptest.NewRequest(http.MethodPost, "/api/push/test", nil)
	req.Header.Set("Authorization", "Bearer tok-bob")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("first push test (no devices) = %d, want 400", rec.Code)
	}
	// Immediate second call is rate-limited.
	req = httptest.NewRequest(http.MethodPost, "/api/push/test", nil)
	req.Header.Set("Authorization", "Bearer tok-bob")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("second rapid push test = %d, want 429", rec.Code)
	}
	// After cooldown elapses, allowed again.
	now = now.Add(pushTestCooldown + time.Second)
	req = httptest.NewRequest(http.MethodPost, "/api/push/test", nil)
	req.Header.Set("Authorization", "Bearer tok-bob")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("post-cooldown push test = %d, want 400", rec.Code)
	}
}

func TestHSTSOnTLSOrTrustedProxy(t *testing.T) {
	for _, tc := range []struct {
		name, url, forwardedProto string
		trust, want               bool
	}{
		{name: "direct TLS", url: "https://example.com/health", want: true},
		{name: "trusted proxy", url: "/health", forwardedProto: "https", trust: true, want: true},
		{name: "proxy forwards HTTP", url: "/health", forwardedProto: "http", trust: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := New(Config{TrustForwardedProto: tc.trust})
			req := httptest.NewRequest(http.MethodGet, tc.url, nil)
			req.Header.Set("X-Forwarded-Proto", tc.forwardedProto)
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, req)
			if got := rec.Header().Get("Strict-Transport-Security"); (got != "") != tc.want {
				t.Fatalf("HSTS = %q, expected present = %v", got, tc.want)
			}
		})
	}
}
