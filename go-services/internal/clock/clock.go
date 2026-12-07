// Package clock is the time seam. Outside production a request or event may carry a fake
// "now" (the X-Fake-Now header or the fake_now event field), mirroring the Rails middleware.
package clock

import (
	"fmt"
	"strings"
	"time"
	_ "time/tzdata"
)

// Header is the HTTP header that carries a fake now.
const Header = "X-Fake-Now"

// Pacific is the zone the Rails app runs in (config.time_zone).
var Pacific = mustLoad("America/Los_Angeles")

// Eastern is Rails' "Eastern Time (US & Canada)" zone.
var Eastern = mustLoad("America/New_York")

// Clock tells the time.
type Clock interface {
	Now() time.Time
}

// System is the real clock.
type System struct{}

func (System) Now() time.Time { return time.Now().UTC() }

// Fixed always returns the same instant.
type Fixed time.Time

func (f Fixed) Now() time.Time { return time.Time(f).UTC() }

// FromFakeNow returns a Fixed clock for raw when fake time is allowed in appEnv, otherwise the
// system clock. An empty raw value means "use the real time".
func FromFakeNow(raw, appEnv string) (Clock, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || appEnv == "production" {
		return System{}, nil
	}
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return nil, fmt.Errorf("clock: invalid fake now %q", raw)
	}
	return Fixed(t), nil
}

// Date is a calendar date with no time zone.
type Date struct{ t time.Time }

// DateIn returns the calendar date of instant t in loc.
func DateIn(t time.Time, loc *time.Location) Date {
	y, m, d := t.In(loc).Date()
	return NewDate(y, m, d)
}

// NewDate builds a Date.
func NewDate(y int, m time.Month, d int) Date {
	return Date{time.Date(y, m, d, 0, 0, 0, 0, time.UTC)}
}

// ParseDate parses an ISO date (YYYY-MM-DD).
func ParseDate(s string) (Date, error) {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return Date{}, err
	}
	return Date{t}, nil
}

func (d Date) AddDays(n int) Date           { return Date{d.t.AddDate(0, 0, n)} }
func (d Date) After(o Date) bool            { return d.t.After(o.t) }
func (d Date) Before(o Date) bool           { return d.t.Before(o.t) }
func (d Date) IsZero() bool                 { return d.t.IsZero() }
func (d Date) String() string               { return d.t.Format(time.DateOnly) }
func (d Date) MarshalText() ([]byte, error) { return []byte(d.String()), nil }

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}
