// Package ca is California's registration rules, moved from
// rails-app/app/rules/jurisdictions/ca.rb. It is the template for every later port: one
// constant per Rails constant, one method per Rails method, same names where Go allows,
// and behaviour matched exactly (parity is checked by make parity J=ca).
package ca

import (
	_ "embed"
	"encoding/csv"
	"strconv"
	"strings"

	"github.com/Taher13/registration-modernization/go-services/internal/money"
	"github.com/Taher13/registration-modernization/go-services/internal/rules"
)

// Code is the jurisdiction code.
const Code = "CA"

// Rule values. All values are invented for the demo.
const (
	RegistrationFee         money.Cents = 7_300
	BusinessRegistrationFee money.Cents = 9_800
	EVRoadFee               money.Cents = 11_800
	PHEVRoadFee             money.Cents = 5_900
	DefaultCountyFee        money.Cents = 300
	WeightFeeLight          money.Cents = 4_200
	WeightFeeHeavy          money.Cents = 6_400
	LatePenalty             money.Cents = 1_500
	TransitPermitFee        money.Cents = 1_500
	HighValueThreshold      int64       = 15_000_000

	WeightLightLimitKg = 2_700
	WeightHeavyLimitKg = 3_200

	TempTagDays            = 90
	NonresidentTempTagDays = 30
	LienDueDays            = 10
	SubmissionDueDays      = 20
)

// VehicleLicenseFeeRate is applied to price less trade-in, rounded half-up to the cent
// (BigDecimal#round(0, :half_up) in Rails).
var VehicleLicenseFeeRate = money.MustRate("0.0065")

//go:embed county_fees.csv
var countyFeesCSV string

// countyFees mirrors config/rules/ca_county_fees.csv.
var countyFees = parseCountyFees(countyFeesCSV)

// Rules implements rules.Policy for California.
type Rules struct {
	rules.Defaults
}

func (Rules) Code() string { return Code }

func (Rules) FeeLines(f rules.Facts) []rules.Fee {
	d := f.Deal
	if !f.Resident {
		return []rules.Fee{{Code: "CA_TRANSIT_PERMIT_FEE", Amount: TransitPermitFee}}
	}
	registration := RegistrationFee
	if d.Business() {
		registration = BusinessRegistrationFee
	}
	lines := []rules.Fee{
		{Code: "CA_REGISTRATION_FEE", Amount: registration},
		{Code: "CA_VEHICLE_LICENSE_FEE", Amount: vehicleLicenseFee(d)},
	}
	if fee, ok := roadUseFee(d); ok {
		lines = append(lines, rules.Fee{Code: "CA_ROAD_IMPROVEMENT_FEE", Amount: fee})
	}
	lines = append(lines, rules.Fee{Code: "CA_COUNTY_FEE", Amount: countyFee(d)})
	if fee, ok := weightFee(d); ok {
		lines = append(lines, rules.Fee{Code: "CA_COMMERCIAL_WEIGHT_FEE", Amount: fee})
	}
	if late(f) {
		lines = append(lines, rules.Fee{Code: "CA_LATE_PENALTY", Amount: LatePenalty})
	}
	return lines
}

func (Rules) Documents(f rules.Facts) []string {
	d := f.Deal
	if !f.Resident {
		return []string{"MCO", "BILL_OF_SALE", "HOME_STATE_TITLE_APPLICATION"}
	}
	docs := []string{"MCO", "TITLE_APPLICATION", "BILL_OF_SALE"}
	if d.Business() {
		docs = append(docs, "POWER_OF_ATTORNEY")
	}
	if d.Lease() {
		docs = append(docs, "LEASE_AGREEMENT")
	}
	if d.TradeInCents > 0 {
		docs = append(docs, "ODOMETER_DISCLOSURE_TRADE_IN")
	}
	return docs
}

func (Rules) Warnings(f rules.Facts) []string {
	d := f.Deal
	codes := []string{}
	if !f.Resident {
		codes = append(codes, "CA_NONRESIDENT_BUYER")
	}
	if !f.Resident && d.Financed() {
		codes = append(codes, "CA_LIEN_HOME_STATE")
	}
	if f.Resident && !knownCounty(d) {
		codes = append(codes, "CA_COUNTY_DEFAULTED")
	}
	if d.PriceCents > HighValueThreshold {
		codes = append(codes, "CA_HIGH_VALUE_REVIEW")
	}
	if f.Resident && late(f) {
		codes = append(codes, "CA_LATE_SUBMISSION")
	}
	return codes
}

func (Rules) TempTagDays(f rules.Facts) int {
	if f.Resident {
		return TempTagDays
	}
	return NonresidentTempTagDays
}

func (Rules) LienRequired(f rules.Facts) bool { return f.Deal.Financed() && f.Resident }

func (Rules) LienDueDays(rules.Facts) int { return LienDueDays }

func (Rules) SubmissionDueDays(rules.Facts) int { return SubmissionDueDays }

func vehicleLicenseFee(d rules.Deal) money.Cents {
	taxable := max(d.PriceCents-d.TradeInCents, 0)
	return VehicleLicenseFeeRate.Apply(money.Cents(taxable), money.HalfUp)
}

func roadUseFee(d rules.Deal) (money.Cents, bool) {
	switch d.Powertrain() {
	case "ev":
		return EVRoadFee, true
	case "phev":
		return PHEVRoadFee, true
	}
	return 0, false
}

func countyFee(d rules.Deal) money.Cents {
	if d.Buyer.County != nil {
		if fee, ok := countyFees[*d.Buyer.County]; ok {
			return fee
		}
	}
	return DefaultCountyFee
}

func knownCounty(d rules.Deal) bool {
	if d.Buyer.County == nil {
		return false
	}
	_, ok := countyFees[*d.Buyer.County]
	return ok
}

func weightFee(d rules.Deal) (money.Cents, bool) {
	if !d.Business() {
		return 0, false
	}
	switch kg := d.CurbWeightKg; {
	case kg > WeightHeavyLimitKg:
		return WeightFeeHeavy, true
	case kg > WeightLightLimitKg:
		return WeightFeeLight, true
	}
	return 0, false
}

// late mirrors Date.current > submission_due_on.
func late(f rules.Facts) bool {
	return f.Today.After(f.DeliveryDate.AddDays(SubmissionDueDays))
}

func parseCountyFees(src string) map[string]money.Cents {
	records, err := csv.NewReader(strings.NewReader(src)).ReadAll()
	if err != nil {
		panic(err)
	}
	fees := make(map[string]money.Cents, len(records))
	for _, rec := range records[1:] {
		cents, err := strconv.ParseInt(rec[1], 10, 64)
		if err != nil {
			panic(err)
		}
		fees[rec[0]] = money.Cents(cents)
	}
	return fees
}
