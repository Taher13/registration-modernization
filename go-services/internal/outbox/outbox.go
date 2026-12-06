// Package outbox is the transactional outbox. Submissions and events are written in the same
// transaction as the packet that caused them; Relay later delivers them.
//
// Delivery is exactly-once towards services that do not deduplicate: a row is marked
// in_flight (and committed) before its request goes out, and any row that was in flight
// before (a crash, a timeout, a lost response) is looked up on the service by idempotency
// key before it is ever sent again.
package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/Taher13/registration-modernization/go-services/internal/adapters"
	"github.com/Taher13/registration-modernization/go-services/internal/events"
)

// MaxAttempts is how often a submission is tried before it goes to the DLQ.
const MaxAttempts = 5

// Submission is a submission row to enqueue.
type Submission struct {
	DealID       string
	Jurisdiction string
	Kind         string
	Service      string
	Path         string
	Payload      any
}

// IdempotencyKey is deal_id:submission_type.
func (s Submission) IdempotencyKey() string { return s.DealID + ":" + s.Kind }

// EnqueueSubmission adds a submission inside tx.
func EnqueueSubmission(ctx context.Context, tx pgx.Tx, s Submission) error {
	payload, err := json.Marshal(s.Payload)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
INSERT INTO outbox (deal_id, jurisdiction, entry_type, submission_kind, service, path, idempotency_key, payload)
VALUES ($1, $2, 'submission', $3, $4, $5, $6, $7)
ON CONFLICT (idempotency_key) WHERE entry_type = 'submission' DO NOTHING`,
		s.DealID, s.Jurisdiction, s.Kind, s.Service, s.Path, s.IdempotencyKey(), payload)
	return err
}

// EnqueueEvent adds an event to publish inside tx.
func EnqueueEvent(ctx context.Context, tx pgx.Tx, dealID, jurisdiction, topic string, event any) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
INSERT INTO outbox (deal_id, jurisdiction, entry_type, topic, payload) VALUES ($1, $2, 'event', $3, $4)`,
		dealID, jurisdiction, topic, payload)
	return err
}

// Relay delivers outbox rows.
type Relay struct {
	DB       *pgxpool.Pool
	Kafka    *kgo.Client
	Senders  map[string]adapters.Sender
	Log      *slog.Logger
	Batch    int
	Interval time.Duration
}

type row struct {
	id           int64
	dealID       string
	jurisdiction string
	entryType    string
	kind         string
	service      string
	path         string
	key          string
	topic        string
	payload      json.RawMessage
	attempts     int
}

// Run delivers rows until ctx is done.
func (r *Relay) Run(ctx context.Context) error {
	if _, err := r.DB.Exec(ctx, `UPDATE outbox SET status = 'pending' WHERE status = 'in_flight'`); err != nil {
		return fmt.Errorf("outbox: recover in-flight rows: %w", err)
	}
	batch, interval := r.Batch, r.Interval
	if batch == 0 {
		batch = 25
	}
	if interval == 0 {
		interval = 100 * time.Millisecond
	}
	for {
		rows, err := r.claim(ctx, batch)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			r.Log.Error("outbox claim failed", "err", err)
		}
		for _, rw := range rows {
			if err := r.deliver(ctx, rw); err != nil && ctx.Err() == nil {
				r.Log.Error("outbox delivery failed", "outbox_id", rw.id, "deal_id", rw.dealID, "err", err)
			}
		}
		if len(rows) == 0 {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(interval):
			}
		}
	}
}

// claim marks a batch of pending rows in_flight and commits before anything is sent.
func (r *Relay) claim(ctx context.Context, n int) ([]row, error) {
	rows, err := r.DB.Query(ctx, `
UPDATE outbox SET status = 'in_flight', attempts = attempts + 1
WHERE id IN (SELECT id FROM outbox WHERE status = 'pending' ORDER BY id LIMIT $1 FOR UPDATE SKIP LOCKED)
RETURNING id, deal_id, jurisdiction, entry_type, coalesce(submission_kind, ''), coalesce(service, ''),
          coalesce(path, ''), coalesce(idempotency_key, ''), coalesce(topic, ''), payload, attempts`, n)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(cr pgx.CollectableRow) (row, error) {
		var x row
		err := cr.Scan(&x.id, &x.dealID, &x.jurisdiction, &x.entryType, &x.kind, &x.service, &x.path, &x.key, &x.topic, &x.payload, &x.attempts)
		return x, err
	})
	if err != nil {
		return nil, err
	}
	// RETURNING order is not guaranteed; deliver in insertion order.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].id < out[j-1].id; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out, nil
}

