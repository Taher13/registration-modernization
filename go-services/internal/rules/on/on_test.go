package on

import (
	"reflect"
	"testing"
	"time"

	"github.com/Taher13/registration-modernization/go-services/internal/rules"
)

func str(s string) *string { return &s }

// baseDeal is an Ontario resident individual buying a gas car with a new plate, paid in
// cash, delivered 2025-03-04 01:00 UTC (2025-03-03 20:00 Eastern).
func baseDeal() rules.Deal {
	return rules.Deal{
		DealID:       "ON-T-0001",
		VIN:          "ZZZ1A2B3C4D5E6F78",
		Model:        "Talon Sport",
		NewVehicle:   true,
		PriceCents:   4_000_000,
		DeliveredAt:  time.Date(2025, 3, 4, 1, 0, 0, 0, time.UTC),
		Jurisdiction: "ON",
		Buyer: rules.Buyer{
			Kind:          "individual",
			FullName:      "Ada Quill",
			Street:        str("1 Elm St"),
			City:          str("Toronto"),
			PostalCode:    str("M5V 2T6"),
			Residence:     "ON",
			DriverLicence: str("A1234-56789-01234"),
		},
	}
}

var now = time.Date(2025, 3, 5, 18, 0, 0, 0, time.UTC)

func prepare(d rules.Deal) (rules.Packet, []rules.Submission) {
	return rules.Prepare(Rules{}, d, now)
}

func feeCodes(p rules.Packet) map[string]int64 {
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

func TestRejections(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*rules.Deal)
		want   []string
	}{
		{"valid resident", func(*rules.Deal) {}, nil},
		{"postal without space", func(d *rules.Deal) { d.Buyer.PostalCode = str("M5V2T6") }, nil},
		{"other province prefix accepted", func(d *rules.Deal) { d.Buyer.PostalCode = str("H2X 1Y4") }, nil},
		{"invalid letter D", func(d *rules.Deal) { d.Buyer.PostalCode = str("D5V 2T6") }, []string{"ON_INVALID_POSTAL_CODE"}},
		{"double space", func(d *rules.Deal) { d.Buyer.PostalCode = str("M5V  2T6") }, []string{"ON_INVALID_POSTAL_CODE"}},
		{"missing postal", func(d *rules.Deal) { d.Buyer.PostalCode = nil }, []string{"ON_INVALID_POSTAL_CODE"}},
		{"US zip", func(d *rules.Deal) { d.Buyer.PostalCode = str("94601") }, []string{"ON_INVALID_POSTAL_CODE"}},
		{"nonresident postal not checked", func(d *rules.Deal) { d.Buyer.Residence = "QC"; d.Buyer.PostalCode = str("94601") }, nil},
		{"used vehicle", func(d *rules.Deal) { d.NewVehicle = false }, []string{"REJ_USED_VEHICLE"}},
		{"base codes come first", func(d *rules.Deal) {
			d.NewVehicle = false
			d.Buyer.DriverLicence = nil
			d.Buyer.PostalCode = nil
		}, []string{"REJ_USED_VEHICLE", "REJ_MISSING_DRIVER_LICENCE", "ON_INVALID_POSTAL_CODE"}},
		{"lease without lessor", func(d *rules.Deal) { d.Buyer.Kind = "lease" }, []string{"REJ_MISSING_LESSOR"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := baseDeal()
			tt.mutate(&d)
			p, subs := prepare(d)
			got := p.Rejections
			if len(tt.want) == 0 {
				if len(got) != 0 {
					t.Fatalf("rejections = %v, want none", got)
				}
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("rejections = %v, want %v", got, tt.want)
			}
			if len(subs) != 0 || len(p.Fees) != 0 || p.LienFiling.Method != "none" {
				t.Fatalf("rejected packet must be empty: %+v %v", p, subs)
			}
		})
	}
}

