# moku

A calm, multi-user personal morning brief PWA (rebranded from `morningbrief`), designed to run privately on TrueNAS behind Tailscale Serve.

Every morning at **06:00 (Asia/Taipei)**, `moku` gathers CWA (中央氣象署) weather forecasts and vetted English news feeds, uses **Claude Haiku** to summarize (and translate into Taiwan Traditional Chinese for `zh-TW` readers), and delivers native OS-level **Web Push notifications** at each user's chosen morning time (default **07:00**).

## Features

- **Multi-user isolation**: Firebase Authentication uses email and password with enforced email verification. The server requires `MOKU_ALLOWED_EMAILS` by default. Set `MOKU_ALLOW_OPEN_SIGNUP=true` with an empty allowlist to accept every email-verified account in the Firebase project. Every user has their own isolated language (`English` / `繁體中文`), weather district(s), subscribed topics & display order, brief length (`Compact 3 / Standard 5 / Deep 8`), text size (`標準 / 大 / 特大`), light/dark theme, read state, bookmarks (preserved past 30 days), and push notification time.
- **CWA weather & clothing advice**: Per-user Taiwan city/district selector (all 22 cities/counties, 368 districts) with 30-day history comparison and localized English / 繁體中文 "what to wear" guidance.
- **Vetted English-only news catalog**: 8 standard categories (*Taiwan, World, Business & Markets, Tech & AI, Cybersecurity, Science & Health, Sports, Culture & Lifestyle*) backed strictly by open, plain-HTTP, `robots.txt`-compliant outlets (Taipei Times, BBC, The Guardian, MarketWatch, CNBC Tech, Hacker News, Ars Technica, CISA KEV, The Hacker News, Krebs on Security, STAT, BioPharma Dive).
- **Token-smart Haiku caching & cost guardrail**: Only fetches topics with ≥1 subscriber, only summarizes languages actively used by subscribers of each topic, caches summaries centrally per `(article, language)`, never translates for English users, and enforces `MOKU_HAIKU_DAILY_LIMIT` (default `200`).
- **Native-feeling PWA notifications**: RFC 8291 / VAPID Web Push (auto-generated and stored in SQLite if not set in `.env`), working on Android and iOS 16.4+ (via Share → Add to Home Screen).
- **GitHub Pages prototype**: `npm run build:demo` builds the real PWA with an in-browser mock backend (`web/src/demo.ts`), zero real Firebase keys or API secrets, and `<meta name="robots" content="noindex">`.

## Architecture

| Path | Role |
|---|---|
| `cmd/moku/` | Single static Go binary (`serve`, `fetch-now`, `backup`, `healthcheck`) |
| `internal/cwa`, `weather`, `advice` | CWA 3-day township forecast, 368 Taiwan districts, EN/繁體中文 clothing advice |
| `internal/catalog`, `feed`, `fetch`, `digest`, `hn`, `sanitize`, `summarize` | Vetted topic catalog, RSS 2.0/1.0-RDF/Atom parser, SSRF + `robots.txt` fetcher, prompt-injection-hardened Claude Haiku client |
| `internal/db`, `auth`, `push`, `pipeline`, `scheduler`, `server` | Pure-Go SQLite (WAL), Firebase RS256 ID token verifier, VAPID Web Push, 06:00 batch runner, minute-tick scheduler, HTTP API |
| `web/` | Vite + React + TypeScript PWA with a service worker for app assets and Web Push. Loading a brief or profile requires a connection. |
| `truenas.yaml`, `compose.yaml`, `Dockerfile` | Non-root (`10001:10001`), read-only container deployment with nightly SQLite backup and a Tailscale Serve sidecar. The Moku image contains the static app, web assets, and TLS certificates. |

## Setup

### 1. Firebase Authentication (no Firebase CLI needed)

1. In [Firebase Console](https://console.firebase.google.com/), create a project and add a **Web App**.
2. Go to **Authentication → Sign-in method** and enable **Email/Password**.
3. Go to **Authentication → Settings → Authorized domains** and add your Tailscale hostname (e.g. `moku.<tailnet>.ts.net`).
4. Copy the public web app fields (`FIREBASE_API_KEY`, `FIREBASE_AUTH_DOMAIN`, `FIREBASE_PROJECT_ID`, `FIREBASE_APP_ID`, `FIREBASE_MESSAGING_SENDER_ID`) into your private `.env` or `truenas.yaml`.

### 2. TrueNAS Deployment

On your TrueNAS host:

```sh
mkdir -p /mnt/<pool>/apps/moku/db /mnt/<pool>/apps/moku/backups
chown 10001:10001 /mnt/<pool>/apps/moku/db /mnt/<pool>/apps/moku/backups
chmod 700 /mnt/<pool>/apps/moku/db /mnt/<pool>/apps/moku/backups
```

Copy `truenas.yaml.example` to `truenas.yaml` (gitignored). Use the full image reference from the successful publish run’s **TrueNAS image** summary and fill in the remaining placeholders. Install via TrueNAS **Apps → Discover Apps → Install via YAML**. For upgrades, set both the `moku` and `backup` services to the same new image reference. The example uses a YAML alias to keep them in sync.

The TrueNAS example uses private Tailscale Serve, keeps Funnel disabled, and publishes no Moku port on the host. Its `MOKU_ALLOW_OPEN_SIGNUP: "true"` lets anyone who can reach the app sign in with an email-verified account in your Firebase project. For an existing private deployment, add that setting and remove `MOKU_ALLOWED_EMAILS` from the `moku` service environment. A populated allowlist still restricts access to the listed emails.

Moku writes new SQLite backups with owner-only file permissions. Backups include the VAPID signing key if Moku generated and stored it in the database. Encrypt copies before moving them off the pool. For a new installation, set `MOKU_VAPID_PUBLIC_KEY` and `MOKU_VAPID_PRIVATE_KEY` together to supply the signing key outside SQLite. Existing databases and backups can still contain an earlier stored key. Changing the key pair requires browsers to subscribe again.

On each iPhone:
1. Ensure Tailscale is connected.
2. Open `https://moku.<tailnet>.ts.net/` in Safari → **Share → Add to Home Screen**.
3. Open `moku` from the Home Screen icon, sign up, click the verification link in your email, and enable notifications in **Settings**.

## Development

```sh
# Go backend tests
go vet ./...
go test ./...

# Run backend locally
cp .env.example .env
go run ./cmd/moku serve -addr :8787

# Frontend tests, production build, and GitHub Pages demo build
cd web
npm ci
npm test
npm run build
npm run build:demo
```

## CI / CD

- **GitHub Pages (`.github/workflows/pages.yml`)**: Automatically builds `web/dist-demo` (mock data only, zero secrets) and deploys to GitHub Pages on pushes to `main`.
- **Docker Hub (`.github/workflows/docker-publish.yml`)** runs Go and frontend tests, audits Go modules with govulncheck and npm dependencies at moderate severity or higher, then runs Trivy on the built image. Trivy blocks `MEDIUM`, `HIGH`, and `CRITICAL` findings, including unfixed ones. On `main`, the workflow pushes the scanned image as `latest` and `sha-<commit>` and prints its digest for TrueNAS.
