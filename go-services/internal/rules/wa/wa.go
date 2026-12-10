// Package wa is Washington's registration rules, moved from
// rails-app/app/rules/jurisdictions/wa.rb. One constant per Rails constant, one method per
// Rails method, and behaviour matched exactly (parity is checked by make parity J=wa).
package wa

import (
	_ "embed"
	"encoding/csv"
	"strings"
	"time"

	"github.com/Taher13/registration-modernization/go-services/internal/clock"
	"github.com/Taher13/registration-modernization/go-services/internal/money"
	"github.com/Taher13/registration-modernization/go-services/internal/rules"
)

// Code is the jurisdiction code.
const Code = "WA"

// Schedule is one fee schedule (SCHEDULE_2025_07, LEGACY_SCHEDULE).
type Schedule struct {
	Registration money.Cents
	EV           money.Cents
	Hybrid       money.Cents
}

// Rule values. All values are invented for the demo.
var (
	Schedule202507 = Schedule{Registration: 3_000, EV: 15_000, Hybrid: 7_500}
	LegacySchedule = Schedule{Registration: 2_500, EV: 10_000, Hybrid: 0}

	// ScheduleChangeDate is Date.new(2025, 7, 1); fee_schedule compares it with Date.current.
	ScheduleChangeDate = clock.NewDate(2025, time.July, 1)
)

const (
	WeightFee     money.Cents = 5_300
	WeightLimitKg             = 2_700
	PlateFee      money.Cents = 1_000

	TempTagDays       = 45
	LienDueDays       = 10
	SubmissionDueDays = 45
)

// TransitTaxRate is applied to the full price (no trade-in deduction) and rounded half-up to
// the cent, as BigDecimal#round does with its default mode in Rails.
var TransitTaxRate = money.MustRate("0.011")

//go:embed transit_district_zips.csv
var transitDistrictZipsCSV string

// transitDistrictZips mirrors config/rules/wa_transit_district_zips.csv.
var transitDistrictZips = parseZips(transitDistrictZipsCSV)

// Rules implements rules.Policy for Washington.
type Rules struct {
	rules.Defaults
}

func (Rules) Code() string { return Code }

// feeSchedule mirrors fee_schedule: the schedule is chosen by today's date (Date.current), not
// the delivery date.
func feeSchedule(f rules.Facts) Schedule {
	if f.Today.Before(ScheduleChangeDate) {
		return LegacySchedule
	}
	return Schedule202507
}

func (Rules) FeeLines(f rules.Facts) []rules.Fee {
	if !f.Resident {
		return []rules.Fee{}
	}
	d := f.Deal
	schedule := feeSchedule(f)
	lines := []rules.Fee{{Code: "WA_REGISTRATION_FEE", Amount: schedule.Registration}}
	if !d.Buyer.HasPriorPlate {
		lines = append(lines, rules.Fee{Code: "WA_PLATE_FEE", Amount: PlateFee})
	}
	switch {
	case d.Powertrain() == "ev":
		lines = append(lines, rules.Fee{Code: "WA_EV_FEE", Amount: schedule.EV})
	case d.Powertrain() == "phev" && schedule.Hybrid > 0:
		lines = append(lines, rules.Fee{Code: "WA_HYBRID_FEE", Amount: schedule.Hybrid})
	}
	if d.CurbWeightKg > WeightLimitKg {
		lines = append(lines, rules.Fee{Code: "WA_WEIGHT_FEE", Amount: WeightFee})
	}
	if transitDistrict(d) {
		lines = append(lines, rules.Fee{Code: "WA_REGIONAL_TRANSIT_TAX", Amount: transitTax(d)})
	}
	return lines
}

func (Rules) Documents(f rules.Facts) []string {
	if !f.Resident {
		return []string{"MCO", "BILL_OF_SALE", "HOME_STATE_REGISTRATION_FORMS"}
	}
	d := f.Deal
	docs := []string{"MCO", "TITLE_APPLICATION", "BILL_OF_SALE"}
	if d.Business() {
		docs = append(docs, "POWER_OF_ATTORNEY")
	}
	if d.Lease() {
		docs = append(docs, "LEASE_AGREEMENT")
	}
	return docs
}

func (Rules) Warnings(f rules.Facts) []string {
	codes := []string{}
	if !f.Resident {
		codes = append(codes, "WA_NONRESIDENT_BUYER")
	}
	if f.Resident && transitDistrict(f.Deal) {
		codes = append(codes, "WA_TRANSIT_DISTRICT")
	}
	return codes
}

func (Rules) TempTagDays(rules.Facts) int { return TempTagDays }

func (Rules) LienDueDays(rules.Facts) int { return LienDueDays }

func (Rules) LienRequired(f rules.Facts) bool { return f.Resident && f.Deal.Financed() }

func (Rules) SubmissionDueDays(rules.Facts) int { return SubmissionDueDays }

// Registrant mirrors registrant: a lease registers to the lessor with no address or licence.
func (r Rules) Registrant(f rules.Facts) map[string]any {
	if !f.Deal.Lease() {
		return r.Defaults.Registrant(f)
	}
	var name any
	if f.Deal.LessorName != nil {
		name = *f.Deal.LessorName
	}
	return map[string]any{
		"name":                  name,
		"street":                nil,
		"city":                  nil,
		"county":                nil,
		"postal_code":           nil,
		"driver_licence_number": nil,
	}
}

// transitDistrict mirrors transit_district?: the first five characters of the postal code.
func transitDistrict(d rules.Deal) bool {
	if d.Buyer.PostalCode == nil {
		return false
	}
	zip := []rune(*d.Buyer.PostalCode)
	if len(zip) > 5 {
		zip = zip[:5]
	}
	_, ok := transitDistrictZips[string(zip)]
	return ok
}

func transitTax(d rules.Deal) money.Cents {
	return TransitTaxRate.Apply(money.Cents(d.PriceCents), money.HalfUp)
}

func parseZips(src string) map[string]struct{} {
	records, err := csv.NewReader(strings.NewReader(src)).ReadAll()
	if err != nil {
		panic(err)
	}
	zips := make(map[string]struct{}, len(records))
	for _, rec := range records[1:] {
		zips[rec[0]] = struct{}{}
	}
	return zips
}
