// Package push sends RFC 8291 / VAPID Web Push notifications to subscribed
// PWA devices (iOS Home Screen PWA and Android/desktop browsers).
package push

import (
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"moku/internal/fetch"
)

const (
	defaultVAPIDSubject = "https://github.com/MSKWKR/morningbrief"
	MaxEndpointLength   = 2048
)

var (
	// ErrSubscriptionGone indicates the push service returned 404 or 410,
	// meaning the subscription is expired and should be removed from storage.
	ErrSubscriptionGone = errors.New("push: subscription gone")
	// ErrInvalidEndpoint indicates the push endpoint URL is not an allowed HTTPS push service.
	ErrInvalidEndpoint = errors.New("push: invalid endpoint")
	// ErrInvalidKeys indicates the push subscription encryption keys are malformed.
	ErrInvalidKeys = errors.New("push: invalid subscription keys")
)

var allowedPushHosts = map[string]bool{
	"fcm.googleapis.com":                 true,
	"android.googleapis.com":             true,
	"updates.push.services.mozilla.com":  true,
}

var allowedPushHostSuffixes = []string{
	".push.apple.com",
	".push.services.mozilla.com",
	".notify.windows.com",
}

// ValidateEndpoint checks that raw is a safe HTTPS URL pointing to a recognized
// Web Push service provider on port 443 without userinfo.
func ValidateEndpoint(raw string) error {
	if raw == "" || len(raw) > MaxEndpointLength {
		return fmt.Errorf("%w: length out of bounds", ErrInvalidEndpoint)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%w: unparsable URL", ErrInvalidEndpoint)
	}
	if u.Scheme != "https" {
		return fmt.Errorf("%w: scheme must be https", ErrInvalidEndpoint)
	}
	if u.User != nil {
		return fmt.Errorf("%w: userinfo not allowed", ErrInvalidEndpoint)
	}
	if port := u.Port(); port != "" && port != "443" {
		return fmt.Errorf("%w: non-443 port not allowed", ErrInvalidEndpoint)
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "" {
		return fmt.Errorf("%w: empty hostname", ErrInvalidEndpoint)
	}
	if !isAllowedPushHost(host) {
		return fmt.Errorf("%w: host %q is not an allowed push service", ErrInvalidEndpoint, host)
	}
	return nil
}

func isAllowedPushHost(host string) bool {
	if allowedPushHosts[host] {
		return true
	}
	for _, sfx := range allowedPushHostSuffixes {
		if strings.HasSuffix(host, sfx) && len(host) > len(sfx) {
			return true
		}
	}
	return false
}

// ValidateKeys checks that p256dh is a valid uncompressed NIST P-256 public key
// (65 bytes, base64url) and auth is a 16-byte RFC 8291 authentication secret.
func ValidateKeys(p256dh, auth string) error {
	if len(p256dh) > 256 || len(auth) > 128 {
		return fmt.Errorf("%w: key too long", ErrInvalidKeys)
	}
	pubBytes, err := decodeBase64URL(p256dh)
	if err != nil || len(pubBytes) != 65 {
		return fmt.Errorf("%w: p256dh must be a 65-byte base64url P-256 public key", ErrInvalidKeys)
	}
	if _, err := ecdh.P256().NewPublicKey(pubBytes); err != nil {
		return fmt.Errorf("%w: invalid P-256 public key", ErrInvalidKeys)
	}
	authBytes, err := decodeBase64URL(auth)
	if err != nil || len(authBytes) != 16 {
		return fmt.Errorf("%w: auth must be a 16-byte base64url secret", ErrInvalidKeys)
	}
	return nil
}

func decodeBase64URL(s string) ([]byte, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "=")
	if s == "" {
		return nil, errors.New("empty")
	}
	return base64.RawURLEncoding.DecodeString(s)
}

// Keys holds a VAPID keypair and subject (mailto: or https:// URL).
type Keys struct {
	PublicKey  string
	PrivateKey string
	Subject    string
}

