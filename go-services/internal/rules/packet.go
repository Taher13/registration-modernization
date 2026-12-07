package rules

import (
	"strings"
	"time"

	"github.com/Taher13/registration-modernization/go-services/internal/clock"
	"github.com/Taher13/registration-modernization/go-services/internal/money"
)

// Fee is one fee line a jurisdiction charges.
type Fee struct {
	Code   string
	Amount money.Cents
}

// Facts are the derived values every policy method receives.
type Facts struct {
	Deal         Deal
	Code         string
	DeliveryDate clock.Date // Jurisdictions::Base#delivery_date: Pacific unless the policy is a DeliveryDater
	Today        clock.Date // Date.current
	Resident     bool
}

// Policy is one jurisdiction's rules. Embed Defaults to inherit the shared behaviour of
// Jurisdictions::Base and override what the jurisdiction changes.
type Policy interface {
	Code() string
	Currency() string
	Rejections(f Facts) []string
	FeeLines(f Facts) []Fee
	Documents(f Facts) []string
	Warnings(f Facts) []string
	IssueTempTag(f Facts) bool
	TempTagDays(f Facts) int
	TempTagIssueDate(f Facts) clock.Date
	RegistersVehicle(f Facts) bool
	TitleIssued(f Facts) bool
	ElectronicTitle(f Facts) bool
	LienRequired(f Facts) bool
	LienMethod(f Facts) string
	LienDueDays(f Facts) int
	SubmissionDueDays(f Facts) int
	Registrant(f Facts) map[string]any
}

// DeliveryDater is implemented by a policy that overrides Jurisdictions::Base#delivery_date.
type DeliveryDater interface {
	DeliveryDate(d Deal) clock.Date
}

// SubmissionsAdjuster is implemented by a policy that overrides Jurisdictions::Base#submissions_for.
// It receives the default submissions of a packet that was not rejected and returns the list to send.
type SubmissionsAdjuster interface {
	AdjustSubmissions(f Facts, packet Packet, list []Submission) []Submission
}

// Defaults is the Go form of the default methods on Jurisdictions::Base.
type Defaults struct{}

func (Defaults) Currency() string { return "USD" }

func (Defaults) Rejections(f Facts) []string {
	d := f.Deal
	codes := []string{}
	if !d.NewVehicle {
		codes = append(codes, "REJ_USED_VEHICLE")
	}
	if d.Buyer.NeedsDriverLicence() && Blank(d.Buyer.DriverLicence) {
		codes = append(codes, "REJ_MISSING_DRIVER_LICENCE")
	}
	if d.Lease() && Blank(d.LessorName) {
		codes = append(codes, "REJ_MISSING_LESSOR")
	}
	return codes
}

func (Defaults) Warnings(Facts) []string             { return []string{} }
func (Defaults) IssueTempTag(Facts) bool             { return true }
func (Defaults) TempTagIssueDate(f Facts) clock.Date { return f.DeliveryDate }
func (Defaults) RegistersVehicle(f Facts) bool       { return f.Resident }
func (Defaults) TitleIssued(f Facts) bool            { return f.Resident }
func (Defaults) ElectronicTitle(f Facts) bool        { return f.Deal.Financed() }
func (Defaults) LienRequired(f Facts) bool           { return f.Deal.Financed() }
func (Defaults) LienMethod(Facts) string             { return "elt" }

func (Defaults) Registrant(f Facts) map[string]any {
	b := f.Deal.Buyer
	return map[string]any{
		"name":                  b.FullName,
		"street":                ptrValue(b.Street),
		"city":                  ptrValue(b.City),
		"county":                ptrValue(b.County),
		"postal_code":           ptrValue(b.PostalCode),
		"driver_licence_number": ptrValue(b.DriverLicence),
	}
}

// NewFacts derives the facts for a deal evaluated at now.
func NewFacts(p Policy, d Deal, now time.Time) Facts {
	delivery := clock.DateIn(d.DeliveredAt, clock.Pacific)
	if dd, ok := p.(DeliveryDater); ok {
		delivery = dd.DeliveryDate(d)
	}
	return Facts{
		Deal:         d,
		Code:         p.Code(),
		DeliveryDate: delivery,
		Today:        clock.DateIn(now, clock.Pacific),
		Resident:     strings.ToUpper(d.Buyer.Residence) == p.Code(),
	}
}

