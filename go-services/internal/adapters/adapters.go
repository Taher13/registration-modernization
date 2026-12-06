// Package adapters calls the external registration services. dmv, elt and ppsa build a
// Client for their service; ShadowRecorder stands in for all of them in shadow mode.
package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// UserAgent identifies the Go core to the external services.
const UserAgent = "registration-svc/1.0"

// Request is one outbound submission.
type Request struct {
	DealID         string
	Jurisdiction   string
	Path           string
	IdempotencyKey string
	Payload        json.RawMessage
}

// Response is what the service answered.
type Response struct {
	Status int
	Body   map[string]any
}

// OK reports a 2xx status.
func (r Response) OK() bool { return r.Status >= 200 && r.Status < 300 }

// Sender is an external service.
type Sender interface {
	Service() string
	Send(ctx context.Context, req Request) (Response, error)
	// Lookup asks whether a request with this idempotency key already arrived. It is used
	// after a crash or a lost response, because the services do not deduplicate.
	Lookup(ctx context.Context, key string) (found bool, body map[string]any, err error)
}

// Client is an HTTP Sender.
type Client struct {
	service string
	base    string
	http    *http.Client
}

// NewClient returns a client for one service.
func NewClient(service, baseURL string) *Client {
	return &Client{service: service, base: strings.TrimRight(baseURL, "/"), http: &http.Client{Timeout: 10 * time.Second}}
}

func (c *Client) Service() string { return c.service }

func (c *Client) Send(ctx context.Context, r Request) (Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+r.Path, bytes.NewReader(r.Payload))
	if err != nil {
		return Response{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Idempotency-Key", r.IdempotencyKey)
	return c.do(req)
}

func (c *Client) Lookup(ctx context.Context, key string) (bool, map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/submissions/status?idempotency_key="+url.QueryEscape(key), nil)
	if err != nil {
		return false, nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	resp, err := c.do(req)
	if err != nil {
		return false, nil, err
	}
	switch resp.Status {
	case http.StatusOK:
		return true, resp.Body, nil
	case http.StatusNotFound:
		return false, nil, nil
	default:
		return false, nil, fmt.Errorf("%s lookup: status %d", c.service, resp.Status)
	}
}

func (c *Client) do(req *http.Request) (Response, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		return Response{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	body := map[string]any{}
	_ = json.Unmarshal(raw, &body)
	return Response{Status: resp.StatusCode, Body: body}, nil
}

// ShadowRecorder records would-send submissions instead of calling a service.
type ShadowRecorder struct{ Tx pgx.Tx }

// Record stores a would-send submission whose payload is already tokenized.
func (s ShadowRecorder) Record(ctx context.Context, service string, r Request) error {
	_, err := s.Tx.Exec(ctx, `
INSERT INTO shadow_submissions (deal_id, jurisdiction, service, path, idempotency_key, payload)
VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (idempotency_key) DO NOTHING`,
		r.DealID, r.Jurisdiction, service, r.Path, r.IdempotencyKey, r.Payload)
	return err
}
