// Command mock-services runs one fake government endpoint (mock-dmv, mock-elt or mock-ppsa).
// Every request is recorded in that service's ledger table. Nothing is deduplicated: a request
// sent twice appears twice, which is how duplicate submissions are detected.
package main

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var routes = map[string][]string{
	"dmv":  {"/registrations", "/titles", "/temp-tags", "/vehicle-permits"},
	"elt":  {"/liens"},
	"ppsa": {"/registrations"},
}

type server struct {
	service string
	table   string
	db      *pgxpool.Pool
	log     *slog.Logger
}

type entry struct {
	ID             int64           `json:"id"`
	ReceivedAt     time.Time       `json:"received_at"`
	Service        string          `json:"service"`
	Path           string          `json:"path"`
	IdempotencyKey string          `json:"idempotency_key"`
	Client         string          `json:"client"`
	DealID         string          `json:"deal_id"`
	Jurisdiction   string          `json:"jurisdiction"`
	Kind           string          `json:"kind"`
	Body           json.RawMessage `json:"body"`
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		resp, err := http.Get("http://localhost:" + os.Getenv("PORT") + "/healthz")
		if err != nil || resp.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		return
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	service := os.Getenv("MOCK_SERVICE")
	if _, ok := routes[service]; !ok {
		logger.Error("MOCK_SERVICE must be dmv, elt or ppsa", "got", service)
		os.Exit(2)
	}

	ctx := context.Background()
	db, err := connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		logger.Error("database", "err", err)
		os.Exit(1)
	}
	s := &server{service: service, table: service + "_ledger", db: db, log: logger}
	if err := s.migrate(ctx); err != nil {
		logger.Error("migrate", "err", err)
		os.Exit(1)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := s.migrate(r.Context()); err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /ledger", s.listLedger)
	mux.HandleFunc("GET /ledger/summary", s.summary)
	mux.HandleFunc("DELETE /ledger", s.resetLedger)
	mux.HandleFunc("GET /submissions/status", s.status)
	for _, p := range routes[service] {
		mux.HandleFunc("POST "+p, s.record)
	}

	addr := ":" + envOr("PORT", "4001")
	logger.Info("mock service listening", "service", service, "addr", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		logger.Error("serve", "err", err)
		os.Exit(1)
	}
}

func connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	var lastErr error
	for i := 0; i < 30; i++ {
		db, err := pgxpool.New(ctx, url)
		if err == nil {
			if err = db.Ping(ctx); err == nil {
				return db, nil
			}
			db.Close()
		}
		lastErr = err
		time.Sleep(time.Second)
	}
	return nil, lastErr
}

func (s *server) migrate(ctx context.Context) error {
	_, err := s.db.Exec(ctx, fmt.Sprintf(`
CREATE TABLE IF NOT EXISTS %[1]s (
  id bigserial PRIMARY KEY,
  received_at timestamptz NOT NULL DEFAULT now(),
  path text NOT NULL,
  idempotency_key text NOT NULL DEFAULT '',
  client text NOT NULL,
  user_agent text NOT NULL DEFAULT '',
  deal_id text NOT NULL DEFAULT '',
  jurisdiction text NOT NULL DEFAULT '',
  kind text NOT NULL DEFAULT '',
  body jsonb NOT NULL
);
CREATE INDEX IF NOT EXISTS %[1]s_deal_idx ON %[1]s (deal_id);
CREATE INDEX IF NOT EXISTS %[1]s_key_idx ON %[1]s (idempotency_key);`, s.table))
	return err
}

