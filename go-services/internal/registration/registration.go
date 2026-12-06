// Package registration handles deal.delivered: it computes the packet with the jurisdiction's
// rules and stores it with its outbound submissions in one transaction. In shadow mode the
// packet and the would-send submissions go to the shadow tables (tokenized) and nothing is
// queued for the external services.
package registration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Taher13/registration-modernization/go-services/internal/adapters"
	"github.com/Taher13/registration-modernization/go-services/internal/clock"
	"github.com/Taher13/registration-modernization/go-services/internal/events"
	"github.com/Taher13/registration-modernization/go-services/internal/outbox"
	"github.com/Taher13/registration-modernization/go-services/internal/pii"
	"github.com/Taher13/registration-modernization/go-services/internal/rules"
	"github.com/Taher13/registration-modernization/go-services/internal/rules/registry"
)

// PermanentError marks an event that can never succeed; it goes to the DLQ.
type PermanentError struct{ Reason string }

func (e PermanentError) Error() string { return e.Reason }

// IsPermanent reports whether err is a PermanentError.
func IsPermanent(err error) bool {
	var p PermanentError
	return errors.As(err, &p)
}

// Service prepares packets.
type Service struct {
	DB     *pgxpool.Pool
	Tokens pii.Tokenizer
	AppEnv string
	Log    *slog.Logger
}

// LoadDeal reads a stored deal.
func LoadDeal(ctx context.Context, db *pgxpool.Pool, dealID string) (rules.Deal, string, error) {
	var body, coOwners []byte
	var jurisdiction string
	err := db.QueryRow(ctx, `SELECT body, co_owners, jurisdiction FROM deals WHERE deal_id = $1`, dealID).Scan(&body, &coOwners, &jurisdiction)
	if errors.Is(err, pgx.ErrNoRows) {
		return rules.Deal{}, "", PermanentError{"deal not stored"}
	}
	if err != nil {
		return rules.Deal{}, "", err
	}
	d, err := rules.ParseDeal(body)
	if err != nil {
		return rules.Deal{}, "", PermanentError{"stored deal does not parse"}
	}
	if err := json.Unmarshal(coOwners, &d.CoOwners); err != nil {
		return rules.Deal{}, "", PermanentError{"stored co-owners do not parse"}
	}
	return d, jurisdiction, nil
}

// Handle processes one deal.delivered event. It is idempotent: a redelivered event finds the
// packet already stored and does nothing.
func (s *Service) Handle(ctx context.Context, ev events.DealDelivered) error {
	deal, jurisdiction, err := LoadDeal(ctx, s.DB, ev.DealID)
	if err != nil {
		return err
	}
	policy, err := registry.For(jurisdiction)
	if err != nil {
		return PermanentError{err.Error()}
	}
	clk, err := clock.FromFakeNow(ev.FakeNow, s.AppEnv)
	if err != nil {
		return PermanentError{"invalid fake_now"}
	}
	packet, subs := rules.Prepare(policy, deal, clk.Now())

	if ev.Shadow {
		return s.storeShadow(ctx, packet, subs)
	}
	return s.store(ctx, packet, subs)
}

func (s *Service) store(ctx context.Context, packet rules.Packet, subs []rules.Submission) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		raw, err := json.Marshal(packet)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO packets (deal_id, jurisdiction, packet) VALUES ($1, $2, $3) ON CONFLICT (deal_id) DO NOTHING`,
			packet.DealID, packet.Jurisdiction, raw)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			s.Log.Info("packet already prepared, event ignored", "deal_id", packet.DealID)
			return nil
		}
		kinds := make([]string, 0, len(subs))
		for _, sub := range subs {
			kinds = append(kinds, sub.Kind)
			if err := outbox.EnqueueSubmission(ctx, tx, outbox.Submission{
				DealID: packet.DealID, Jurisdiction: packet.Jurisdiction, Kind: sub.Kind,
				Service: sub.Service, Path: sub.Path, Payload: sub.Payload,
			}); err != nil {
				return err
			}
		}
		s.Log.Info("packet prepared", "deal_id", packet.DealID, "jurisdiction", packet.Jurisdiction, "submissions", len(subs), "rejections", packet.Rejections)
		return outbox.EnqueueEvent(ctx, tx, packet.DealID, packet.Jurisdiction, events.TopicPacketPrepared, events.PacketPrepared{
			DealID: packet.DealID, Jurisdiction: packet.Jurisdiction, TotalCents: int64(packet.TotalCents),
			Currency: packet.Currency, Submissions: kinds, Rejections: packet.Rejections,
		})
	})
}

func (s *Service) storeShadow(ctx context.Context, packet rules.Packet, subs []rules.Submission) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		raw, err := s.redacted(packet)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO shadow_packets (deal_id, jurisdiction, packet) VALUES ($1, $2, $3) ON CONFLICT (deal_id) DO NOTHING`,
			packet.DealID, packet.Jurisdiction, raw)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		rec := adapters.ShadowRecorder{Tx: tx}
		for _, sub := range subs {
			payload, err := s.redacted(sub.Payload)
			if err != nil {
				return err
			}
			if err := rec.Record(ctx, sub.Service, adapters.Request{
				DealID: packet.DealID, Jurisdiction: packet.Jurisdiction, Path: sub.Path,
				IdempotencyKey: sub.IdempotencyKey(packet.DealID), Payload: payload,
			}); err != nil {
				return err
			}
		}
		s.Log.Info("shadow packet recorded", "deal_id", packet.DealID, "jurisdiction", packet.Jurisdiction, "would_send", len(subs))
		return nil
	})
}

func (s *Service) redacted(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return nil, err
	}
	return json.Marshal(s.Tokens.Redact(generic))
}

// Describe is a short, personal-data-free description of an event for logs.
func Describe(ev events.DealDelivered) string {
	return fmt.Sprintf("deal_id=%s jurisdiction=%s shadow=%t", ev.DealID, ev.Jurisdiction, ev.Shadow)
}
