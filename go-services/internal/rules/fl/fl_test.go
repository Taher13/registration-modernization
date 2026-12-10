package fl

import (
	"reflect"
	"testing"
	"time"

	"github.com/Taher13/registration-modernization/go-services/internal/rules"
)

func str(s string) *string { return &s }

// baseDeal is a resident individual buying a gas car in Miami-Dade, paid in cash, with no prior
// plate, delivered 2025-03-03 21:12 Pacific (05:12 UTC the next day).
func baseDeal() rules.Deal {
	return rules.Deal{
		DealID:       "FL-T-0001",
		VIN:          "ZZZ1A2B3C4D5E6F78",
		Model:        "Talon Sport",
		NewVehicle:   true,
		PriceCents:   4_000_000,
		CurbWeightKg: 1_800,
		DeliveredAt:  time.Date(2025, 3, 4, 5, 12, 0, 0, time.UTC),
		Jurisdiction: "FL",
		Buyer: rules.Buyer{
			Kind:          "individual",
			FullName:      "Ada Quill",
			Street:        str("1 Elm St"),
			City:          str("Lakeview"),
			PostalCode:    str("33101"),
			County:        str("Miami-Dade"),
			Residence:     "FL",
			DriverLicence: str("A123-456-78-901-2"),
		},
	}
}

var now = time.Date(2025, 3, 5, 18, 0, 0, 0, time.UTC)

func prepare(d rules.Deal) (rules.Packet, []rules.Submission) {
	return rules.Prepare(Rules{}, d, now)
}

type fee struct {
	code   string
	amount int64
}

func fees(p rules.Packet) []fee {
	out := []fee{}
	for _, l := range p.Fees {
		out = append(out, fee{l.Code, int64(l.AmountCents)})
	}
	return out
}

func kinds(subs []rules.Submission) []string {
	out := []string{}
	for _, s := range subs {
		out = append(out, s.Kind)
	}
	return out
}

