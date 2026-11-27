package lifeastroapi

import (
	"net/url"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // Make IANA dates work in containers without system tzdata.
)

// Language selects the language of supported API responses.
type Language string

const (
	English   Language = "en"
	Hindi     Language = "hi"
	Marathi   Language = "mr"
	Gujarati  Language = "gu"
	Bengali   Language = "bn"
	Telugu    Language = "te"
	Tamil     Language = "ta"
	Kannada   Language = "kn"
	Malayalam Language = "ml"
	Punjabi   Language = "pa"
)

// Ptr supplies an explicit optional value, including zero or false.
func Ptr[T any](value T) *T { return &value }

// BirthInput describes a birth for endpoints with a nested birth, partner or
// comparison input. Zero coordinates are valid. Date and time follow the API's
// YYYY-MM-DD and HH:MM formats, and TZ should be an IANA timezone or UTC offset.
type BirthInput struct {
	Date string
	Time string
	TZ   string
	Lat  float64
	Lon  float64
}

func (b BirthInput) addTo(q url.Values, prefix string) {
	q.Set(prefix+"date", b.Date)
	q.Set(prefix+"time", b.Time)
	q.Set(prefix+"tz", b.TZ)
	q.Set(prefix+"lat", strconv.FormatFloat(b.Lat, 'f', -1, 64))
	q.Set(prefix+"lon", strconv.FormatFloat(b.Lon, 'f', -1, 64))
}

// Coordinates is a latitude/longitude pair in degrees. Its zero value is the
// geographic location at latitude 0, longitude 0.
type Coordinates struct {
	Lat float64
	Lon float64
}

// TransitBirthInput describes an optional natal reference for Transit.Windows.
// Leave Location nil to calculate houses from the natal Moon only.
type TransitBirthInput struct {
	Date     string
	Time     string
	TZ       string
	Location *Coordinates
}

func (b TransitBirthInput) addTo(q url.Values, prefix string) {
	q.Set(prefix+"date", b.Date)
	if b.Time != "" {
		q.Set(prefix+"time", b.Time)
	}
	q.Set(prefix+"tz", b.TZ)
	if b.Location != nil {
		q.Set(prefix+"lat", strconv.FormatFloat(b.Location.Lat, 'f', -1, 64))
		q.Set(prefix+"lon", strconv.FormatFloat(b.Location.Lon, 'f', -1, 64))
	}
}

func todayIn(tz string) string {
	return dateIn(time.Now(), tz)
}

func dateIn(now time.Time, tz string) string {
	tz = strings.TrimSpace(tz)
	if tz == "" || tz == "Z" || strings.EqualFold(tz, "utc") || strings.EqualFold(tz, "gmt") {
		return now.UTC().Format(time.DateOnly)
	}
	// The API accepts unsigned HH:MM and HHMM as positive offsets.
	offset := tz
	if n := len(tz); !strings.HasPrefix(tz, "+") && !strings.HasPrefix(tz, "-") &&
		(n == 4 || (n == 5 && tz[2] == ':')) {
		offset = "+" + tz
	}
	if strings.HasPrefix(offset, "+") || strings.HasPrefix(offset, "-") {
		for _, layout := range []string{"-07:00", "-0700", "-07"} {
			if parsed, err := time.Parse(layout, offset); err == nil {
				return now.In(parsed.Location()).Format(time.DateOnly)
			}
		}
	}
	if zone, err := time.LoadLocation(tz); err == nil {
		return now.In(zone).Format(time.DateOnly)
	}
	// Preserve the original timezone so the API can reject an invalid name.
	return now.UTC().Format(time.DateOnly)
}
