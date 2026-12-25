// Package cwa talks to Taiwan's Central Weather Administration (中央氣象署)
// open data API: https://opendata.cwa.gov.tw
//
// We use the "鄉鎮天氣預報 未來3天" datasets (F-D0047-xxx), which give a
// district-level forecast in 1–3 hour steps. CWA does not forecast below
// district level, so a 里 like 葫洲里 uses its district (內湖區).
package cwa

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	DefaultBaseURL  = "https://opendata.cwa.gov.tw/api/v1/rest/datastore/"
	maxCWABodyBytes = 5 << 20
)

// ErrResponseTooLarge is returned when a CWA API response exceeds maxCWABodyBytes.
var ErrResponseTooLarge = errors.New("cwa: response too large")

// Response mirrors the parts of the JSON we care about. Struct tags tell
// encoding/json which JSON key maps to which field.
type Response struct {
	Success string `json:"success"`
	Records struct {
		Locations []struct {
			LocationsName string     `json:"LocationsName"` // city, e.g. 臺北市
			Location      []Location `json:"Location"`
		} `json:"Locations"`
	} `json:"records"`
}

type Location struct {
	LocationName   string    `json:"LocationName"` // district, e.g. 內湖區
	Latitude       string    `json:"Latitude"`
	Longitude      string    `json:"Longitude"`
	WeatherElement []Element `json:"WeatherElement"`
}

// Element is one forecast variable (溫度, 體感溫度, 3小時降雨機率 ...).
type Element struct {
	ElementName string      `json:"ElementName"`
	Time        []TimeEntry `json:"Time"`
}

// TimeEntry is either a point in time (DataTime) or an interval
// (StartTime/EndTime), depending on the element. ElementValue holds
// key/value pairs like {"Temperature": "23"}.
type TimeEntry struct {
	DataTime     string              `json:"DataTime,omitempty"`
	StartTime    string              `json:"StartTime,omitempty"`
	EndTime      string              `json:"EndTime,omitempty"`
	ElementValue []map[string]string `json:"ElementValue"`
}

type Client struct {
	APIKey  string
	BaseURL string
	HTTP    *http.Client
}

func NewClient(apiKey string) *Client {
	return &Client{
		APIKey:  apiKey,
		BaseURL: DefaultBaseURL,
		HTTP:    &http.Client{Timeout: 20 * time.Second},
	}
}

// TownshipForecast fetches one district from a F-D0047 dataset.
// It returns the parsed location plus the raw body so it can be archived.
func (c *Client) TownshipForecast(ctx context.Context, datasetID, district string) (*Location, []byte, error) {
	q := url.Values{}
	q.Set("LocationName", district)
	q.Set("format", "JSON")
	q.Set("sort", "time")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+datasetID+"?"+q.Encode(), nil)
	if err != nil {
		return nil, nil, sanitizeErr(err, c.APIKey)
	}
	req.Header.Set("Authorization", c.APIKey)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("cwa request (%s): %w", datasetID, sanitizeErr(err, c.APIKey))
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxCWABodyBytes+1))
	if err != nil {
		return nil, nil, fmt.Errorf("cwa read body: %w", err)
	}
	if len(body) > maxCWABodyBytes {
		return nil, nil, ErrResponseTooLarge
	}
	if resp.StatusCode != http.StatusOK {
		snippet := string(body)
		if len(snippet) > 200 {
			snippet = snippet[:200]
		}
		if c.APIKey != "" {
			snippet = strings.ReplaceAll(snippet, c.APIKey, "[REDACTED]")
		}
		return nil, body, fmt.Errorf("cwa: HTTP %d: %s", resp.StatusCode, snippet)
	}

	loc, err := Parse(body, district)
	return loc, body, err
}

// sanitizeErr strips full request URLs from *url.Error and redacts the API key
// so secrets can never leak into logs, SQLite notes, or backups.
func sanitizeErr(err error, apiKey string) error {
	if err == nil {
		return nil
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		inner := ue.Err
		msg := ""
		if inner != nil {
			msg = inner.Error()
		} else {
			msg = ue.Op + " failed"
		}
		if apiKey != "" {
			msg = strings.ReplaceAll(msg, apiKey, "[REDACTED]")
		}
		return fmt.Errorf("%s: %s", ue.Op, msg)
	}
	msg := err.Error()
	if apiKey != "" && strings.Contains(msg, apiKey) {
		return errors.New(strings.ReplaceAll(msg, apiKey, "[REDACTED]"))
	}
	return err
}

// Parse decodes a F-D0047 response and returns the named district.
// It is separate from the HTTP call so tests (and -fixture runs) can use it.
func Parse(body []byte, district string) (*Location, error) {
	var r Response
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("cwa decode: %w", err)
	}
	if r.Success != "true" {
		return nil, fmt.Errorf("cwa: success=%q", r.Success)
	}
	for _, city := range r.Records.Locations {
		for i := range city.Location {
			if city.Location[i].LocationName == district {
				return &city.Location[i], nil
			}
		}
	}
	return nil, fmt.Errorf("cwa: district %q not in response", district)
}
