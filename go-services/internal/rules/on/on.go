// Package on is Ontario's registration rules, moved from
// rails-app/app/rules/jurisdictions/on.rb. It follows the California template: one
// constant per Rails constant, one method per Rails method, and behaviour matched exactly
// (parity is checked by make parity J=on).
package on

import (
	"regexp"

	"github.com/Taher13/registration-modernization/go-services/internal/clock"
	"github.com/Taher13/registration-modernization/go-services/internal/money"
	"github.com/Taher13/registration-modernization/go-services/internal/rules"
)

// Code is the jurisdiction code.
const Code = "ON"

// Rule values. All values are invented for the demo.
const (
	PermitFee             money.Cents = 3_200
	PlateFee              money.Cents = 5_900
	BusinessValidationFee money.Cents = 12_000

	TempPermitDays    = 10
	PPSADueDays       = 15
	SubmissionDueDays = 6
)

// PostalCode mirrors On::POSTAL_CODE.
var PostalCode = regexp.MustCompile(`\A[ABCEGHJ-NPRSTVXY]\d[ABCEGHJ-NPRSTV-Z] ?\d[ABCEGHJ-NPRSTV-Z]\d\z`)

// Rules implements rules.Policy for Ontario.
type Rules struct {
	rules.Defaults
}

func (Rules) Code() string { return Code }

func (Rules) Currency() string { return "CAD" }

// DeliveryDate mirrors deal.delivered_at.in_time_zone("Eastern Time (US & Canada)").to_date.
func (Rules) DeliveryDate(d rules.Deal) clock.Date {
	return clock.DateIn(d.DeliveredAt, clock.Eastern)
}

func (r Rules) Rejections(f rules.Facts) []string {
	codes := r.Defaults.Rejections(f)
	if f.Resident && !PostalCode.MatchString(postalCode(f.Deal)) {
		codes = append(codes, "ON_INVALID_POSTAL_CODE")
	}
	return codes
}

func (Rules) FeeLines(f rules.Facts) []rules.Fee {
	d := f.Deal
	if !f.Resident {
		return []rules.Fee{}
	}
	lines := []rules.Fee{{Code: "ON_VEHICLE_PERMIT_FEE", Amount: PermitFee}}
	if !d.Buyer.HasPriorPlate {
		lines = append(lines, rules.Fee{Code: "ON_PLATE_FEE", Amount: PlateFee})
	}
	if d.Business() {
		lines = append(lines, rules.Fee{Code: "ON_BUSINESS_VALIDATION_FEE", Amount: BusinessValidationFee})
	}
	return lines
}

func (Rules) Documents(f rules.Facts) []string {
	d := f.Deal
	if !f.Resident {
		return []string{"MCO", "BILL_OF_SALE", "INTERPROVINCIAL_EXPORT_FORM"}
	}
	docs := []string{"MCO", "BILL_OF_SALE", "VEHICLE_PERMIT_APPLICATION"}
	if d.Buyer.HasPriorPlate {
		docs = append(docs, "PLATE_PORTABILITY_DECLARATION")
	}
	if d.Powertrain() == "ev" {
		docs = append(docs, "GREEN_PLATE_APPLICATION")
	}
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
		codes = append(codes, "ON_OUT_OF_PROVINCE")
	}
	return codes
}

func (Rules) IssueTempTag(f rules.Facts) bool { return f.Resident && !f.Deal.Buyer.HasPriorPlate }

func (Rules) TempTagDays(rules.Facts) int { return TempPermitDays }

// TitleIssued is always false: Ontario records ownership on the vehicle permit.
func (Rules) TitleIssued(rules.Facts) bool { return false }

func (Rules) LienMethod(rules.Facts) string { return "ppsa" }

func (Rules) LienDueDays(rules.Facts) int { return PPSADueDays }

func (Rules) SubmissionDueDays(rules.Facts) int { return SubmissionDueDays }

// AdjustSubmissions mirrors On#submissions_for: the registration application becomes a
// vehicle permit application; every other submission is unchanged.
func (r Rules) AdjustSubmissions(f rules.Facts, packet rules.Packet, list []rules.Submission) []rules.Submission {
	out := make([]rules.Submission, 0, len(list))
	for _, s := range list {
		if s.Kind == "registration_application" {
			s = r.permitSubmission(f, packet)
		}
		out = append(out, s)
	}
	return out
}

func (r Rules) permitSubmission(f rules.Facts, packet rules.Packet) rules.Submission {
	d := f.Deal
	return rules.Submission{Kind: "vehicle_permit_application", Service: "dmv", Path: "/vehicle-permits", Payload: map[string]any{
		"deal_id":       d.DealID,
		"jurisdiction":  f.Code,
		"vin":           d.VIN,
		"model":         d.Model,
		"permit_holder": r.Registrant(f),
		"plate":         map[string]any{"portable": d.Buyer.HasPriorPlate},
		"fees":          rules.FeePayload(packet),
		"total_cents":   packet.TotalCents,
		"currency":      packet.Currency,
	}}
}

// postalCode mirrors buyer.postal_code.to_s.
func postalCode(d rules.Deal) string {
	if d.Buyer.PostalCode == nil {
		return ""
	}
	return *d.Buyer.PostalCode
}