func TestFees(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*rules.Deal)
		want   map[string]int64
		total  int64
	}{
		{"resident new plate", func(*rules.Deal) {}, map[string]int64{"ON_VEHICLE_PERMIT_FEE": 3200, "ON_PLATE_FEE": 5900}, 9100},
		{"prior plate skips plate fee", func(d *rules.Deal) { d.Buyer.HasPriorPlate = true }, map[string]int64{"ON_VEHICLE_PERMIT_FEE": 3200}, 3200},
		{"business adds validation fee", func(d *rules.Deal) { d.Buyer.Kind = "business" },
			map[string]int64{"ON_VEHICLE_PERMIT_FEE": 3200, "ON_PLATE_FEE": 5900, "ON_BUSINESS_VALIDATION_FEE": 12000}, 21100},
		{"nonresident pays nothing", func(d *rules.Deal) { d.Buyer.Residence = "MB" }, map[string]int64{}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := baseDeal()
			tt.mutate(&d)
			p, _ := prepare(d)
			if got := feeCodes(p); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("fees = %v, want %v", got, tt.want)
			}
			if int64(p.TotalCents) != tt.total {
				t.Fatalf("total = %d, want %d", p.TotalCents, tt.total)
			}
			if p.Currency != "CAD" {
				t.Fatalf("currency = %s", p.Currency)
			}
			for _, l := range p.Fees {
				if l.Currency != "CAD" {
					t.Fatalf("fee currency = %s", l.Currency)
				}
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
		{"resident", func(*rules.Deal) {}, []string{"MCO", "BILL_OF_SALE", "VEHICLE_PERMIT_APPLICATION"}, []string{}},
		{"prior plate", func(d *rules.Deal) { d.Buyer.HasPriorPlate = true },
			[]string{"MCO", "BILL_OF_SALE", "VEHICLE_PERMIT_APPLICATION", "PLATE_PORTABILITY_DECLARATION"}, []string{}},
		{"ev", func(d *rules.Deal) { d.Model = "Sable" },
			[]string{"MCO", "BILL_OF_SALE", "VEHICLE_PERMIT_APPLICATION", "GREEN_PLATE_APPLICATION"}, []string{}},
		{"phev is not green", func(d *rules.Deal) { d.Model = "Kestrel Range" },
			[]string{"MCO", "BILL_OF_SALE", "VEHICLE_PERMIT_APPLICATION"}, []string{}},
		{"business", func(d *rules.Deal) { d.Buyer.Kind = "business" },
			[]string{"MCO", "BILL_OF_SALE", "VEHICLE_PERMIT_APPLICATION", "POWER_OF_ATTORNEY"}, []string{}},
		{"ev lease with prior plate", func(d *rules.Deal) {
			d.Buyer.Kind = "lease"
			d.LessorName = str("Maple Leaf Leasing")
			d.Model = "Kestrel"
			d.Buyer.HasPriorPlate = true
		}, []string{"MCO", "BILL_OF_SALE", "VEHICLE_PERMIT_APPLICATION", "PLATE_PORTABILITY_DECLARATION", "GREEN_PLATE_APPLICATION", "LEASE_AGREEMENT"}, []string{}},
		{"nonresident", func(d *rules.Deal) { d.Buyer.Residence = "QC"; d.Model = "Sable" },
			[]string{"MCO", "BILL_OF_SALE", "INTERPROVINCIAL_EXPORT_FORM"}, []string{"ON_OUT_OF_PROVINCE"}},
		{"lower-case residence is resident", func(d *rules.Deal) { d.Buyer.Residence = "on" },
			[]string{"MCO", "BILL_OF_SALE", "VEHICLE_PERMIT_APPLICATION"}, []string{}},
		{"missing residence is out of province", func(d *rules.Deal) { d.Buyer.Residence = "" },
			[]string{"MCO", "BILL_OF_SALE", "INTERPROVINCIAL_EXPORT_FORM"}, []string{"ON_OUT_OF_PROVINCE"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := baseDeal()
			tt.mutate(&d)
			p, _ := prepare(d)
			if !reflect.DeepEqual(p.Documents, tt.docs) {
				t.Fatalf("documents = %v, want %v", p.Documents, tt.docs)
			}
			if !reflect.DeepEqual(p.Warnings, tt.warnings) {
				t.Fatalf("warnings = %v, want %v", p.Warnings, tt.warnings)
			}
		})
	}
}

func TestDatesTempPermitTitleAndLien(t *testing.T) {
	tests := []struct {
		name       string
		mutate     func(*rules.Deal)
		tempIssue  bool
		tempExp    string
		submission string
		lienMethod string
		lienDue    string
	}{
		{"eastern evening is same day", func(*rules.Deal) {}, true, "2025-03-13", "2025-03-09", "none", ""},
		{"after midnight eastern", func(d *rules.Deal) { d.DeliveredAt = time.Date(2025, 3, 4, 5, 30, 0, 0, time.UTC) },
			true, "2025-03-14", "2025-03-10", "none", ""},
		{"DST start day", func(d *rules.Deal) { d.DeliveredAt = time.Date(2025, 3, 9, 6, 30, 0, 0, time.UTC) },
			true, "2025-03-19", "2025-03-15", "none", ""},
		{"financed files ppsa", func(d *rules.Deal) { d.LienholderName = str("Harborview Credit Union") },
			true, "2025-03-13", "2025-03-09", "ppsa", "2025-03-18"},
		{"blank lienholder is not financed", func(d *rules.Deal) { d.LienholderName = str("   ") },
			true, "2025-03-13", "2025-03-09", "none", ""},
		{"prior plate gets no temp permit", func(d *rules.Deal) { d.Buyer.HasPriorPlate = true },
			false, "", "2025-03-09", "none", ""},
		{"nonresident financed still files ppsa, no permit", func(d *rules.Deal) {
			d.Buyer.Residence = "QC"
			d.LienholderName = str("Northgate Lending")
		}, false, "", "2025-03-09", "ppsa", "2025-03-18"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := baseDeal()
			tt.mutate(&d)
			p, _ := prepare(d)
			if p.TempTag.Issue != tt.tempIssue {
				t.Fatalf("temp tag issue = %v", p.TempTag.Issue)
			}
			if tt.tempIssue && (p.TempTag.ValidDays != TempPermitDays || *p.TempTag.ExpiresOn != tt.tempExp) {
				t.Fatalf("temp tag = %+v, want expires %s", p.TempTag, tt.tempExp)
			}
			if !tt.tempIssue && (p.TempTag.ValidDays != 0 || p.TempTag.ExpiresOn != nil) {
				t.Fatalf("temp tag = %+v, want none", p.TempTag)
			}
			if *p.SubmissionDueOn != tt.submission {
				t.Fatalf("submission due = %s, want %s", *p.SubmissionDueOn, tt.submission)
			}
			if p.Title.Issued || p.Title.Electronic || p.Title.LienholderOfRecord != nil {
				t.Fatalf("title = %+v, want never issued", p.Title)
			}
			if p.LienFiling.Method != tt.lienMethod {
				t.Fatalf("lien method = %s, want %s", p.LienFiling.Method, tt.lienMethod)
			}
			if tt.lienDue == "" {
				if p.LienFiling.Required || p.LienFiling.DueOn != nil {
					t.Fatalf("lien = %+v, want none", p.LienFiling)
				}
			} else if !p.LienFiling.Required || *p.LienFiling.DueOn != tt.lienDue {
				t.Fatalf("lien = %+v, want due %s", p.LienFiling, tt.lienDue)
			}
		})
	}
}

