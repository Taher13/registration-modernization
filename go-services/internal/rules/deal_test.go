package rules

import "testing"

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
