package facade

import "testing"

func TestCompare(t *testing.T) {
	rp := []byte(`{"total_cents": 100, "fees": [{"code": "A", "amount_cents": 100}]}`)
	subs := []byte(`[{"idempotency_key": "D:temp_tag", "body": {"expires_on": "2025-06-01"}}]`)
	if d := Compare(rp, []byte(`{"fees": [{"amount_cents": 100, "code": "A"}], "total_cents": 100}`), subs, subs); len(d) != 0 {
		t.Fatalf("expected a match, got %v", d)
	}
	other := []byte(`[{"idempotency_key": "D:temp_tag", "body": {"expires_on": "2025-06-02"}}]`)
	d := Compare(rp, rp, subs, other)
	if len(d) != 1 || d[0].Path != "submissions.D:temp_tag.body.expires_on" {
		t.Fatalf("unexpected diff %v", d)
	}
	if d := Compare(rp, rp, subs, []byte(`[]`)); len(d) != 1 {
		t.Fatalf("missing submission must be a difference, got %v", d)
	}
}