func (r *Relay) deliver(ctx context.Context, rw row) error {
	if rw.entryType == "event" {
		return r.publish(ctx, rw)
	}
	sender, ok := r.Senders[rw.service]
	if !ok {
		return r.fail(ctx, rw, "no adapter for service "+rw.service)
	}

	if rw.attempts > 1 {
		found, body, err := sender.Lookup(ctx, rw.key)
		if err != nil {
			return r.retry(ctx, rw, "lookup: "+err.Error())
		}
		if found {
			r.Log.Info("submission already received, not resending", "deal_id", rw.dealID, "kind", rw.kind, "idempotency_key", rw.key)
			return r.succeed(ctx, rw, body)
		}
	}

	resp, err := sender.Send(ctx, adapters.Request{
		DealID: rw.dealID, Jurisdiction: rw.jurisdiction, Path: rw.path, IdempotencyKey: rw.key, Payload: rw.payload,
	})
	if err != nil {
		return r.retry(ctx, rw, "send: "+err.Error())
	}
	if !resp.OK() {
		return r.retry(ctx, rw, fmt.Sprintf("send: status %d", resp.Status))
	}
	r.Log.Info("submission sent", "deal_id", rw.dealID, "kind", rw.kind, "service", rw.service, "status", resp.Status)
	return r.succeed(ctx, rw, resp.Body)
}

func (r *Relay) succeed(ctx context.Context, rw row, body map[string]any) error {
	return pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		resp, _ := json.Marshal(body)
		if _, err := tx.Exec(ctx, `UPDATE outbox SET status = 'sent', sent_at = now(), response = $2, last_error = NULL WHERE id = $1`, rw.id, resp); err != nil {
			return err
		}
		reference, _ := body["reference"].(string)
		switch rw.kind {
		case "temp_tag":
			var p struct {
				ExpiresOn string `json:"expires_on"`
			}
			_ = json.Unmarshal(rw.payload, &p)
			tag, _ := body["tag_number"].(string)
			return EnqueueEvent(ctx, tx, rw.dealID, rw.jurisdiction, events.TopicTempTagIssued, events.TempTagIssued{
				DealID: rw.dealID, Jurisdiction: rw.jurisdiction, TagNumber: tag, ExpiresOn: p.ExpiresOn,
			})
		case "lien_filing":
			return EnqueueEvent(ctx, tx, rw.dealID, rw.jurisdiction, events.TopicLienFilingSubmit, events.LienFilingSubmitted{
				DealID: rw.dealID, Jurisdiction: rw.jurisdiction, Method: rw.service, Reference: reference,
			})
		}
		return nil
	})
}

// retry puts the row back as pending; the next attempt starts with a Lookup because
// attempts > 1, so a request that did arrive is never sent twice.
func (r *Relay) retry(ctx context.Context, rw row, reason string) error {
	if rw.attempts >= MaxAttempts {
		return r.fail(ctx, rw, reason)
	}
	_, err := r.DB.Exec(ctx, `UPDATE outbox SET status = 'pending', last_error = $2 WHERE id = $1`, rw.id, reason)
	if err == nil {
		time.Sleep(time.Duration(rw.attempts) * 100 * time.Millisecond)
	}
	return err
}

func (r *Relay) fail(ctx context.Context, rw row, reason string) error {
	r.Log.Error("outbox row dead-lettered", "outbox_id", rw.id, "deal_id", rw.dealID, "kind", rw.kind, "reason", reason)
	return pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE outbox SET status = 'failed', last_error = $2 WHERE id = $1`, rw.id, reason); err != nil {
			return err
		}
		return EnqueueEvent(ctx, tx, rw.dealID, rw.jurisdiction, events.TopicDLQ, events.DeadLetter{
			DealID: rw.dealID, Source: "outbox:" + rw.kind, Reason: reason, Attempts: rw.attempts,
		})
	})
}

func (r *Relay) publish(ctx context.Context, rw row) error {
	rec := &kgo.Record{Topic: rw.topic, Key: []byte(rw.dealID), Value: rw.payload}
	if err := r.Kafka.ProduceSync(ctx, rec).FirstErr(); err != nil {
		_, _ = r.DB.Exec(ctx, `UPDATE outbox SET status = 'pending', last_error = $2 WHERE id = $1`, rw.id, "publish: "+err.Error())
		return err
	}
	_, err := r.DB.Exec(ctx, `UPDATE outbox SET status = 'sent', sent_at = now() WHERE id = $1`, rw.id)
	return err
}
