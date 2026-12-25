// Package server implements moku's HTTP API and serves the compiled PWA.
package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"moku/internal/advice"
	"moku/internal/auth"
	"moku/internal/catalog"
	"moku/internal/cwa"
	"moku/internal/db"
	"moku/internal/push"
	"moku/internal/weather"
)

// FirebaseClientConfig holds public (non-secret) Firebase Web App config
// returned to the PWA on /api/config.
type FirebaseClientConfig struct {
	APIKey            string `json:"apiKey"`
	AuthDomain        string `json:"authDomain"`
	ProjectID         string `json:"projectId"`
	AppID             string `json:"appId,omitempty"`
	MessagingSenderID string `json:"messagingSenderId,omitempty"`
}

// Config configures the HTTP server.
type Config struct {
	Store               *db.Store
	Verifier            auth.Verifier
	Push                *push.Sender
	FirebaseClient      FirebaseClientConfig
	StaticFS            fs.FS // optional built PWA files
	TrustForwardedProto bool
	Logf                func(string, ...any)
}

const (
	maxJSONBodyBytes   = 64 * 1024
	maxPushSubsPerUser = 10
	maxUserAgentLen    = 256
	pushTestCooldown   = 15 * time.Second

	cspHeader = "default-src 'self'; " +
		"connect-src 'self' https://identitytoolkit.googleapis.com https://securetoken.googleapis.com; " +
		"img-src 'self' data: blob:; " +
		"style-src 'self' 'unsafe-inline'; " +
		"object-src 'none'; " +
		"base-uri 'none'; " +
		"form-action 'none'; " +
		"frame-ancestors 'none'"
)

// Server serves moku's REST API and PWA assets.
type Server struct {
	cfg Config
	mux *http.ServeMux
	tz  *time.Location

	pushTestMu   sync.Mutex
	pushTestLast map[string]time.Time
	nowFunc      func() time.Time
}

// New constructs a Server with all routes registered.
func New(cfg Config) *Server {
	if cfg.Logf == nil {
		cfg.Logf = log.Printf
	}
	tz, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		tz = time.FixedZone("CST", 8*3600)
	}
	s := &Server{
		cfg:          cfg,
		mux:          http.NewServeMux(),
		tz:           tz,
		pushTestLast: map[string]time.Time{},
		nowFunc:      time.Now,
	}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Baseline security headers on every response.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", cspHeader)
	w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
	if r.TLS != nil || (s.cfg.TrustForwardedProto && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")) {
		w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /health", s.handleHealth)
	s.mux.HandleFunc("GET /api/config", s.handleConfig)

	s.mux.Handle("GET /api/me", s.requireAuth(s.handleGetMe))
	s.mux.Handle("PUT /api/me/settings", s.requireAuth(s.handleUpdateSettings))
	s.mux.Handle("GET /api/brief", s.requireAuth(s.handleGetBrief))
	s.mux.Handle("GET /api/dates", s.requireAuth(s.handleGetDates))
	s.mux.Handle("POST /api/articles/{id}/read", s.requireAuth(s.handleSetRead(true)))
	s.mux.Handle("DELETE /api/articles/{id}/read", s.requireAuth(s.handleSetRead(false)))
	s.mux.Handle("GET /api/bookmarks", s.requireAuth(s.handleListBookmarks))
	s.mux.Handle("POST /api/bookmarks/{id}", s.requireAuth(s.handleAddBookmark))
	s.mux.Handle("DELETE /api/bookmarks/{id}", s.requireAuth(s.handleDeleteBookmark))
	s.mux.Handle("POST /api/push/subscribe", s.requireAuth(s.handlePushSubscribe))
	s.mux.Handle("DELETE /api/push/subscribe", s.requireAuth(s.handlePushUnsubscribe))
	s.mux.Handle("POST /api/push/test", s.requireAuth(s.handlePushTest))

	if s.cfg.StaticFS != nil {
		s.mux.Handle("/", s.spaHandler(s.cfg.StaticFS))
	}
}

type ctxKey struct{}

