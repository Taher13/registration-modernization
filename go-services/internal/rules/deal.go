// Package rules holds what every jurisdiction shares: the deal as the rules see it, the
// registration packet, the outbound submissions, and the packet assembly that mirrors
// rails-app/app/rules/jurisdictions/base.rb. Jurisdiction packages (internal/rules/ca, ...)
// implement Policy; internal/rules/registry maps codes to the ported jurisdictions.
package rules

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Deal is a delivered deal after the same normalisation the Rails intake applies
// (DealIntake, Deal#normalize_identifiers, Buyer#normalize_postal_code).
type Deal struct {
	DealID         string
	VIN            string
	Model          string
	NewVehicle     bool
	PriceCents     int64
	CurbWeightKg   int64
	DeliveredAt    time.Time
	Jurisdiction   string
	TradeInCents   int64
	LessorName     *string
	LienholderName *string
	LienholderELT  *string
	Buyer          Buyer
	CoOwners       []string
}

// Buyer is the deal's buyer. Optional strings stay nil when absent so payloads carry null
// exactly where Rails does.
type Buyer struct {
	Kind          string
	FullName      string
	Street        *string
	City          *string
	PostalCode    *string
	County        *string
	Residence     string
	HasPriorPlate bool
	DriverLicence *string
}

// DealInput is the wire shape of POST /api/v1/deals and of corpus lines.
type DealInput struct {
	DealID       string   `json:"deal_id"`
	VIN          string   `json:"vin"`
	Model        string   `json:"model"`
	NewVehicle   *bool    `json:"new_vehicle"`
	PriceCents   Int      `json:"price_cents"`
	CurbWeightKg *Int     `json:"curb_weight_kg"`
	DeliveryAt   string   `json:"delivery_at"`
	Jurisdiction string   `json:"delivery_jurisdiction"`
	TradeInCents *Int     `json:"trade_in_cents"`
	Lessor       *party   `json:"lessor"`
	Lienholder   *party   `json:"lienholder"`
	Buyer        buyerIn  `json:"buyer"`
	CoOwners     []string `json:"co_owners,omitempty"`
}

type party struct {
	Name  *string `json:"name"`
	ELTID *string `json:"elt_id"`
}

type buyerIn struct {
	Type          string  `json:"type"`
	Name          string  `json:"name"`
	Address       address `json:"address"`
	PostalCode    *string `json:"postal_code"`
	County        *string `json:"county"`
	Residence     *string `json:"residence_jurisdiction"`
	HasPriorPlate *bool   `json:"has_prior_plate"`
	DriverLicence *string `json:"driver_licence_number"`
}

type address struct {
	Street     *string `json:"street"`
	City       *string `json:"city"`
	PostalCode *string `json:"postal_code"`
}

// Int decodes an integer deal field the way ActiveRecord casts an integer column: a JSON
// number is truncated, a string is read like Ruby's String#to_i ("2e5" is 2, "abc" is 0).
type Int int64

func (n *Int) UnmarshalJSON(b []byte) error {
	raw := strings.TrimSpace(string(b))
	if raw == "null" {
		return nil
	}
	if strings.HasPrefix(raw, `"`) {
		var str string
		if err := json.Unmarshal(b, &str); err != nil {
			return fmt.Errorf("rules: integer field: %w", err)
		}
		*n = Int(rubyToI(str))
		return nil
	}
	if i, err := strconv.ParseInt(raw, 10, 64); err == nil {
		*n = Int(i)
		return nil
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return fmt.Errorf("rules: %s is not a number", raw)
	}
	*n = Int(int64(f))
	return nil
}

// rubyToI mirrors String#to_i: leading whitespace, an optional sign, then decimal digits with
// single underscores between them; anything else ends the number.
func rubyToI(s string) int64 {
	s = strings.TrimLeft(s, " \t\n\v\f\r")
	neg := false
	if s != "" && (s[0] == '+' || s[0] == '-') {
		neg = s[0] == '-'
		s = s[1:]
	}
	var v int64
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '_' && i > 0 && i+1 < len(s) && s[i-1] != '_' && s[i+1] >= '0' && s[i+1] <= '9' {
			continue
		}
		if c < '0' || c > '9' {
			break
		}
		v = v*10 + int64(c-'0')
	}
	if neg {
		return -v
	}
	return v
}

// ParseDeal decodes and normalises a deal.
func ParseDeal(raw []byte) (Deal, error) {
	var in DealInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return Deal{}, fmt.Errorf("rules: decode deal: %w", err)
	}
	return in.Normalize()
}