func TestFeeLines(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*rules.Deal)
		want   []fee
	}{
		{"resident: registration, new plate, class B, surcharge", func(*rules.Deal) {},
			[]fee{{"FL_REGISTRATION_FEE", 4_610}, {"FL_NEW_PLATE_FEE", 2_810}, {"FL_WEIGHT_CLASS_B", 2_725}, {"FL_COUNTY_SURCHARGE", 20_000}}},
		{"non-resident pays the temp tag fee only", func(d *rules.Deal) { d.Buyer.Residence = "GA" },
			[]fee{{"FL_TEMP_TAG_FEE", 250}}},
		{"prior plate skips the new plate fee", func(d *rules.Deal) { d.Buyer.HasPriorPlate = true },
			[]fee{{"FL_REGISTRATION_FEE", 4_610}, {"FL_WEIGHT_CLASS_B", 2_725}, {"FL_COUNTY_SURCHARGE", 20_000}}},
		{"ev fee for ev models", func(d *rules.Deal) { d.Model = "Sable" },
			[]fee{{"FL_REGISTRATION_FEE", 4_610}, {"FL_NEW_PLATE_FEE", 2_810}, {"FL_WEIGHT_CLASS_B", 2_725}, {"FL_EV_FEE", 13_500}, {"FL_COUNTY_SURCHARGE", 20_000}}},
		{"no ev fee for a plug-in hybrid", func(d *rules.Deal) { d.Model = "Kestrel Range" },
			[]fee{{"FL_REGISTRATION_FEE", 4_610}, {"FL_NEW_PLATE_FEE", 2_810}, {"FL_WEIGHT_CLASS_B", 2_725}, {"FL_COUNTY_SURCHARGE", 20_000}}},
		{"below 1,600 kg is class A", func(d *rules.Deal) { d.CurbWeightKg = 1_599 },
			[]fee{{"FL_REGISTRATION_FEE", 4_610}, {"FL_NEW_PLATE_FEE", 2_810}, {"FL_WEIGHT_CLASS_A", 1_450}, {"FL_COUNTY_SURCHARGE", 20_000}}},
		{"missing curb weight is 0 kg, class A", func(d *rules.Deal) { d.CurbWeightKg = 0 },
			[]fee{{"FL_REGISTRATION_FEE", 4_610}, {"FL_NEW_PLATE_FEE", 2_810}, {"FL_WEIGHT_CLASS_A", 1_450}, {"FL_COUNTY_SURCHARGE", 20_000}}},
		{"exactly 1,600 kg is class B", func(d *rules.Deal) { d.CurbWeightKg = 1_600 },
			[]fee{{"FL_REGISTRATION_FEE", 4_610}, {"FL_NEW_PLATE_FEE", 2_810}, {"FL_WEIGHT_CLASS_B", 2_725}, {"FL_COUNTY_SURCHARGE", 20_000}}},
		{"exactly 2,300 kg is class C", func(d *rules.Deal) { d.CurbWeightKg = 2_300 },
			[]fee{{"FL_REGISTRATION_FEE", 4_610}, {"FL_NEW_PLATE_FEE", 2_810}, {"FL_WEIGHT_CLASS_C", 4_500}, {"FL_COUNTY_SURCHARGE", 20_000}}},
		{"trade-in equal to price: no surcharge line", func(d *rules.Deal) { d.TradeInCents = d.PriceCents },
			[]fee{{"FL_REGISTRATION_FEE", 4_610}, {"FL_NEW_PLATE_FEE", 2_810}, {"FL_WEIGHT_CLASS_B", 2_725}}},
		{"surcharge rounding to zero: no surcharge line", func(d *rules.Deal) { d.PriceCents = 100 },
			[]fee{{"FL_REGISTRATION_FEE", 4_610}, {"FL_NEW_PLATE_FEE", 2_810}, {"FL_WEIGHT_CLASS_B", 2_725}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := baseDeal()
			tc.mutate(&d)
			p, _ := prepare(d)
			if got := fees(p); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("fees = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCountySurcharge(t *testing.T) {
	tests := []struct {
		name    string
		county  *string
		price   int64
		tradeIn int64
		want    int64
	}{
		{"Miami-Dade half cent rounds to even (down)", str("Miami-Dade"), 4_000_100, 0, 20_000},
		{"Miami-Dade half cent rounds to even (up)", str("Miami-Dade"), 4_000_300, 0, 20_002},
		{"Broward half cent after trade-in", str("Broward"), 3_300_600, 500_000, 21_004},
		{"Hillsborough", str("Hillsborough"), 4_000_000, 0, 10_000},
		{"Orange", str("Orange"), 4_000_000, 0, 18_000},
		{"Duval", str("Duval"), 4_000_000, 0, 24_000},
		{"Pinellas", str("Pinellas"), 4_000_000, 0, 14_000},
		{"unknown county uses the default rate", str("Leon"), 3_001_500, 0, 9_004},
		{"missing county uses the default rate", nil, 4_000_000, 0, 12_000},
		{"nothing taxable", str("Broward"), 1_000_000, 1_500_000, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := baseDeal()
			d.Buyer.County, d.PriceCents, d.TradeInCents = tc.county, tc.price, tc.tradeIn
			if got := int64(countySurcharge(d)); got != tc.want {
				t.Fatalf("countySurcharge = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestDocuments(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*rules.Deal)
		want   []string
	}{
		{"resident individual", func(*rules.Deal) {}, []string{"MCO", "TITLE_APPLICATION", "BILL_OF_SALE"}},
		{"business adds power of attorney", func(d *rules.Deal) { d.Buyer.Kind = "business" },
			[]string{"MCO", "TITLE_APPLICATION", "BILL_OF_SALE", "POWER_OF_ATTORNEY"}},
		{"lease adds power of attorney and lease agreement", func(d *rules.Deal) { d.Buyer.Kind = "lease"; d.LessorName = str("Keystone Lease Co") },
			[]string{"MCO", "TITLE_APPLICATION", "BILL_OF_SALE", "POWER_OF_ATTORNEY", "LEASE_AGREEMENT"}},
		{"non-resident", func(d *rules.Deal) {
			d.Buyer.Residence = "AL"
			d.Buyer.Kind = "lease"
			d.LessorName = str("Keystone Lease Co")
		},
			[]string{"MCO", "BILL_OF_SALE", "HOME_STATE_REGISTRATION_FORMS"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := baseDeal()
			tc.mutate(&d)
			p, _ := prepare(d)
			if !reflect.DeepEqual(p.Documents, tc.want) {
				t.Fatalf("documents = %v, want %v", p.Documents, tc.want)
			}
		})
	}
}

func TestWarnings(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*rules.Deal)
		want   []string
	}{
		{"none", func(*rules.Deal) {}, []string{}},
		{"out of state", func(d *rules.Deal) { d.Buyer.Residence = "GA"; d.Buyer.County = nil },
			[]string{"FL_OUT_OF_STATE_BUYER"}},
		{"trade exceeds price, out of state too", func(d *rules.Deal) { d.Buyer.Residence = "GA"; d.TradeInCents = d.PriceCents + 1 },
			[]string{"FL_OUT_OF_STATE_BUYER", "FL_TRADE_EXCEEDS_PRICE"}},
		{"trade equal to price does not warn", func(d *rules.Deal) { d.TradeInCents = d.PriceCents }, []string{}},
		{"unknown county", func(d *rules.Deal) { d.Buyer.County = str("Monroe") }, []string{"FL_SURCHARGE_DEFAULT_RATE"}},
		{"missing county", func(d *rules.Deal) { d.Buyer.County = nil }, []string{"FL_SURCHARGE_DEFAULT_RATE"}},
		{"unknown county warns even with nothing taxable", func(d *rules.Deal) { d.Buyer.County = str("Alachua"); d.TradeInCents = d.PriceCents + 1 },
			[]string{"FL_TRADE_EXCEEDS_PRICE", "FL_SURCHARGE_DEFAULT_RATE"}},
		{"lower-case residence is a resident", func(d *rules.Deal) { d.Buyer.Residence = "fl" }, []string{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := baseDeal()
			tc.mutate(&d)
			p, _ := prepare(d)
			if !reflect.DeepEqual(p.Warnings, tc.want) {
				t.Fatalf("warnings = %v, want %v", p.Warnings, tc.want)
			}
		})
	}
}

func TestDatesUseUTCForTempTagAndPacificOtherwise(t *testing.T) {
	d := baseDeal()
	d.LienholderName, d.LienholderELT = str("Summit Auto Finance"), str("ELT-SAF")
	p, subs := prepare(d)
	// Delivered 2025-03-03 Pacific, 2025-03-04 UTC.
	if got := *p.TempTag.ExpiresOn; got != "2025-04-03" {
		t.Fatalf("temp tag expires_on = %s, want 2025-04-03 (UTC date + 30)", got)
	}
	if got := *p.LienFiling.DueOn; got != "2025-04-02" {
		t.Fatalf("lien due_on = %s, want 2025-04-02 (Pacific date + 30)", got)
	}
	if got := *p.SubmissionDueOn; got != "2025-04-02" {
		t.Fatalf("submission_due_on = %s, want 2025-04-02 (Pacific date + 30)", got)
	}
	for _, s := range subs {
		if s.Kind == "temp_tag" && s.Payload["issued_on"] != "2025-03-04" {
			t.Fatalf("temp tag issued_on = %v, want 2025-03-04", s.Payload["issued_on"])
		}
	}
}

func TestLienAndSubmissions(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*rules.Deal)
		lien   string
		kinds  []string
	}{
		{"resident cash", func(*rules.Deal) {}, "none", []string{"registration_application", "title_application", "temp_tag"}},
		{"resident financed files an ELT lien", func(d *rules.Deal) { d.LienholderName, d.LienholderELT = str("Northgate Lending"), str("ELT-NGL") },
			"elt", []string{"registration_application", "title_application", "temp_tag", "lien_filing"}},
		{"non-resident financed files nothing but the temp tag", func(d *rules.Deal) {
			d.Buyer.Residence = "GA"
			d.LienholderName, d.LienholderELT = str("Northgate Lending"), str("ELT-NGL")
		}, "none", []string{"temp_tag"}},
		{"used vehicle is rejected", func(d *rules.Deal) { d.NewVehicle = false }, "none", []string{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := baseDeal()
			tc.mutate(&d)
			p, subs := prepare(d)
			if p.LienFiling.Method != tc.lien {
				t.Fatalf("lien method = %s, want %s", p.LienFiling.Method, tc.lien)
			}
			if got := kinds(subs); !reflect.DeepEqual(got, tc.kinds) {
				t.Fatalf("submissions = %v, want %v", got, tc.kinds)
			}
		})
	}
}
