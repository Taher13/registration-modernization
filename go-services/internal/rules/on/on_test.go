package on

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/Taher13/registration-modernization/go-services/internal/rules"
)

func str(s string) *string { return &s }

// baseDeal is a resident individual buying a gas car in Ontario, paid in cash, delivered
// 2025-03-04 00:30 Eastern (05:30 UTC, which is 2025-03-03 21:30 Pacific).
func baseDeal() rules.Deal {
	return rules.Deal{
		DealID:       "ON-T-0001",
		VIN:          "ZZZ1A2B3C4D5E6F78",
		Model:        "Talon Sport",
		NewVehicle:   true,
		PriceCents:   4_000_000,
		CurbWeightKg: 1_800,
		DeliveredAt:  time.Date(2025, 3, 4, 5, 30, 0, 0, time.UTC),
		Jurisdiction: "ON",
		Buyer: rules.Buyer{
			Kind:          "individual",
			FullName:      "Ada Quill",
			Street:        str("1 Elm St"),
			City:          str("Lakeview"),
			PostalCode:    str("M5V 2T6"),
			Residence:     "ON",
			DriverLicence: str("D1234-56789-01234"),
		},
	}
}

var onTime = time.Date(2025, 3, 5, 18, 0, 0, 0, time.UTC)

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
		want   map[string]int64
	}{
		{"resident individual without prior plate", func(*rules.Deal) {},
			map[string]int64{"ON_VEHICLE_PERMIT_FEE": 3200, "ON_PLATE_FEE": 5900}},
		{"resident individual with prior plate", func(d *rules.Deal) { d.Buyer.HasPriorPlate = true },
			map[string]int64{"ON_VEHICLE_PERMIT_FEE": 3200}},
		{"resident business without prior plate", func(d *rules.Deal) { d.Buyer.Kind = "business" },
			map[string]int64{"ON_VEHICLE_PERMIT_FEE": 3200, "ON_PLATE_FEE": 5900, "ON_BUSINESS_VALIDATION_FEE": 12000}},
		{"resident business with prior plate", func(d *rules.Deal) { d.Buyer.Kind = "business"; d.Buyer.HasPriorPlate = true },
			map[string]int64{"ON_VEHICLE_PERMIT_FEE": 3200, "ON_BUSINESS_VALIDATION_FEE": 12000}},
		{"out-of-province pays no ON fees", func(d *rules.Deal) { d.Buyer.Residence = "QC" },
			map[string]int64{}},
		{"residence compared case-insensitively", func(d *rules.Deal) { d.Buyer.Residence = "on" },
			map[string]int64{"ON_VEHICLE_PERMIT_FEE": 3200, "ON_PLATE_FEE": 5900}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := baseDeal()
			tc.mutate(&d)
			p, _ := prepare(d, onTime)
			if p.Currency != "CAD" {
				t.Fatalf("currency = %q, want CAD", p.Currency)
			}
			if got := feeMap(p); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("fees = %v, want %v", got, tc.want)
			}
			var total int64
			for _, v := range tc.want {
				total += v
			}
			if int64(p.TotalCents) != total {
				t.Fatalf("total = %d, want %d", p.TotalCents, total)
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
		{"resident individual gas", func(*rules.Deal) {},
			[]string{"MCO", "BILL_OF_SALE", "VEHICLE_PERMIT_APPLICATION"}, []string{}},
		{"resident ev with prior plate", func(d *rules.Deal) { d.Model = "Sable"; d.Buyer.HasPriorPlate = true },
			[]string{"MCO", "BILL_OF_SALE", "VEHICLE_PERMIT_APPLICATION", "PLATE_PORTABILITY_DECLARATION", "GREEN_PLATE_APPLICATION"}, []string{}},
		{"resident phev gets no green plate doc", func(d *rules.Deal) { d.Model = "Kestrel Range" },
			[]string{"MCO", "BILL_OF_SALE", "VEHICLE_PERMIT_APPLICATION"}, []string{}},
		{"resident business ev", func(d *rules.Deal) { d.Buyer.Kind = "business"; d.Model = "Kestrel" },
			[]string{"MCO", "BILL_OF_SALE", "VEHICLE_PERMIT_APPLICATION", "GREEN_PLATE_APPLICATION", "POWER_OF_ATTORNEY"}, []string{}},
		{"resident lease", func(d *rules.Deal) { d.Buyer.Kind = "lease"; d.LessorName = str("Brightline Leasing Trust") },
			[]string{"MCO", "BILL_OF_SALE", "VEHICLE_PERMIT_APPLICATION", "LEASE_AGREEMENT"}, []string{}},
		{"out-of-province buyer", func(d *rules.Deal) { d.Buyer.Residence = "MB" },
			[]string{"MCO", "BILL_OF_SALE", "INTERPROVINCIAL_EXPORT_FORM"}, []string{"ON_OUT_OF_PROVINCE"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := baseDeal()
			tc.mutate(&d)
			p, _ := prepare(d, onTime)
			if !reflect.DeepEqual(p.Documents, tc.docs) {
				t.Errorf("documents = %v, want %v", p.Documents, tc.docs)
			}
			if !reflect.DeepEqual(p.Warnings, tc.warnings) {
				t.Errorf("warnings = %v, want %v", p.Warnings, tc.warnings)
			}
		})
	}
}

