package rules

import (
	"testing"
	"time"

	"github.com/Taher13/registration-modernization/go-services/internal/clock"
	"github.com/Taher13/registration-modernization/go-services/internal/money"
)

type hookPolicy struct{ Defaults }

func (hookPolicy) Code() string                { return "XX" }
func (hookPolicy) FeeLines(Facts) []Fee        { return []Fee{{Code: "XX_FEE", Amount: money.Cents(1500)}} }
func (hookPolicy) Documents(Facts) []string    { return []string{"MCO"} }
func (hookPolicy) TempTagDays(Facts) int       { return 10 }
func (hookPolicy) LienDueDays(Facts) int       { return 10 }
func (hookPolicy) SubmissionDueDays(Facts) int { return 5 }

type easternPolicy struct{ hookPolicy }

func (easternPolicy) DeliveryDate(d Deal) clock.Date {
	return clock.DateIn(d.DeliveredAt, clock.Eastern)
}

func (easternPolicy) AdjustSubmissions(f Facts, packet Packet, list []Submission) []Submission {
	out := make([]Submission, 0, len(list))
	for _, s := range list {
		if s.Kind == "registration_application" {
			s = Submission{Kind: "permit", Service: "dmv", Path: "/permits", Payload: map[string]any{"fees": FeePayload(packet)}}
		}
		out = append(out, s)
	}
	return out
}

func hookDeal() Deal {
	var d Deal
	d.DealID = "XX-1"
	d.NewVehicle = true
	d.DeliveredAt = time.Date(2025, 3, 4, 6, 0, 0, 0, time.UTC) // 01:00 Eastern, 22:00 Pacific the day before
	d.Buyer.Residence = "xx"
	d.Buyer.Kind = "individual"
	d.Buyer.FullName = "Ada Quill"
	licence := "D1234567"
	d.Buyer.DriverLicence = &licence
	return d
}

func TestDefaultDeliveryDateIsPacific(t *testing.T) {
	f := NewFacts(hookPolicy{}, hookDeal(), time.Now())
	if got := f.DeliveryDate.String(); got != "2025-03-03" {
		t.Fatalf("DeliveryDate = %s, want 2025-03-03", got)
	}
}

func TestDeliveryDaterOverridesDeliveryDate(t *testing.T) {
	packet, _ := Prepare(easternPolicy{}, hookDeal(), time.Now())
	if got := *packet.SubmissionDueOn; got != "2025-03-09" {
		t.Fatalf("SubmissionDueOn = %s, want 2025-03-09", got)
	}
	if got := *packet.TempTag.ExpiresOn; got != "2025-03-14" {
		t.Fatalf("temp tag ExpiresOn = %s, want 2025-03-14", got)
	}
}

func TestSubmissionsAdjusterReplacesSubmissions(t *testing.T) {
	_, plain := Prepare(hookPolicy{}, hookDeal(), time.Now())
	_, adjusted := Prepare(easternPolicy{}, hookDeal(), time.Now())
	if len(plain) != len(adjusted) || plain[0].Kind != "registration_application" {
		t.Fatalf("plain %v adjusted %v", plain, adjusted)
	}
	if adjusted[0].Kind != "permit" || adjusted[0].Path != "/permits" {
		t.Fatalf("first submission = %+v", adjusted[0])
	}
	fees := adjusted[0].Payload["fees"].([]any)
	if len(fees) != 1 || fees[0].(map[string]any)["amount_cents"] != money.Cents(1500) {
		t.Fatalf("fees = %v", fees)
	}
	for i := 1; i < len(plain); i++ {
		if plain[i].Kind != adjusted[i].Kind {
			t.Fatalf("submission %d: %s vs %s", i, plain[i].Kind, adjusted[i].Kind)
		}
	}
}
