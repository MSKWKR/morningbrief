// Package push sends RFC 8291 / VAPID Web Push notifications to subscribed
// PWA devices (iOS Home Screen PWA and Android/desktop browsers).
package push

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
)

// ErrSubscriptionGone indicates the push service returned 404 or 410,
// meaning the subscription is expired and should be removed from storage.
var ErrSubscriptionGone = errors.New("push: subscription gone")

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
		subject = "mailto:moku@localhost"
	}
	return Keys{PublicKey: pub, PrivateKey: priv, Subject: subject}, nil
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
	keys   Keys
	client *http.Client
}

// NewSender creates a Sender with the given VAPID keys.
func NewSender(keys Keys) *Sender {
	return &Sender{
		keys:   keys,
		client: &http.Client{Timeout: 15 * time.Second},
	}
}

// PublicKey returns the base64url VAPID public key needed by the browser.
func (s *Sender) PublicKey() string { return s.keys.PublicKey }

// Send delivers payload to sub. Returns ErrSubscriptionGone on 404/410.
func (s *Sender) Send(_ context.Context, sub Subscription, payload Payload) error {
	if s.keys.PublicKey == "" || s.keys.PrivateKey == "" {
		return errors.New("push: VAPID keys not configured")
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
	resp, err := webpush.SendNotification(data, wpSub, &webpush.Options{
		Subscriber:      s.keys.Subject,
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
		return fmt.Errorf("push: endpoint returned status %d", resp.StatusCode)
	}
	return nil
}
