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

	// Empty allowlist permits any verified email
	vOpen := NewFirebaseVerifier("moku-prod", nil)
	vOpen.certsURL = srv.URL
	vOpen.nowFunc = func() time.Time { return now }
	if _, err := vOpen.Verify(context.Background(), signToken(t, priv, "kid1", cStranger)); err != nil {
		t.Fatalf("open verifier should allow verified stranger: %v", err)
	}
}
