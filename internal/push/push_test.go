package push

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func makeValidSubKeys(t *testing.T) (string, string) {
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
	sender.allowAnyEndpoint = true
	sender.client = srv.Client()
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

func TestValidateEndpoint(t *testing.T) {
	valid := []string{
		"https://web.push.apple.com/Q12345",
		"https://fcm.googleapis.com/fcm/send/abc",
		"https://android.googleapis.com/gcm/send/abc",
		"https://updates.push.services.mozilla.com/wpush/v2/abc",
		"https://sub.push.services.mozilla.com/wpush/v2/abc",
		"https://wns2-bl2p.notify.windows.com/w/?token=abc",
		"https://fcm.googleapis.com:443/fcm/send/abc",
	}
	for _, ep := range valid {
		if err := ValidateEndpoint(ep); err != nil {
			t.Errorf("ValidateEndpoint(%q) unexpected error: %v", ep, err)
		}
	}

	invalid := []string{
		"",
		"http://fcm.googleapis.com/fcm/send/abc",
		"https://127.0.0.1/push",
		"https://100.64.0.1/push",
		"https://tailscale:9002/healthz",
		"https://evil.example.com/push",
		"https://evil-fcm.googleapis.com/push",
		"https://push.apple.com/missing-subdomain",
		"https://user:pass@fcm.googleapis.com/fcm/send/abc",
		"https://fcm.googleapis.com:8443/fcm/send/abc",
		"https://fcm.googleapis.com/" + strings.Repeat("a", MaxEndpointLength),
	}
	for _, ep := range invalid {
		if err := ValidateEndpoint(ep); !errors.Is(err, ErrInvalidEndpoint) {
			t.Errorf("ValidateEndpoint(%q) = %v, want ErrInvalidEndpoint", ep, err)
		}
	}
}

func TestValidateKeys(t *testing.T) {
	p256dh, auth := makeValidSubKeys(t)
	if err := ValidateKeys(p256dh, auth); err != nil {
		t.Fatalf("ValidateKeys valid failed: %v", err)
	}
	// Padded base64url should also be accepted.
	if err := ValidateKeys(p256dh+"=", auth+"=="); err != nil {
		t.Fatalf("ValidateKeys padded failed: %v", err)
	}
	if err := ValidateKeys("not-a-key", auth); !errors.Is(err, ErrInvalidKeys) {
		t.Fatalf("expected ErrInvalidKeys for bad p256dh, got %v", err)
	}
	if err := ValidateKeys(p256dh, "short"); !errors.Is(err, ErrInvalidKeys) {
		t.Fatalf("expected ErrInvalidKeys for bad auth, got %v", err)
	}
}

func TestSenderBlocksSSRFRedirectsAndRespectsContext(t *testing.T) {
	keys, err := GenerateKeys("")
	if err != nil {
		t.Fatal(err)
	}
	p256dh, auth := makeValidSubKeys(t)

	// 1. Default sender rejects loopback / non-allowlisted endpoints.
	sender := NewSender(keys)
	err = sender.Send(context.Background(), Subscription{
		Endpoint: "https://127.0.0.1:443/push",
		P256dh:   p256dh,
		Auth:     auth,
	}, Payload{Title: "moku", Body: "hi", URL: "/"})
	if !errors.Is(err, ErrInvalidEndpoint) {
		t.Fatalf("expected ErrInvalidEndpoint, got %v", err)
	}

	// 2. Even if allowAnyEndpoint is bypassed, hardened transport blocks loopback dial.
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	sender.allowAnyEndpoint = true
	err = sender.Send(context.Background(), Subscription{
		Endpoint: srv.URL + "/push",
		P256dh:   p256dh,
		Auth:     auth,
	}, Payload{Title: "moku", Body: "hi", URL: "/"})
	if err == nil {
		t.Fatal("expected dial policy error against loopback TLS server")
	}

	// 3. Redirects are never followed.
	redirectFollowed := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		redirectFollowed = true
		w.WriteHeader(http.StatusCreated)
	}))
	defer target.Close()
	redir := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer redir.Close()

	sNoRedir := NewSender(keys)
	sNoRedir.allowAnyEndpoint = true
	sNoRedir.client.Transport = redir.Client().Transport
	err = sNoRedir.Send(context.Background(), Subscription{
		Endpoint: redir.URL + "/push",
		P256dh:   p256dh,
		Auth:     auth,
	}, Payload{Title: "moku", Body: "hi", URL: "/"})
	if err == nil {
		t.Fatal("expected error on 302 redirect response")
	}
	if redirectFollowed {
		t.Fatal("sender followed HTTP redirect")
	}

	// 4. Context cancellation aborts an in-flight push request promptly.
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer slow.Close()

	sCancel := NewSender(keys)
	sCancel.allowAnyEndpoint = true
	sCancel.client = slow.Client()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	err = sCancel.Send(ctx, Subscription{
		Endpoint: slow.URL + "/push",
		P256dh:   p256dh,
		Auth:     auth,
	}, Payload{Title: "moku", Body: "hi", URL: "/"})
	if err == nil {
		t.Fatal("expected context deadline error")
	}
	if time.Since(start) > time.Second {
		t.Fatalf("Send did not respect context cancellation (took %v)", time.Since(start))
	}
}
