package facade

import (
	"context"
	"encoding/json"
	"html/template"
	"net/http"
	"sort"
)

// JurisdictionStats are the /shadow counters for one jurisdiction.
type JurisdictionStats struct {
	Jurisdiction      string `json:"jurisdiction"`
	Mode              string `json:"mode"`
	Mirrored          int64  `json:"mirrored"`
	GoShadowPackets   int64  `json:"go_shadow_packets"`
	Compared          int64  `json:"compared"`
	Matched           int64  `json:"matched"`
	Mismatched        int64  `json:"mismatched"`
	Pending           int64  `json:"pending"`
	GoRealSubmissions int64  `json:"go_real_submissions"`
}

func (s *Server) stats(ctx context.Context) ([]JurisdictionStats, error) {
	byJ := map[string]*JurisdictionStats{}
	get := func(j string) *JurisdictionStats {
		if _, ok := byJ[j]; !ok {
			byJ[j] = &JurisdictionStats{Jurisdiction: j, Mode: s.Routes.Mode(j)}
		}
		return byJ[j]
	}
	for j := range s.Routes.All() {
		get(j)
	}
	rows, err := s.DB.Query(ctx, `
SELECT j, sum(mirrored), sum(go_packets), sum(compared), sum(matched) FROM (
  SELECT jurisdiction AS j, count(*) AS mirrored, 0 AS go_packets, 0 AS compared, 0 AS matched FROM shadow_rails GROUP BY 1
  UNION ALL SELECT jurisdiction, 0, count(*), 0, 0 FROM shadow_packets GROUP BY 1
  UNION ALL SELECT jurisdiction, 0, 0, count(*), count(*) FILTER (WHERE matched) FROM shadow_comparisons GROUP BY 1
) t GROUP BY j`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var j string
		var mirrored, goPackets, compared, matched int64
		if err := rows.Scan(&j, &mirrored, &goPackets, &compared, &matched); err != nil {
			rows.Close()
			return nil, err
		}
		st := get(j)
		st.Mirrored, st.GoShadowPackets, st.Compared, st.Matched = mirrored, goPackets, compared, matched
		st.Mismatched = compared - matched
		st.Pending = mirrored - compared
	}
	rows.Close()
	for service, base := range s.Mocks {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base+"/ledger/summary", nil)
		resp, err := s.client.Do(req)
		if err != nil {
			s.Log.Warn("ledger summary unavailable", "service", service)
			continue
		}
		var summary struct {
			Rows []struct {
				Client       string `json:"client"`
				Jurisdiction string `json:"jurisdiction"`
				Count        int64  `json:"count"`
			} `json:"rows"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&summary)
		resp.Body.Close()
		for _, r := range summary.Rows {
			if r.Client == "go" {
				get(r.Jurisdiction).GoRealSubmissions += r.Count
			}
		}
	}
	out := make([]JurisdictionStats, 0, len(byJ))
	for _, st := range byJ {
		out = append(out, *st)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Jurisdiction < out[j].Jurisdiction })
	return out, nil
}

func (s *Server) shadowStatsJSON(w http.ResponseWriter, r *http.Request) {
	st, err := s.stats(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"jurisdictions": st})
}

type mismatchRow struct {
	DealID       string
	Jurisdiction string
	Count        int
}

func (s *Server) shadowPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	st, err := s.stats(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	rows, err := s.DB.Query(ctx, `
SELECT deal_id, jurisdiction, jsonb_array_length(differences) FROM shadow_comparisons
WHERE NOT matched ORDER BY compared_at DESC LIMIT 50`)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var mismatches []mismatchRow
	for rows.Next() {
		var m mismatchRow
		if rows.Scan(&m.DealID, &m.Jurisdiction, &m.Count) == nil {
			mismatches = append(mismatches, m)
		}
	}
	rows.Close()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = shadowTmpl.Execute(w, map[string]any{"Stats": st, "Mismatches": mismatches})
}

func (s *Server) shadowDealPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	var jurisdiction string
	var matched bool
	var diffsRaw, railsPacket, railsSubs, goPacket, goSubs []byte
	err := s.DB.QueryRow(ctx, `
SELECT c.jurisdiction, c.matched, c.differences, r.packet, r.submissions, g.packet,
       coalesce((SELECT json_agg(json_build_object('service', ss.service, 'path', ss.path,
                 'idempotency_key', ss.idempotency_key, 'body', ss.payload) ORDER BY ss.id)
                 FROM shadow_submissions ss WHERE ss.deal_id = c.deal_id), '[]')
FROM shadow_comparisons c JOIN shadow_rails r USING (deal_id) JOIN shadow_packets g USING (deal_id)
WHERE c.deal_id = $1`, id).Scan(&jurisdiction, &matched, &diffsRaw, &railsPacket, &railsSubs, &goPacket, &goSubs)
	if err != nil {
		http.Error(w, "no comparison for this deal", http.StatusNotFound)
		return
	}
	var diffs []Difference
	_ = json.Unmarshal(diffsRaw, &diffs)
	type cell struct{ Path, Rails, Go string }
	cells := make([]cell, 0, len(diffs))
	for _, d := range diffs {
		cells = append(cells, cell{Path: d.Path, Rails: pretty(d.Rails), Go: pretty(d.Go)})
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = dealTmpl.Execute(w, map[string]any{
		"DealID": id, "Jurisdiction": jurisdiction, "Matched": matched, "Diffs": cells,
		"RailsPacket": prettyRaw(railsPacket), "GoPacket": prettyRaw(goPacket),
		"RailsSubs": prettyRaw(railsSubs), "GoSubs": prettyRaw(goSubs),
	})
}

func pretty(v any) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}

func prettyRaw(raw []byte) string {
	var v any
	_ = json.Unmarshal(raw, &v)
	return pretty(v)
}

const pageStyle = `
<style>
  body { font-family: system-ui, sans-serif; font-size: 20px; margin: 24px; color: #111; max-width: 1000px; }
  h1 { font-size: 30px; margin: 0 0 8px; }
  p.note { color: #444; margin: 0 0 16px; }
  table { border-collapse: collapse; width: 100%; margin-bottom: 24px; }
  th, td { border: 1px solid #999; padding: 8px 10px; text-align: right; }
  th:first-child, td:first-child, th.l, td.l { text-align: left; }
  th { background: #eee; }
  .bad { background: #fdd; font-weight: bold; }
  .good { background: #dfd; }
  pre { font-size: 15px; white-space: pre-wrap; word-break: break-all; margin: 0; }
  td.code { text-align: left; vertical-align: top; width: 50%; }
  footer { margin-top: 32px; padding-top: 12px; border-top: 1px solid #999; font-size: 18px; }
  a { color: #0645ad; }
</style>`

const footer = `<footer>Demo environment. Synthetic data. Rule values are invented.</footer>`

var shadowTmpl = template.Must(template.New("shadow").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta http-equiv="refresh" content="2">
<meta name="viewport" content="width=device-width, initial-scale=1"><title>Shadow comparison</title>` + pageStyle + `</head>
<body>
<h1>Shadow comparison: Rails vs Go</h1>
<p class="note">In shadow mode Rails answers and sends; Go only records what it would send. Refreshes every 2 seconds.</p>
<table>
  <tr><th>Jurisdiction</th><th class="l">Mode</th><th>Deals mirrored</th><th>Compared</th><th>Matched</th><th>Mismatched</th><th>Pending</th><th>Go real submissions</th></tr>
  {{range .Stats}}
  <tr>
    <td>{{.Jurisdiction}}</td><td class="l">{{.Mode}}</td><td>{{.Mirrored}}</td><td>{{.Compared}}</td>
    <td>{{.Matched}}</td>
    <td class="{{if gt .Mismatched 0}}bad{{end}}">{{.Mismatched}}</td>
    <td>{{.Pending}}</td>
    <td class="{{if and (eq .Mode "shadow") (gt .GoRealSubmissions 0)}}bad{{else if eq .Mode "shadow"}}good{{end}}">{{.GoRealSubmissions}}</td>
  </tr>
  {{end}}
</table>
<p class="note">Go real submissions must be 0 for every jurisdiction in shadow mode (a jurisdiction in go mode sends for real).</p>
<h2>Mismatches</h2>
{{if .Mismatches}}
<table>
  <tr><th>Deal</th><th class="l">Jurisdiction</th><th>Fields that differ</th></tr>
  {{range .Mismatches}}<tr><td><a href="/shadow/deals/{{.DealID}}">{{.DealID}}</a></td><td class="l">{{.Jurisdiction}}</td><td>{{.Count}}</td></tr>{{end}}
</table>
{{else}}<p>None.</p>{{end}}
` + footer + `
</body></html>`))

var dealTmpl = template.Must(template.New("deal").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Shadow deal {{.DealID}}</title>` + pageStyle + `</head>
<body>
<p><a href="/shadow">&larr; Back to shadow comparison</a></p>
<h1>Deal {{.DealID}} ({{.Jurisdiction}}): {{if .Matched}}matched{{else}}mismatch{{end}}</h1>
<p class="note">Personal fields are shown as tokens.</p>
{{if .Diffs}}
<h2>Differences</h2>
<table>
  <tr><th class="l">Field</th><th class="l">Rails</th><th class="l">Go</th></tr>
  {{range .Diffs}}<tr><td class="l"><pre>{{.Path}}</pre></td><td class="code"><pre>{{.Rails}}</pre></td><td class="code"><pre>{{.Go}}</pre></td></tr>{{end}}
</table>
{{end}}
<h2>Packet</h2>
<table><tr><th class="l">Rails</th><th class="l">Go</th></tr>
<tr><td class="code"><pre>{{.RailsPacket}}</pre></td><td class="code"><pre>{{.GoPacket}}</pre></td></tr></table>
<h2>Submissions</h2>
<table><tr><th class="l">Rails (sent)</th><th class="l">Go (would send)</th></tr>
<tr><td class="code"><pre>{{.RailsSubs}}</pre></td><td class="code"><pre>{{.GoSubs}}</pre></td></tr></table>
` + footer + `
</body></html>`))
