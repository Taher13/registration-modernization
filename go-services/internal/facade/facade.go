// Package facade is the strangler router in front of Rails and the Go core.
//
//	rails:  every request goes to Rails.
//	shadow: Rails answers and performs the real submissions; the deal is also published to the
//	        Go core flagged shadow=true, which only records would-send submissions. The
//	        comparator diffs both sides.
//	go:     the Go core prepares the packet and performs the submissions.
//
// Rails stays the system of record for deals and authorization: every deal-scoped request is
// checked against Rails with the caller's own token before the Go side is used.
package facade

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/Taher13/registration-modernization/go-services/internal/clock"
	"github.com/Taher13/registration-modernization/go-services/internal/events"
	"github.com/Taher13/registration-modernization/go-services/internal/pii"
)

// SubmissionKinds are the submissions the registration flow sends. Jurisdictions::On sends a
// vehicle_permit_application in place of a registration_application.
var SubmissionKinds = []string{"registration_application", "title_application", "temp_tag", "lien_filing", "vehicle_permit_application"}

// Server is the facade.
type Server struct {
	Rails  *url.URL
	DB     *pgxpool.Pool
	Kafka  *kgo.Client
	Routes *Routes
	Tokens pii.Tokenizer
	Mocks  map[string]string // service name -> base URL
	Log    *slog.Logger

	PacketWait time.Duration

	proxy  *httputil.ReverseProxy
	client *http.Client
}

// Handler returns the facade's HTTP handler.
func (s *Server) Handler() http.Handler {
	s.proxy = httputil.NewSingleHostReverseProxy(s.Rails)
	s.client = &http.Client{Timeout: 30 * time.Second}
	if s.PacketWait == 0 {
		s.PacketWait = 20 * time.Second
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("GET /shadow", s.shadowPage)
	mux.HandleFunc("GET /shadow/stats.json", s.shadowStatsJSON)
	mux.HandleFunc("GET /shadow/deals/{id}", s.shadowDealPage)
	mux.HandleFunc("POST /api/v1/deals", s.createDeal)
	mux.HandleFunc("POST /api/v1/deals/{id}/registration", s.registration)
	mux.HandleFunc("GET /api/v1/deals/{id}/packet", s.packet)
	mux.HandleFunc("POST /api/v1/deals/{id}/transfer", s.transfer)
	mux.HandleFunc("POST /api/v1/deals/{id}/temp_tags/reissue", s.reissue)
	mux.Handle("/", s.proxy)
	return mux
}

type railsResponse struct {
	status int
	header http.Header
	body   []byte
}

func (s *Server) callRails(r *http.Request, method, path string, body []byte) (railsResponse, error) {
	u := *s.Rails
	u.Path = path
	req, err := http.NewRequestWithContext(r.Context(), method, u.String(), bytes.NewReader(body))
	if err != nil {
		return railsResponse{}, err
	}
	for _, h := range []string{"Authorization", "Content-Type", "Accept", clock.Header} {
		if v := r.Header.Get(h); v != "" {
			req.Header.Set(h, v)
		}
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return railsResponse{}, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	return railsResponse{status: resp.StatusCode, header: resp.Header, body: raw}, err
}

func (s *Server) relay(w http.ResponseWriter, rr railsResponse) {
	if ct := rr.header.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.WriteHeader(rr.status)
	_, _ = w.Write(rr.body)
}

// forward sends the request to Rails unchanged and relays the answer.
func (s *Server) forward(w http.ResponseWriter, r *http.Request, body []byte) (railsResponse, bool) {
	rr, err := s.callRails(r, r.Method, r.URL.Path, body)
	if err != nil {
		s.Log.Error("rails unavailable", "path", r.URL.Path, "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "rails unavailable"})
		return rr, false
	}
	s.relay(w, rr)
	return rr, true
}

// authorizedDeal asks Rails, with the caller's token, for the deal. Rails decides access.
func (s *Server) authorizedDeal(w http.ResponseWriter, r *http.Request) (dealID, jurisdiction string, ok bool) {
	dealID = r.PathValue("id")
	rr, err := s.callRails(r, http.MethodGet, "/api/v1/deals/"+url.PathEscape(dealID), nil)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "rails unavailable"})
		return "", "", false
	}
	if rr.status != http.StatusOK {
		s.relay(w, rr)
		return "", "", false
	}
	var d struct {
		Jurisdiction string `json:"delivery_jurisdiction"`
	}
	_ = json.Unmarshal(rr.body, &d)
	return dealID, d.Jurisdiction, true
}

