package clock

import (
	"testing"
	"time"
)

func TestFromFakeNow(t *testing.T) {
	c, err := FromFakeNow("2025-03-05T18:00:00Z", "demo")
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Now(); !got.Equal(time.Date(2025, 3, 5, 18, 0, 0, 0, time.UTC)) {
		t.Fatalf("Now() = %v", got)
	}
	if _, ok := mustClock(t, "2025-03-05T18:00:00Z", "production").(System); !ok {
		t.Fatal("production must ignore fake now")
	}
	if _, ok := mustClock(t, "", "demo").(System); !ok {
		t.Fatal("empty fake now must use the system clock")
	}
	if _, err := FromFakeNow("yesterday", "demo"); err == nil {
		t.Fatal("expected an error for a malformed timestamp")
	}
}

func TestDateInPacific(t *testing.T) {
	tests := []struct {
		utc  string
		want string
	}{
		{"2025-03-04T05:12:00Z", "2025-03-03"},
		{"2025-03-04T08:00:00Z", "2025-03-04"},
		{"2025-07-01T06:59:59Z", "2025-06-30"},
		{"2025-07-01T07:00:00Z", "2025-07-01"},
	}
	for _, tc := range tests {
		ts, _ := time.Parse(time.RFC3339, tc.utc)
		if got := DateIn(ts, Pacific).String(); got != tc.want {
			t.Errorf("DateIn(%s) = %s, want %s", tc.utc, got, tc.want)
		}
	}
}

func TestDateArithmetic(t *testing.T) {
	d := NewDate(2025, 3, 3)
	if got := d.AddDays(90).String(); got != "2025-06-01" {
		t.Fatalf("AddDays = %s", got)
	}
	if !d.AddDays(1).After(d) || !d.Before(d.AddDays(1)) {
		t.Fatal("ordering broken")
	}
}

func mustClock(t *testing.T, raw, env string) Clock {
	t.Helper()
	c, err := FromFakeNow(raw, env)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestDateInEastern(t *testing.T) {
	tests := []struct {
		utc  string
		want string
	}{
		{"2025-03-04T04:59:59Z", "2025-03-03"},
		{"2025-03-04T05:00:00Z", "2025-03-04"},
		{"2025-07-01T03:59:59Z", "2025-06-30"},
		{"2025-07-01T04:00:00Z", "2025-07-01"},
	}
	for _, tc := range tests {
		ts, _ := time.Parse(time.RFC3339, tc.utc)
		if got := DateIn(ts, Eastern).String(); got != tc.want {
			t.Errorf("DateIn(%s) = %s, want %s", tc.utc, got, tc.want)
		}
	}
}
