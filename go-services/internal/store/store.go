// Package store owns the Go core's Postgres schema.
package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const schema = `
CREATE TABLE IF NOT EXISTS deals (
  deal_id      text PRIMARY KEY,
  jurisdiction text NOT NULL,
  body         jsonb NOT NULL,
  co_owners    jsonb NOT NULL DEFAULT '[]',
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS packets (
  deal_id      text PRIMARY KEY,
  jurisdiction text NOT NULL,
  packet       jsonb NOT NULL,
  prepared_at  timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS outbox (
  id              bigserial PRIMARY KEY,
  deal_id         text NOT NULL,
  jurisdiction    text NOT NULL,
  entry_type      text NOT NULL CHECK (entry_type IN ('submission', 'event')),
  submission_kind text,
  service         text,
  path            text,
  idempotency_key text,
  topic           text,
  payload         jsonb NOT NULL,
  status          text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'in_flight', 'sent', 'failed')),
  attempts        int NOT NULL DEFAULT 0,
  last_error      text,
  response        jsonb,
  created_at      timestamptz NOT NULL DEFAULT now(),
  sent_at         timestamptz
);
CREATE UNIQUE INDEX IF NOT EXISTS outbox_submission_key ON outbox (idempotency_key) WHERE entry_type = 'submission';
CREATE INDEX IF NOT EXISTS outbox_open ON outbox (id) WHERE status IN ('pending', 'in_flight');
CREATE TABLE IF NOT EXISTS shadow_packets (
  deal_id      text PRIMARY KEY,
  jurisdiction text NOT NULL,
  packet       jsonb NOT NULL,
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS shadow_submissions (
  id              bigserial PRIMARY KEY,
  deal_id         text NOT NULL,
  jurisdiction    text NOT NULL,
  service         text NOT NULL,
  path            text NOT NULL,
  idempotency_key text NOT NULL UNIQUE,
  payload         jsonb NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS shadow_rails (
  deal_id      text PRIMARY KEY,
  jurisdiction text NOT NULL,
  packet       jsonb NOT NULL,
  submissions  jsonb NOT NULL,
  captured_at  timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS shadow_comparisons (
  deal_id      text PRIMARY KEY,
  jurisdiction text NOT NULL,
  matched      boolean NOT NULL,
  differences  jsonb NOT NULL,
  compared_at  timestamptz NOT NULL DEFAULT now()
);
`

// Tables lists every table, for resets between harness runs.
var Tables = []string{"deals", "packets", "outbox", "shadow_packets", "shadow_submissions", "shadow_rails", "shadow_comparisons"}

// Connect opens a pool, waiting for Postgres to accept connections, and applies the schema.
func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	var lastErr error
	for i := 0; i < 60; i++ {
		pool, err := pgxpool.New(ctx, url)
		if err == nil {
			if err = pool.Ping(ctx); err == nil {
				if _, err = pool.Exec(ctx, schema); err == nil {
					return pool, nil
				}
			}
			pool.Close()
		}
		lastErr = err
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return nil, fmt.Errorf("store: connect: %w", lastErr)
}
