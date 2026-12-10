package wa

import (
	"reflect"
	"testing"
	"time"

	"github.com/Taher13/registration-modernization/go-services/internal/rules"
)

func str(s string) *string { return &s }

// baseDeal is a resident individual buying a gas car outside the transit district, paid in
// cash, delivered 2025-03-03 21:12 Pacific (05:12 UTC the next day).
func baseDeal() rules.Deal {
	return rules.Deal{
		DealID:       "WA-T-0001",
		VIN:          "ZZZ1A2B3C4D5E6F78",
		Model:        "Talon Sport",
		NewVehicle:   true,
		PriceCents:   4_000_000,
		CurbWeightKg: 1_800,
		DeliveredAt:  time.Date(2025, 3, 4, 5, 12, 0, 0, time.UTC),
		Jurisdiction: "WA",
		Buyer: rules.Buyer{
			Kind:          "individual",
			FullName:      "Ada Quill",
			Street:        str("1 Elm St"),
			City:          str("Lakeview"),
			PostalCode:    str("98501"),
			County:        str("King"),
			Residence:     "WA",
			DriverLicence: str("WDLABC123456"),
		},
	}
}

var (
	legacyNow = time.Date(2025, 3, 5, 18, 0, 0, 0, time.UTC)
	// 2025-07-01 00:00 Pacific is 07:00 UTC.
	lastLegacyNow = time.Date(2025, 7, 1, 6, 59, 59, 0, time.UTC)
	firstNewNow   = time.Date(2025, 7, 1, 7, 0, 0, 0, time.UTC)
)

func prepare(d rules.Deal, now time.Time) (rules.Packet, []rules.Submission) {
	return rules.Prepare(Rules{}, d, now)
}

func feeMap(p rules.Packet) map[string]int64 {
	m := map[string]int64{}
	for _, l := range p.Fees {
		m[l.Code] = int64(l.AmountCents)
	}
	return m
}

func kinds(subs []rules.Submission) []string {
	out := []string{}
	for _, s := range subs {
		out = append(out, s.Kind)
	}
	return out
}