func (s *Server) createDeal(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unreadable body"})
		return
	}
	rr, ok := s.forward(w, r, body)
	if !ok || rr.status != http.StatusCreated {
		return
	}
	var d struct {
		DealID       string `json:"deal_id"`
		Jurisdiction string `json:"delivery_jurisdiction"`
	}
	if err := json.Unmarshal(rr.body, &d); err != nil {
		return
	}
	if s.Routes.Mode(d.Jurisdiction) == ModeRails {
		return
	}
	if _, err := s.DB.Exec(r.Context(), `
INSERT INTO deals (deal_id, jurisdiction, body) VALUES ($1, $2, $3)
ON CONFLICT (deal_id) DO UPDATE SET body = EXCLUDED.body, jurisdiction = EXCLUDED.jurisdiction`,
		d.DealID, strings.ToUpper(d.Jurisdiction), body); err != nil {
		s.Log.Error("storing deal for go path failed", "deal_id", d.DealID, "err", err)
	}
}

func (s *Server) registration(w http.ResponseWriter, r *http.Request) {
	dealID, jurisdiction, ok := s.authorizedDeal(w, r)
	if !ok {
		return
	}
	switch s.Routes.Mode(jurisdiction) {
	case ModeGo:
		s.goRegistration(w, r, dealID, jurisdiction)
	case ModeShadow:
		rr, ok := s.forward(w, r, nil)
		if ok && rr.status >= 200 && rr.status < 300 {
			s.mirror(r, dealID, jurisdiction, rr.body)
		}
	default:
		s.forward(w, r, nil)
	}
}

func (s *Server) goRegistration(w http.ResponseWriter, r *http.Request, dealID, jurisdiction string) {
	ctx := r.Context()
	if packet, err := s.storedPacket(ctx, dealID); err == nil {
		writeRaw(w, http.StatusOK, packet)
		return
	}
	if rr, err := s.callRails(r, http.MethodGet, "/api/v1/deals/"+url.PathEscape(dealID)+"/packet", nil); err == nil && rr.status == http.StatusOK {
		s.relay(w, rr)
		return
	}
	if !s.goKnowsDeal(ctx, dealID) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "deal was recorded before this jurisdiction moved to Go"})
		return
	}
	if err := s.publish(ctx, events.DealDelivered{DealID: dealID, Jurisdiction: jurisdiction, FakeNow: r.Header.Get(clock.Header)}); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "event bus unavailable"})
		return
	}
	deadline := time.Now().Add(s.PacketWait)
	for time.Now().Before(deadline) {
		if packet, err := s.storedPacket(ctx, dealID); err == nil {
			writeRaw(w, http.StatusCreated, packet)
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(25 * time.Millisecond):
		}
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "preparing", "deal_id": dealID})
}

func (s *Server) packet(w http.ResponseWriter, r *http.Request) {
	dealID, jurisdiction, ok := s.authorizedDeal(w, r)
	if !ok {
		return
	}
	if s.Routes.Mode(jurisdiction) != ModeGo {
		s.forward(w, r, nil)
		return
	}
	packet, err := s.storedPacket(r.Context(), dealID)
	if err != nil {
		s.forward(w, r, nil)
		return
	}
	writeRaw(w, http.StatusOK, packet)
}

func (s *Server) transfer(w http.ResponseWriter, r *http.Request) {
	dealID, jurisdiction, ok := s.authorizedDeal(w, r)
	if !ok {
		return
	}
	if s.Routes.Mode(jurisdiction) == ModeGo {
		if _, err := s.storedPacket(r.Context(), dealID); err == nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "registration already prepared"})
			return
		}
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	rr, ok := s.forward(w, r, body)
	if !ok || rr.status >= 300 || s.Routes.Mode(jurisdiction) == ModeRails {
		return
	}
	var d struct {
		CoOwners []string `json:"co_owners"`
	}
	if json.Unmarshal(rr.body, &d) == nil && d.CoOwners != nil {
		owners, _ := json.Marshal(d.CoOwners)
		if _, err := s.DB.Exec(r.Context(), `UPDATE deals SET co_owners = $2 WHERE deal_id = $1`, dealID, owners); err != nil {
			s.Log.Error("co-owner sync failed", "deal_id", dealID, "err", err)
		}
	}
}