func TestSubmissions(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*rules.Deal)
		want   []string
	}{
		{"resident cash", func(*rules.Deal) {}, []string{"vehicle_permit_application", "temp_tag"}},
		{"resident financed prior plate", func(d *rules.Deal) {
			d.LienholderName = str("Harborview Credit Union")
			d.Buyer.HasPriorPlate = true
		}, []string{"vehicle_permit_application", "lien_filing"}},
		{"nonresident cash", func(d *rules.Deal) { d.Buyer.Residence = "QC" }, []string{}},
		{"nonresident financed", func(d *rules.Deal) {
			d.Buyer.Residence = "QC"
			d.LienholderName = str("Northgate Lending")
		}, []string{"lien_filing"}},
		{"rejected", func(d *rules.Deal) { d.Buyer.PostalCode = nil }, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := baseDeal()
			tt.mutate(&d)
			_, subs := prepare(d)
			if got := kinds(subs); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("submissions = %v, want %v", got, tt.want)
			}
			for _, s := range subs {
				if s.Kind == "lien_filing" && (s.Service != "ppsa" || s.Path != "/registrations") {
					t.Fatalf("lien filing = %s %s", s.Service, s.Path)
				}
			}
		})
	}
}

func TestPermitSubmissionPayload(t *testing.T) {
	d := baseDeal()
	d.Buyer.HasPriorPlate = true
	p, subs := prepare(d)
	s := subs[0]
	if s.Kind != "vehicle_permit_application" || s.Service != "dmv" || s.Path != "/vehicle-permits" {
		t.Fatalf("submission = %s %s %s", s.Kind, s.Service, s.Path)
	}
	if got := s.IdempotencyKey(d.DealID); got != "ON-T-0001:vehicle_permit_application" {
		t.Fatalf("idempotency key = %s", got)
	}
	want := map[string]any{
		"deal_id":       "ON-T-0001",
		"jurisdiction":  "ON",
		"vin":           "ZZZ1A2B3C4D5E6F78",
		"model":         "Talon Sport",
		"permit_holder": Rules{}.Registrant(rules.NewFacts(Rules{}, d, now)),
		"plate":         map[string]any{"portable": true},
		"fees":          rules.FeePayload(p),
		"total_cents":   p.TotalCents,
		"currency":      "CAD",
	}
	if !reflect.DeepEqual(s.Payload, want) {
		t.Fatalf("payload = %#v\nwant %#v", s.Payload, want)
	}
	if _, ok := s.Payload["registrant"]; ok {
		t.Fatal("permit payload must use permit_holder, not registrant")
	}
}

// Buyer#normalize_postal_code uses String#strip, which keeps nonbreaking spaces, so a
// padded postal code fails POSTAL_CODE in Rails.
func TestRejectsNonbreakingPaddedPostalCode(t *testing.T) {
	raw := `{"deal_id":"ON-T-NBSP","vin":"ZZZ1A2B3C4D5E6F78","model":"Talon Sport","price_cents":4000000,
		"delivery_at":"2025-03-03T20:00:00-0500","delivery_jurisdiction":"on",
		"buyer":{"type":"individual","name":"Ada Quill","residence_jurisdiction":"ON",
		"driver_licence_number":"A1234-56789-01234","address":{"postal_code":"\u00a0M5V 2T6\u00a0"}}}`
	d, err := rules.ParseDeal([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if got := (Rules{}).Rejections(rules.NewFacts(Rules{}, d, now)); !reflect.DeepEqual(got, []string{"ON_INVALID_POSTAL_CODE"}) {
		t.Fatalf("got %v", got)
	}
}
