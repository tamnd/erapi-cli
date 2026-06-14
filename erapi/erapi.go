// Package erapi is the library behind the erapi command line:
// the HTTP client, request shaping, and the typed data models for
// the ExchangeRate-API (open.er-api.com).
//
// The Client here is the spine every command shares. It sets a real
// User-Agent, paces requests so a busy session stays polite, and retries the
// transient failures (429 and 5xx) that any public API throws under load.
package erapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// DefaultUserAgent identifies the client to ExchangeRate-API.
const DefaultUserAgent = "erapi/dev (+https://github.com/tamnd/erapi-cli)"

// Host is the site this client talks to.
const Host = "open.er-api.com"

// BaseURL is the root every request is built from.
const BaseURL = "https://" + Host

// Client talks to open.er-api.com over HTTP.
type Client struct {
	HTTP      *http.Client
	UserAgent string
	// Rate is the minimum gap between requests. Zero means no pacing.
	Rate    time.Duration
	Retries int

	last time.Time
}

// NewClient returns a Client with sensible defaults: a 30s timeout, a 1s
// minimum gap between requests, and five retries on transient errors.
func NewClient() *Client {
	return &Client{
		HTTP:      &http.Client{Timeout: 30 * time.Second},
		UserAgent: DefaultUserAgent,
		Rate:      1 * time.Second,
		Retries:   5,
	}
}

// Get fetches url and returns the response body. It paces and retries according
// to the client's settings. The caller owns nothing extra; the body is read
// fully and closed here.
func (c *Client) Get(ctx context.Context, url string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, url)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", url, lastErr)
}

func (c *Client) do(ctx context.Context, url string) (body []byte, retry bool, err error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.UserAgent)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// pace blocks until at least Rate has passed since the previous request.
func (c *Client) pace() {
	if c.Rate <= 0 {
		return
	}
	if wait := c.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

// --- wire types ---

// apiResponse is the JSON envelope returned by /v6/latest/{base}.
type apiResponse struct {
	Result        string             `json:"result"`
	BaseCode      string             `json:"base_code"`
	Rates         map[string]float64 `json:"rates"`
	TimeLastUpdate string            `json:"time_last_update_utc"`
}

// --- output record types ---

// Rate is one exchange rate entry: how many units of Currency you get for one
// unit of Base.
type Rate struct {
	Base      string  `kit:"id" json:"base"`
	Currency  string  `json:"currency"`
	Rate      float64 `json:"rate"`
	UpdatedAt string  `json:"updated_at"`
}

// Conversion records an amount converted from one currency to another.
type Conversion struct {
	Base      string  `kit:"id" json:"base"`
	Target    string  `json:"target"`
	Amount    float64 `json:"amount"`
	Result    float64 `json:"result"`
	Rate      float64 `json:"rate"`
	UpdatedAt string  `json:"updated_at"`
}

// --- client methods ---

// GetRates fetches the latest rates for base and returns one Rate per currency.
func (c *Client) GetRates(ctx context.Context, base string, limit int) ([]*Rate, error) {
	base = strings.ToUpper(strings.TrimSpace(base))
	if base == "" {
		base = "USD"
	}
	url := BaseURL + "/v6/latest/" + base
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	var resp apiResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode rates: %w", err)
	}
	if resp.Result != "success" {
		return nil, fmt.Errorf("api error: result=%s", resp.Result)
	}
	var out []*Rate
	for currency, rate := range resp.Rates {
		out = append(out, &Rate{
			Base:      resp.BaseCode,
			Currency:  currency,
			Rate:      rate,
			UpdatedAt: resp.TimeLastUpdate,
		})
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

// GetConversion fetches the rate for base→target and computes amount * rate.
func (c *Client) GetConversion(ctx context.Context, base, target string, amount float64) (*Conversion, error) {
	base = strings.ToUpper(strings.TrimSpace(base))
	target = strings.ToUpper(strings.TrimSpace(target))
	if base == "" {
		base = "USD"
	}
	if target == "" {
		target = "EUR"
	}
	url := BaseURL + "/v6/latest/" + base
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	var resp apiResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode rates: %w", err)
	}
	if resp.Result != "success" {
		return nil, fmt.Errorf("api error: result=%s", resp.Result)
	}
	rate, ok := resp.Rates[target]
	if !ok {
		return nil, fmt.Errorf("unknown target currency: %s", target)
	}
	return &Conversion{
		Base:      resp.BaseCode,
		Target:    target,
		Amount:    amount,
		Result:    amount * rate,
		Rate:      rate,
		UpdatedAt: resp.TimeLastUpdate,
	}, nil
}
