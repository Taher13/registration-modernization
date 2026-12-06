package facade

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"time"
)

// Difference is one field where Rails and Go disagree (values are tokenized).
type Difference struct {
	Path  string `json:"path"`
	Rails any    `json:"rails"`
	Go    any    `json:"go"`
}

// RunComparator compares every mirrored deal once both sides are stored.
func (s *Server) RunComparator(ctx context.Context) {
	for {
		if err := s.compareReady(ctx); err != nil && ctx.Err() == nil {
			s.Log.Error("comparator pass failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func (s *Server) compareReady(ctx context.Context) error {
	rows, err := s.DB.Query(ctx, `
SELECT r.deal_id, r.jurisdiction, r.packet, r.submissions, g.packet,
       coalesce((SELECT json_agg(json_build_object('service', ss.service, 'path', ss.path,
                 'idempotency_key', ss.idempotency_key, 'body', ss.payload) ORDER BY ss.id)
                 FROM shadow_submissions ss WHERE ss.deal_id = r.deal_id), '[]')
FROM shadow_rails r
JOIN shadow_packets g USING (deal_id)
LEFT JOIN shadow_comparisons c USING (deal_id)
WHERE c.deal_id IS NULL
LIMIT 500`)
	if err != nil {
		return err
	}
	type pair struct {
		dealID, jurisdiction             string
		railsPacket, railsSubs, goPacket []byte
		goSubs                           []byte
	}
	var pairs []pair
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.dealID, &p.jurisdiction, &p.railsPacket, &p.railsSubs, &p.goPacket, &p.goSubs); err != nil {
			rows.Close()
			return err
		}
		pairs = append(pairs, p)
	}
	rows.Close()
	for _, p := range pairs {
		diffs := Compare(p.railsPacket, p.goPacket, p.railsSubs, p.goSubs)
		raw, _ := json.Marshal(diffs)
		if _, err := s.DB.Exec(ctx, `
INSERT INTO shadow_comparisons (deal_id, jurisdiction, matched, differences) VALUES ($1, $2, $3, $4)
ON CONFLICT (deal_id) DO NOTHING`, p.dealID, p.jurisdiction, len(diffs) == 0, raw); err != nil {
			return err
		}
		if len(diffs) > 0 {
			s.Log.Warn("shadow mismatch", "deal_id", p.dealID, "jurisdiction", p.jurisdiction, "differences", len(diffs))
		}
	}
	return nil
}

// Compare diffs both sides' packets and submissions (submissions keyed by idempotency key).
func Compare(railsPacket, goPacket, railsSubs, goSubs []byte) []Difference {
	diffs := []Difference{}
	var rp, gp any
	_ = json.Unmarshal(railsPacket, &rp)
	_ = json.Unmarshal(goPacket, &gp)
	diffs = diff("packet", rp, gp, diffs)
	diffs = diff("submissions", keyed(railsSubs), keyed(goSubs), diffs)
	return diffs
}

func keyed(raw []byte) map[string]any {
	var list []map[string]any
	_ = json.Unmarshal(raw, &list)
	out := map[string]any{}
	for _, item := range list {
		key := fmt.Sprintf("%v", item["idempotency_key"])
		if prev, dup := out[key]; dup {
			out[key+"#dup"] = prev
		}
		out[key] = item
	}
	return out
}

func diff(path string, a, b any, acc []Difference) []Difference {
	am, aok := a.(map[string]any)
	bm, bok := b.(map[string]any)
	if aok && bok {
		keys := map[string]bool{}
		for k := range am {
			keys[k] = true
		}
		for k := range bm {
			keys[k] = true
		}
		sorted := make([]string, 0, len(keys))
		for k := range keys {
			sorted = append(sorted, k)
		}
		sort.Strings(sorted)
		for _, k := range sorted {
			acc = diff(path+"."+k, am[k], bm[k], acc)
		}
		return acc
	}
	if !reflect.DeepEqual(a, b) {
		acc = append(acc, Difference{Path: path, Rails: a, Go: b})
	}
	return acc
}
