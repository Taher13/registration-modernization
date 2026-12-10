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

func TestRailsCaptureKeepsEveryRegistrationKind(t *testing.T) {
	for _, k := range []string{"registration_application", "vehicle_permit_application", "title_application", "temp_tag", "lien_filing"} {
		if !isRegistrationKind(k) {
			t.Fatalf("%s must be captured from the Rails ledger", k)
		}
	}
	if isRegistrationKind("temp_tag_reissue") {
		t.Fatal("temp tag reissues are not part of the registration flow")
	}
}
