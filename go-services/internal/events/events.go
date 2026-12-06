// Package events defines the Kafka topics and event payloads. Events carry identifiers and
// codes only, never personal data (see go-services/pii.yaml).
package events

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
)

const (
	TopicDealDelivered    = "deal.delivered"
	TopicPacketPrepared   = "registration.packet.prepared"
	TopicTempTagIssued    = "temp_tag.issued"
	TopicLienFilingSubmit = "lien.filing.submitted"
	TopicDLQ              = "registration.dlq"
)

// All lists every topic the Go core uses.
var All = []string{TopicDealDelivered, TopicPacketPrepared, TopicTempTagIssued, TopicLienFilingSubmit, TopicDLQ}

// DealDelivered asks the core to prepare a registration packet for a stored deal.
type DealDelivered struct {
	DealID       string `json:"deal_id"`
	Jurisdiction string `json:"jurisdiction"`
	Shadow       bool   `json:"shadow"`
	FakeNow      string `json:"fake_now,omitempty"`
}

// PacketPrepared announces a stored packet.
type PacketPrepared struct {
	DealID       string   `json:"deal_id"`
	Jurisdiction string   `json:"jurisdiction"`
	TotalCents   int64    `json:"total_cents"`
	Currency     string   `json:"currency"`
	Submissions  []string `json:"submissions"`
	Rejections   []string `json:"rejections"`
}

// TempTagIssued announces a temp tag accepted by the DMV.
type TempTagIssued struct {
	DealID       string `json:"deal_id"`
	Jurisdiction string `json:"jurisdiction"`
	TagNumber    string `json:"tag_number"`
	ExpiresOn    string `json:"expires_on"`
}

// LienFilingSubmitted announces a lien filing accepted by ELT or PPSA.
type LienFilingSubmitted struct {
	DealID       string `json:"deal_id"`
	Jurisdiction string `json:"jurisdiction"`
	Method       string `json:"method"`
	Reference    string `json:"reference"`
}

// DeadLetter records an event or submission the core gave up on.
type DeadLetter struct {
	DealID      string `json:"deal_id"`
	Source      string `json:"source"`
	Reason      string `json:"reason"`
	Attempts    int    `json:"attempts,omitempty"`
	SourceTopic string `json:"source_topic,omitempty"`
	Offset      int64  `json:"offset,omitempty"`
}

// Brokers splits a comma-separated broker list.
func Brokers(s string) []string { return strings.Split(s, ",") }

// EnsureTopics creates any missing topic, waiting for the broker to come up.
func EnsureTopics(ctx context.Context, brokers []string) error {
	cl, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	if err != nil {
		return err
	}
	defer cl.Close()
	adm := kadm.NewClient(cl)
	var lastErr error
	for i := 0; i < 60; i++ {
		resp, err := adm.CreateTopics(ctx, 1, 1, nil, All...)
		if err == nil {
			lastErr = nil
			for _, t := range resp.Sorted() {
				if t.Err != nil && !errors.Is(t.Err, kerr.TopicAlreadyExists) {
					lastErr = t.Err
				}
			}
			if lastErr == nil {
				return nil
			}
		} else {
			lastErr = err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return fmt.Errorf("events: ensure topics: %w", lastErr)
}
