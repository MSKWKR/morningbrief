package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func makeTestCert(t *testing.T) (*rsa.PrivateKey, string) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "firebase-test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	return priv, string(pemBytes)
}

func signToken(t *testing.T, priv *rsa.PrivateKey, kid string, claims firebaseClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = kid
	s, err := tok.SignedString(priv)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestFirebaseVerifierValidAndEnforcement(t *testing.T) {
	priv, certPEM := makeTestCert(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_ = json.NewEncoder(w).Encode(map[string]string{"kid1": certPEM})
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	baseClaims := func() firebaseClaims {
		return firebaseClaims{
			Email:         "Alice@Example.com",
			EmailVerified: true,
			Name:          "Alice",
			AuthTime:      now.Add(-10 * time.Minute).Unix(),
			RegisteredClaims: jwt.RegisteredClaims{
				Issuer:    "https://securetoken.google.com/moku-prod",
				Audience:  jwt.ClaimStrings{"moku-prod"},
				Subject:   "uid-alice",
				IssuedAt:  jwt.NewNumericDate(now.Add(-5 * time.Minute)),
				ExpiresAt: jwt.NewNumericDate(now.Add(55 * time.Minute)),
			},
		}
	}

	v := NewFirebaseVerifier("moku-prod", []string{"alice@example.com"})
	v.certsURL = srv.URL
	v.nowFunc = func() time.Time { return now }

	// Valid verified & allowed user
	tok := signToken(t, priv, "kid1", baseClaims())
	id, err := v.Verify(context.Background(), tok)
	if err != nil {
		t.Fatalf("expected valid token, got %v", err)
	}
	if id.UID != "uid-alice" || id.Email != "alice@example.com" || !id.EmailVerified {
		t.Fatalf("unexpected identity: %+v", id)
	}

	// Unverified email rejected
	cUnverified := baseClaims()
	cUnverified.EmailVerified = false
	if _, err := v.Verify(context.Background(), signToken(t, priv, "kid1", cUnverified)); !errors.Is(err, ErrEmailUnverified) {
		t.Fatalf("got %v, want ErrEmailUnverified", err)
	}

	// Non-allowlisted email rejected
	cStranger := baseClaims()
	cStranger.Email = "stranger@example.com"
	if _, err := v.Verify(context.Background(), signToken(t, priv, "kid1", cStranger)); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("got %v, want ErrNotAllowed", err)
	}

	// Wrong audience rejected
	cWrongAud := baseClaims()
	cWrongAud.Audience = jwt.ClaimStrings{"other-project"}
	if _, err := v.Verify(context.Background(), signToken(t, priv, "kid1", cWrongAud)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("got %v, want ErrUnauthenticated", err)
	}

	// Expired token rejected
	cExpired := baseClaims()
	cExpired.ExpiresAt = jwt.NewNumericDate(now.Add(-time.Minute))
	if _, err := v.Verify(context.Background(), signToken(t, priv, "kid1", cExpired)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("got %v, want ErrUnauthenticated", err)
	}

	// Missing iat rejected
	cNoIat := baseClaims()
	cNoIat.IssuedAt = nil
	if _, err := v.Verify(context.Background(), signToken(t, priv, "kid1", cNoIat)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("missing iat: got %v, want ErrUnauthenticated", err)
	}

	// Missing or future auth_time rejected
	cNoAuthTime := baseClaims()
	cNoAuthTime.AuthTime = 0
	if _, err := v.Verify(context.Background(), signToken(t, priv, "kid1", cNoAuthTime)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("missing auth_time: got %v, want ErrUnauthenticated", err)
	}
	cFutureAuthTime := baseClaims()
	cFutureAuthTime.AuthTime = now.Add(2 * time.Minute).Unix()
	if _, err := v.Verify(context.Background(), signToken(t, priv, "kid1", cFutureAuthTime)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("future auth_time: got %v, want ErrUnauthenticated", err)
	}

	// Empty allowlist fails closed by default
	vClosed := NewFirebaseVerifier("moku-prod", nil)
	vClosed.certsURL = srv.URL
	vClosed.nowFunc = func() time.Time { return now }
	if _, err := vClosed.Verify(context.Background(), signToken(t, priv, "kid1", cStranger)); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("empty allowlist should fail closed, got %v", err)
	}

	// Explicit WithOpenSignup(true) permits any verified email when allowlist is empty
	vOpen := NewFirebaseVerifier("moku-prod", nil, WithOpenSignup(true))
	vOpen.certsURL = srv.URL
	vOpen.nowFunc = func() time.Time { return now }
	if _, err := vOpen.Verify(context.Background(), signToken(t, priv, "kid1", cStranger)); err != nil {
		t.Fatalf("open verifier should allow verified stranger: %v", err)
	}
}

func TestFirebaseVerifierRefreshSingleflightAndCooldown(t *testing.T) {
	priv, certPEM := makeTestCert(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		time.Sleep(25 * time.Millisecond)
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_ = json.NewEncoder(w).Encode(map[string]string{"kid1": certPEM})
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	v := NewFirebaseVerifier("moku-prod", []string{"alice@example.com"})
	v.certsURL = srv.URL
	v.nowFunc = func() time.Time { return now }

	badTok := signToken(t, priv, "unknown-kid", firebaseClaims{
		Email:         "alice@example.com",
		EmailVerified: true,
		AuthTime:      now.Add(-time.Minute).Unix(),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "https://securetoken.google.com/moku-prod",
			Audience:  jwt.ClaimStrings{"moku-prod"},
			Subject:   "uid-alice",
			IssuedAt:  jwt.NewNumericDate(now.Add(-time.Minute)),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
		},
	})

	// Prime the cache once.
	_, _ = v.getKeys(context.Background())
	if got := hits.Load(); got != 1 {
		t.Fatalf("initial hits = %d, want 1", got)
	}

	// 10 concurrent requests with unknown kid should trigger at most 1 forced refresh.
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = v.Verify(context.Background(), badTok)
		}()
	}
	wg.Wait()
	if got := hits.Load(); got != 2 {
		t.Fatalf("after concurrent unknown-kid burst hits = %d, want 2", got)
	}

	// Subsequent unknown-kid requests within cooldown should NOT hit the server.
	_, _ = v.Verify(context.Background(), badTok)
	if got := hits.Load(); got != 2 {
		t.Fatalf("within cooldown hits = %d, want 2", got)
	}

	// After cooldown elapses, a single forced refresh is allowed again.
	now = now.Add(61 * time.Second)
	_, _ = v.Verify(context.Background(), badTok)
	if got := hits.Load(); got != 3 {
		t.Fatalf("after cooldown hits = %d, want 3", got)
	}
}
