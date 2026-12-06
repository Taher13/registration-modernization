// regctl is the harness's handle on the Go core.
//
//	regctl ported J              exit 0 if J's rules are in Go, 3 if not
//	regctl compute               corpus JSONL on stdin -> packets and submissions JSONL on stdout
//	regctl load-deals FILE...    store corpus deals for the Go path
//	regctl publish -times N FILE publish deal.delivered for every deal, N times over
//	regctl stats                 packet and outbox counts as JSON
//	regctl dump-topics           every record on every topic as JSONL
//	regctl reset                 empty the Go tables, topics and consumer offsets
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/Taher13/registration-modernization/go-services/internal/clock"
	"github.com/Taher13/registration-modernization/go-services/internal/events"
	"github.com/Taher13/registration-modernization/go-services/internal/rules"
	"github.com/Taher13/registration-modernization/go-services/internal/rules/registry"
	"github.com/Taher13/registration-modernization/go-services/internal/store"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: regctl ported|compute|load-deals|publish|stats|dump-topics|reset")
		os.Exit(2)
	}
	ctx := context.Background()
	var err error
	switch os.Args[1] {
	case "ported":
		if len(os.Args) < 3 {
			err = errors.New("usage: regctl ported J")
			break
		}
		_, err = registry.For(strings.ToUpper(os.Args[2]))
	case "compute":
		err = compute(os.Stdin, os.Stdout)
	case "load-deals":
		err = loadDeals(ctx, os.Args[2:])
	case "publish":
		fs := flag.NewFlagSet("publish", flag.ExitOnError)
		times := fs.Int("times", 1, "how many times to publish every deal")
		_ = fs.Parse(os.Args[2:])
		err = publish(ctx, fs.Args(), *times)
	case "stats":
		err = stats(ctx)
	case "dump-topics":
		err = dumpTopics(ctx)
	case "reset":
		err = reset(ctx)
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if errors.Is(err, registry.ErrNotPorted) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(3)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "regctl:", err)
		os.Exit(1)
	}
}

type corpusLine struct {
	rules.DealInput
	FakeNow string `json:"fake_now"`
}

func compute(in io.Reader, out io.Writer) error {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	w := bufio.NewWriter(out)
	defer w.Flush()
	enc := json.NewEncoder(w)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		var c corpusLine
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			return fmt.Errorf("corpus line: %w", err)
		}
		deal, err := c.Normalize()
		if err != nil {
			return err
		}
		policy, err := registry.For(deal.Jurisdiction)
		if err != nil {
			return err
		}
		clk, err := clock.FromFakeNow(c.FakeNow, "demo")
		if err != nil {
			return err
		}
		packet, subs := rules.Prepare(policy, deal, clk.Now())
		sent := make([]map[string]any, 0, len(subs))
		for _, s := range subs {
			sent = append(sent, map[string]any{"service": s.Service, "path": s.Path, "idempotency_key": s.IdempotencyKey(deal.DealID), "body": s.Payload})
		}
		if err := enc.Encode(map[string]any{"deal_id": deal.DealID, "packet": packet, "submissions": sent}); err != nil {
			return err
		}
	}
	return sc.Err()
}

func readCorpus(files []string) ([]corpusLine, [][]byte, error) {
	var lines []corpusLine
	var raws [][]byte
	for _, f := range files {
		fh, err := os.Open(f)
		if err != nil {
			return nil, nil, err
		}
		sc := bufio.NewScanner(fh)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
				continue
			}
			var c corpusLine
			if err := json.Unmarshal([]byte(line), &c); err != nil {
				fh.Close()
				return nil, nil, err
			}
			lines = append(lines, c)
			raws = append(raws, []byte(line))
		}
		fh.Close()
	}
	return lines, raws, nil
}

func dbURL() string {
	return env("DATABASE_URL", "postgres://registrar:registrar@localhost:55432/registration_go?sslmode=disable")
}

func brokers() []string { return events.Brokers(env("KAFKA_BROKERS", "localhost:19092")) }

func loadDeals(ctx context.Context, files []string) error {
	lines, raws, err := readCorpus(files)
	if err != nil {
		return err
	}
	db, err := store.Connect(ctx, dbURL())
	if err != nil {
		return err
	}
	defer db.Close()
	batch := &pgx.Batch{}
	for i, c := range lines {
		batch.Queue(`INSERT INTO deals (deal_id, jurisdiction, body) VALUES ($1, $2, $3)
ON CONFLICT (deal_id) DO UPDATE SET body = EXCLUDED.body`, c.DealID, strings.ToUpper(c.Jurisdiction), raws[i])
	}
	if err := db.SendBatch(ctx, batch).Close(); err != nil {
		return err
	}
	fmt.Printf("loaded %d deals\n", len(lines))
	return nil
}