func (s *Server) requireAuth(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Vary", "Authorization")

		// Same-origin check on state-changing requests (matches shoku's CSRF guard).
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if origin := r.Header.Get("Origin"); origin != "" {
				u, err := url.Parse(origin)
				if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !strings.EqualFold(u.Host, r.Host) {
					writeErr(w, http.StatusForbidden, "cross_origin_forbidden", "cross-origin request rejected")
					return
				}
			}
		}

		hdr := r.Header.Get("Authorization")
		if !strings.HasPrefix(hdr, "Bearer ") {
			writeErr(w, http.StatusUnauthorized, "unauthenticated", "missing bearer token")
			return
		}
		raw := strings.TrimPrefix(hdr, "Bearer ")
		id, err := s.cfg.Verifier.Verify(r.Context(), raw)
		if err != nil {
			switch {
			case errors.Is(err, auth.ErrEmailUnverified):
				writeErr(w, http.StatusForbidden, "email_not_verified", "please verify your email address first")
			case errors.Is(err, auth.ErrNotAllowed):
				writeErr(w, http.StatusForbidden, "not_allowed", "this email address is not permitted on this server")
			default:
				writeErr(w, http.StatusUnauthorized, "unauthenticated", "invalid or expired token")
			}
			return
		}
		ctx := context.WithValue(r.Context(), ctxKey{}, id)
		next(w, r.WithContext(ctx))
	})
}

func identityFrom(r *http.Request) auth.Identity {
	id, _ := r.Context().Value(ctxKey{}).(auth.Identity)
	return id
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleConfig(w http.ResponseWriter, _ *http.Request) {
	vapidPub := ""
	if s.cfg.Push != nil {
		vapidPub = s.cfg.Push.PublicKey()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"firebase":       s.cfg.FirebaseClient,
		"vapidPublicKey": vapidPub,
		"topics":         catalog.Topics(),
		"cities":         cwa.AllCities(),
	})
}

func (s *Server) handleGetMe(w http.ResponseWriter, r *http.Request) {
	id := identityFrom(r)
	u, err := s.cfg.Store.EnsureUser(r.Context(), id.UID, id.Email, id.Name)
	if err != nil {
		s.cfg.Logf("server: ensure user: %v", err)
		writeErr(w, http.StatusInternalServerError, "db_error", "could not load profile")
		return
	}
	writeJSON(w, http.StatusOK, u)
}

var hhmmRe = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	id := identityFrom(r)
	if _, err := s.cfg.Store.EnsureUser(r.Context(), id.UID, id.Email, id.Name); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "could not load profile")
		return
	}
	var upd db.SettingsUpdate
	if err := decodeJSON(w, r, &upd); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_json", "invalid request body")
		return
	}

	upd.DisplayName = strings.TrimSpace(upd.DisplayName)
	if len([]rune(upd.DisplayName)) > 40 {
		upd.DisplayName = string([]rune(upd.DisplayName)[:40])
	}
	if upd.Lang != "en" && upd.Lang != "zh-TW" {
		writeErr(w, http.StatusBadRequest, "invalid_lang", "lang must be en or zh-TW")
		return
	}
	if upd.TextSize < 1 || upd.TextSize > 3 {
		writeErr(w, http.StatusBadRequest, "invalid_text_size", "text_size must be 1, 2, or 3")
		return
	}
	if upd.Theme != "auto" && upd.Theme != "light" && upd.Theme != "dark" {
		writeErr(w, http.StatusBadRequest, "invalid_theme", "theme must be auto, light, or dark")
		return
	}
	if upd.BriefLength != "compact" && upd.BriefLength != "standard" && upd.BriefLength != "deep" {
		writeErr(w, http.StatusBadRequest, "invalid_length", "brief_length must be compact, standard, or deep")
		return
	}
	if !hhmmRe.MatchString(upd.PushTime) {
		writeErr(w, http.StatusBadRequest, "invalid_push_time", "push_time must be HH:MM (24h)")
		return
	}
	if len(upd.WeatherPlaces) > 4 {
		writeErr(w, http.StatusBadRequest, "too_many_places", "at most 4 weather districts allowed")
		return
	}
	cleanPlaces := make([]db.Place, 0, len(upd.WeatherPlaces))
	seenPlace := map[string]bool{}
	for _, p := range upd.WeatherPlaces {
		city := cwa.NormalizeName(p.City)
		dist := cwa.NormalizeName(p.District)
		if !cwa.IsValidPlace(city, dist) {
			writeErr(w, http.StatusBadRequest, "invalid_place", "unknown Taiwan city or district")
			return
		}
		k := city + dist
		if !seenPlace[k] {
			seenPlace[k] = true
			cleanPlaces = append(cleanPlaces, db.Place{City: city, District: dist})
		}
	}
	upd.WeatherPlaces = cleanPlaces

	u, err := s.cfg.Store.UpdateSettings(r.Context(), id.UID, upd)
	if err != nil {
		s.cfg.Logf("server: update settings: %v", err)
		writeErr(w, http.StatusInternalServerError, "db_error", "could not save settings")
		return
	}
	writeJSON(w, http.StatusOK, u)
}

