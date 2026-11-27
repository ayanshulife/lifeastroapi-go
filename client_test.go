package lifeastroapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func localClient(t *testing.T, handler http.HandlerFunc, retries int) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	c, err := NewClient(Options{APIKey: "fixture", BaseURL: server.URL, RateLimitRetries: retries})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestPanchangTithi(t *testing.T) {
	c := localClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/v1/panchang/tithi" || r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("unexpected method, path or authentication")
		}
		q := r.URL.Query()
		if q.Get("lat") != "0" || q.Get("lon") != "77.209" || q.Get("tz") != "+05:30" || q.Get("lang") != "hi" || q.Get("locale") != "hi" {
			t.Errorf("unexpected Tithi query: %v", q)
		}
		if _, err := time.Parse(time.DateOnly, q.Get("date")); err != nil {
			t.Errorf("date was not defaulted: %v", err)
		}
		if q.Has("time") {
			t.Error("optional time should be omitted")
		}
		w.Header().Set("X-Credits-Remaining", "0")
		w.Header().Set("X-Request-ID", "fixture-request")
		io.WriteString(w, `{"name":"Saptami"}`)
	}, 0)
	res, err := c.Panchang.Tithi(context.Background(), PanchangTithiParams{TZ: "+05:30", Lon: 77.209, Lang: Hindi})
	if err != nil {
		t.Fatal(err)
	}
	var result struct{ Name string }
	if err := res.Decode(&result); err != nil || result.Name != "Saptami" {
		t.Fatalf("decoded %v, %v", result, err)
	}
	if n, ok := res.CreditsRemaining(); !ok || n != 0 {
		t.Fatal("explicit zero balance lost")
	}
	if res.Header.Get("X-Request-ID") != "fixture-request" {
		t.Error("request ID missing")
	}
}

func TestNestedInputsAndPath(t *testing.T) {
	birth := BirthInput{Date: "1990-01-15", Time: "10:30", TZ: "Asia/Kolkata", Lon: 77.209}
	c := localClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/milan/ashtakoota":
			q := r.URL.Query()
			if q.Get("boy.date") != birth.Date || q.Get("girl.lat") != "0" || q.Has("lat") {
				t.Errorf("nested fields: %v", q)
			}
		case "/v1/western/transits/to-natal":
			q := r.URL.Query()
			if q.Get("birth.date") != birth.Date || q.Get("date") != "2026-11-27" || q.Get("orb_conjunction") != "0" || q.Has("orb_square") {
				t.Errorf("transit fields: %v", q)
			}
		case "/v1/geo/place/A? B":
			if !strings.HasSuffix(r.URL.EscapedPath(), "A%3F%20B") {
				t.Errorf("path was not escaped: %s", r.URL.EscapedPath())
			}
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
		}
		io.WriteString(w, `{}`)
	}, 0)
	ctx := context.Background()
	if _, err := c.Milan.Ashtakoota(ctx, MilanAshtakootaParams{Boy: birth, Girl: birth}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Western.Transits.ToNatal(ctx, WesternTransitsToNatalParams{Birth: birth, Date: "2026-11-27", TZ: birth.TZ, OrbConjunction: Ptr(0.0)}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Geo.Place(ctx, GeoPlaceParams{ID: "A? B"}); err != nil {
		t.Fatal(err)
	}
}

func TestErrorEnvelopes(t *testing.T) {
	for _, tc := range []struct{ name, body, code, message, id string }{
		{"nested", `{"error":{"code":"invalid_param","message":"Invalid value","request_id":"nested-id"}}`, "invalid_param", "Invalid value", "nested-id"},
		{"flat", `{"error":"invalid_param","message":"Invalid value"}`, "invalid_param", "Invalid value", "fixture"},
		{"plain", "Bad gateway", "", "Bad Request", "fixture"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := localClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-Request-ID", "fixture")
				w.WriteHeader(http.StatusBadRequest)
				io.WriteString(w, tc.body)
			}, 0)
			_, err := c.Get(context.Background(), "/v1/panchang/tithi", nil)
			var e *APIError
			if !errors.As(err, &e) || e.StatusCode != 400 || e.Code != tc.code || e.Message != tc.message || e.RequestID != tc.id {
				t.Fatalf("unexpected error: %#v", err)
			}
		})
	}
}

func TestRetryPolicy(t *testing.T) {
	for _, tc := range []struct {
		name                       string
		status, retries, wantCalls int
	}{
		{"limited", 429, 1, 2}, {"disabled", 429, 0, 1}, {"server error", 503, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			c := localClient(t, func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) == 1 {
					w.Header().Set("Retry-After", "0")
					w.WriteHeader(tc.status)
					return
				}
				json.NewEncoder(w).Encode(map[string]bool{"ok": true})
			}, tc.retries)
			_, err := c.Get(context.Background(), "/v1/meta/version", nil)
			if tc.wantCalls == 2 && err != nil {
				t.Fatal(err)
			}
			if int(calls.Load()) != tc.wantCalls {
				t.Errorf("got %d calls, want %d", calls.Load(), tc.wantCalls)
			}
		})
	}
}

func TestCancellationAndRedirect(t *testing.T) {
	var followed atomic.Bool
	c := localClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/target" {
			followed.Store(true)
		}
		http.Redirect(w, r, "/v1/target", http.StatusFound)
	}, 0)
	_, err := c.Get(context.Background(), "/v1/meta/version", url.Values{"lang": {"gu"}})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 302 || followed.Load() {
		t.Fatalf("unexpected redirect result: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = c.Get(ctx, "/v1/meta/version", nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation not propagated: %v", err)
	}
	if _, err := c.Get(context.Background(), "https://other.invalid", nil); err == nil {
		t.Error("absolute API path accepted")
	}
}

func TestEnvironmentKey(t *testing.T) {
	t.Setenv("LIFEASTRO_API_KEY", " fixture ")
	c, err := NewClient(Options{})
	if err != nil || c.apiKey != "fixture" {
		t.Fatal("environment key did not load")
	}
	t.Setenv("LIFEASTRO_API_KEY", "")
	if _, err := NewClient(Options{}); err == nil {
		t.Error("missing key should fail")
	}
}