func TestFees(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*rules.Deal)
		now    time.Time
		want   map[string]int64
	}{
		{"legacy schedule, new plate", func(*rules.Deal) {}, legacyNow,
			map[string]int64{"WA_REGISTRATION_FEE": 2500, "WA_PLATE_FEE": 1000}},
		{"prior plate skips plate fee", func(d *rules.Deal) { d.Buyer.HasPriorPlate = true }, legacyNow,
			map[string]int64{"WA_REGISTRATION_FEE": 2500}},
		{"2025-07 schedule from Pacific midnight", func(*rules.Deal) {}, firstNewNow,
			map[string]int64{"WA_REGISTRATION_FEE": 3000, "WA_PLATE_FEE": 1000}},
		{"legacy schedule one second before", func(*rules.Deal) {}, lastLegacyNow,
			map[string]int64{"WA_REGISTRATION_FEE": 2500, "WA_PLATE_FEE": 1000}},
		{"schedule follows today, not delivery date", func(d *rules.Deal) {
			d.DeliveredAt = time.Date(2025, 6, 20, 18, 0, 0, 0, time.UTC)
		}, firstNewNow, map[string]int64{"WA_REGISTRATION_FEE": 3000, "WA_PLATE_FEE": 1000}},
		{"ev legacy", func(d *rules.Deal) { d.Model = "Sable" }, legacyNow,
			map[string]int64{"WA_REGISTRATION_FEE": 2500, "WA_PLATE_FEE": 1000, "WA_EV_FEE": 10000}},
		{"ev 2025-07", func(d *rules.Deal) { d.Model = "Kestrel" }, firstNewNow,
			map[string]int64{"WA_REGISTRATION_FEE": 3000, "WA_PLATE_FEE": 1000, "WA_EV_FEE": 15000}},
		{"phev legacy has no hybrid fee", func(d *rules.Deal) { d.Model = "Kestrel Range" }, legacyNow,
			map[string]int64{"WA_REGISTRATION_FEE": 2500, "WA_PLATE_FEE": 1000}},
		{"phev 2025-07 hybrid fee", func(d *rules.Deal) { d.Model = "Kestrel Range" }, firstNewNow,
			map[string]int64{"WA_REGISTRATION_FEE": 3000, "WA_PLATE_FEE": 1000, "WA_HYBRID_FEE": 7500}},
		{"plain hybrid pays no hybrid fee", func(d *rules.Deal) { d.Model = "Talon" }, firstNewNow,
			map[string]int64{"WA_REGISTRATION_FEE": 3000, "WA_PLATE_FEE": 1000}},
		{"weight at limit pays nothing", func(d *rules.Deal) { d.CurbWeightKg = 2_700 }, legacyNow,
			map[string]int64{"WA_REGISTRATION_FEE": 2500, "WA_PLATE_FEE": 1000}},
		{"weight above limit", func(d *rules.Deal) { d.CurbWeightKg = 2_701 }, legacyNow,
			map[string]int64{"WA_REGISTRATION_FEE": 2500, "WA_PLATE_FEE": 1000, "WA_WEIGHT_FEE": 5300}},
		{"transit tax on gross price ignores trade-in", func(d *rules.Deal) {
			d.Buyer.PostalCode = str("98101")
			d.TradeInCents = 1_000_000
		}, legacyNow, map[string]int64{"WA_REGISTRATION_FEE": 2500, "WA_PLATE_FEE": 1000, "WA_REGIONAL_TRANSIT_TAX": 44000}},
		{"transit tax half cent rounds up", func(d *rules.Deal) {
			d.Buyer.PostalCode = str("98101")
			d.PriceCents = 4_000_050 // 44000.55
		}, legacyNow, map[string]int64{"WA_REGISTRATION_FEE": 2500, "WA_PLATE_FEE": 1000, "WA_REGIONAL_TRANSIT_TAX": 44001}},
		{"transit tax exact half rounds up", func(d *rules.Deal) {
			d.Buyer.PostalCode = str("98101")
			d.PriceCents = 1_500 // 16.5
		}, legacyNow, map[string]int64{"WA_REGISTRATION_FEE": 2500, "WA_PLATE_FEE": 1000, "WA_REGIONAL_TRANSIT_TAX": 17}},
		{"zip+4 in transit district", func(d *rules.Deal) { d.Buyer.PostalCode = str("98101-1234") }, legacyNow,
			map[string]int64{"WA_REGISTRATION_FEE": 2500, "WA_PLATE_FEE": 1000, "WA_REGIONAL_TRANSIT_TAX": 44000}},
		{"nonresident pays nothing", func(d *rules.Deal) { d.Buyer.Residence = "OR"; d.Buyer.PostalCode = str("98101") }, legacyNow,
			map[string]int64{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := baseDeal()
			tc.mutate(&d)
			p, _ := prepare(d, tc.now)
			if got := feeMap(p); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("fees = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDocumentsAndWarnings(t *testing.T) {
	tests := []struct {
		name     string
		mutate   func(*rules.Deal)
		docs     []string
		warnings []string
	}{
		{"resident individual", func(*rules.Deal) {}, []string{"MCO", "TITLE_APPLICATION", "BILL_OF_SALE"}, []string{}},
		{"resident business", func(d *rules.Deal) { d.Buyer.Kind = "business" },
			[]string{"MCO", "TITLE_APPLICATION", "BILL_OF_SALE", "POWER_OF_ATTORNEY"}, []string{}},
		{"resident lease", func(d *rules.Deal) { d.Buyer.Kind = "lease"; d.LessorName = str("Keystone Lease Co") },
			[]string{"MCO", "TITLE_APPLICATION", "BILL_OF_SALE", "LEASE_AGREEMENT"}, []string{}},
		{"resident in transit district", func(d *rules.Deal) { d.Buyer.PostalCode = str("98402") },
			[]string{"MCO", "TITLE_APPLICATION", "BILL_OF_SALE"}, []string{"WA_TRANSIT_DISTRICT"}},
		{"nonresident in transit district", func(d *rules.Deal) { d.Buyer.Residence = "ID"; d.Buyer.PostalCode = str("98402") },
			[]string{"MCO", "BILL_OF_SALE", "HOME_STATE_REGISTRATION_FORMS"}, []string{"WA_NONRESIDENT_BUYER"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := baseDeal()
			tc.mutate(&d)
			p, _ := prepare(d, legacyNow)
			if !reflect.DeepEqual(p.Documents, tc.docs) {
				t.Fatalf("documents = %v, want %v", p.Documents, tc.docs)
			}
			if !reflect.DeepEqual(p.Warnings, tc.warnings) {
				t.Fatalf("warnings = %v, want %v", p.Warnings, tc.warnings)
			}
		})
	}
}

func TestDatesAndLien(t *testing.T) {
	tests := []struct {
		name       string
		mutate     func(*rules.Deal)
		lien       rules.LienFiling
		submission []string
	}{
		{"cash resident", func(*rules.Deal) {}, rules.LienFiling{Method: "none"},
			[]string{"registration_application", "title_application", "temp_tag"}},
		{"financed resident files ELT lien 10 days after Pacific delivery date",
			func(d *rules.Deal) { d.LienholderName = str("Summit Auto Finance"); d.LienholderELT = str("ELT-SAF") },
			rules.LienFiling{Required: true, Method: "elt", DueOn: str("2025-03-13")},
			[]string{"registration_application", "title_application", "temp_tag", "lien_filing"}},
		{"financed nonresident files no lien", func(d *rules.Deal) {
			d.Buyer.Residence = "OR"
			d.LienholderName = str("Summit Auto Finance")
		}, rules.LienFiling{Method: "none"}, []string{"temp_tag"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := baseDeal()
			tc.mutate(&d)
			p, subs := prepare(d, legacyNow)
			if !reflect.DeepEqual(p.LienFiling, tc.lien) {
				t.Fatalf("lien = %+v, want %+v", p.LienFiling, tc.lien)
			}
			if got := kinds(subs); !reflect.DeepEqual(got, tc.submission) {
				t.Fatalf("submissions = %v, want %v", got, tc.submission)
			}
			if p.TempTag.ValidDays != TempTagDays || *p.TempTag.ExpiresOn != "2025-04-17" {
				t.Fatalf("temp tag = %+v", p.TempTag)
			}
			if *p.SubmissionDueOn != "2025-04-17" {
				t.Fatalf("submission due = %s", *p.SubmissionDueOn)
			}
		})
	}
}

func TestRegistrant(t *testing.T) {
	d := baseDeal()
	_, subs := prepare(d, legacyNow)
	if got := subs[0].Payload["registrant"].(map[string]any)["street"]; got != "1 Elm St" {
		t.Fatalf("individual registrant street = %v", got)
	}

	d.Buyer.Kind = "lease"
	d.LessorName = str("Brightline Leasing Trust")
	_, subs = prepare(d, legacyNow)
	want := map[string]any{"name": "Brightline Leasing Trust", "street": nil, "city": nil, "county": nil,
		"postal_code": nil, "driver_licence_number": nil}
	if got := subs[0].Payload["registrant"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("lease registrant = %v, want %v", got, want)
	}
}

func TestRejectedDealSendsNothing(t *testing.T) {
	d := baseDeal()
	d.NewVehicle = false
	p, subs := prepare(d, legacyNow)
	if !reflect.DeepEqual(p.Rejections, []string{"REJ_USED_VEHICLE"}) || len(subs) != 0 {
		t.Fatalf("rejections = %v, submissions = %v", p.Rejections, kinds(subs))
	}
}