func (s *server) record(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "read body", http.StatusBadRequest)
		return
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body must be a JSON object"})
		return
	}
	key := r.Header.Get("Idempotency-Key")
	dealID, _ := body["deal_id"].(string)
	jurisdiction, _ := body["jurisdiction"].(string)
	if jurisdiction == "" && s.service == "ppsa" {
		jurisdiction = "ON"
	}
	ua := r.UserAgent()

	var id int64
	err = s.db.QueryRow(r.Context(), fmt.Sprintf(`
INSERT INTO %s (path, idempotency_key, client, user_agent, deal_id, jurisdiction, kind, body)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`, s.table),
		r.URL.Path, key, clientOf(ua), ua, dealID, jurisdiction, kindOf(key), raw).Scan(&id)
	if err != nil {
		s.log.Error("ledger insert", "err", err)
		http.Error(w, "ledger unavailable", http.StatusServiceUnavailable)
		return
	}

	resp := map[string]any{
		"status":    "accepted",
		"reference": fmt.Sprintf("%s-%08d", strings.ToUpper(s.service), id),
	}
	if r.URL.Path == "/temp-tags" {
		resp["tag_number"] = tagNumber(key)
	}
	writeJSON(w, http.StatusCreated, resp)
}

func (s *server) listLedger(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	where, args := []string{"true"}, []any{}
	for _, col := range []string{"deal_id", "idempotency_key", "client", "jurisdiction", "kind"} {
		if v := q.Get(col); v != "" {
			args = append(args, v)
			where = append(where, fmt.Sprintf("%s = $%d", col, len(args)))
		}
	}
	rows, err := s.db.Query(r.Context(), fmt.Sprintf(`
SELECT id, received_at, path, idempotency_key, client, deal_id, jurisdiction, kind, body
FROM %s WHERE %s ORDER BY id`, s.table, strings.Join(where, " AND ")), args...)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	entries, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (entry, error) {
		e := entry{Service: s.service}
		err := row.Scan(&e.ID, &e.ReceivedAt, &e.Path, &e.IdempotencyKey, &e.Client, &e.DealID, &e.Jurisdiction, &e.Kind, &e.Body)
		return e, err
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if entries == nil {
		entries = []entry{}
	}
	writeJSON(w, http.StatusOK, entries)
}

func (s *server) summary(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), fmt.Sprintf(`
SELECT client, jurisdiction, kind, count(*), count(DISTINCT idempotency_key)
FROM %s GROUP BY 1, 2, 3 ORDER BY 1, 2, 3`, s.table))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	type row struct {
		Client       string `json:"client"`
		Jurisdiction string `json:"jurisdiction"`
		Kind         string `json:"kind"`
		Count        int64  `json:"count"`
		DistinctKeys int64  `json:"distinct_keys"`
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		err := r.Scan(&x.Client, &x.Jurisdiction, &x.Kind, &x.Count, &x.DistinctKeys)
		return x, err
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if out == nil {
		out = []row{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"service": s.service, "rows": out})
}

// status lets a client that lost track of a request (e.g. it crashed mid-call) find out
// whether the request with this idempotency key was received.
func (s *server) status(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("idempotency_key")
	var id int64
	var path string
	err := s.db.QueryRow(r.Context(), fmt.Sprintf(
		`SELECT id, path FROM %s WHERE idempotency_key = $1 ORDER BY id LIMIT 1`, s.table), key).Scan(&id, &path)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, map[string]any{"found": false})
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	resp := map[string]any{
		"found":     true,
		"reference": fmt.Sprintf("%s-%08d", strings.ToUpper(s.service), id),
	}
	if path == "/temp-tags" {
		resp["tag_number"] = tagNumber(key)
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *server) resetLedger(w http.ResponseWriter, r *http.Request) {
	if _, err := s.db.Exec(r.Context(), fmt.Sprintf("TRUNCATE %s RESTART IDENTITY", s.table)); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func clientOf(userAgent string) string {
	switch {
	case strings.HasPrefix(userAgent, "registration-rails"):
		return "rails"
	case strings.HasPrefix(userAgent, "registration-svc"):
		return "go"
	default:
		return "other"
	}
}

// kindOf reads the submission type out of an idempotency key of the form deal_id:submission_type[:n].
func kindOf(key string) string {
	parts := strings.Split(key, ":")
	if len(parts) < 2 {
		return ""
	}
	return parts[1]
}

func tagNumber(key string) string {
	sum := sha1.Sum([]byte(key))
	return "TT" + strings.ToUpper(hex.EncodeToString(sum[:4]))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
