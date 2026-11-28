// Package lifeastroapi is the official Go client for the LifeAstroAPI REST API.
package lifeastroapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	Version          = "1.2.0"
	DefaultBaseURL   = "https://api.lifeastroapi.com"
	maxResponseBytes = 32 << 20
)

// Options configures a Client. The zero value reads LIFEASTRO_API_KEY and uses
// the production URL with a 30-second timeout.
type Options struct {
	APIKey     string
	BaseURL    string
	HTTPClient *http.Client
	Timeout    time.Duration
	// RateLimitRetries permits retrying HTTP 429 when Retry-After is present.
	// The timeout covers all attempts and waits. The default is zero retries.
	RateLimitRetries int
}

// Client can be shared by goroutines. Construct it with NewClient and leave its
// service fields unchanged.
type Client struct {
	Services
	apiKey           string
	baseURL          string
	httpClient       http.Client
	timeout          time.Duration
	rateLimitRetries int
}

// NewClient creates a client without making a network request.
func NewClient(options Options) (*Client, error) {
	key := strings.TrimSpace(options.APIKey)
	if key == "" {
		key = strings.TrimSpace(os.Getenv("LIFEASTRO_API_KEY"))
	}
	if key == "" {
		return nil, errors.New("lifeastroapi: set LIFEASTRO_API_KEY or Options.APIKey (https://lifeastroapi.com/dashboard/api-keys/)")
	}
	base := options.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || u.ForceQuery || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("lifeastroapi: BaseURL must be an HTTP(S) URL without credentials, query or fragment")
	}
	if options.Timeout < 0 || options.RateLimitRetries < 0 {
		return nil, errors.New("lifeastroapi: timeout and retry count cannot be negative")
	}
	timeout := options.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	transport := options.HTTPClient
	if transport == nil {
		transport = http.DefaultClient
	}
	// Never forward the API key, or retry a billed call, through redirects.
	httpClient := http.Client{
		Transport: transport.Transport, Jar: transport.Jar, Timeout: transport.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	c := &Client{apiKey: key, baseURL: strings.TrimRight(u.String(), "/"), httpClient: httpClient, timeout: timeout, rateLimitRetries: options.RateLimitRetries}
	c.Services = newServices(c)
	return c, nil
}

// Response contains the unmodified body and HTTP metadata for a successful call.
type Response struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

// Decode decodes a JSON response into dst, which must be a pointer.
func (r *Response) Decode(dst any) error { return json.Unmarshal(r.Body, dst) }

// CreditsRemaining reports the returned balance. The second value is false
// when the server omits the header, as it can for free-tier calls.
func (r *Response) CreditsRemaining() (int64, bool) {
	n, err := strconv.ParseInt(r.Header.Get("X-Credits-Remaining"), 10, 64)
	return n, err == nil
}

// APIError is a non-success response from LifeAstroAPI.
type APIError struct {
	StatusCode int
	Code       string
	Message    string
	RequestID  string
	Header     http.Header
}

func (e *APIError) Error() string {
	if e.Code == "" {
		return fmt.Sprintf("lifeastroapi: HTTP %d: %s", e.StatusCode, e.Message)
	}
	return fmt.Sprintf("lifeastroapi: HTTP %d (%s): %s", e.StatusCode, e.Code, e.Message)
}

// Get calls a relative /v1/ API route. Pass URL-encoded path segments and give
// query values separately. Named services handle that encoding for their routes.
func (c *Client) Get(ctx context.Context, apiPath string, query url.Values) (*Response, error) {
	if !validAPIPath(apiPath) {
		return nil, errors.New("lifeastroapi: expected a relative /v1/ API path")
	}
	target := c.baseURL + apiPath
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	for attempt := 0; ; attempt++ {
		result, err := c.getOnce(ctx, target)
		var apiErr *APIError
		if attempt >= c.rateLimitRetries || !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusTooManyRequests {
			return result, err
		}
		delay, ok := retryAfter(apiErr.Header.Get("Retry-After"), time.Now())
		if !ok {
			return nil, err
		}
		if deadline, ok := ctx.Deadline(); ok && delay >= time.Until(deadline) {
			return nil, err
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

func validAPIPath(path string) bool {
	if !strings.HasPrefix(path, "/v1/") || strings.ContainsAny(path, "?#\\") {
		return false
	}
	for _, segment := range strings.Split(strings.TrimPrefix(path, "/v1/"), "/") {
		decoded, err := url.PathUnescape(segment)
		if err != nil || decoded == "" || decoded == "." || decoded == ".." {
			return false
		}
	}
	return true
}

func (c *Client) getOnce(ctx context.Context, target string) (*Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, errors.New("lifeastroapi: invalid request URL")
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("User-Agent", "lifeastroapi-go/"+Version)
	req.Header.Set("Accept", "application/json, application/pdf")
	res, err := c.httpClient.Do(req)
	if err != nil {
		// url.Error includes the request URL, which can contain birth details.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return nil, fmt.Errorf("lifeastroapi: request failed: %w", err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("lifeastroapi: read response: %w", err)
	}
	if len(body) > maxResponseBytes {
		return nil, errors.New("lifeastroapi: response exceeds 32 MiB")
	}
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return &Response{StatusCode: res.StatusCode, Header: res.Header, Body: body}, nil
	}
	return nil, parseAPIError(res.StatusCode, res.Header, body)
}

func parseAPIError(status int, header http.Header, body []byte) *APIError {
	type details struct {
		Code      string `json:"code"`
		Message   string `json:"message"`
		RequestID string `json:"request_id"`
	}
	var envelope struct {
		details
		Error json.RawMessage `json:"error"`
	}
	_ = json.Unmarshal(body, &envelope)
	info := envelope.details
	if len(envelope.Error) > 0 {
		var nested details
		if err := json.Unmarshal(envelope.Error, &nested); err == nil {
			if nested.Code != "" {
				info.Code = nested.Code
			}
			if nested.Message != "" {
				info.Message = nested.Message
			}
			if nested.RequestID != "" {
				info.RequestID = nested.RequestID
			}
		} else if info.Code == "" {
			_ = json.Unmarshal(envelope.Error, &info.Code)
		}
	}
	if info.Message == "" {
		info.Message = http.StatusText(status)
	}
	if info.RequestID == "" {
		info.RequestID = header.Get("X-Request-ID")
	}
	return &APIError{StatusCode: status, Code: info.Code, Message: info.Message, RequestID: info.RequestID, Header: header}
}

func retryAfter(value string, now time.Time) (time.Duration, bool) {
	if n, err := strconv.ParseInt(value, 10, 32); err == nil && n >= 0 {
		return time.Duration(n) * time.Second, true
	}
	if at, err := http.ParseTime(value); err == nil {
		return max(at.Sub(now), 0), true
	}
	return 0, false
}
