// Package db implements moku's multi-user SQLite storage layer in WAL mode.
// All user-owned tables are keyed by Firebase UID so users never interfere with
// one another, while fetched articles, weather history, and Haiku summaries are
// shared centrally to avoid duplicate fetches and token spend.
package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"moku/internal/catalog"
	"moku/internal/weather"
)

// Place is a Taiwan city + district pair chosen by a user.
type Place struct {
	City     string `json:"city"`
	District string `json:"district"`
}

func (p Place) Key() string { return p.City + p.District }

// User holds per-user preferences and ordered topic subscriptions.
type User struct {
	UID            string   `json:"uid"`
	Email          string   `json:"email"`
	DisplayName    string   `json:"display_name"`
	Lang           string   `json:"lang"`            // "en" or "zh-TW"
	TextSize       int      `json:"text_size"`       // 1, 2, or 3
	Theme          string   `json:"theme"`           // "auto", "light", "dark"
	BriefLength    string   `json:"brief_length"`    // "compact", "standard", "deep"
	WeatherEnabled bool     `json:"weather_enabled"`
	WeatherPlaces  []Place  `json:"weather_places"`
	PushEnabled    bool     `json:"push_enabled"`
	PushTime       string   `json:"push_time"` // "HH:MM" in Asia/Taipei
	Topics         []string `json:"topics"`    // ordered topic IDs
	PushDevices    int      `json:"push_devices"`
}

// SettingsUpdate is the validated payload from PUT /api/me/settings.
type SettingsUpdate struct {
	DisplayName    string   `json:"display_name"`
	Lang           string   `json:"lang"`
	TextSize       int      `json:"text_size"`
	Theme          string   `json:"theme"`
	BriefLength    string   `json:"brief_length"`
	WeatherEnabled bool     `json:"weather_enabled"`
	WeatherPlaces  []Place  `json:"weather_places"`
	PushEnabled    bool     `json:"push_enabled"`
	PushTime       string   `json:"push_time"`
	Topics         []string `json:"topics"`
}

// Article is one fetched story stored for a brief date and topic.
type Article struct {
	ID          int64     `json:"id"`
	BriefDate   string    `json:"brief_date"`
	TopicID     string    `json:"topic_id"`
	SourceName  string    `json:"source_name"`
	Title       string    `json:"title"`
	URL         string    `json:"url"`
	Excerpt     string    `json:"excerpt"`
	PublishedAt time.Time `json:"published_at"`
	MetaJSON    string    `json:"meta_json,omitempty"`
}

// LocalizedArticle is an article hydrated with the user's language summary and
// per-user read/bookmark state.
type LocalizedArticle struct {
	ID           int64     `json:"id"`
	BriefDate    string    `json:"brief_date"`
	TopicID      string    `json:"topic_id"`
	SourceName   string    `json:"source_name"`
	Title        string    `json:"title"`
	OriginalURL  string    `json:"url"`
	Summary      string    `json:"summary"`
	PublishedAt  time.Time `json:"published_at"`
	IsRead       bool      `json:"is_read"`
	IsBookmarked bool      `json:"is_bookmarked"`
	Ransomware   bool      `json:"ransomware,omitempty"`
	CVE          string    `json:"cve,omitempty"`
}

// Bookmark is a saved reading-list item whose snapshot survives 30-day pruning.
type Bookmark struct {
	ArticleID   int64     `json:"article_id"`
	SavedAt     time.Time `json:"saved_at"`
	BriefDate   string    `json:"brief_date"`
	TopicID     string    `json:"topic_id"`
	SourceName  string    `json:"source_name"`
	Title       string    `json:"title"`
	URL         string    `json:"url"`
	Summary     string    `json:"summary"`
	PublishedAt time.Time `json:"published_at"`
}

// PushSub is a stored browser Web Push subscription for a user.
type PushSub struct {
	ID           int64
	UID          string
	Endpoint     string
	P256dh       string
	Auth         string
	UserAgent    string
	LastSentDate string
}

// Store wraps the SQLite database handle.
type Store struct {
	db *sql.DB
}