func publish(ctx context.Context, files []string, times int) error {
	lines, _, err := readCorpus(files)
	if err != nil {
		return err
	}
	cl, err := kgo.NewClient(kgo.SeedBrokers(brokers()...), kgo.RequiredAcks(kgo.AllISRAcks()))
	if err != nil {
		return err
	}
	defer cl.Close()
	n := 0
	for round := 0; round < times; round++ {
		for _, c := range lines {
			v, _ := json.Marshal(events.DealDelivered{DealID: c.DealID, Jurisdiction: strings.ToUpper(c.Jurisdiction), FakeNow: c.FakeNow})
			cl.Produce(ctx, &kgo.Record{Topic: events.TopicDealDelivered, Key: []byte(c.DealID), Value: v}, func(_ *kgo.Record, perr error) {
				if perr != nil {
					err = perr
				}
			})
			n++
		}
	}
	if ferr := cl.Flush(ctx); ferr != nil {
		return ferr
	}
	if err != nil {
		return err
	}
	fmt.Printf("published %d events\n", n)
	return nil
}

func stats(ctx context.Context) error {
	db, err := store.Connect(ctx, dbURL())
	if err != nil {
		return err
	}
	defer db.Close()
	out := map[string]int64{}
	var packets int64
	if err := db.QueryRow(ctx, `SELECT count(*) FROM packets`).Scan(&packets); err != nil {
		return err
	}
	out["packets"] = packets
	rows, err := db.Query(ctx, `SELECT entry_type || ':' || status, count(*) FROM outbox GROUP BY 1`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var k string
		var v int64
		if err := rows.Scan(&k, &v); err != nil {
			return err
		}
		out[k] = v
	}
	rows.Close()
	return json.NewEncoder(os.Stdout).Encode(out)
}

func dumpTopics(ctx context.Context) error {
	cl, err := kgo.NewClient(kgo.SeedBrokers(brokers()...))
	if err != nil {
		return err
	}
	defer cl.Close()
	adm := kadm.NewClient(cl)
	ends, err := adm.ListEndOffsets(ctx, events.All...)
	if err != nil {
		return err
	}
	remaining := map[string]map[int32]int64{}
	ends.Each(func(o kadm.ListedOffset) {
		if o.Err == nil && o.Offset > 0 {
			if remaining[o.Topic] == nil {
				remaining[o.Topic] = map[int32]int64{}
			}
			remaining[o.Topic][o.Partition] = o.Offset
		}
	})
	if len(remaining) == 0 {
		return nil
	}
	consumer, err := kgo.NewClient(kgo.SeedBrokers(brokers()...), kgo.ConsumeTopics(events.All...),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()))
	if err != nil {
		return err
	}
	defer consumer.Close()
	enc := json.NewEncoder(os.Stdout)
	deadline, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	for len(remaining) > 0 {
		fetches := consumer.PollFetches(deadline)
		if deadline.Err() != nil {
			return fmt.Errorf("dump-topics: timed out with %v left", remaining)
		}
		fetches.EachRecord(func(r *kgo.Record) {
			_ = enc.Encode(map[string]any{"topic": r.Topic, "partition": r.Partition, "offset": r.Offset, "key": string(r.Key), "value": json.RawMessage(r.Value)})
			if end, ok := remaining[r.Topic][r.Partition]; ok && r.Offset+1 >= end {
				delete(remaining[r.Topic], r.Partition)
				if len(remaining[r.Topic]) == 0 {
					delete(remaining, r.Topic)
				}
			}
		})
	}
	return nil
}

func reset(ctx context.Context) error {
	db, err := store.Connect(ctx, dbURL())
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := db.Exec(ctx, "TRUNCATE "+strings.Join(store.Tables, ", ")+" RESTART IDENTITY"); err != nil {
		return err
	}
	cl, err := kgo.NewClient(kgo.SeedBrokers(brokers()...))
	if err != nil {
		return err
	}
	defer cl.Close()
	adm := kadm.NewClient(cl)
	_, _ = adm.DeleteGroups(ctx, "registration-svc")
	if _, err := adm.DeleteTopics(ctx, events.All...); err != nil {
		return err
	}
	for i := 0; i < 30; i++ {
		topics, err := adm.ListTopics(ctx, events.All...)
		if err == nil && len(topics.Names()) == 0 {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	return events.EnsureTopics(ctx, brokers())
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
