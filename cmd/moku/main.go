// Command moku runs the moku morning brief PWA server, daily news/weather
// fetcher, Web Push scheduler, and SQLite backup tool.
//
// Usage:
//
//	moku serve          # run HTTP server + daily scheduler (default)
//	moku fetch-now      # run today's 06:00 weather + news batch immediately
//	moku healthcheck    # check the default HTTP server from inside the container
//	moku backup         # run one atomic SQLite backup into MOKU_BACKUP_DIR
//	moku backup --loop  # run nightly SQLite backup loop (for TrueNAS backup sidecar)
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"moku/internal/auth"
	"moku/internal/cwa"
	"moku/internal/db"
	"moku/internal/fetch"
	"moku/internal/hn"
	"moku/internal/pipeline"
	"moku/internal/push"
	"moku/internal/scheduler"
	"moku/internal/server"
	"moku/internal/summarize"
)

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return def
	}
	return n
}

func main() {
	cmd := "serve"
	args := os.Args[1:]
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd = args[0]
		args = args[1:]
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var err error
	switch cmd {
	case "serve":
		err = runServe(ctx, args)
	case "fetch-now":
		err = runFetchNow(ctx, args)
	case "healthcheck":
		err = runHealthcheck(ctx)
	case "backup":
		err = runBackup(ctx, args)
	default:
		err = fmt.Errorf("unknown subcommand %q (expected serve, fetch-now, healthcheck, or backup)", cmd)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func runHealthcheck(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:8787/health", nil)
	if err != nil {
		return err
	}
	client := http.Client{
		Timeout: 4 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthcheck: HTTP %d", resp.StatusCode)
	}
	return nil
}

func openStore() (*db.Store, error) {
	dbPath := env("MOKU_DB_PATH", "/data/moku.db")
	return db.Open(dbPath)
}

func buildPipeline(store *db.Store) *pipeline.Runner {
	var cwaClient pipeline.CWAClient
	if key := env("CWA_API_KEY", ""); key != "" {
		cwaClient = cwa.NewClient(key)
	} else {
		log.Printf("moku: CWA_API_KEY not set — weather updates disabled")
	}

	var sumClient pipeline.Summarizer
	if key := env("ANTHROPIC_API_KEY", ""); key != "" {
		model := env("MOKU_NEWS_MODEL", env("NEWS_MODEL", "claude-haiku-5-5"))
		sumClient = summarize.New(key, model)
	} else {
		log.Printf("moku: ANTHROPIC_API_KEY not set — using RSS excerpts without Haiku")
	}

	return &pipeline.Runner{
		Store:           store,
		CWA:             cwaClient,
		Fetcher:         fetch.New(),
		HN:              hn.New(),
		Summarizer:      sumClient,
		HaikuDailyLimit: envInt("MOKU_HAIKU_DAILY_LIMIT", 200),
		RetentionDays:   envInt("MOKU_RETENTION_DAYS", 30),
		Logf:            log.Printf,
	}
}

func loadOrCreateVAPID(ctx context.Context, store *db.Store) (push.Keys, error) {
	sub := env("MOKU_VAPID_SUBJECT", "https://github.com/MSKWKR/morningbrief")
	pub := env("MOKU_VAPID_PUBLIC_KEY", "")
	priv := env("MOKU_VAPID_PRIVATE_KEY", "")
	if pub != "" && priv != "" {
		return push.Keys{PublicKey: pub, PrivateKey: priv, Subject: sub}, nil
	}
	dbPub, ok1, err := store.GetKV(ctx, "vapid_public_key")
	if err != nil {
		return push.Keys{}, err
	}
	dbPriv, ok2, err := store.GetKV(ctx, "vapid_private_key")
	if err != nil {
		return push.Keys{}, err
	}
	if ok1 && ok2 && dbPub != "" && dbPriv != "" {
		return push.Keys{PublicKey: dbPub, PrivateKey: dbPriv, Subject: sub}, nil
	}
	keys, err := push.GenerateKeys(sub)
	if err != nil {
		return push.Keys{}, err
	}
	if err := store.SetKV(ctx, "vapid_public_key", keys.PublicKey); err != nil {
		return push.Keys{}, err
	}
	if err := store.SetKV(ctx, "vapid_private_key", keys.PrivateKey); err != nil {
		return push.Keys{}, err
	}
	log.Printf("moku: generated and stored new VAPID keypair in SQLite")
	return keys, nil
}

func runServe(ctx context.Context, args []string) error {
	fsFlags := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fsFlags.String("addr", env("MOKU_ADDR", ":8787"), "listen address")
	staticDir := fsFlags.String("static", env("MOKU_STATIC_DIR", "/app/web"), "directory of built PWA static files")
	_ = fsFlags.Parse(args)

	store, err := openStore()
	if err != nil {
		return err
	}
	defer store.Close()

	vapidKeys, err := loadOrCreateVAPID(ctx, store)
	if err != nil {
		return err
	}
	pushSender := push.NewSender(vapidKeys)

	var allowed []string
	for _, e := range strings.Split(env("MOKU_ALLOWED_EMAILS", ""), ",") {
		if e = strings.TrimSpace(e); e != "" {
			allowed = append(allowed, e)
		}
	}
	openSignup := strings.EqualFold(env("MOKU_ALLOW_OPEN_SIGNUP", ""), "true")
	if len(allowed) == 0 {
		if openSignup {
			log.Printf("moku: WARNING MOKU_ALLOW_OPEN_SIGNUP=true with empty MOKU_ALLOWED_EMAILS — any email-verified Firebase user can sign in")
		} else {
			log.Printf("moku: MOKU_ALLOWED_EMAILS is empty — failing closed (set MOKU_ALLOWED_EMAILS or MOKU_ALLOW_OPEN_SIGNUP=true)")
		}
	}
	projectID := env("FIREBASE_PROJECT_ID", "")
	verifier := auth.NewFirebaseVerifier(projectID, allowed, auth.WithOpenSignup(openSignup))

	var staticFS fs.FS
	if info, err := os.Stat(*staticDir); err == nil && info.IsDir() {
		staticFS = os.DirFS(*staticDir)
	} else {
		log.Printf("moku: static dir %s not found; running API-only", *staticDir)
	}

	srv := server.New(server.Config{
		Store:    store,
		Verifier: verifier,
		Push:     pushSender,
		FirebaseClient: server.FirebaseClientConfig{
			APIKey:            env("FIREBASE_API_KEY", ""),
			AuthDomain:        env("FIREBASE_AUTH_DOMAIN", ""),
			ProjectID:         projectID,
			AppID:             env("FIREBASE_APP_ID", ""),
			MessagingSenderID: env("FIREBASE_MESSAGING_SENDER_ID", ""),
		},
		StaticFS:            staticFS,
		TrustForwardedProto: strings.EqualFold(env("MOKU_TRUST_FORWARDED_PROTO", ""), "true"),
		Logf:                log.Printf,
	})

	sched := &scheduler.Scheduler{
		Store:    store,
		Pipeline: buildPipeline(store),
		Push:     pushSender,
		FetchAt:  env("MOKU_FETCH_TIME", "06:00"),
		PruneAt:  env("MOKU_PRUNE_TIME", "03:00"),
		Logf:     log.Printf,
	}
	go sched.Run(ctx)

	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           srv,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shCtx)
	}()

	log.Printf("moku: listening on %s", *addr)
	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func runFetchNow(ctx context.Context, args []string) error {
	fsFlags := flag.NewFlagSet("fetch-now", flag.ExitOnError)
	dateFlag := fsFlags.String("date", "", "override YYYY-MM-DD (Asia/Taipei)")
	_ = fsFlags.Parse(args)

	store, err := openStore()
	if err != nil {
		return err
	}
	defer store.Close()

	tz, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		tz = time.FixedZone("CST", 8*3600)
	}
	now := time.Now().In(tz)
	if *dateFlag != "" {
		if now, err = time.ParseInLocation("2006-01-02", *dateFlag, tz); err != nil {
			return err
		}
	}
	res, err := buildPipeline(store).RunDaily(ctx, now)
	if err != nil {
		return err
	}
	log.Printf("fetch-now complete: date=%s weather=%d articles=%d summaries=%d haiku_limit_hit=%v",
		res.Date, res.WeatherFetched, res.ArticlesSaved, res.Summaries, res.HaikuLimitHit)
	return nil
}