// Normalize applies the Rails intake normalisation.
func (in DealInput) Normalize() (Deal, error) {
	delivered, err := parseISO8601(in.DeliveryAt)
	if err != nil {
		return Deal{}, fmt.Errorf("rules: delivery_at: %w", err)
	}
	d := Deal{
		DealID:       in.DealID,
		VIN:          strings.ToUpper(strings.TrimSpace(in.VIN)),
		Model:        in.Model,
		NewVehicle:   in.NewVehicle == nil || *in.NewVehicle,
		PriceCents:   int64(in.PriceCents),
		CurbWeightKg: int64(deref(in.CurbWeightKg)),
		DeliveredAt:  delivered.UTC(),
		Jurisdiction: strings.ToUpper(strings.TrimSpace(in.Jurisdiction)),
		TradeInCents: int64(deref(in.TradeInCents)),
		CoOwners:     in.CoOwners,
	}
	if in.Lessor != nil {
		d.LessorName = in.Lessor.Name
	}
	if in.Lienholder != nil {
		d.LienholderName = in.Lienholder.Name
		d.LienholderELT = in.Lienholder.ELTID
	}
	b := in.Buyer
	postal := b.PostalCode
	if postal == nil {
		postal = b.Address.PostalCode
	}
	d.Buyer = Buyer{
		Kind:          b.Type,
		FullName:      b.Name,
		Street:        b.Address.Street,
		City:          b.Address.City,
		PostalCode:    normalizePostal(postal),
		County:        b.County,
		HasPriorPlate: b.HasPriorPlate != nil && *b.HasPriorPlate,
		DriverLicence: b.DriverLicence,
	}
	if b.Residence != nil {
		d.Buyer.Residence = *b.Residence
	}
	return d, nil
}

// Financed mirrors Deal#financed? (lienholder name present).
func (d Deal) Financed() bool { return present(d.LienholderName) }

// Lease mirrors Deal#lease?.
func (d Deal) Lease() bool { return d.Buyer.Kind == "lease" }

// Business mirrors Deal#business?.
func (d Deal) Business() bool { return d.Buyer.Kind == "business" }

// Powertrain mirrors VehicleCatalog.powertrain_for.
func (d Deal) Powertrain() string { return PowertrainFor(d.Model) }

// OwnerNames mirrors Deal#owner_names.
func (d Deal) OwnerNames() []any {
	var first any = d.Buyer.FullName
	if d.Lease() {
		first = ptrValue(d.LessorName)
	}
	names := []any{first}
	for _, n := range d.CoOwners {
		names = append(names, n)
	}
	return names
}

// NeedsDriverLicence mirrors Buyer#needs_driver_licence?.
func (b Buyer) NeedsDriverLicence() bool { return b.Kind != "business" }

// rubyWhitespace is what Ruby's String#strip removes (ASCII only, unlike strings.TrimSpace).
const rubyWhitespace = "\x00\t\n\v\f\r "

// iso8601 mirrors the date-time form of Ruby's Time.iso8601 (Time.xmlschema).
var iso8601 = regexp.MustCompile(`(?i)\A[ \t\n\v\f\r]*(-?\d+-\d\d-\d\d)T(\d\d:\d\d:\d\d(?:\.\d+)?)(Z|[+-]\d\d(?::?\d\d)?)?[ \t\n\v\f\r]*\z`)

// parseISO8601 mirrors DealIntake's Time.iso8601: compact (-0500) and hour-only (-05)
// offsets are accepted, and a missing offset means local time.
func parseISO8601(s string) (time.Time, error) {
	m := iso8601.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}, fmt.Errorf("invalid xmlschema format: %q", s)
	}
	v := m[1] + "T" + m[2]
	switch zone := strings.ToUpper(m[3]); {
	case zone == "":
		return time.ParseInLocation("2006-01-02T15:04:05.999999999", v, time.Local)
	case zone == "Z":
		v += "Z"
	case len(zone) == 3:
		v += zone + ":00"
	default:
		v += zone[:3] + ":" + zone[len(zone)-2:]
	}
	return time.Parse(time.RFC3339Nano, v)
}

func normalizePostal(p *string) *string {
	if p == nil {
		return nil
	}
	v := strings.ToUpper(strings.Trim(*p, rubyWhitespace))
	if Blank(&v) {
		return nil
	}
	return &v
}

// present mirrors ActiveSupport's present? for an optional string.
func present(s *string) bool { return s != nil && strings.TrimSpace(*s) != "" }

// Blank mirrors ActiveSupport's blank? for an optional string.
func Blank(s *string) bool { return !present(s) }

func deref[T any](v *T) T {
	var zero T
	if v == nil {
		return zero
	}
	return *v
}

func ptrValue(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}