const schemaSQL = `
CREATE TABLE IF NOT EXISTS users (
	uid TEXT PRIMARY KEY,
	email TEXT NOT NULL,
	display_name TEXT NOT NULL DEFAULT '',
	lang TEXT NOT NULL DEFAULT 'zh-TW',
	text_size INTEGER NOT NULL DEFAULT 1,
	theme TEXT NOT NULL DEFAULT 'auto',
	brief_length TEXT NOT NULL DEFAULT 'standard',
	weather_enabled INTEGER NOT NULL DEFAULT 1,
	weather_places_json TEXT NOT NULL DEFAULT '[{"city":"臺北市","district":"內湖區"}]',
	push_enabled INTEGER NOT NULL DEFAULT 0,
	push_time TEXT NOT NULL DEFAULT '07:00',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS user_topics (
	uid TEXT NOT NULL REFERENCES users(uid) ON DELETE CASCADE,
	topic_id TEXT NOT NULL,
	position INTEGER NOT NULL,
	PRIMARY KEY (uid, topic_id)
);

CREATE TABLE IF NOT EXISTS weather_days (
	place TEXT NOT NULL,
	date TEXT NOT NULL,
	summary_json TEXT NOT NULL,
	fetched_at TEXT NOT NULL,
	PRIMARY KEY (place, date)
);

CREATE TABLE IF NOT EXISTS articles (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	brief_date TEXT NOT NULL,
	topic_id TEXT NOT NULL,
	source_name TEXT NOT NULL,
	title TEXT NOT NULL,
	url TEXT NOT NULL,
	excerpt TEXT NOT NULL DEFAULT '',
	published_at TEXT NOT NULL,
	fetched_at TEXT NOT NULL,
	meta_json TEXT NOT NULL DEFAULT '{}',
	UNIQUE (brief_date, topic_id, url)
);
CREATE INDEX IF NOT EXISTS idx_articles_date_topic ON articles(brief_date, topic_id);

CREATE TABLE IF NOT EXISTS article_summaries (
	article_id INTEGER NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
	lang TEXT NOT NULL,
	title TEXT NOT NULL,
	summary TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'ok',
	created_at TEXT NOT NULL,
	PRIMARY KEY (article_id, lang)
);

CREATE TABLE IF NOT EXISTS user_reads (
	uid TEXT NOT NULL REFERENCES users(uid) ON DELETE CASCADE,
	article_id INTEGER NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
	read_at TEXT NOT NULL,
	PRIMARY KEY (uid, article_id)
);

CREATE TABLE IF NOT EXISTS user_bookmarks (
	uid TEXT NOT NULL REFERENCES users(uid) ON DELETE CASCADE,
	article_id INTEGER NOT NULL,
	saved_at TEXT NOT NULL,
	snapshot_json TEXT NOT NULL,
	PRIMARY KEY (uid, article_id)
);

CREATE TABLE IF NOT EXISTS push_subscriptions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	uid TEXT NOT NULL REFERENCES users(uid) ON DELETE CASCADE,
	endpoint TEXT NOT NULL UNIQUE,
	p256dh TEXT NOT NULL,
	auth TEXT NOT NULL,
	user_agent TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	last_sent_date TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_push_uid ON push_subscriptions(uid);

CREATE TABLE IF NOT EXISTS haiku_usage (
	date TEXT PRIMARY KEY,
	call_count INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS kv (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS brief_runs (
	date TEXT PRIMARY KEY,
	started_at TEXT NOT NULL,
	finished_at TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL,
	notes TEXT NOT NULL DEFAULT ''
);
`

// Open opens (or creates) a SQLite database at path with WAL mode enabled.
func Open(path string) (*Store, error) {
	if path != ":memory:" && !strings.HasPrefix(path, "file:") {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, fmt.Errorf("db: mkdir: %w", err)
		}
	}
	sqldb, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("db: open: %w", err)
	}
	// Single open connection avoids SQLITE_BUSY write contention in modernc/sqlite
	// while WAL still permits fast non-blocking reads and external backups.
	sqldb.SetMaxOpenConns(1)

	pragmas := []string{
		"PRAGMA journal_mode = WAL;",
		"PRAGMA synchronous = NORMAL;",
		"PRAGMA busy_timeout = 5000;",
		"PRAGMA foreign_keys = ON;",
	}
	for _, p := range pragmas {
		if _, err := sqldb.Exec(p); err != nil {
			_ = sqldb.Close()
			return nil, fmt.Errorf("db: pragma %q: %w", p, err)
		}
	}
	if _, err := sqldb.Exec(schemaSQL); err != nil {
		_ = sqldb.Close()
		return nil, fmt.Errorf("db: migrate: %w", err)
	}
	return &Store{db: sqldb}, nil
}