func runBackup(ctx context.Context, args []string) error {
	fsFlags := flag.NewFlagSet("backup", flag.ExitOnError)
	loop := fsFlags.Bool("loop", false, "run nightly backup loop")
	dir := fsFlags.String("dir", env("MOKU_BACKUP_DIR", "/backups"), "backup output directory")
	hour := fsFlags.Int("hour", envInt("MOKU_BACKUP_HOUR", 3), "hour of day (Asia/Taipei) to back up in loop mode")
	keep := fsFlags.Int("keep", envInt("MOKU_BACKUP_KEEP", 14), "number of backups to retain")
	_ = fsFlags.Parse(args)

	doOne := func() error {
		store, err := openStore()
		if err != nil {
			return err
		}
		defer store.Close()
		tz, _ := time.LoadLocation("Asia/Taipei")
		if tz == nil {
			tz = time.FixedZone("CST", 8*3600)
		}
		name := fmt.Sprintf("moku-%s.db", time.Now().In(tz).Format("2006-01-02_150405"))
		dst := filepath.Join(*dir, name)
		if err := store.BackupTo(ctx, dst); err != nil {
			return err
		}
		log.Printf("backup: wrote %s", dst)
		pruneBackups(*dir, *keep)
		return nil
	}

	if !*loop {
		return doOne()
	}

	tz, _ := time.LoadLocation("Asia/Taipei")
	if tz == nil {
		tz = time.FixedZone("CST", 8*3600)
	}
	lastDate := ""
	log.Printf("backup: loop active (hour=%02d:00 Asia/Taipei, keep=%d, dir=%s)", *hour, *keep, *dir)
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case t := <-ticker.C:
			local := t.In(tz)
			today := local.Format("2006-01-02")
			if local.Hour() == *hour && local.Minute() == 0 && lastDate != today {
				lastDate = today
				if err := doOne(); err != nil {
					log.Printf("backup: failed: %v", err)
				}
			}
		}
	}
}

func pruneBackups(dir string, keep int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "moku-") && strings.HasSuffix(e.Name(), ".db") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	if len(names) <= keep {
		return
	}
	for _, old := range names[:len(names)-keep] {
		_ = os.Remove(filepath.Join(dir, old))
	}
}
