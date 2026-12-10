// Package fl is Florida's registration rules, moved from
// rails-app/app/rules/jurisdictions/fl.rb. One constant per Rails constant, one method per Rails
// method, and behaviour matched exactly (parity is checked by make parity J=fl).
package fl

import (
	"time"

	"github.com/Taher13/registration-modernization/go-services/internal/clock"
	"github.com/Taher13/registration-modernization/go-services/internal/money"
	"github.com/Taher13/registration-modernization/go-services/internal/rules"
)

// Code is the jurisdiction code.
const Code = "FL"

// Rule values. All values are invented for the demo.
const (
	RegistrationFee money.Cents = 4_610
	NewPlateFee     money.Cents = 2_810
	EVFee           money.Cents = 13_500
	TempTagFee      money.Cents = 250

	TempTagDays       = 30
	LienDueDays       = 30
	SubmissionDueDays = 30
)

type weightClass struct {
	limitKg int64
	code    string
	amount  money.Cents
}

// WeightClassFees mirrors WEIGHT_CLASS_FEES: the first class whose limit the curb weight is
// below applies.
var WeightClassFees = []weightClass{
	{1_600, "FL_WEIGHT_CLASS_A", 1_450},
	{2_300, "FL_WEIGHT_CLASS_B", 2_725},
}

// WeightClassC mirrors WEIGHT_CLASS_C, the class for every curb weight at or above the last limit.
var WeightClassC = rules.Fee{Code: "FL_WEIGHT_CLASS_C", Amount: 4_500}

// CountySurchargeRates mirrors COUNTY_SURCHARGE_RATES.
var CountySurchargeRates = map[string]money.Rate{
	"Miami-Dade":   money.MustRate("0.0050"),
	"Broward":      money.MustRate("0.0075"),
	"Hillsborough": money.MustRate("0.0025"),
	"Orange":       money.MustRate("0.0045"),
	"Duval":        money.MustRate("0.0060"),
	"Pinellas":     money.MustRate("0.0035"),
}

// DefaultSurchargeRate mirrors DEFAULT_SURCHARGE_RATE.
var DefaultSurchargeRate = money.MustRate("0.0030")

// Rules implements rules.Policy for Florida.
type Rules struct {
	rules.Defaults
}

func (Rules) Code() string { return Code }

func (Rules) FeeLines(f rules.Facts) []rules.Fee {
	d := f.Deal
	if !f.Resident {
		return []rules.Fee{{Code: "FL_TEMP_TAG_FEE", Amount: TempTagFee}}
	}
	lines := []rules.Fee{{Code: "FL_REGISTRATION_FEE", Amount: RegistrationFee}}
	if !d.Buyer.HasPriorPlate {
		lines = append(lines, rules.Fee{Code: "FL_NEW_PLATE_FEE", Amount: NewPlateFee})
	}
	lines = append(lines, weightClassFee(d))
	if d.Powertrain() == "ev" {
		lines = append(lines, rules.Fee{Code: "FL_EV_FEE", Amount: EVFee})
	}
	if surcharge := countySurcharge(d); surcharge > 0 {
		lines = append(lines, rules.Fee{Code: "FL_COUNTY_SURCHARGE", Amount: surcharge})
	}
	return lines
}

func (Rules) Documents(f rules.Facts) []string {
	d := f.Deal
	if !f.Resident {
		return []string{"MCO", "BILL_OF_SALE", "HOME_STATE_REGISTRATION_FORMS"}
	}
	docs := []string{"MCO", "TITLE_APPLICATION", "BILL_OF_SALE"}
	if d.Business() || d.Lease() {
		docs = append(docs, "POWER_OF_ATTORNEY")
	}
	if d.Lease() {
		docs = append(docs, "LEASE_AGREEMENT")
	}
	return docs
}

func (Rules) Warnings(f rules.Facts) []string {
	d := f.Deal
	codes := []string{}
	if !f.Resident {
		codes = append(codes, "FL_OUT_OF_STATE_BUYER")
	}
	if d.TradeInCents > d.PriceCents {
		codes = append(codes, "FL_TRADE_EXCEEDS_PRICE")
	}
	if f.Resident && !knownCounty(d) {
		codes = append(codes, "FL_SURCHARGE_DEFAULT_RATE")
	}
	return codes
}

// TempTagIssueDate mirrors deal.delivered_at.utc.to_date: Florida uses the UTC calendar date,
// not the Pacific delivery date the other dates use.
func (Rules) TempTagIssueDate(f rules.Facts) clock.Date {
	return clock.DateIn(f.Deal.DeliveredAt, time.UTC)
}

func (Rules) TempTagDays(rules.Facts) int { return TempTagDays }

func (Rules) LienRequired(f rules.Facts) bool { return f.Resident && f.Deal.Financed() }

func (Rules) LienDueDays(rules.Facts) int { return LienDueDays }

func (Rules) SubmissionDueDays(rules.Facts) int { return SubmissionDueDays }

// weightClassFee mirrors weight_class_fee; a missing curb weight is 0 kg (nil.to_i).
func weightClassFee(d rules.Deal) rules.Fee {
	kg := d.CurbWeightKg
	for _, c := range WeightClassFees {
		if kg < c.limitKg {
			return rules.Fee{Code: c.code, Amount: c.amount}
		}
	}
	return WeightClassC
}

// countySurcharge mirrors county_surcharge: the county rate on price less trade-in, rounded to
// the cent with banker's rounding (BigDecimal#round(2, :banker) on dollars).
func countySurcharge(d rules.Deal) money.Cents {
	taxable := d.PriceCents - d.TradeInCents
	if taxable <= 0 {
		return 0
	}
	rate := DefaultSurchargeRate
	if d.Buyer.County != nil {
		if r, ok := CountySurchargeRates[*d.Buyer.County]; ok {
			rate = r
		}
	}
	return rate.Apply(money.Cents(taxable), money.HalfEven)
}

func knownCounty(d rules.Deal) bool {
	if d.Buyer.County == nil {
		return false
	}
	_, ok := CountySurchargeRates[*d.Buyer.County]
	return ok
}
