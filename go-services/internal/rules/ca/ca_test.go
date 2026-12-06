package ca

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/Taher13/registration-modernization/go-services/internal/rules"
)

func str(s string) *string { return &s }

// baseDeal is a resident individual buying a gas car in Alameda, paid in cash, delivered
// 2025-03-03 21:12 Pacific (05:12 UTC the next day).
func baseDeal() rules.Deal {
	return rules.Deal{
		DealID:       "CA-T-0001",
		VIN:          "ZZZ1A2B3C4D5E6F78",
		Model:        "Talon Sport",
		NewVehicle:   true,
		PriceCents:   4_000_000,
		CurbWeightKg: 1_800,
		DeliveredAt:  time.Date(2025, 3, 4, 5, 12, 0, 0, time.UTC),
		Jurisdiction: "CA",
		Buyer: rules.Buyer{
			Kind:          "individual",
			FullName:      "Ada Quill",
			Street:        str("1 Elm St"),
			City:          str("Oakland"),
			PostalCode:    str("94601"),
			County:        str("Alameda"),
			Residence:     "CA",
			DriverLicence: str("D1234567"),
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
		now    time.Time
		want   map[string]int64
	}{
		{"resident gas car", func(*rules.Deal) {}, onTime,
			map[string]int64{"CA_REGISTRATION_FEE": 7300, "CA_VEHICLE_LICENSE_FEE": 26000, "CA_COUNTY_FEE": 1200}},
		{"ev adds road fee", func(d *rules.Deal) { d.Model = "Sable" }, onTime,
			map[string]int64{"CA_REGISTRATION_FEE": 7300, "CA_VEHICLE_LICENSE_FEE": 26000, "CA_ROAD_IMPROVEMENT_FEE": 11800, "CA_COUNTY_FEE": 1200}},
		{"phev adds smaller road fee", func(d *rules.Deal) { d.Model = "Kestrel Range" }, onTime,
			map[string]int64{"CA_REGISTRATION_FEE": 7300, "CA_VEHICLE_LICENSE_FEE": 26000, "CA_ROAD_IMPROVEMENT_FEE": 5900, "CA_COUNTY_FEE": 1200}},
		{"hybrid pays no road fee", func(d *rules.Deal) { d.Model = "Talon" }, onTime,
			map[string]int64{"CA_REGISTRATION_FEE": 7300, "CA_VEHICLE_LICENSE_FEE": 26000, "CA_COUNTY_FEE": 1200}},
		{"trade-in reduces licence fee, half-up", func(d *rules.Deal) { d.PriceCents = 5_432_150; d.TradeInCents = 500_000 }, onTime,
			map[string]int64{"CA_REGISTRATION_FEE": 7300, "CA_VEHICLE_LICENSE_FEE": 32059, "CA_COUNTY_FEE": 1200}},
		{"exact half rounds up", func(d *rules.Deal) { d.PriceCents = 76_923 }, onTime,
			map[string]int64{"CA_REGISTRATION_FEE": 7300, "CA_VEHICLE_LICENSE_FEE": 500, "CA_COUNTY_FEE": 1200}},
		{"trade-in above price floors at zero", func(d *rules.Deal) { d.PriceCents = 100_000; d.TradeInCents = 200_000 }, onTime,
			map[string]int64{"CA_REGISTRATION_FEE": 7300, "CA_VEHICLE_LICENSE_FEE": 0, "CA_COUNTY_FEE": 1200}},
		{"unknown county uses default", func(d *rules.Deal) { d.Buyer.County = str("Atlantis") }, onTime,
			map[string]int64{"CA_REGISTRATION_FEE": 7300, "CA_VEHICLE_LICENSE_FEE": 26000, "CA_COUNTY_FEE": 300}},
		{"missing county uses default", func(d *rules.Deal) { d.Buyer.County = nil }, onTime,
			map[string]int64{"CA_REGISTRATION_FEE": 7300, "CA_VEHICLE_LICENSE_FEE": 26000, "CA_COUNTY_FEE": 300}},
		{"business light", func(d *rules.Deal) { d.Buyer.Kind = "business"; d.CurbWeightKg = 2_700 }, onTime,
			map[string]int64{"CA_REGISTRATION_FEE": 9800, "CA_VEHICLE_LICENSE_FEE": 26000, "CA_COUNTY_FEE": 1200}},
		{"business medium weight", func(d *rules.Deal) { d.Buyer.Kind = "business"; d.CurbWeightKg = 2_701 }, onTime,
			map[string]int64{"CA_REGISTRATION_FEE": 9800, "CA_VEHICLE_LICENSE_FEE": 26000, "CA_COUNTY_FEE": 1200, "CA_COMMERCIAL_WEIGHT_FEE": 4200}},
		{"business heavy", func(d *rules.Deal) { d.Buyer.Kind = "business"; d.CurbWeightKg = 3_201 }, onTime,
			map[string]int64{"CA_REGISTRATION_FEE": 9800, "CA_VEHICLE_LICENSE_FEE": 26000, "CA_COUNTY_FEE": 1200, "CA_COMMERCIAL_WEIGHT_FEE": 6400}},
		{"late on day 21 (Pacific)", func(*rules.Deal) {}, time.Date(2025, 3, 24, 8, 0, 0, 0, time.UTC),
			map[string]int64{"CA_REGISTRATION_FEE": 7300, "CA_VEHICLE_LICENSE_FEE": 26000, "CA_COUNTY_FEE": 1200, "CA_LATE_PENALTY": 1500}},
		{"not late on day 20 evening Pacific", func(*rules.Deal) {}, time.Date(2025, 3, 24, 6, 59, 0, 0, time.UTC),
			map[string]int64{"CA_REGISTRATION_FEE": 7300, "CA_VEHICLE_LICENSE_FEE": 26000, "CA_COUNTY_FEE": 1200}},
		{"nonresident pays transit permit only", func(d *rules.Deal) { d.Buyer.Residence = "NV" }, onTime,
			map[string]int64{"CA_TRANSIT_PERMIT_FEE": 1500}},
		{"residence compared case-insensitively", func(d *rules.Deal) { d.Buyer.Residence = "ca" }, onTime,
			map[string]int64{"CA_REGISTRATION_FEE": 7300, "CA_VEHICLE_LICENSE_FEE": 26000, "CA_COUNTY_FEE": 1200}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := baseDeal()
			tc.mutate(&d)
			p, _ := prepare(d, tc.now)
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
		now      time.Time
		docs     []string
		warnings []string
	}{
		{"resident individual", func(*rules.Deal) {}, onTime,
			[]string{"MCO", "TITLE_APPLICATION", "BILL_OF_SALE"}, []string{}},
		{"business with trade-in", func(d *rules.Deal) { d.Buyer.Kind = "business"; d.TradeInCents = 1 }, onTime,
			[]string{"MCO", "TITLE_APPLICATION", "BILL_OF_SALE", "POWER_OF_ATTORNEY", "ODOMETER_DISCLOSURE_TRADE_IN"}, []string{}},
		{"lease", func(d *rules.Deal) { d.Buyer.Kind = "lease"; d.LessorName = str("Brightline Leasing Trust") }, onTime,
			[]string{"MCO", "TITLE_APPLICATION", "BILL_OF_SALE", "LEASE_AGREEMENT"}, []string{}},
		{"nonresident financed", func(d *rules.Deal) { d.Buyer.Residence = "OR"; d.LienholderName = str("Harborview Credit Union") }, onTime,
			[]string{"MCO", "BILL_OF_SALE", "HOME_STATE_TITLE_APPLICATION"}, []string{"CA_NONRESIDENT_BUYER", "CA_LIEN_HOME_STATE"}},
		{"nonresident late is not flagged late", func(d *rules.Deal) { d.Buyer.Residence = "OR" }, time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC),
			[]string{"MCO", "BILL_OF_SALE", "HOME_STATE_TITLE_APPLICATION"}, []string{"CA_NONRESIDENT_BUYER"}},
		{"defaulted county, high value, late", func(d *rules.Deal) { d.Buyer.County = str("Atlantis"); d.PriceCents = 15_000_001 },
			time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC),
			[]string{"MCO", "TITLE_APPLICATION", "BILL_OF_SALE"}, []string{"CA_COUNTY_DEFAULTED", "CA_HIGH_VALUE_REVIEW", "CA_LATE_SUBMISSION"}},
		{"price at threshold is not high value", func(d *rules.Deal) { d.PriceCents = 15_000_000 }, onTime,
			[]string{"MCO", "TITLE_APPLICATION", "BILL_OF_SALE"}, []string{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := baseDeal()
			tc.mutate(&d)
			p, _ := prepare(d, tc.now)
			if !reflect.DeepEqual(p.Documents, tc.docs) {
				t.Errorf("documents = %v, want %v", p.Documents, tc.docs)
			}
			if !reflect.DeepEqual(p.Warnings, tc.warnings) {
				t.Errorf("warnings = %v, want %v", p.Warnings, tc.warnings)
			}
		})
	}
}

