package cwa

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTownshipForecastUsesHeaderAuthAndRedactsErrors(t *testing.T) {
	const secretKey = "CWA-SUPER-SECRET-KEY-12345"

	var gotAuthHeader string
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuthHeader = r.Header.Get("Authorization")
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(`{"success":"true","records":{"Locations":[{"LocationsName":"臺北市","Location":[{"LocationName":"內湖區","WeatherElement":[]}]}]}}`))
	}))
	defer srv.Close()

	c := NewClient(secretKey)
	c.BaseURL = srv.URL + "/"
	loc, _, err := c.TownshipForecast(context.Background(), "F-D0047-061", "內湖區")
	if err != nil {
		t.Fatalf("TownshipForecast error: %v", err)
	}
	if loc.LocationName != "內湖區" {
		t.Fatalf("LocationName = %q", loc.LocationName)
	}
	if gotAuthHeader != secretKey {
		t.Fatalf("Authorization header = %q, want %q", gotAuthHeader, secretKey)
	}
	if strings.Contains(gotQuery, secretKey) || strings.Contains(gotQuery, "Authorization") {
		t.Fatalf("API key leaked into query string: %q", gotQuery)
	}

	// Error when server echoes key in non-200 body must redact the key.
	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("invalid key " + secretKey))
	}))
	defer errSrv.Close()
	c.BaseURL = errSrv.URL + "/"
	_, _, err = c.TownshipForecast(context.Background(), "F-D0047-061", "內湖區")
	if err == nil {
		t.Fatal("expected HTTP 401 error")
	}
	if strings.Contains(err.Error(), secretKey) {
		t.Fatalf("API key leaked in HTTP error: %v", err)
	}

	// Network error must not expose full URL or key.
	c.BaseURL = "http://127.0.0.1:1/"
	_, _, err = c.TownshipForecast(context.Background(), "F-D0047-061", "內湖區")
	if err == nil {
		t.Fatal("expected network error")
	}
	if strings.Contains(err.Error(), secretKey) || strings.Contains(err.Error(), "127.0.0.1:1/F-D0047-061?") {
		t.Fatalf("URL or secret leaked in network error: %v", err)
	}
}

func TestTownshipForecastRejectsOversizedBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		chunk := strings.Repeat("a", 64*1024)
		for written := 0; written <= maxCWABodyBytes; written += len(chunk) {
			_, _ = w.Write([]byte(chunk))
		}
	}))
	defer srv.Close()

	c := NewClient("key")
	c.BaseURL = srv.URL + "/"
	_, _, err := c.TownshipForecast(context.Background(), "F-D0047-061", "內湖區")
	if !errors.Is(err, ErrResponseTooLarge) {
		t.Fatalf("got %v, want ErrResponseTooLarge", err)
	}
}
