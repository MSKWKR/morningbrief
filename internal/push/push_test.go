package push

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNormalizeSubscriber(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"", defaultVAPIDSubject},
		{"mailto:moku@localhost", defaultVAPIDSubject},
		{"moku@localhost", defaultVAPIDSubject},
		{"mailto:moku@localhost.localdomain", defaultVAPIDSubject},
		{"mailto:owner@example.com", "owner@example.com"},
		{"MAILTO:owner@example.com", "owner@example.com"},
		{"owner@example.com", "owner@example.com"},
		{"https://moku.example.com", "https://moku.example.com"},
		{"not-an-email", defaultVAPIDSubject},
	}
	for _, tc := range tests {
		if got := normalizeSubscriber(tc.in); got != tc.want {
			t.Errorf("normalizeSubscriber(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSendNormalizesVAPIDSubjectClaim(t *testing.T) {
	var authHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	keys, err := GenerateKeys("mailto:moku@localhost")
	if err != nil {
		t.Fatal(err)
	}
	// Generate a valid P-256 client public key and 16-byte auth secret.
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	authSecret := make([]byte, 16)
	_, _ = rand.Read(authSecret)

	sender := NewSender(keys)
	err = sender.Send(context.Background(), Subscription{
		Endpoint: srv.URL + "/push/sub1",
		P256dh:   base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes()),
		Auth:     base64.RawURLEncoding.EncodeToString(authSecret),
	}, Payload{Title: "moku", Body: "hello", URL: "/"})
	if err != nil {
		t.Fatalf("Send failed: %v", err)
	}

	// Parse VAPID JWT payload from `vapid t=<jwt>, k=<pub>`
	if !strings.HasPrefix(authHeader, "vapid t=") {
		t.Fatalf("unexpected Authorization header: %q", authHeader)
	}
	token := strings.SplitN(strings.TrimPrefix(authHeader, "vapid t="), ",", 2)[0]
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("invalid jwt: %q", token)
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims struct {
		Sub string `json:"sub"`
	}
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		t.Fatal(err)
	}
	if claims.Sub != defaultVAPIDSubject {
		t.Fatalf("VAPID JWT sub = %q, want %q", claims.Sub, defaultVAPIDSubject)
	}
}
