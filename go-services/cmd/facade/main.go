// facade is the strangler router: it reads deploy/facade/routes.yaml and sends each
// jurisdiction's traffic to Rails, to Rails with a Go shadow, or to Go.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/Taher13/registration-modernization/go-services/internal/events"
	"github.com/Taher13/registration-modernization/go-services/internal/facade"
	"github.com/Taher13/registration-modernization/go-services/internal/pii"
	"github.com/Taher13/registration-modernization/go-services/internal/store"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "facade")
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, log); err != nil {
		log.Error("exiting", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, log *slog.Logger) error {
	rails, err := url.Parse(env("RAILS_URL", "http://localhost:3000"))
	if err != nil {
		return err
	}
	routes, err := facade.LoadRoutes(env("ROUTES_FILE", "deploy/facade/routes.yaml"))
	if err != nil {
		return err
	}
	db, err := store.Connect(ctx, env("DATABASE_URL", "postgres://registrar:registrar@localhost:55432/registration_go?sslmode=disable"))
	if err != nil {
		return err
	}
	defer db.Close()
	brokers := events.Brokers(env("KAFKA_BROKERS", "localhost:19092"))
	if err := events.EnsureTopics(ctx, brokers); err != nil {
		return err
	}
	kafka, err := kgo.NewClient(kgo.SeedBrokers(brokers...), kgo.RequiredAcks(kgo.AllISRAcks()))
	if err != nil {
		return err
	}
	defer kafka.Close()

	srv := &facade.Server{
		Rails:  rails,
		DB:     db,
		Kafka:  kafka,
		Routes: routes,
		Tokens: pii.New(env("PII_TOKEN_KEY", "")),
		Log:    log,
		Mocks: map[string]string{
			"dmv":  env("MOCK_DMV_URL", "http://localhost:4001"),
			"elt":  env("MOCK_ELT_URL", "http://localhost:4002"),
			"ppsa": env("MOCK_PPSA_URL", "http://localhost:4003"),
		},
	}
	go srv.RunComparator(ctx)

	httpSrv := &http.Server{Addr: ":" + env("PORT", "8080"), Handler: srv.Handler(), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdown)
	}()
	log.Info("listening", "addr", httpSrv.Addr, "routes", routes.All())
	if err := httpSrv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
