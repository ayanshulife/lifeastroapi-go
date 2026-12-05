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

func TestKundliFactsVargaReference(t *testing.T) {
	requests := make(chan url.Values, 1)
	c := localClient(t, func(w http.ResponseWriter, r *http.Request) {
		requests <- r.URL.Query()
		io.WriteString(w, "{}")
	}, 0)
	params := ChartKundliFactsParams{Date: "1990-01-15", Time: "10:30", TZ: "Asia/Kolkata"}
	if _, err := c.Chart.KundliFacts(context.Background(), params); err != nil {
		t.Fatal(err)
	}
	if q := <-requests; q.Has("reference") {
		t.Errorf("default request unexpectedly sent reference: %v", q)
	}
	params.Include, params.Vargas, params.Reference = "varga_charts", "D9,D10", "moon"
	if _, err := c.Chart.KundliFacts(context.Background(), params); err != nil {
		t.Fatal(err)
	}
	q := <-requests
	if q.Get("include") != "varga_charts" || q.Get("vargas") != "D9,D10" || q.Get("reference") != "moon" {
		t.Errorf("varga chart query = %v", q)
	}
}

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

func TestAshtottariJaiminiAndMuhurtaRites(t *testing.T) {
	type request struct {
		path  string
		query url.Values
	}
	requests := make(chan request, 1)
	c := localClient(t, func(w http.ResponseWriter, r *http.Request) {
		requests <- request{r.URL.Path, r.URL.Query()}
		io.WriteString(w, "{}")
	}, 0)
	ctx := context.Background()
	const lat, lon, tz = 19.076, 72.8777, "Asia/Kolkata"
	birth := map[string]string{"date": "1990-01-15", "time": "10:30", "tz": tz, "lat": "19.076", "lon": "72.8777"}
	moment := map[string]string{"date": "2027-01-18", "time": "10:30", "tz": tz, "lat": "19.076", "lon": "72.8777"}
	with := func(base map[string]string, extra ...string) map[string]string {
		out := make(map[string]string, len(base)+len(extra)/2)
		for k, v := range base {
			out[k] = v
		}
		for i := 0; i < len(extra); i += 2 {
			out[extra[i]] = extra[i+1]
		}
		return out
	}
	for _, tc := range []struct {
		name   string
		call   func() (*Response, error)
		path   string
		want   map[string]string
		absent []string
	}{
		{"Ashtottari", func() (*Response, error) {
			return c.Dasha.Ashtottari(ctx, DashaAshtottariParams{
				Lat: lat, Lon: lon, Date: "1990-01-15", Time: "10:30", TZ: tz,
				Depth: Ptr(2), Scheme: Ptr(27), AntarStart: "next_lord", Lang: Hindi,
			})
		}, "/v1/dasha/ashtottari", with(birth, "depth", "2", "scheme", "27", "antar_start", "next_lord", "lang", "hi", "locale", "hi"), []string{"birth.date", "at"}},
		{"Ashtottari current", func() (*Response, error) {
			return c.Dasha.AshtottariCurrent(ctx, DashaAshtottariCurrentParams{
				Lat: lat, Lon: lon, Date: "1990-01-15", Time: "10:30", TZ: tz,
				At: "2027-01-15T00:00:00Z", Scheme: Ptr(28), AntarStart: "maha_lord",
			})
		}, "/v1/dasha/ashtottari/current", with(birth, "at", "2027-01-15T00:00:00Z", "scheme", "28", "antar_start", "maha_lord"), []string{"depth", "lang"}},
		{"Ashtottari defaults", func() (*Response, error) {
			return c.Dasha.Ashtottari(ctx, DashaAshtottariParams{Lat: lat, Lon: lon, Date: "1990-01-15", Time: "10:30", TZ: tz})
		}, "/v1/dasha/ashtottari", birth, []string{"depth", "scheme", "antar_start"}},
		{"Arudha padas", func() (*Response, error) {
			return c.Chart.ArudhaPadas(ctx, ChartArudhaPadasParams{
				Lat: lat, Lon: lon, Date: "1990-01-15", Time: "10:30", TZ: tz,
				Exception: "none", ScorpioLord: "ketu", AquariusLord: "rahu",
			})
		}, "/v1/chart/arudha-padas", with(birth, "exception", "none", "scorpio_lord", "ketu", "aquarius_lord", "rahu"), nil},
		{"Upapada", func() (*Response, error) {
			return c.Chart.Upapada(ctx, ChartUpapadaParams{
				Lat: lat, Lon: lon, Date: "1990-01-15", Time: "10:30", TZ: tz,
				Exception: "none", ScorpioLord: "ketu", AquariusLord: "rahu",
			})
		}, "/v1/chart/upapada", with(birth, "exception", "none", "scorpio_lord", "ketu", "aquarius_lord", "rahu"), nil},
		{"Argala", func() (*Response, error) {
			return c.Chart.Argala(ctx, ChartArgalaParams{
				Lat: lat, Lon: lon, Date: "1990-01-15", Time: "10:30", TZ: tz,
				House: Ptr(7), IncludeEighth: Ptr(true), NodeReversal: "rahu_ketu", VipareetaMinMalefics: Ptr(2),
			})
		}, "/v1/chart/argala", with(birth, "house", "7", "include_eighth", "true", "node_reversal", "rahu_ketu", "vipareeta_min_malefics", "2"), nil},
		{"Argala defaults", func() (*Response, error) {
			return c.Chart.Argala(ctx, ChartArgalaParams{Lat: lat, Lon: lon, Date: "1990-01-15", Time: "10:30", TZ: tz})
		}, "/v1/chart/argala", birth, []string{"house", "include_eighth", "node_reversal", "vipareeta_min_malefics"}},
		{"Vahan", func() (*Response, error) {
			return c.Muhurta.Vahan(ctx, MuhurtaVahanParams{Lat: lat, Lon: lon, TZ: tz, Date: "2027-01-18", Time: "10:30"})
		}, "/v1/muhurta/vahan", moment, []string{"start_date"}},
		{"Bhoomi pujan", func() (*Response, error) {
			return c.Muhurta.BhoomiPujan(ctx, MuhurtaBhoomiPujanParams{Lat: lat, Lon: lon, TZ: tz, Date: "2027-01-18", Time: "10:30"})
		}, "/v1/muhurta/bhoomi-pujan", moment, []string{"start_date"}},
		{"Upanayan", func() (*Response, error) {
			return c.Muhurta.Upanayan(ctx, MuhurtaUpanayanParams{Lat: lat, Lon: lon, TZ: tz, Date: "2027-01-18", Time: "10:30", Lang: Marathi})
		}, "/v1/muhurta/upanayan", with(moment, "lang", "mr"), []string{"start_date"}},
		{"Annaprashan", func() (*Response, error) {
			return c.Muhurta.Annaprashan(ctx, MuhurtaAnnaprashanParams{
				Lat: lat, Lon: lon, TZ: tz, Date: "2027-01-18", Time: "10:30", BirthDate: "2026-07-01", Sex: "female",
			})
		}, "/v1/muhurta/annaprashan", with(moment, "birth_date", "2026-07-01", "sex", "female"), nil},
		{"Annaprashan without birth date", func() (*Response, error) {
			return c.Muhurta.Annaprashan(ctx, MuhurtaAnnaprashanParams{Lat: lat, Lon: lon, TZ: tz, Date: "2027-01-18", Time: "10:30"})
		}, "/v1/muhurta/annaprashan", moment, []string{"birth_date", "sex"}},
		{"Vidyarambh", func() (*Response, error) {
			return c.Muhurta.Vidyarambh(ctx, MuhurtaVidyarambhParams{Lat: lat, Lon: lon, TZ: tz, Date: "2027-01-18", Time: "10:30", BirthDate: "2022-03-10"})
		}, "/v1/muhurta/vidyarambh", with(moment, "birth_date", "2022-03-10"), nil},
		{"Karnavedha", func() (*Response, error) {
			return c.Muhurta.Karnavedha(ctx, MuhurtaKarnavedhaParams{Lat: lat, Lon: lon, TZ: tz, Date: "2027-01-18", Time: "10:30", BirthDate: "2026-11-01"})
		}, "/v1/muhurta/karnavedha", with(moment, "birth_date", "2026-11-01"), nil},
		{"Best time yatra with direction", func() (*Response, error) {
			return c.Muhurta.BestTime(ctx, MuhurtaBestTimeParams{
				Lat: lat, Lon: lon, TZ: tz, StartDate: "2027-01-01", EndDate: "2027-01-31", Purpose: "yatra", Direction: "NE",
			})
		}, "/v1/muhurta/best-time", map[string]string{"purpose": "yatra", "direction": "NE", "start_date": "2027-01-01", "end_date": "2027-01-31"}, nil},
		{"Yatra without direction", func() (*Response, error) {
			return c.Muhurta.Yatra(ctx, MuhurtaYatraParams{Lat: lat, Lon: lon, TZ: tz, Date: "2027-01-18", Time: "07:00"})
		}, "/v1/muhurta/yatra", map[string]string{"date": "2027-01-18", "time": "07:00"}, []string{"direction"}},
		{"Yatra with direction", func() (*Response, error) {
			return c.Muhurta.Yatra(ctx, MuhurtaYatraParams{Lat: lat, Lon: lon, TZ: tz, Date: "2027-01-18", Time: "07:00", Direction: "W"})
		}, "/v1/muhurta/yatra", map[string]string{"direction": "W"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := tc.call(); err != nil {
				t.Fatal(err)
			}
			got := <-requests
			if got.path != tc.path {
				t.Errorf("path = %s, want %s", got.path, tc.path)
			}
			for k, want := range tc.want {
				if v := got.query.Get(k); v != want {
					t.Errorf("%s = %q, want %q", k, v, want)
				}
			}
			for _, k := range tc.absent {
				if got.query.Has(k) {
					t.Errorf("%s should be omitted, got %q", k, got.query.Get(k))
				}
			}
		})
	}
	for _, purpose := range []string{"vyapar", "vahan", "bhoomi_pujan"} {
		t.Run("Best time "+purpose, func(t *testing.T) {
			_, err := c.Muhurta.BestTime(ctx, MuhurtaBestTimeParams{
				Lat: lat, Lon: lon, TZ: tz, StartDate: "2027-01-01", EndDate: "2027-01-31", Purpose: purpose,
			})
			if err != nil {
				t.Fatal(err)
			}
			got := <-requests
			if got.query.Get("purpose") != purpose || got.query.Has("direction") {
				t.Errorf("query = %v", got.query)
			}
		})
	}
	t.Run("Muhurta date defaults to today", func(t *testing.T) {
		if _, err := c.Muhurta.Vahan(ctx, MuhurtaVahanParams{Lat: lat, Lon: lon, TZ: tz}); err != nil {
			t.Fatal(err)
		}
		got := <-requests
		if _, err := time.Parse(time.DateOnly, got.query.Get("date")); err != nil || got.query.Has("time") {
			t.Errorf("query = %v", got.query)
		}
	})
}
