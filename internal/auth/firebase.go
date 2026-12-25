// Package auth verifies Firebase ID tokens (RS256) using Google's public X.509
// signing certificates, enforces email_verified == true, and applies an optional
// email allowlist. No Firebase CLI or service account JSON file is required.
package auth

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/sync/singleflight"
)

const (
	firebaseCertsURL     = "https://www.googleapis.com/robot/v1/metadata/x509/securetoken@system.gserviceaccount.com"
	defaultForceCooldown = 60 * time.Second
	authTimeLeeway       = 30 * time.Second
)

var (
	ErrUnauthenticated = errors.New("unauthenticated")
	ErrEmailUnverified = errors.New("email not verified")
	ErrNotAllowed      = errors.New("email not allowed")
)

// Identity is the verified caller derived from a Firebase ID token.
type Identity struct {
	UID           string
	Email         string
	EmailVerified bool
	Name          string
}

// Verifier verifies a raw bearer token and returns the authenticated Identity.
type Verifier interface {
	Verify(ctx context.Context, rawToken string) (Identity, error)
}

// FirebaseOption configures a FirebaseVerifier.
type FirebaseOption func(*FirebaseVerifier)

// WithOpenSignup permits any email-verified user in the Firebase project when
// allowedEmails is empty. By default, an empty allowlist fails closed.
func WithOpenSignup(allow bool) FirebaseOption {
	return func(v *FirebaseVerifier) { v.allowOpenSignup = allow }
}

// FirebaseVerifier validates Firebase Authentication ID tokens against Google's
// public X.509 certificates without requiring a service account key.
type FirebaseVerifier struct {
	projectID       string
	certsURL        string
	httpClient      *http.Client
	allowedEmails   map[string]bool // normalized lowercase
	allowOpenSignup bool
	forceCooldown   time.Duration

	mu               sync.RWMutex
	keys             map[string]*rsa.PublicKey
	expiresAt        time.Time
	lastForceRefresh time.Time
	refreshGroup     singleflight.Group
	nowFunc          func() time.Time
}

// NewFirebaseVerifier builds a verifier for a Firebase project.
// allowedEmails is the list of permitted email addresses (case-insensitive).
// When allowedEmails is empty, verification fails closed unless WithOpenSignup(true) is passed.
func NewFirebaseVerifier(projectID string, allowedEmails []string, opts ...FirebaseOption) *FirebaseVerifier {
	allow := make(map[string]bool, len(allowedEmails))
	for _, e := range allowedEmails {
		e = strings.ToLower(strings.TrimSpace(e))
		if e != "" {
			allow[e] = true
		}
	}
	v := &FirebaseVerifier{
		projectID:     strings.TrimSpace(projectID),
		certsURL:      firebaseCertsURL,
		httpClient:    &http.Client{Timeout: 10 * time.Second},
		allowedEmails: allow,
		forceCooldown: defaultForceCooldown,
		nowFunc:       time.Now,
	}
	for _, o := range opts {
		o(v)
	}
	return v
}

type firebaseClaims struct {
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	AuthTime      int64  `json:"auth_time"`
	jwt.RegisteredClaims
}