func TestTagTitleLienAndSubmissions(t *testing.T) {
	financed := func(d *rules.Deal) {
		d.LienholderName = str("Harborview Credit Union")
		d.LienholderELT = str("ELT-HCU")
	}
	tests := []struct {
		name        string
		mutate      func(*rules.Deal)
		tagDays     int
		tagExpires  string
		titleIssued bool
		electronic  bool
		lien        rules.LienFiling
		submissions []string
	}{
		{"resident cash", func(*rules.Deal) {}, 90, "2025-06-01", true, false,
			rules.LienFiling{Method: "none"},
			[]string{"registration_application", "title_application", "temp_tag"}},
		{"resident financed", financed, 90, "2025-06-01", true, true,
			rules.LienFiling{Required: true, Method: "elt", DueOn: str("2025-03-13")},
			[]string{"registration_application", "title_application", "temp_tag", "lien_filing"}},
		{"blank lienholder is not financed", func(d *rules.Deal) { d.LienholderName = str("  ") }, 90, "2025-06-01", true, false,
			rules.LienFiling{Method: "none"},
			[]string{"registration_application", "title_application", "temp_tag"}},
		{"nonresident financed", func(d *rules.Deal) { financed(d); d.Buyer.Residence = "AZ" }, 30, "2025-04-02", false, false,
			rules.LienFiling{Method: "none"},
			[]string{"temp_tag"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := baseDeal()
			tc.mutate(&d)
			p, subs := prepare(d, onTime)
			if !p.TempTag.Issue || p.TempTag.ValidDays != tc.tagDays || *p.TempTag.ExpiresOn != tc.tagExpires {
				t.Errorf("temp tag = %+v (expires %s)", p.TempTag, *p.TempTag.ExpiresOn)
			}
			if p.Title.Issued != tc.titleIssued || p.Title.Electronic != tc.electronic {
				t.Errorf("title = %+v", p.Title)
			}
			if !reflect.DeepEqual(p.LienFiling, tc.lien) {
				t.Errorf("lien = %+v, want %+v", p.LienFiling, tc.lien)
			}
			if got := kinds(subs); !reflect.DeepEqual(got, tc.submissions) {
				t.Errorf("submissions = %v, want %v", got, tc.submissions)
			}
			if *p.SubmissionDueOn != "2025-03-23" {
				t.Errorf("submission due = %s", *p.SubmissionDueOn)
			}
		})
	}
}

func TestRejections(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*rules.Deal)
		want   []string
	}{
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

func TestLeaseOwnerOfRecordIsLessor(t *testing.T) {
	d := baseDeal()
	d.Buyer.Kind = "lease"
	d.LessorName = str("Brightline Leasing Trust")
	d.CoOwners = []string{"Bo Quill"}
	p, _ := prepare(d, onTime)
	if want := []any{"Brightline Leasing Trust", "Bo Quill"}; !reflect.DeepEqual(p.Title.OwnerOfRecord, want) {
		t.Fatalf("owners = %v", p.Title.OwnerOfRecord)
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
