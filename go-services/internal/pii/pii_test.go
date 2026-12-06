package pii

import (
	"reflect"
	"testing"
)

func TestRedact(t *testing.T) {
	tk := New("k")
	in := map[string]any{
		"deal_id":    "CA-1",
		"registrant": map[string]any{"name": "Ada", "county": "Alameda", "driver_licence_number": "D1234567", "street": nil},
		"owners":     []any{"Ada", "Bo"},
		"total":      float64(12),
	}
	got := tk.Redact(in).(map[string]any)
	want := map[string]any{
		"deal_id":    "CA-1",
		"registrant": map[string]any{"name": tk.Token("Ada"), "county": "Alameda", "driver_licence_number": tk.Token("D1234567"), "street": nil},
		"owners":     []any{tk.Token("Ada"), tk.Token("Bo")},
		"total":      float64(12),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
	if tk.Token("Ada") == New("other").Token("Ada") {
		t.Fatal("token must depend on the key")
	}
}
