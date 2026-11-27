package lifeastroapi

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"testing"
	"time"
)

func TestTransitWindowsPreservesMissingCoordinates(t *testing.T) {
	requests := make(chan url.Values, 1)
	c := localClient(t, func(w http.ResponseWriter, r *http.Request) {
		requests <- r.URL.Query()
		io.WriteString(w, "{}")
	}, 0)

	for _, tc := range []struct {
		name  string
		birth *TransitBirthInput
		want  url.Values
	}{
		{"no birth", nil, url.Values{"planet": {"saturn"}}},
		{"no location", &TransitBirthInput{Date: "1990-01-15", TZ: "Asia/Kolkata"}, url.Values{
			"planet": {"saturn"}, "birth.date": {"1990-01-15"}, "birth.tz": {"Asia/Kolkata"},
		}},
		{"explicit zero location", &TransitBirthInput{
			Date: "1990-01-15", Time: "10:30", TZ: "Asia/Kolkata", Location: &Coordinates{},
		}, url.Values{
			"planet": {"saturn"}, "birth.date": {"1990-01-15"}, "birth.time": {"10:30"},
			"birth.tz": {"Asia/Kolkata"}, "birth.lat": {"0"}, "birth.lon": {"0"},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := c.Transit.Windows(context.Background(), TransitWindowsParams{
				Planet: "saturn", Birth: tc.birth,
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := <-requests; !reflect.DeepEqual(got, tc.want) {
				t.Errorf("query = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDateInAtLocalDayBoundaries(t *testing.T) {
	east := time.Date(2026, 11, 27, 11, 0, 0, 0, time.UTC)
	west := time.Date(2026, 11, 27, 3, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		now  time.Time
		zone string
		want string
	}{
		{east, "14:00", "2026-11-28"},
		{east, " 1400 ", "2026-11-28"},
		{east, "+14", "2026-11-28"},
		{east, "Pacific/Kiritimati", "2026-11-28"},
		{west, " -0430 ", "2026-11-26"},
		{west, "-04", "2026-11-26"},
		{west, "America/New_York", "2026-11-26"},
		{east, "gmt", "2026-11-27"},
	} {
		t.Run(tc.zone, func(t *testing.T) {
			if got := dateIn(tc.now, tc.zone); got != tc.want {
				t.Errorf("date = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestTypedTransitAndDirectionOptions(t *testing.T) {
	requests := make(chan url.Values, 1)
	c := localClient(t, func(w http.ResponseWriter, r *http.Request) {
		requests <- r.URL.Query()
		io.WriteString(w, "{}")
	}, 0)
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		call func() (*Response, error)
		want map[string]string
	}{
		{"Sade Sati", func() (*Response, error) {
			return c.Transit.SadeSati(ctx, TransitSadeSatiParams{
				Date: "1990-01-15", Time: "10:30", TZ: "Asia/Kolkata",
				TransitDate: "2026-11-27", TransitTime: "18:00", TransitTZ: "+05:30",
			})
		}, map[string]string{"birth.date": "1990-01-15", "date": "2026-11-27", "time": "18:00", "tz": "+05:30"}},
		{"Transit Ashtakavarga", func() (*Response, error) {
			return c.Narrative.TransitAshtakavarga(ctx, NarrativeTransitAshtakavargaParams{
				BirthDate: "1990-01-15", BirthTZ: "Asia/Kolkata",
				TransitDate: "2026-11-27", TransitTime: "18:00", TransitTZ: "+05:30",
				Ayanamsa: "lahiri", Alt: Ptr(0.0),
			})
		}, map[string]string{"birth.date": "1990-01-15", "date": "2026-11-27", "time": "18:00", "tz": "+05:30", "ayanamsa": "lahiri", "alt": "0"}},
		{"Sankranti", func() (*Response, error) {
			return c.Panchang.Sankranti(ctx, PanchangSankrantiParams{
				Date: "2026-11-27", TZ: "Asia/Kolkata", Direction: "previous", Rashi: Ptr(0),
			})
		}, map[string]string{"direction": "previous", "rashi": "0"}},
		{"Yatra", func() (*Response, error) {
			return c.Muhurta.Yatra(ctx, MuhurtaYatraParams{
				Date: "2026-11-27", TZ: "Asia/Kolkata", Direction: "W",
			})
		}, map[string]string{"direction": "W"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := tc.call(); err != nil {
				t.Fatal(err)
			}
			query := <-requests
			for k, want := range tc.want {
				if got := query.Get(k); got != want {
					t.Errorf("%s = %q, want %q", k, got, want)
				}
			}
		})
	}
}