// Close closes the underlying database.
func (s *Store) Close() error { return s.db.Close() }

// BackupTo writes a consistent point-in-time SQLite snapshot to dstPath.
func (s *Store) BackupTo(ctx context.Context, dstPath string) error {
	dir := filepath.Dir(dstPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// VACUUM INTO accepts an empty file. Create it with owner-only permissions
	// and move it into place once the snapshot is complete.
	file, err := os.CreateTemp(dir, ".moku-backup-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err := file.Close(); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, "VACUUM INTO ?", file.Name()); err != nil {
		return err
	}
	return os.Rename(file.Name(), dstPath)
}

// EnsureUser creates a user with sensible defaults on first sign-in or updates
// their email if it changed, then returns the full User record.
func (s *Store) EnsureUser(ctx context.Context, uid, email, displayName string) (User, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	if displayName == "" {
		if before, _, ok := strings.Cut(email, "@"); ok {
			displayName = before
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()

	var exists int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM users WHERE uid = ?", uid).Scan(&exists); err != nil {
		return User{}, err
	}
	if exists == 0 {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO users (uid, email, display_name, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?)`,
			uid, email, displayName, now, now)
		if err != nil {
			return User{}, err
		}
		for pos, tid := range catalog.DefaultTopicIDs() {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO user_topics (uid, topic_id, position) VALUES (?, ?, ?)`,
				uid, tid, pos); err != nil {
				return User{}, err
			}
		}
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE users SET email = ?, updated_at = ? WHERE uid = ? AND email != ?`,
			email, now, uid, email)
		if err != nil {
			return User{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return s.GetUser(ctx, uid)
}

// GetUser fetches a single user's preferences, ordered topics, and push count.
func (s *Store) GetUser(ctx context.Context, uid string) (User, error) {
	var u User
	var placesJSON string
	var weatherOn, pushOn int
	err := s.db.QueryRowContext(ctx, `
		SELECT uid, email, display_name, lang, text_size, theme, brief_length,
		       weather_enabled, weather_places_json, push_enabled, push_time
		FROM users WHERE uid = ?`, uid).Scan(
		&u.UID, &u.Email, &u.DisplayName, &u.Lang, &u.TextSize, &u.Theme,
		&u.BriefLength, &weatherOn, &placesJSON, &pushOn, &u.PushTime,
	)
	if err != nil {
		return User{}, err
	}
	u.WeatherEnabled = weatherOn != 0
	u.PushEnabled = pushOn != 0
	_ = json.Unmarshal([]byte(placesJSON), &u.WeatherPlaces)
	if u.WeatherPlaces == nil {
		u.WeatherPlaces = []Place{}
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT topic_id FROM user_topics WHERE uid = ? ORDER BY position ASC`, uid)
	if err != nil {
		return User{}, err
	}
	defer rows.Close()
	u.Topics = []string{}
	for rows.Next() {
		var tid string
		if err := rows.Scan(&tid); err != nil {
			return User{}, err
		}
		u.Topics = append(u.Topics, tid)
	}
	if err := rows.Err(); err != nil {
		return User{}, err
	}
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM push_subscriptions WHERE uid = ?`, uid).Scan(&u.PushDevices)
	return u, nil
}

// UpdateSettings updates only the specified user's settings and topic order.
func (s *Store) UpdateSettings(ctx context.Context, uid string, upd SettingsUpdate) (User, error) {
	placesBytes, err := json.Marshal(upd.WeatherPlaces)
	if err != nil {
		return User{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx, `
		UPDATE users
		SET display_name = ?, lang = ?, text_size = ?, theme = ?, brief_length = ?,
		    weather_enabled = ?, weather_places_json = ?, push_enabled = ?, push_time = ?,
		    updated_at = ?
		WHERE uid = ?`,
		upd.DisplayName, upd.Lang, upd.TextSize, upd.Theme, upd.BriefLength,
		boolInt(upd.WeatherEnabled), string(placesBytes), boolInt(upd.PushEnabled), upd.PushTime,
		now, uid,
	)
	if err != nil {
		return User{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_topics WHERE uid = ?`, uid); err != nil {
		return User{}, err
	}
	seen := map[string]bool{}
	pos := 0
	for _, tid := range upd.Topics {
		if seen[tid] {
			continue
		}
		if _, ok := catalog.ByID(tid); !ok {
			continue
		}
		seen[tid] = true
		if _, err := tx.ExecContext(ctx, `INSERT INTO user_topics (uid, topic_id, position) VALUES (?, ?, ?)`, uid, tid, pos); err != nil {
			return User{}, err
		}
		pos++
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return s.GetUser(ctx, uid)
}