// Packet is the registration packet, in the JSON shape of RegistrationPacket#as_packet_json.
type Packet struct {
	DealID          string      `json:"deal_id"`
	Jurisdiction    string      `json:"jurisdiction"`
	Currency        string      `json:"currency"`
	Fees            []FeeLine   `json:"fees"`
	TotalCents      money.Cents `json:"total_cents"`
	Documents       []string    `json:"documents"`
	TempTag         TempTag     `json:"temp_tag"`
	Title           Title       `json:"title"`
	LienFiling      LienFiling  `json:"lien_filing"`
	SubmissionDueOn *string     `json:"submission_due_on"`
	Warnings        []string    `json:"warnings"`
	Rejections      []string    `json:"rejections"`
}

type FeeLine struct {
	Code        string      `json:"code"`
	AmountCents money.Cents `json:"amount_cents"`
	Currency    string      `json:"currency"`
}

type TempTag struct {
	Issue     bool    `json:"issue"`
	ValidDays int     `json:"valid_days"`
	ExpiresOn *string `json:"expires_on"`
}

type Title struct {
	Issued             bool  `json:"issued"`
	OwnerOfRecord      []any `json:"owner_of_record"`
	LienholderOfRecord any   `json:"lienholder_of_record"`
	Electronic         bool  `json:"electronic"`
}

type LienFiling struct {
	Required bool    `json:"required"`
	Method   string  `json:"method"`
	DueOn    *string `json:"due_on"`
}

// Rejected reports whether the packet was rejected.
func (p Packet) Rejected() bool { return len(p.Rejections) > 0 }

// Submission is one outbound call to a state or registry service.
type Submission struct {
	Kind    string         `json:"kind"`
	Service string         `json:"service"`
	Path    string         `json:"path"`
	Payload map[string]any `json:"payload"`
}

// IdempotencyKey is deal_id:submission_type, the same key Rails sends.
func (s Submission) IdempotencyKey(dealID string) string { return dealID + ":" + s.Kind }

// Prepare evaluates a deal and returns its packet and outbound submissions, mirroring
// Jurisdictions::Base#packet_attributes and #submissions_for.
func Prepare(p Policy, d Deal, now time.Time) (Packet, []Submission) {
	f := NewFacts(p, d, now)
	packet := assemble(p, f)
	return packet, submissions(p, f, packet)
}

func assemble(p Policy, f Facts) Packet {
	currency := p.Currency()
	if rejected := p.Rejections(f); len(rejected) > 0 {
		return Packet{
			DealID:       f.Deal.DealID,
			Jurisdiction: f.Code,
			Currency:     currency,
			Fees:         []FeeLine{},
			Documents:    []string{},
			Title:        Title{OwnerOfRecord: []any{}},
			LienFiling:   LienFiling{Method: "none"},
			Warnings:     []string{},
			Rejections:   rejected,
		}
	}

	fees := p.FeeLines(f)
	lines := make([]FeeLine, 0, len(fees))
	var total money.Cents
	for _, fee := range fees {
		lines = append(lines, FeeLine{Code: fee.Code, AmountCents: fee.Amount, Currency: currency})
		total += fee.Amount
	}

	titleIssued := p.TitleIssued(f)
	title := Title{
		Issued:        titleIssued,
		OwnerOfRecord: f.Deal.OwnerNames(),
		Electronic:    titleIssued && p.ElectronicTitle(f),
	}
	if titleIssued {
		title.LienholderOfRecord = ptrValue(f.Deal.LienholderName)
	}

	due := iso(f.DeliveryDate.AddDays(p.SubmissionDueDays(f)))
	return Packet{
		DealID:          f.Deal.DealID,
		Jurisdiction:    f.Code,
		Currency:        currency,
		Fees:            lines,
		TotalCents:      total,
		Documents:       p.Documents(f),
		TempTag:         tempTag(p, f),
		Title:           title,
		LienFiling:      lienFiling(p, f),
		SubmissionDueOn: &due,
		Warnings:        p.Warnings(f),
		Rejections:      []string{},
	}
}