func TestDeliveryDateEasternAndSubmissions(t *testing.T) {
	financed := func(d *rules.Deal) {
		d.LienholderName = str("Harborview Credit Union")
		d.LienholderELT = str("ELT-HCU")
	}
	tests := []struct {
		name        string
		mutate      func(*rules.Deal)
		issueTag    bool
		tagExpires  string
		lien        rules.LienFiling
		dueOn       string
		submissions []string
	}{
		{"resident cash no prior plate (EST)", func(*rules.Deal) {}, true, "2025-03-14",
			rules.LienFiling{Method: "none"}, "2025-03-10",
			[]string{"vehicle_permit_application", "temp_tag"}},
		{"resident cash with prior plate (EDT)", func(d *rules.Deal) {
			d.DeliveredAt = time.Date(2025, 7, 1, 4, 30, 0, 0, time.UTC)
			d.Buyer.HasPriorPlate = true
		}, false, "", rules.LienFiling{Method: "none"}, "2025-07-07",
			[]string{"vehicle_permit_application"}},
		{"resident financed", financed, true, "2025-03-14",
			rules.LienFiling{Required: true, Method: "ppsa", DueOn: str("2025-03-19")}, "2025-03-10",
			[]string{"vehicle_permit_application", "temp_tag", "lien_filing"}},
		{"nonresident financed still files PPSA lien", func(d *rules.Deal) {
			financed(d)
			d.Buyer.Residence = "QC"
		}, false, "",
			rules.LienFiling{Required: true, Method: "ppsa", DueOn: str("2025-03-19")}, "2025-03-10",
			[]string{"lien_filing"}},
		{"nonresident cash sends no submissions", func(d *rules.Deal) { d.Buyer.Residence = "QC" }, false, "",
			rules.LienFiling{Method: "none"}, "2025-03-10",
			[]string{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := baseDeal()
			tc.mutate(&d)
			p, subs := prepare(d, onTime)
			if p.TempTag.Issue != tc.issueTag {
				t.Errorf("temp_tag.issue = %v, want %v", p.TempTag.Issue, tc.issueTag)
			}
			if tc.issueTag {
				if p.TempTag.ValidDays != TempPermitDays || *p.TempTag.ExpiresOn != tc.tagExpires {
					t.Errorf("temp_tag = %+v, want days=%d expires=%s", p.TempTag, TempPermitDays, tc.tagExpires)
				}
			}
			if p.Title.Issued || p.Title.Electronic || p.Title.LienholderOfRecord != nil {
				t.Errorf("ON must not issue title: %+v", p.Title)
			}
			if !reflect.DeepEqual(p.LienFiling, tc.lien) {
				t.Errorf("lien = %+v, want %+v", p.LienFiling, tc.lien)
			}
			if *p.SubmissionDueOn != tc.dueOn {
				t.Errorf("submission_due_on = %s, want %s", *p.SubmissionDueOn, tc.dueOn)
			}
			if got := kinds(subs); !reflect.DeepEqual(got, tc.submissions) {
				t.Errorf("submissions = %v, want %v", got, tc.submissions)
			}
		})
	}
}