type weatherCard struct {
	City     string             `json:"city"`
	District string             `json:"district"`
	Summary  weather.DaySummary `json:"summary"`
	Advice   advice.Advice      `json:"advice"`
}

type topicSection struct {
	ID      string                `json:"id"`
	Name    string                `json:"name"`
	Sources []string              `json:"sources"`
	Items   []db.LocalizedArticle `json:"items"`
}

type briefResponse struct {
	Date      string         `json:"date"`
	Lang      string         `json:"lang"`
	Weather   []weatherCard  `json:"weather"`
	Sections  []topicSection `json:"sections"`
	Available []string       `json:"available_dates"`
}

var dateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func (s *Server) handleGetBrief(w http.ResponseWriter, r *http.Request) {
	id := identityFrom(r)
	u, err := s.cfg.Store.EnsureUser(r.Context(), id.UID, id.Email, id.Name)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "could not load profile")
		return
	}
	date := r.URL.Query().Get("date")
	if date == "" {
		date = time.Now().In(s.tz).Format("2006-01-02")
	} else if !dateRe.MatchString(date) {
		writeErr(w, http.StatusBadRequest, "invalid_date", "date must be YYYY-MM-DD")
		return
	}

	resp := briefResponse{
		Date:     date,
		Lang:     u.Lang,
		Weather:  []weatherCard{},
		Sections: []topicSection{},
	}

	if u.WeatherEnabled {
		for _, p := range u.WeatherPlaces {
			sum, err := s.cfg.Store.GetWeatherDay(r.Context(), p.Key(), date)
			if err != nil {
				continue
			}
			hist, _ := s.cfg.Store.GetWeatherHistory(r.Context(), p.Key(), date, 7)
			resp.Weather = append(resp.Weather, weatherCard{
				City:     p.City,
				District: p.District,
				Summary:  sum,
				Advice:   advice.BuildLocalized(sum, hist, u.Lang),
			})
		}
	}

	perTopic := catalog.MaxItemsForLength(u.BriefLength)
	for _, tid := range u.Topics {
		t, ok := catalog.ByID(tid)
		if !ok {
			continue
		}
		items, err := s.cfg.Store.ListBriefArticles(r.Context(), u.UID, date, tid, u.Lang, perTopic)
		if err != nil {
			continue
		}
		if items == nil {
			items = []db.LocalizedArticle{}
		}
		name := t.NameEN
		if u.Lang == "zh-TW" {
			name = t.NameZH
		}
		resp.Sections = append(resp.Sections, topicSection{
			ID:      t.ID,
			Name:    name,
			Sources: t.SourceNames,
			Items:   items,
		})
	}

	dates, _ := s.cfg.Store.AvailableBriefDates(r.Context(), 30)
	if dates == nil {
		dates = []string{}
	}
	resp.Available = dates
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleGetDates(w http.ResponseWriter, r *http.Request) {
	dates, err := s.cfg.Store.AvailableBriefDates(r.Context(), 30)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "could not list dates")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"dates": dates})
}

func (s *Server) handleSetRead(read bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := identityFrom(r)
		artID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || artID <= 0 {
			writeErr(w, http.StatusBadRequest, "invalid_id", "invalid article id")
			return
		}
		if err := s.cfg.Store.SetArticleRead(r.Context(), id.UID, artID, read); err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error", "could not update read state")
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"is_read": read})
	}
}