// ActiveWeatherPlaces returns all distinct (city, district) pairs enabled by at least one user.
func (s *Store) ActiveWeatherPlaces(ctx context.Context) ([]Place, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT weather_places_json FROM users WHERE weather_enabled = 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	var out []Place
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var ps []Place
		if err := json.Unmarshal([]byte(raw), &ps); err != nil {
			continue
		}
		for _, p := range ps {
			k := p.Key()
			if k != "" && !seen[k] {
				seen[k] = true
				out = append(out, p)
			}
		}
	}
	return out, rows.Err()
}

// ActiveTopicLanguages returns a map of topic_id -> list of languages ("en", "zh-TW")
// actively used by at least one subscriber of that topic.
func (s *Store) ActiveTopicLanguages(ctx context.Context) (map[string][]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT ut.topic_id, u.lang
		FROM user_topics ut
		JOIN users u ON u.uid = ut.uid
		ORDER BY ut.topic_id, u.lang`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var tid, lang string
		if err := rows.Scan(&tid, &lang); err != nil {
			return nil, err
		}
		out[tid] = append(out[tid], lang)
	}
	return out, rows.Err()
}

// SaveWeatherDay inserts or replaces a day's weather summary for a place.
func (s *Store) SaveWeatherDay(ctx context.Context, sum weather.DaySummary) error {
	b, err := json.Marshal(sum)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO weather_days (place, date, summary_json, fetched_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(place, date) DO UPDATE SET summary_json = excluded.summary_json, fetched_at = excluded.fetched_at`,
		sum.Place, sum.Date, string(b), time.Now().UTC().Format(time.RFC3339))
	return err
}

// GetWeatherDay returns the stored summary for place on date, or sql.ErrNoRows.
func (s *Store) GetWeatherDay(ctx context.Context, place, date string) (weather.DaySummary, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT summary_json FROM weather_days WHERE place = ? AND date = ?`, place, date).Scan(&raw)
	if err != nil {
		return weather.DaySummary{}, err
	}
	var sum weather.DaySummary
	if err := json.Unmarshal([]byte(raw), &sum); err != nil {
		return weather.DaySummary{}, err
	}
	return sum, nil
}

// GetWeatherHistory returns up to limit prior days for place strictly before date, newest first.
func (s *Store) GetWeatherHistory(ctx context.Context, place, beforeDate string, limit int) ([]weather.DaySummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT summary_json FROM weather_days
		WHERE place = ? AND date < ?
		ORDER BY date DESC LIMIT ?`, place, beforeDate, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []weather.DaySummary
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var sum weather.DaySummary
		if err := json.Unmarshal([]byte(raw), &sum); err == nil {
			out = append(out, sum)
		}
	}
	return out, rows.Err()
}