// GenerateKeys creates a fresh P-256 VAPID keypair.
func GenerateKeys(subject string) (Keys, error) {
	priv, pub, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		return Keys{}, fmt.Errorf("push: generate vapid keys: %w", err)
	}
	if subject == "" {
		subject = defaultVAPIDSubject
	}
	return Keys{PublicKey: pub, PrivateKey: priv, Subject: subject}, nil
}

// normalizeSubscriber prepares the VAPID subject for webpush-go, which
// unconditionally prepends "mailto:" to any value not starting with "https:".
// It also replaces localhost addresses (rejected by Apple APNs) with a valid
// RFC 8292 https: contact URI.
func normalizeSubscriber(subject string) string {
	s := strings.TrimSpace(subject)
	if len(s) >= 7 && strings.EqualFold(s[:7], "mailto:") {
		s = strings.TrimSpace(s[7:])
	}
	if s == "" {
		return defaultVAPIDSubject
	}
	if strings.HasPrefix(s, "https://") {
		return s
	}
	lower := strings.ToLower(s)
	if strings.HasSuffix(lower, "@localhost") || strings.HasSuffix(lower, "@localhost.localdomain") || !strings.Contains(s, "@") {
		return defaultVAPIDSubject
	}
	return s
}

// Subscription holds the browser PushSubscription fields.
type Subscription struct {
	Endpoint string `json:"endpoint"`
	P256dh   string `json:"p256dh"`
	Auth     string `json:"auth"`
}

// Payload is the JSON notification body sent to the PWA service worker.
type Payload struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
	Tag   string `json:"tag,omitempty"`
}

// Sender delivers Web Push messages using VAPID.
type Sender struct {
	keys             Keys
	client           *http.Client
	allowAnyEndpoint bool // tests only
}

// NewSender creates a Sender with the given VAPID keys and an SSRF-hardened
// HTTP client (post-DNS public IP & port-443 guard, no proxy, no redirects).
func NewSender(keys Keys) *Sender {
	tr := &http.Transport{
		Proxy:                  nil,
		DialContext:            fetch.NewDialer(fetch.HTTPSDialPolicy).DialContext,
		TLSHandshakeTimeout:    10 * time.Second,
		ResponseHeaderTimeout:  15 * time.Second,
		MaxResponseHeaderBytes: 64 << 10,
		MaxIdleConns:           10,
		IdleConnTimeout:        30 * time.Second,
	}
	return &Sender{
		keys: keys,
		client: &http.Client{
			Transport: tr,
			Timeout:   15 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// PublicKey returns the base64url VAPID public key needed by the browser.
func (s *Sender) PublicKey() string { return s.keys.PublicKey }

// Send delivers payload to sub. Returns ErrSubscriptionGone on 404/410.
func (s *Sender) Send(ctx context.Context, sub Subscription, payload Payload) error {
	if s.keys.PublicKey == "" || s.keys.PrivateKey == "" {
		return errors.New("push: VAPID keys not configured")
	}
	if !s.allowAnyEndpoint {
		if err := ValidateEndpoint(sub.Endpoint); err != nil {
			return err
		}
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	wpSub := &webpush.Subscription{
		Endpoint: sub.Endpoint,
		Keys: webpush.Keys{
			P256dh: sub.P256dh,
			Auth:   sub.Auth,
		},
	}
	resp, err := webpush.SendNotificationWithContext(ctx, data, wpSub, &webpush.Options{
		Subscriber:      normalizeSubscriber(s.keys.Subject),
		VAPIDPublicKey:  s.keys.PublicKey,
		VAPIDPrivateKey: s.keys.PrivateKey,
		TTL:             3600,
		Urgency:         webpush.UrgencyNormal,
		HTTPClient:      s.client,
	})
	if err != nil {
		return fmt.Errorf("push: send: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusGone || resp.StatusCode == http.StatusNotFound {
		return ErrSubscriptionGone
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		msg := strings.TrimSpace(string(body))
		if msg != "" {
			return fmt.Errorf("push: endpoint returned status %d: %s", resp.StatusCode, msg)
		}
		return fmt.Errorf("push: endpoint returned status %d", resp.StatusCode)
	}
	return nil
}