func tempTag(p Policy, f Facts) TempTag {
	if !p.IssueTempTag(f) {
		return TempTag{}
	}
	days := p.TempTagDays(f)
	expires := iso(p.TempTagIssueDate(f).AddDays(days))
	return TempTag{Issue: true, ValidDays: days, ExpiresOn: &expires}
}

func lienFiling(p Policy, f Facts) LienFiling {
	if !p.LienRequired(f) {
		return LienFiling{Method: "none"}
	}
	due := iso(f.DeliveryDate.AddDays(p.LienDueDays(f)))
	return LienFiling{Required: true, Method: p.LienMethod(f), DueOn: &due}
}

func submissions(p Policy, f Facts, packet Packet) []Submission {
	list := []Submission{}
	if packet.Rejected() {
		return list
	}
	d := f.Deal
	if p.RegistersVehicle(f) {
		fees := FeePayload(packet)
		list = append(list, Submission{Kind: "registration_application", Service: "dmv", Path: "/registrations", Payload: map[string]any{
			"deal_id":      d.DealID,
			"jurisdiction": f.Code,
			"vin":          d.VIN,
			"model":        d.Model,
			"registrant":   p.Registrant(f),
			"fees":         fees,
			"total_cents":  packet.TotalCents,
			"currency":     packet.Currency,
		}})
	}
	if packet.Title.Issued {
		var lienholder any
		if d.Financed() {
			lienholder = map[string]any{"name": ptrValue(d.LienholderName), "elt_id": ptrValue(d.LienholderELT)}
		}
		list = append(list, Submission{Kind: "title_application", Service: "dmv", Path: "/titles", Payload: map[string]any{
			"deal_id":      d.DealID,
			"jurisdiction": f.Code,
			"vin":          d.VIN,
			"owners":       packet.Title.OwnerOfRecord,
			"lienholder":   lienholder,
			"electronic":   packet.Title.Electronic,
		}})
	}
	if packet.TempTag.Issue {
		list = append(list, Submission{Kind: "temp_tag", Service: "dmv", Path: "/temp-tags", Payload: map[string]any{
			"deal_id":      d.DealID,
			"jurisdiction": f.Code,
			"vin":          d.VIN,
			"issued_on":    iso(p.TempTagIssueDate(f)),
			"expires_on":   ptrValue(packet.TempTag.ExpiresOn),
			"valid_days":   packet.TempTag.ValidDays,
		}})
	}
	switch packet.LienFiling.Method {
	case "elt":
		list = append(list, Submission{Kind: "lien_filing", Service: "elt", Path: "/liens", Payload: map[string]any{
			"deal_id":         d.DealID,
			"jurisdiction":    f.Code,
			"vin":             d.VIN,
			"elt_id":          ptrValue(d.LienholderELT),
			"lienholder_name": ptrValue(d.LienholderName),
			"debtor_name":     d.Buyer.FullName,
			"due_on":          ptrValue(packet.LienFiling.DueOn),
		}})
	case "ppsa":
		list = append(list, Submission{Kind: "lien_filing", Service: "ppsa", Path: "/registrations", Payload: map[string]any{
			"deal_id": d.DealID,
			"vin":     d.VIN,
			"debtor": map[string]any{
				"name":        d.Buyer.FullName,
				"street":      ptrValue(d.Buyer.Street),
				"city":        ptrValue(d.Buyer.City),
				"postal_code": ptrValue(d.Buyer.PostalCode),
			},
			"secured_party":    ptrValue(d.LienholderName),
			"collateral_class": "MV",
			"period_years":     5,
			"due_on":           ptrValue(packet.LienFiling.DueOn),
		}})
	}
	if adj, ok := p.(SubmissionsAdjuster); ok {
		list = adj.AdjustSubmissions(f, packet, list)
	}
	return list
}

// FeePayload is Jurisdictions::Base#fee_payload: the packet's fee lines as sent to a service.
func FeePayload(packet Packet) []any {
	fees := make([]any, 0, len(packet.Fees))
	for _, line := range packet.Fees {
		fees = append(fees, map[string]any{"code": line.Code, "amount_cents": line.AmountCents})
	}
	return fees
}

func iso(d clock.Date) string { return d.String() }
