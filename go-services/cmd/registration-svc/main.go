// registration-svc is the event-driven core: it consumes deal.delivered, prepares packets
// through the transactional outbox and relays submissions to the external services.
package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/Taher13/registration-modernization/go-services/internal/adapters"
	"github.com/Taher13/registration-modernization/go-services/internal/adapters/dmv"
	"github.com/Taher13/registration-modernization/go-services/internal/adapters/elt"
	"github.com/Taher13/registration-modernization/go-services/internal/adapters/ppsa"
	"github.com/Taher13/registration-modernization/go-services/internal/events"
	"github.com/Taher13/registration-modernization/go-services/internal/outbox"
	"github.com/Taher13/registration-modernization/go-services/internal/pii"
	"github.com/Taher13/registration-modernization/go-services/internal/registration"
	"github.com/Taher13/registration-modernization/go-services/internal/store"
)

const consumerGroup = "registration-svc"

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "registration-svc")
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, log); err != nil {
		log.Error("exiting", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, log *slog.Logger) error {
	db, err := store.Connect(ctx, env("DATABASE_URL", "postgres://registrar:registrar@localhost:55432/registration_go?sslmode=disable"))
	if err != nil {
		return err
	}
	defer db.Close()
	brokers := events.Brokers(env("KAFKA_BROKERS", "localhost:19092"))
	if err := events.EnsureTopics(ctx, brokers); err != nil {
		return err
	}

	producer, err := kgo.NewClient(kgo.SeedBrokers(brokers...), kgo.RequiredAcks(kgo.AllISRAcks()))
	if err != nil {
		return err
	}
	defer producer.Close()

	relay := &outbox.Relay{
		DB:    db,
		Kafka: producer,
		Log:   log,
		Senders: map[string]adapters.Sender{
			dmv.Service:  dmv.New(env("MOCK_DMV_URL", "http://localhost:4001")),
			elt.Service:  elt.New(env("MOCK_ELT_URL", "http://localhost:4002")),
			ppsa.Service: ppsa.New(env("MOCK_PPSA_URL", "http://localhost:4003")),
		},
	}
	go func() {
		if err := relay.Run(ctx); err != nil {
			log.Error("relay stopped", "err", err)
			os.Exit(1)
		}
	}()

	svc := &registration.Service{DB: db, Tokens: pii.New(env("PII_TOKEN_KEY", "")), AppEnv: env("APP_ENV", "production"), Log: log}

	consumer, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumerGroup(consumerGroup),
		kgo.ConsumeTopics(events.TopicDealDelivered),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.DisableAutoCommit(),
		kgo.SessionTimeout(6*time.Second),
		kgo.HeartbeatInterval(time.Second),
		kgo.FetchMaxWait(250*time.Millisecond),
	)
	if err != nil {
		return err
	}
	defer consumer.Close()
	log.Info("consuming", "topic", events.TopicDealDelivered)

	for {
		fetches := consumer.PollRecords(ctx, 100)
		if ctx.Err() != nil {
			return nil
		}
		fetches.EachError(func(topic string, partition int32, err error) {
			log.Error("fetch error", "topic", topic, "partition", partition, "err", err)
		})
		records := fetches.Records()
		for _, rec := range records {
			handle(ctx, log, svc, producer, rec)
		}
		if len(records) > 0 {
			if err := consumer.CommitRecords(ctx, records...); err != nil && ctx.Err() == nil {
				log.Error("commit failed", "err", err)
			}
		}
	}
}

// handle processes one record at least once. Transient failures are retried; permanent ones,
// or transient ones that keep failing, go to the DLQ so the partition keeps moving.
func handle(ctx context.Context, log *slog.Logger, svc *registration.Service, producer *kgo.Client, rec *kgo.Record) {
	var ev events.DealDelivered
	if err := json.Unmarshal(rec.Value, &ev); err != nil || ev.DealID == "" {
		deadLetter(ctx, log, producer, rec, string(rec.Key), "event does not parse")
		return
	}
	var err error
	for attempt := 1; attempt <= 5; attempt++ {
		if err = svc.Handle(ctx, ev); err == nil || registration.IsPermanent(err) || ctx.Err() != nil {
			break
		}
		log.Warn("retrying event", "deal_id", ev.DealID, "attempt", attempt, "err", err)
		time.Sleep(time.Duration(attempt) * 200 * time.Millisecond)
	}
	if err != nil && ctx.Err() == nil {
		deadLetter(ctx, log, producer, rec, ev.DealID, err.Error())
	}
}

func deadLetter(ctx context.Context, log *slog.Logger, producer *kgo.Client, rec *kgo.Record, dealID, reason string) {
	log.Error("event dead-lettered", "deal_id", dealID, "offset", rec.Offset, "reason", reason)
	value, _ := json.Marshal(events.DeadLetter{DealID: dealID, Source: "consumer", Reason: reason, SourceTopic: rec.Topic, Offset: rec.Offset})
	if err := producer.ProduceSync(ctx, &kgo.Record{Topic: events.TopicDLQ, Key: []byte(dealID), Value: value}).FirstErr(); err != nil {
		log.Error("dlq publish failed", "deal_id", dealID, "err", err)
	}
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
