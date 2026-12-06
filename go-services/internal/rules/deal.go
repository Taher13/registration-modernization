// Package rules holds what every jurisdiction shares: the deal as the rules see it, the
// registration packet, the outbound submissions, and the packet assembly that mirrors
// rails-app/app/rules/jurisdictions/base.rb. Jurisdiction packages (internal/rules/ca, ...)
// implement Policy; internal/rules/registry maps codes to the ported jurisdictions.
package rules

import (
	"encoding/json"
	"fmt"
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

// Int decodes a JSON number or numeric string the way ActiveRecord casts an integer column.
type Int int64

func (n *Int) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "null" {
		return nil
	}
	s = strings.TrimSpace(strings.Trim(s, `"`))
	if i, err := strconv.ParseInt(s, 10, 64); err == nil {
		*n = Int(i)
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return fmt.Errorf("rules: %q is not a number", s)
	}
	*n = Int(int64(f))
	return nil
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
	delivered, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(in.DeliveryAt))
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

func normalizePostal(p *string) *string {
	if p == nil {
		return nil
	}
	v := strings.ToUpper(strings.TrimSpace(*p))
	if v == "" {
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