func (s *Server) reissue(w http.ResponseWriter, r *http.Request) {
	_, jurisdiction, ok := s.authorizedDeal(w, r)
	if !ok {
		return
	}
	if s.Routes.Mode(jurisdiction) == ModeGo {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "temp tag reissue has not moved to Go for this jurisdiction"})
		return
	}
	s.forward(w, r, nil)
}

// mirror captures what Rails did for a deal and publishes the deal to Go in shadow mode.
func (s *Server) mirror(r *http.Request, dealID, jurisdiction string, railsPacket []byte) {
	ctx := r.Context()
	subs, err := s.railsSubmissions(ctx, dealID)
	if err != nil {
		s.Log.Error("reading rails submissions failed", "deal_id", dealID, "err", err)
		return
	}
	var packet any
	if err := json.Unmarshal(railsPacket, &packet); err != nil {
		return
	}
	packetJSON, _ := json.Marshal(s.Tokens.Redact(packet))
	subsJSON, _ := json.Marshal(s.Tokens.Redact(subs))
	if _, err := s.DB.Exec(ctx, `
INSERT INTO shadow_rails (deal_id, jurisdiction, packet, submissions) VALUES ($1, $2, $3, $4)
ON CONFLICT (deal_id) DO NOTHING`, dealID, strings.ToUpper(jurisdiction), packetJSON, subsJSON); err != nil {
		s.Log.Error("storing rails shadow capture failed", "deal_id", dealID, "err", err)
		return
	}
	if !s.goKnowsDeal(ctx, dealID) {
		return
	}
	if err := s.publish(ctx, events.DealDelivered{DealID: dealID, Jurisdiction: jurisdiction, Shadow: true, FakeNow: r.Header.Get(clock.Header)}); err != nil {
		s.Log.Error("shadow publish failed", "deal_id", dealID, "err", err)
	}
}

// railsSubmissions reads what the external services received from Rails for a deal.
func (s *Server) railsSubmissions(ctx context.Context, dealID string) ([]any, error) {
	out := []any{}
	for _, service := range []string{"dmv", "elt", "ppsa"} {
		u := s.Mocks[service] + "/ledger?client=rails&deal_id=" + url.QueryEscape(dealID)
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		resp, err := s.client.Do(req)
		if err != nil {
			return nil, err
		}
		var entries []struct {
			Path           string          `json:"path"`
			IdempotencyKey string          `json:"idempotency_key"`
			Kind           string          `json:"kind"`
			Body           json.RawMessage `json:"body"`
		}
		err = json.NewDecoder(resp.Body).Decode(&entries)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if !isRegistrationKind(e.Kind) {
				continue
			}
			var body any
			_ = json.Unmarshal(e.Body, &body)
			out = append(out, map[string]any{"service": service, "path": e.Path, "idempotency_key": e.IdempotencyKey, "body": body})
		}
	}
	return out, nil
}

func isRegistrationKind(k string) bool {
	for _, x := range SubmissionKinds {
		if x == k {
			return true
		}
	}
	return false
}

func (s *Server) publish(ctx context.Context, ev events.DealDelivered) error {
	value, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	return s.Kafka.ProduceSync(ctx, &kgo.Record{Topic: events.TopicDealDelivered, Key: []byte(ev.DealID), Value: value}).FirstErr()
}

func (s *Server) storedPacket(ctx context.Context, dealID string) ([]byte, error) {
	var raw []byte
	err := s.DB.QueryRow(ctx, `SELECT packet FROM packets WHERE deal_id = $1`, dealID).Scan(&raw)
	return raw, err
}

func (s *Server) goKnowsDeal(ctx context.Context, dealID string) bool {
	var one int
	err := s.DB.QueryRow(ctx, `SELECT 1 FROM deals WHERE deal_id = $1`, dealID).Scan(&one)
	return err == nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeRaw(w http.ResponseWriter, status int, raw []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}
