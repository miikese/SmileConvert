package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"
)

type Selection struct {
	ID          string  `json:"id"`
	Sport       string  `json:"sport"`
	Competition string  `json:"competition"`
	Home        string  `json:"home"`
	Away        string  `json:"away"`
	Start       string  `json:"start"`
	EventID     string  `json:"event_id"`
	Provenance  string  `json:"provenance"`
	Period      string  `json:"period"`
	Market      string  `json:"market"`
	Side        string  `json:"side"`
	Line        *string `json:"line"`
	Settlement  *string `json:"settlement"`
	Odds        string  `json:"odds"`
	Subject     string  `json:"subject,omitempty"`
	Statistic   string  `json:"statistic,omitempty"`
}
type Item struct {
	Original     Selection          `json:"original"`
	Candidate    *Selection         `json:"candidate"`
	Decision     string             `json:"decision"`
	Band         string             `json:"confidence_band,omitempty"`
	Confidence   float64            `json:"confidence"`
	Components   map[string]float64 `json:"components"`
	Matched      []string           `json:"matched_fields"`
	Mismatched   []string           `json:"mismatched_fields"`
	Alternatives []any              `json:"alternatives"`
	Explanation  string             `json:"explanation"`
	Provenance   string             `json:"provenance"`
}
type Destination struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	IsMock      bool   `json:"is_mock"`
	Items       []Item `json:"items"`
	Error       string `json:"error,omitempty"`
	CodeCapable *bool  `json:"export_capable,omitempty"`
}
type Preview struct {
	Version      string        `json:"version"`
	BatchID      string        `json:"batch_id"`
	IsMock       bool          `json:"is_mock"`
	Original     []Selection   `json:"original"`
	Destinations []Destination `json:"destinations"`
}
type Generated struct {
	Version     string      `json:"version"`
	Destination string      `json:"destination"`
	IsMock      bool        `json:"is_mock"`
	Status      string      `json:"status"`
	Code        string      `json:"code"`
	Selections  []Selection `json:"selections,omitempty"`
	Verified    bool        `json:"verified"`
	Count       int         `json:"selection_count"`
	Error       string      `json:"error,omitempty"`
}
type Adapter struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Status  string   `json:"status"`
	Health  string   `json:"health"`
	Import  bool     `json:"import_capable"`
	Export  bool     `json:"export_capable"`
	Match   bool     `json:"matching_capable"`
	Markets []string `json:"markets"`
	Region  string   `json:"region"`
	Note    string   `json:"note"`
}
type Health struct {
	Version   string           `json:"version"`
	Adapters  []Adapter        `json:"adapters"`
	Providers []ProviderStatus `json:"providers,omitempty"`
}
type Engine struct {
	URL, Secret  string
	Client       *http.Client
	sem          chan struct{}
	mu           sync.Mutex
	failures     int
	blockedUntil time.Time
}

func NewEngine(url, secret string) *Engine {
	return &Engine{URL: url, Secret: secret, Client: &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error { return errors.New("redirect refused") }}, sem: make(chan struct{}, 4)}
}
func (e *Engine) Call(ctx context.Context, path string, input, output any) error {
	e.mu.Lock()
	blocked := time.Now().Before(e.blockedUntil)
	e.mu.Unlock()
	if blocked {
		return errors.New("ENGINE_CIRCUIT_OPEN")
	}
	select {
	case e.sem <- struct{}{}:
		defer func() { <-e.sem }()
	case <-ctx.Done():
		return errors.New("ENGINE_TIMEOUT")
	}
	var body io.Reader
	method := "GET"
	if input != nil {
		b, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
		method = "POST"
	}
	req, err := http.NewRequestWithContext(ctx, method, e.URL+"/internal/v1/"+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+e.Secret)
	req.Header.Set("Content-Type", "application/json")
	res, err := e.Client.Do(req)
	if err != nil {
		e.failure()
		var timeout net.Error
		if ctx.Err() != nil || (errors.As(err, &timeout) && timeout.Timeout()) {
			return errors.New("ENGINE_TIMEOUT")
		}
		return errors.New("ENGINE_UNAVAILABLE")
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 262145))
	if err != nil || len(b) > 262144 {
		e.failure()
		return errors.New("ENGINE_INVALID_RESPONSE")
	}
	if res.StatusCode != 200 {
		if res.StatusCode >= 500 {
			e.failure()
			return errors.New("ENGINE_UNAVAILABLE")
		}
		var rejected struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(b, &rejected) == nil && contains([]string{"ADAPTER_UNAVAILABLE", "INVALID_BOOKING_CODE", "VERIFICATION_FAILED", "MEANING_CHANGED", "IMPORT_UNAVAILABLE", "EXPORT_UNAVAILABLE", "MIXED_ADAPTER_MODES", "PROVIDER_KEY_REQUIRED", "PROVIDER_UNAVAILABLE", "PROVIDER_RATE_LIMITED", "PROVIDER_INVALID_RESPONSE", "PROVIDER_AUTH_FAILED", "PROVIDER_PERMISSION_REQUIRED", "LIVE_VERIFICATION_REQUIRED", "PROVIDER_OUTCOME_UNKNOWN", "PROVIDER_CONFIGURATION_INVALID", "PROVIDER_QUOTA_EXHAUSTED", "PROVIDER_REQUEST_REJECTED", "PROVIDER_ENDPOINT_UNAVAILABLE"}, rejected.Error) {
			return fmt.Errorf("%s", rejected.Error)
		}
		return fmt.Errorf("ENGINE_REJECTED")
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err = dec.Decode(output); err != nil {
		e.failure()
		return errors.New("ENGINE_INVALID_RESPONSE")
	}
	var trailing any
	if dec.Decode(&trailing) != io.EOF {
		e.failure()
		return errors.New("ENGINE_INVALID_RESPONSE")
	}
	var envelope struct {
		Version string `json:"version"`
	}
	json.Unmarshal(b, &envelope)
	if envelope.Version != "1" {
		return errors.New("ENGINE_SCHEMA_VERSION")
	}
	e.mu.Lock()
	e.failures = 0
	e.mu.Unlock()
	return nil
}
func (e *Engine) failure() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.failures++
	if e.failures >= 3 {
		e.blockedUntil = time.Now().Add(15 * time.Second)
	}
}