func TestPermitSubmissionPayload(t *testing.T) {
	d := baseDeal()
	d.Buyer.HasPriorPlate = true
	p, subs := prepare(d, onTime)
	if len(subs) != 1 {
		t.Fatalf("subs len = %d, want 1", len(subs))
	}
	s := subs[0]
	if s.Kind != "vehicle_permit_application" || s.Service != "dmv" || s.Path != "/vehicle-permits" {
		t.Fatalf("submission = %+v", s)
	}
	plate, ok := s.Payload["plate"].(map[string]any)
	if !ok || plate["portable"] != true {
		t.Fatalf("plate = %v, want portable=true", s.Payload["plate"])
	}
	if s.Payload["total_cents"] != p.TotalCents || s.Payload["currency"] != "CAD" {
		t.Fatalf("totals = %v %v", s.Payload["total_cents"], s.Payload["currency"])
	}
	holder, ok := s.Payload["permit_holder"].(map[string]any)
	if !ok || holder["name"] != "Ada Quill" || holder["postal_code"] != "M5V 2T6" {
		t.Fatalf("permit_holder = %v", s.Payload["permit_holder"])
	}
}

func TestRejections(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*rules.Deal)
		want   []string
	}{
		{"valid postal without space", func(d *rules.Deal) { d.Buyer.PostalCode = str("M5V2T6") }, []string{}},
		{"invalid postal for resident", func(d *rules.Deal) { d.Buyer.PostalCode = str("Z9Z 9Z9") }, []string{"ON_INVALID_POSTAL_CODE"}},
		{"hyphenated postal rejected for resident", func(d *rules.Deal) { d.Buyer.PostalCode = str("M5V-2T6") }, []string{"ON_INVALID_POSTAL_CODE"}},
		{"missing postal rejected for resident", func(d *rules.Deal) { d.Buyer.PostalCode = nil }, []string{"ON_INVALID_POSTAL_CODE"}},
		{"invalid postal allowed for nonresident", func(d *rules.Deal) { d.Buyer.Residence = "QC"; d.Buyer.PostalCode = str("12345") }, []string{}},
		{"used vehicle", func(d *rules.Deal) { d.NewVehicle = false }, []string{"REJ_USED_VEHICLE"}},
		{"missing licence", func(d *rules.Deal) { d.Buyer.DriverLicence = str("") }, []string{"REJ_MISSING_DRIVER_LICENCE"}},
		{"business needs no licence", func(d *rules.Deal) { d.Buyer.Kind = "business"; d.Buyer.DriverLicence = nil }, []string{}},
		{"lease without lessor", func(d *rules.Deal) { d.Buyer.Kind = "lease" }, []string{"REJ_MISSING_LESSOR"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := baseDeal()
			tc.mutate(&d)
			p, subs := prepare(d, onTime)
			if !reflect.DeepEqual(p.Rejections, tc.want) {
				t.Fatalf("rejections = %v, want %v", p.Rejections, tc.want)
			}
			if len(tc.want) > 0 && (len(subs) != 0 || len(p.Fees) != 0 || p.TempTag.Issue || p.SubmissionDueOn != nil) {
				t.Fatalf("rejected packet must be empty: %+v %v", p, subs)
			}
		})
	}
}

func TestPacketJSONShape(t *testing.T) {
	p, _ := prepare(baseDeal(), onTime)
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	for _, key := range []string{"deal_id", "jurisdiction", "currency", "fees", "total_cents", "documents", "temp_tag", "title", "lien_filing", "submission_due_on", "warnings", "rejections"} {
		if _, ok := m[key]; !ok {
			t.Errorf("packet JSON missing %q", key)
		}
	}
}