// UpsertArticle inserts an article (or returns the existing article ID for the
// same brief_date, topic_id, and url).
func (s *Store) UpsertArticle(ctx context.Context, a Article) (int64, error) {
	if a.MetaJSON == "" {
		a.MetaJSON = "{}"
	}
	now := time.Now().UTC().Format(time.RFC3339)
	pub := a.PublishedAt.UTC().Format(time.RFC3339)
	if a.PublishedAt.IsZero() {
		pub = now
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO articles (brief_date, topic_id, source_name, title, url, excerpt, published_at, fetched_at, meta_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(brief_date, topic_id, url) DO NOTHING`,
		a.BriefDate, a.TopicID, a.SourceName, a.Title, a.URL, a.Excerpt, pub, now, a.MetaJSON)
	if err != nil {
		return 0, err
	}
	var id int64
	err = s.db.QueryRowContext(ctx, `
		SELECT id FROM articles WHERE brief_date = ? AND topic_id = ? AND url = ?`,
		a.BriefDate, a.TopicID, a.URL).Scan(&id)
	return id, err
}

// HasSummary reports whether a completed summary exists for (articleID, lang).
func (s *Store) HasSummary(ctx context.Context, articleID int64, lang string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM article_summaries WHERE article_id = ? AND lang = ? AND status = 'ok'`,
		articleID, lang).Scan(&n)
	return n > 0, err
}

// SaveSummary stores a centrally cached localized title+summary for an article.
func (s *Store) SaveSummary(ctx context.Context, articleID int64, lang, title, summary, status string) error {
	if status == "" {
		status = "ok"
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO article_summaries (article_id, lang, title, summary, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(article_id, lang) DO UPDATE SET
			title = excluded.title,
			summary = excluded.summary,
			status = excluded.status,
			created_at = excluded.created_at`,
		articleID, lang, title, summary, status, time.Now().UTC().Format(time.RFC3339))
	return err
}

type articleMeta struct {
	CVE        string `json:"cve,omitempty"`
	Ransomware bool   `json:"ransomware,omitempty"`
}

// ListBriefArticles returns up to limit articles for (date, topicID) hydrated
// with the user's preferred language summary (falling back to EN or RSS excerpt)
// plus the user's read and bookmark flags.
func (s *Store) ListBriefArticles(ctx context.Context, uid, date, topicID, lang string, limit int) ([]LocalizedArticle, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.id, a.brief_date, a.topic_id, a.source_name,
		       COALESCE(NULLIF(s_pref.title, ''), NULLIF(s_en.title, ''), a.title) AS disp_title,
		       a.url,
		       COALESCE(NULLIF(s_pref.summary, ''), NULLIF(s_en.summary, ''), a.excerpt) AS disp_summary,
		       a.published_at, a.meta_json,
		       CASE WHEN r.article_id IS NOT NULL THEN 1 ELSE 0 END AS is_read,
		       CASE WHEN b.article_id IS NOT NULL THEN 1 ELSE 0 END AS is_bookmarked
		FROM articles a
		LEFT JOIN article_summaries s_pref ON s_pref.article_id = a.id AND s_pref.lang = ?
		LEFT JOIN article_summaries s_en   ON s_en.article_id = a.id AND s_en.lang = 'en'
		LEFT JOIN user_reads r     ON r.article_id = a.id AND r.uid = ?
		LEFT JOIN user_bookmarks b ON b.article_id = a.id AND b.uid = ?
		WHERE a.brief_date = ? AND a.topic_id = ?
		ORDER BY a.id ASC
		LIMIT ?`,
		lang, uid, uid, date, topicID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []LocalizedArticle
	for rows.Next() {
		var item LocalizedArticle
		var pubStr, metaStr string
		var isRead, isSaved int
		if err := rows.Scan(
			&item.ID, &item.BriefDate, &item.TopicID, &item.SourceName,
			&item.Title, &item.OriginalURL, &item.Summary, &pubStr, &metaStr,
			&isRead, &isSaved,
		); err != nil {
			return nil, err
		}
		item.PublishedAt, _ = time.Parse(time.RFC3339, pubStr)
		item.IsRead = isRead != 0
		item.IsBookmarked = isSaved != 0
		var m articleMeta
		if err := json.Unmarshal([]byte(metaStr), &m); err == nil {
			item.CVE = m.CVE
			item.Ransomware = m.Ransomware
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// GetLocalizedArticle fetches a single article hydrated for lang (used when creating a bookmark snapshot).
func (s *Store) GetLocalizedArticle(ctx context.Context, articleID int64, lang string) (LocalizedArticle, error) {
	var item LocalizedArticle
	var pubStr, metaStr string
	err := s.db.QueryRowContext(ctx, `
		SELECT a.id, a.brief_date, a.topic_id, a.source_name,
		       COALESCE(NULLIF(s_pref.title, ''), NULLIF(s_en.title, ''), a.title),
		       a.url,
		       COALESCE(NULLIF(s_pref.summary, ''), NULLIF(s_en.summary, ''), a.excerpt),
		       a.published_at, a.meta_json
		FROM articles a
		LEFT JOIN article_summaries s_pref ON s_pref.article_id = a.id AND s_pref.lang = ?
		LEFT JOIN article_summaries s_en   ON s_en.article_id = a.id AND s_en.lang = 'en'
		WHERE a.id = ?`, lang, articleID).Scan(
		&item.ID, &item.BriefDate, &item.TopicID, &item.SourceName,
		&item.Title, &item.OriginalURL, &item.Summary, &pubStr, &metaStr,
	)
	if err != nil {
		return LocalizedArticle{}, err
	}
	item.PublishedAt, _ = time.Parse(time.RFC3339, pubStr)
	return item, nil
}

// AvailableBriefDates returns distinct brief dates (newest first) up to limit.
func (s *Store) AvailableBriefDates(ctx context.Context, limit int) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT d FROM (
			SELECT brief_date AS d FROM articles
			UNION
			SELECT date AS d FROM weather_days
		) ORDER BY d DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// SetArticleRead marks or unmarks an article as read for a single user.
func (s *Store) SetArticleRead(ctx context.Context, uid string, articleID int64, read bool) error {
	if !read {
		_, err := s.db.ExecContext(ctx, `DELETE FROM user_reads WHERE uid = ? AND article_id = ?`, uid, articleID)
		return err
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO user_reads (uid, article_id, read_at) VALUES (?, ?, ?)
		ON CONFLICT(uid, article_id) DO UPDATE SET read_at = excluded.read_at`,
		uid, articleID, time.Now().UTC().Format(time.RFC3339))
	return err
}

// SaveBookmark persists a bookmark snapshot for a user (survives 30-day pruning).
func (s *Store) SaveBookmark(ctx context.Context, uid string, a LocalizedArticle) error {
	snap := Bookmark{
		ArticleID:   a.ID,
		SavedAt:     time.Now().UTC(),
		BriefDate:   a.BriefDate,
		TopicID:     a.TopicID,
		SourceName:  a.SourceName,
		Title:       a.Title,
		URL:         a.OriginalURL,
		Summary:     a.Summary,
		PublishedAt: a.PublishedAt,
	}
	b, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO user_bookmarks (uid, article_id, saved_at, snapshot_json)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(uid, article_id) DO UPDATE SET snapshot_json = excluded.snapshot_json, saved_at = excluded.saved_at`,
		uid, a.ID, snap.SavedAt.Format(time.RFC3339), string(b))
	return err
}

// DeleteBookmark removes a bookmark for a user.
func (s *Store) DeleteBookmark(ctx context.Context, uid string, articleID int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM user_bookmarks WHERE uid = ? AND article_id = ?`, uid, articleID)
	return err
}

// ListBookmarks returns all saved articles for a user, newest saved first.
func (s *Store) ListBookmarks(ctx context.Context, uid string) ([]Bookmark, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT snapshot_json FROM user_bookmarks WHERE uid = ? ORDER BY saved_at DESC`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Bookmark{}
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var b Bookmark
		if err := json.Unmarshal([]byte(raw), &b); err == nil {
			out = append(out, b)
		}
	}
	return out, rows.Err()
}

// ErrPushSubscriptionOwned indicates that a push endpoint belongs to another user.
var ErrPushSubscriptionOwned = errors.New("push endpoint already registered")

// UpsertPushSubscription saves a browser Web Push subscription for uid.
func (s *Store) UpsertPushSubscription(ctx context.Context, uid, endpoint, p256dh, authKey, ua string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	result, err := s.db.ExecContext(ctx, `
		INSERT INTO push_subscriptions (uid, endpoint, p256dh, auth, user_agent, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(endpoint) DO UPDATE SET
			p256dh = excluded.p256dh,
			auth = excluded.auth,
			user_agent = excluded.user_agent
		WHERE push_subscriptions.uid = excluded.uid`,
		uid, endpoint, p256dh, authKey, ua, now)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err == nil && changed == 0 {
		return ErrPushSubscriptionOwned
	}
	return err
}

// DeletePushSubscription removes a subscription owned by uid.
func (s *Store) DeletePushSubscription(ctx context.Context, uid, endpoint string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE uid = ? AND endpoint = ?`, uid, endpoint)
	return err
}

// SetPushEnabled toggles the user's daily morning push schedule without altering other settings.
func (s *Store) SetPushEnabled(ctx context.Context, uid string, enabled bool) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx, `UPDATE users SET push_enabled = ?, updated_at = ? WHERE uid = ?`, boolInt(enabled), now, uid)
	return err
}

// DeleteExpiredPushSubscription removes the subscription used for a send that returned 404 or 410.
func (s *Store) DeleteExpiredPushSubscription(ctx context.Context, sub PushSub) error {
	_, err := s.db.ExecContext(ctx, `
		DELETE FROM push_subscriptions WHERE id = ? AND uid = ? AND p256dh = ? AND auth = ?`,
		sub.ID, sub.UID, sub.P256dh, sub.Auth)
	return err
}

// ListPushSubscriptions returns all push devices registered to uid.
func (s *Store) ListPushSubscriptions(ctx context.Context, uid string) ([]PushSub, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, uid, endpoint, p256dh, auth, user_agent, last_sent_date
		FROM push_subscriptions WHERE uid = ?`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PushSub
	for rows.Next() {
		var p PushSub
		if err := rows.Scan(&p.ID, &p.UID, &p.Endpoint, &p.P256dh, &p.Auth, &p.UserAgent, &p.LastSentDate); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ListDuePushUsers returns users with push enabled at pushTime ("HH:MM") who
// have at least one subscription not yet sent today.
func (s *Store) ListDuePushUsers(ctx context.Context, pushTime, today string) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT u.uid
		FROM users u
		JOIN push_subscriptions ps ON ps.uid = u.uid
		WHERE u.push_enabled = 1 AND u.push_time = ? AND ps.last_sent_date != ?`,
		pushTime, today)
	if err != nil {
		return nil, err
	}
	var uids []string
	for rows.Next() {
		var uid string
		if err := rows.Scan(&uid); err != nil {
			rows.Close()
			return nil, err
		}
		uids = append(uids, uid)
	}
	rows.Close()

	var users []User
	for _, uid := range uids {
		u, err := s.GetUser(ctx, uid)
		if err == nil {
			users = append(users, u)
		}
	}
	return users, nil
}

// MarkPushSent records today's date so a device isn't notified twice on the same day.
func (s *Store) MarkPushSent(ctx context.Context, subID int64, date string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE push_subscriptions SET last_sent_date = ? WHERE id = ?`, date, subID)
	return err
}

// GetHaikuCalls returns how many Haiku API calls have been made on date (YYYY-MM-DD).
func (s *Store) GetHaikuCalls(ctx context.Context, date string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT call_count FROM haiku_usage WHERE date = ?`, date).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return n, err
}

// IncrementHaikuCalls atomically increments the daily Haiku call counter and returns the new total.
func (s *Store) IncrementHaikuCalls(ctx context.Context, date string) (int, error) {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO haiku_usage (date, call_count) VALUES (?, 1)
		ON CONFLICT(date) DO UPDATE SET call_count = call_count + 1`, date)
	if err != nil {
		return 0, err
	}
	return s.GetHaikuCalls(ctx, date)
}

// GetKV reads a string value from the kv table.
func (s *Store) GetKV(ctx context.Context, key string) (string, bool, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM kv WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return v, err == nil, err
}

// SetKV writes a string value into the kv table.
func (s *Store) SetKV(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO kv (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// RecordBriefRun records the start/completion of a daily brief fetch run.
func (s *Store) RecordBriefRun(ctx context.Context, date, status, notes string, startedAt time.Time, finished bool) error {
	fin := ""
	if finished {
		fin = time.Now().UTC().Format(time.RFC3339)
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO brief_runs (date, started_at, finished_at, status, notes)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(date) DO UPDATE SET
			finished_at = excluded.finished_at,
			status = excluded.status,
			notes = excluded.notes`,
		date, startedAt.UTC().Format(time.RFC3339), fin, status, notes)
	return err
}

// PruneOlderThan deletes weather_days and articles older than cutoffDate (YYYY-MM-DD).
// user_bookmarks snapshots are NOT deleted so saved articles persist indefinitely.
func (s *Store) PruneOlderThan(ctx context.Context, cutoffDate string) (int64, error) {
	res1, err := s.db.ExecContext(ctx, `DELETE FROM weather_days WHERE date < ?`, cutoffDate)
	if err != nil {
		return 0, err
	}
	res2, err := s.db.ExecContext(ctx, `DELETE FROM articles WHERE brief_date < ?`, cutoffDate)
	if err != nil {
		return 0, err
	}
	_, _ = s.db.ExecContext(ctx, `DELETE FROM haiku_usage WHERE date < ?`, cutoffDate)
	n1, _ := res1.RowsAffected()
	n2, _ := res2.RowsAffected()
	return n1 + n2, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