func (s *Server) handleListBookmarks(w http.ResponseWriter, r *http.Request) {
	id := identityFrom(r)
	bms, err := s.cfg.Store.ListBookmarks(r.Context(), id.UID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "could not list bookmarks")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"bookmarks": bms})
}

func (s *Server) handleAddBookmark(w http.ResponseWriter, r *http.Request) {
	id := identityFrom(r)
	u, err := s.cfg.Store.EnsureUser(r.Context(), id.UID, id.Email, id.Name)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "could not load profile")
		return
	}
	artID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || artID <= 0 {
		writeErr(w, http.StatusBadRequest, "invalid_id", "invalid article id")
		return
	}
	art, err := s.cfg.Store.GetLocalizedArticle(r.Context(), artID, u.Lang)
	if errors.Is(err, sql.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "not_found", "article not found")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "could not fetch article")
		return
	}
	if err := s.cfg.Store.SaveBookmark(r.Context(), u.UID, art); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "could not save bookmark")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"is_bookmarked": true})
}

func (s *Server) handleDeleteBookmark(w http.ResponseWriter, r *http.Request) {
	id := identityFrom(r)
	artID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || artID <= 0 {
		writeErr(w, http.StatusBadRequest, "invalid_id", "invalid article id")
		return
	}
	if err := s.cfg.Store.DeleteBookmark(r.Context(), id.UID, artID); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "could not delete bookmark")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"is_bookmarked": false})
}

type pushSubRequest struct {
	Endpoint       string `json:"endpoint"`
	ExpirationTime *int64 `json:"expirationTime,omitempty"`
	Keys           struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

func (s *Server) handlePushSubscribe(w http.ResponseWriter, r *http.Request) {
	id := identityFrom(r)
	if _, err := s.cfg.Store.EnsureUser(r.Context(), id.UID, id.Email, id.Name); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "could not load profile")
		return
	}
	var req pushSubRequest
	// Browsers serialize PushSubscription.toJSON() with extra standard fields
	// such as expirationTime, so decode leniently and validate required fields.
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Endpoint == "" || req.Keys.P256dh == "" || req.Keys.Auth == "" {
		writeErr(w, http.StatusBadRequest, "invalid_subscription", "valid push subscription required")
		return
	}
	if err := push.ValidateEndpoint(req.Endpoint); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_endpoint", "push endpoint must be a recognized HTTPS push service")
		return
	}
	if err := push.ValidateKeys(req.Keys.P256dh, req.Keys.Auth); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_keys", "invalid push subscription encryption keys")
		return
	}
	subs, err := s.cfg.Store.ListPushSubscriptions(r.Context(), id.UID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "could not check subscriptions")
		return
	}
	isExisting := false
	for _, sub := range subs {
		if sub.Endpoint == req.Endpoint {
			isExisting = true
			break
		}
	}
	if !isExisting && len(subs) >= maxPushSubsPerUser {
		writeErr(w, http.StatusBadRequest, "too_many_devices", "maximum number of push devices reached")
		return
	}
	ua := r.UserAgent()
	if len(ua) > maxUserAgentLen {
		ua = ua[:maxUserAgentLen]
	}
	if err := s.cfg.Store.UpsertPushSubscription(r.Context(), id.UID, req.Endpoint, req.Keys.P256dh, req.Keys.Auth, ua); err != nil {
		if errors.Is(err, db.ErrPushSubscriptionOwned) {
			writeErr(w, http.StatusConflict, "endpoint_conflict", "push subscription is already registered")
			return
		}
		writeErr(w, http.StatusInternalServerError, "db_error", "could not save subscription")
		return
	}
	if err := s.cfg.Store.SetPushEnabled(r.Context(), id.UID, true); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "could not enable notifications")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"subscribed": true})
}

