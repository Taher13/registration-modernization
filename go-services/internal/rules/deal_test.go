package rules

import (
	"testing"
	"time"
)

func TestParseDealCastsIntegersLikeActiveRecord(t *testing.T) {
	raw := `{"deal_id":"CA-1","vin":"ZZZ1A2B3C4D5E6F78","price_cents":"5432150","trade_in_cents":"1200.9",
		"curb_weight_kg":2100,"delivery_at":"2025-03-04T05:12:00Z","delivery_jurisdiction":"ca",
		"buyer":{"type":"individual","name":"Ada Quill"}}`
	d, err := ParseDeal([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if d.PriceCents != 5432150 || d.TradeInCents != 1200 || d.CurbWeightKg != 2100 {
		t.Fatalf("got price %d trade-in %d weight %d", d.PriceCents, d.TradeInCents, d.CurbWeightKg)
	}
	for in, want := range map[string]int64{`"2e5"`: 2, `"abc"`: 0, `" 12x"`: 12, `"-3"`: -3, `"+4"`: 4, `"1_000"`: 1000, `"0x1A"`: 0, `2e5`: 200000, `12.9`: 12} {
		var n Int
		if err := n.UnmarshalJSON([]byte(in)); err != nil || int64(n) != want {
			t.Errorf("%s: got %d, %v; want %d", in, n, err, want)
		}
	}
}

func TestNormalizePostalStripsLikeRuby(t *testing.T) {
	for in, want := range map[string]string{" m5v 2t6\t": "M5V 2T6", "\x00M5V 2T6\v": "M5V 2T6", "\u00a0M5V 2T6\u00a0": "\u00a0M5V 2T6\u00a0"} {
		v := in
		if got := normalizePostal(&v); got == nil || *got != want {
			t.Errorf("%q: got %v, want %q", in, got, want)
		}
	}
	for _, blank := range []string{" \t", "\u00a0\u00a0", "\u3000"} {
		if got := normalizePostal(&blank); got != nil {
			t.Errorf("%q: got %q, want nil (String#presence)", blank, *got)
		}
	}
}

func TestParseISO8601LikeRubyTime(t *testing.T) {
	want := time.Date(2025, 8, 28, 17, 3, 29, 0, time.UTC)
	for _, in := range []string{"2025-08-28T17:03:29Z", "2025-08-28T12:03:29-05:00", "2025-08-28T12:03:29-0500", "2025-08-28T12:03:29-05", "2025-08-28t17:03:29z", " 2025-08-28T17:03:29Z\n"} {
		got, err := parseISO8601(in)
		if err != nil || !got.Equal(want) {
			t.Errorf("%q: got %v, %v; want %v", in, got, err, want)
		}
	}
	if got, err := parseISO8601("2025-08-28T17:03:29.5+0130"); err != nil || !got.Equal(time.Date(2025, 8, 28, 15, 33, 29, 5e8, time.UTC)) {
		t.Errorf("fractional compact offset: got %v, %v", got, err)
	}
	if got, err := parseISO8601("2025-08-28T17:03:29"); err != nil || !got.Equal(time.Date(2025, 8, 28, 17, 3, 29, 0, time.Local)) {
		t.Errorf("no offset is local time: got %v, %v", got, err)
	}
	for _, in := range []string{"", "2025-08-28", "2025-08-28 17:03:29Z", "2025-08-28T17:03Z", "\u00a02025-08-28T17:03:29Z", "2025-13-28T17:03:29Z"} {
		if _, err := parseISO8601(in); err == nil {
			t.Errorf("%q: want error", in)
		}
	}
}