// Verify validates signature, audience, issuer, timestamps, subject, email_verified,
// and email allowlist.
func (v *FirebaseVerifier) Verify(ctx context.Context, rawToken string) (Identity, error) {
	if v.projectID == "" {
		return Identity{}, fmt.Errorf("%w: firebase project id not configured", ErrUnauthenticated)
	}
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return Identity{}, ErrUnauthenticated
	}

	keys, err := v.getKeys(ctx)
	if err != nil {
		return Identity{}, fmt.Errorf("auth: fetch signing keys: %w", err)
	}

	claims := &firebaseClaims{}
	issuer := "https://securetoken.google.com/" + v.projectID
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}),
		jwt.WithAudience(v.projectID),
		jwt.WithIssuer(issuer),
		jwt.WithTimeFunc(v.nowFunc),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
	)

	token, err := parser.ParseWithClaims(rawToken, claims, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		if kid == "" {
			return nil, errors.New("missing kid header")
		}
		if pub, ok := keys[kid]; ok {
			return pub, nil
		}
		// Refresh once on unknown kid (subject to singleflight + cooldown) in case Google rotated keys early.
		refreshed, rerr := v.refreshKeys(ctx, true)
		if rerr != nil {
			return nil, rerr
		}
		if pub, ok := refreshed[kid]; ok {
			return pub, nil
		}
		return nil, errors.New("unknown signing key")
	})
	if err != nil || !token.Valid {
		return Identity{}, fmt.Errorf("%w: invalid token", ErrUnauthenticated)
	}
	if claims.IssuedAt == nil {
		return Identity{}, fmt.Errorf("%w: missing iat claim", ErrUnauthenticated)
	}
	now := v.nowFunc()
	if claims.AuthTime <= 0 || time.Unix(claims.AuthTime, 0).After(now.Add(authTimeLeeway)) {
		return Identity{}, fmt.Errorf("%w: invalid auth_time claim", ErrUnauthenticated)
	}
	if claims.Subject == "" || len(claims.Subject) > 128 {
		return Identity{}, fmt.Errorf("%w: invalid subject", ErrUnauthenticated)
	}
	if !claims.EmailVerified {
		return Identity{}, ErrEmailUnverified
	}
	email := strings.ToLower(strings.TrimSpace(claims.Email))
	if email == "" {
		return Identity{}, ErrEmailUnverified
	}
	if len(v.allowedEmails) > 0 {
		if !v.allowedEmails[email] {
			return Identity{}, ErrNotAllowed
		}
	} else if !v.allowOpenSignup {
		return Identity{}, ErrNotAllowed
	}

	return Identity{
		UID:           claims.Subject,
		Email:         email,
		EmailVerified: true,
		Name:          strings.TrimSpace(claims.Name),
	}, nil
}

func (v *FirebaseVerifier) getKeys(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	v.mu.RLock()
	if len(v.keys) > 0 && v.nowFunc().Before(v.expiresAt) {
		k := v.keys
		v.mu.RUnlock()
		return k, nil
	}
	v.mu.RUnlock()
	return v.refreshKeys(ctx, false)
}

var maxAgeRe = regexp.MustCompile(`max-age=(\d+)`)

func (v *FirebaseVerifier) refreshKeys(ctx context.Context, forced bool) (map[string]*rsa.PublicKey, error) {
	if forced {
		v.mu.RLock()
		if len(v.keys) > 0 && !v.lastForceRefresh.IsZero() && v.nowFunc().Sub(v.lastForceRefresh) < v.forceCooldown {
			k := v.keys
			v.mu.RUnlock()
			return k, nil
		}
		v.mu.RUnlock()
	}

	res, err, _ := v.refreshGroup.Do("certs", func() (any, error) {
		if forced {
			v.mu.Lock()
			now := v.nowFunc()
			if len(v.keys) > 0 && !v.lastForceRefresh.IsZero() && now.Sub(v.lastForceRefresh) < v.forceCooldown {
				k := v.keys
				v.mu.Unlock()
				return k, nil
			}
			v.lastForceRefresh = now
			v.mu.Unlock()
		}

		// Use a detached bounded context inside singleflight so one cancelled caller
		// does not abort a shared certificate refresh for other concurrent callers.
		fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		return v.fetchCerts(fctx)
	})
	if err != nil {
		return nil, err
	}
	return res.(map[string]*rsa.PublicKey), nil
}

func (v *FirebaseVerifier) fetchCerts(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.certsURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := v.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("certs endpoint returned %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if err != nil {
		return nil, err
	}
	var raw map[string]string
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	parsed := make(map[string]*rsa.PublicKey, len(raw))
	for kid, certPEM := range raw {
		block, _ := pem.Decode([]byte(certPEM))
		if block == nil {
			continue
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			continue
		}
		if pub, ok := cert.PublicKey.(*rsa.PublicKey); ok {
			parsed[kid] = pub
		}
	}
	if len(parsed) == 0 {
		return nil, errors.New("no valid RSA certificates parsed")
	}

	ttl := 1 * time.Hour
	if m := maxAgeRe.FindStringSubmatch(resp.Header.Get("Cache-Control")); len(m) == 2 {
		if secs, err := strconv.Atoi(m[1]); err == nil && secs > 60 {
			ttl = time.Duration(secs) * time.Second
		}
	}

	v.mu.Lock()
	v.keys = parsed
	v.expiresAt = v.nowFunc().Add(ttl)
	v.mu.Unlock()
	return parsed, nil
}