func (s *Server) handlePushUnsubscribe(w http.ResponseWriter, r *http.Request) {
	id := identityFrom(r)
	var req struct {
		Endpoint string `json:"endpoint"`
	}
	if err := decodeJSON(w, r, &req); err != nil || req.Endpoint == "" {
		writeErr(w, http.StatusBadRequest, "invalid_endpoint", "endpoint required")
		return
	}
	if err := s.cfg.Store.DeletePushSubscription(r.Context(), id.UID, req.Endpoint); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "could not delete subscription")
		return
	}
	if subs, err := s.cfg.Store.ListPushSubscriptions(r.Context(), id.UID); err == nil && len(subs) == 0 {
		_ = s.cfg.Store.SetPushEnabled(r.Context(), id.UID, false)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"subscribed": false})
}

func (s *Server) allowPushTest(uid string) bool {
	now := s.nowFunc()
	s.pushTestMu.Lock()
	defer s.pushTestMu.Unlock()
	if last, ok := s.pushTestLast[uid]; ok && now.Sub(last) < pushTestCooldown {
		return false
	}
	if len(s.pushTestLast) >= 1000 {
		for k, t := range s.pushTestLast {
			if now.Sub(t) >= pushTestCooldown {
				delete(s.pushTestLast, k)
			}
		}
	}
	s.pushTestLast[uid] = now
	return true
}

func (s *Server) handlePushTest(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Push == nil {
		writeErr(w, http.StatusServiceUnavailable, "push_unavailable", "push sender not configured")
		return
	}
	id := identityFrom(r)
	if !s.allowPushTest(id.UID) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "please wait before sending another test notification")
		return
	}
	u, err := s.cfg.Store.EnsureUser(r.Context(), id.UID, id.Email, id.Name)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "could not load profile")
		return
	}
	subs, err := s.cfg.Store.ListPushSubscriptions(r.Context(), u.UID)
	if err != nil || len(subs) == 0 {
		writeErr(w, http.StatusBadRequest, "no_devices", "no push devices registered for this account")
		return
	}
	payload := push.Payload{
		Title: "moku 測試通知",
		Body:  "您的早報推播已啟用，將於每日 " + u.PushTime + " 送達。",
		URL:   "/",
		Tag:   "moku-test",
	}
	if u.Lang == "en" {
		payload = push.Payload{
			Title: "moku — Test Notification",
			Body:  "Daily notifications are active and scheduled for " + u.PushTime + " (Asia/Taipei).",
			URL:   "/",
			Tag:   "moku-test",
		}
	}
	sent := 0
	expired := 0
	var lastErr error
	for _, sub := range subs {
		err := s.cfg.Push.Send(r.Context(), push.Subscription{
			Endpoint: sub.Endpoint,
			P256dh:   sub.P256dh,
			Auth:     sub.Auth,
		}, payload)
		if errors.Is(err, push.ErrSubscriptionGone) {
			_ = s.cfg.Store.DeleteExpiredPushSubscription(r.Context(), sub)
			expired++
			continue
		}
		if err != nil {
			s.cfg.Logf("server: push test to %s failed: %v", u.UID, err)
			lastErr = err
			continue
		}
		sent++
	}
	if sent == 0 {
		if expired > 0 && lastErr == nil {
			writeErr(w, http.StatusGone, "subscription_expired", "Push subscription expired. Please enable notifications again on this device.")
			return
		}
		writeErr(w, http.StatusBadGateway, "push_failed", "Could not deliver test notification to the push service.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"sent": sent})
}

func (s *Server) spaHandler(staticFS fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(staticFS))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clean := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if clean == "" {
			clean = "index.html"
		}
		if f, err := staticFS.Open(clean); err == nil {
			info, statErr := f.Stat()
			_ = f.Close()
			if statErr == nil && !info.IsDir() {
				if clean == "sw.js" || clean == "manifest.webmanifest" || clean == "index.html" {
					w.Header().Set("Cache-Control", "no-cache")
				} else if strings.HasPrefix(clean, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				fileServer.ServeHTTP(w, r)
				return
			}
			// Never expose directory listings (e.g., /assets/).
			if strings.HasPrefix(clean, "assets") {
				http.NotFound(w, r)
				return
			}
		}
		// SPA fallback to index.html for client-side routes (never for /api/*).
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeErr(w, http.StatusNotFound, "not_found", "endpoint not found")
			return
		}
		indexBytes, err := fs.ReadFile(staticFS, "index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(indexBytes)
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": code, "message": msg})
}
