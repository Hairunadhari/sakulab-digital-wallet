package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.opentelemetry.io/otel/sdk/trace"

	"sakulab/internal/app"
	"sakulab/internal/config"
	"sakulab/internal/delivery"
	"sakulab/internal/store"
	"sakulab/internal/transport"
	"sakulab/migrations"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("command failed", "error", err.Error())
		os.Exit(1)
	}
}

func run() error {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	if cmd == "init" {
		return config.Init()
	}
	c, err := config.Load()
	if err != nil {
		return err
	}
	if cmd == "migrate" {
		return migrations.Run(c.MigrationDSN, false)
	}
	if cmd == "rollback-test" {
		if !c.Local || os.Getenv("DB_NAME") != "sakulab_test" {
			return errors.New("rollback only allowed for sakulab_test")
		}
		return migrations.Run(c.MigrationDSN, true)
	}
	db, err := store.Open(c.DSN)
	if err != nil {
		return err
	}
	defer db.Close()
	s := &app.Service{DB: db, C: c}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	switch cmd {
	case "operator":
		_, err := s.Register(
			ctx,
			app.Registration{
				Email:    "operator@sakulab.test",
				Handle:   "operator",
				Password: os.Getenv("OPERATOR_PASSWORD"),
			},
			true,
		)
		return err
	case "reconcile":
		n, e := s.Reconcile(ctx)
		if e != nil {
			return e
		}
		fmt.Printf("mismatches=%d\n", n)
		if n != 0 {
			return errors.New("ledger mismatch")
		}
		return nil
	case "serve":
	default:
		return errors.New("use init, migrate, operator, reconcile, serve or rollback-test")
	}
	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != "" {
		exporter, err := otlptracehttp.New(ctx)
		if err != nil {
			return err
		}
		tp := trace.NewTracerProvider(
			trace.WithBatcher(exporter),
			trace.WithResource(
				resource.NewSchemaless(attribute.String("service.name", "sakulab-api")),
			),
		)
		otel.SetTracerProvider(tp)
		defer tp.Shutdown(context.Background())
	}
	hub := &delivery.Hub{}
	h := transport.API{S: s, Hub: hub}
	cleanup := startEvents(ctx, &h)
	defer cleanup()
	handler := h.Handler()
	mount(handler)
	srv := http.Server{
		Addr:              c.Listen,
		Handler:           handler,
		ReadHeaderTimeout: 4 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	slog.Info(
		"listening",
		"address",
		c.Listen,
		"simulation",
		c.Local,
		"broker",
		c.Broker != "",
	)
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	}
}
