// Package delivery handles events only after the ledger commits.
package delivery

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	amqp "github.com/rabbitmq/amqp091-go"

	"sakulab/internal/app"
	"sakulab/internal/ports"
)

const queue = "sakulab.wallet.posted"

var pendingAge = promauto.NewGauge(
	prometheus.GaugeOpts{
		Name: "wallet_outbox_oldest_seconds",
		Help: "Age of oldest outstanding notification",
	},
)

var quarantined = promauto.NewGauge(
	prometheus.GaugeOpts{
		Name: "wallet_outbox_quarantined",
		Help: "Unsent events after five unsuccessful attempts",
	},
)

type Event struct {
	ID       string
	Attempts int
}
type Worker struct {
	S   *app.Service
	Hub *Hub
}

// Duplicate deliveries do not create duplicate notifications. Hints only trigger a fresh
// read.
func (w Worker) Consume(ctx context.Context, event string) error {
	var users []string
	err := w.S.DB.SelectContext(
		ctx,
		&users,
		`SELECT a.user_id FROM outbox o JOIN entries e ON
e.transaction_id=o.transaction_id JOIN accounts a ON a.id=e.account_id
WHERE o.id=? AND a.user_id IS NOT NULL`,
		event,
	)
	if err != nil {
		return err
	}
	if len(users) == 0 {
		return errors.New("unknown event")
	}
	err = w.S.DB.Write(ctx, func(t ports.Tx) error {
		for _, u := range users {
			if err := t.Exec(`INSERT INTO notifications(id, event_id, user_id) VALUES(?, ?, ?) ON
DUPLICATE KEY UPDATE id=id`, uuid.NewString(), event, u); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		for _, u := range users {
			w.Hub.notify(u)
		}
	}
	return err
}

func (w Worker) drain(ctx context.Context, send func(string) error) error {
	for j := 0; j < 20; j++ {
		var e Event
		err := w.S.DB.GetContext(
			ctx,
			&e,
			`SELECT id, attempts FROM outbox WHERE published_at IS NULL AND
attempts<5 AND next_attempt_at<=UTC_TIMESTAMP(6) ORDER BY
next_attempt_at, id LIMIT 1`,
		)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err = send(e.ID); err != nil {
			_, _ = w.S.DB.ExecContext(ctx, `UPDATE outbox SET attempts=attempts+1,
next_attempt_at=UTC_TIMESTAMP(6)+INTERVAL ? SECOND WHERE id=? AND
published_at IS NULL`, 1<<e.Attempts, e.ID)
			if e.Attempts == 4 {
				slog.Error("notification quarantined", "event_id", e.ID)
			}
			return err
		}
		if _, err = w.S.DB.ExecContext(ctx, "UPDATE outbox SET published_at=UTC_TIMESTAMP(6) WHERE id=?", e.ID); err != nil {
			return err
		}
	}
	return nil
}

func (w Worker) Run(ctx context.Context) {
	go w.Monitor(ctx)
	for ctx.Err() == nil {
		err := w.session(ctx)
		if ctx.Err() == nil {
			slog.Warn("retrying outbox delivery", "reason_type", errorType(err))
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func errorType(e error) string {
	if errors.Is(e, context.DeadlineExceeded) {
		return "timeout"
	}
	return "storage_or_broker"
}

func (w Worker) Monitor(ctx context.Context) {
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		var row struct{ Age, Failed float64 }
		if w.S.DB.GetContext(
			ctx,
			&row,
			`SELECT COALESCE(TIMESTAMPDIFF(SECOND, MIN(t.posted_at),
UTC_TIMESTAMP()), 0) age, COALESCE(SUM(o.attempts>=5), 0) failed FROM
outbox o JOIN transactions t ON o.transaction_id=t.id WHERE
published_at IS NULL`,
		) == nil {
			pendingAge.Set(row.Age)
			quarantined.Set(row.Failed)
		}
		if n, e := w.S.Reconcile(ctx); e == nil && n > 0 {
			slog.Error("ledger mismatch", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (w Worker) session(ctx context.Context) error {
	var deliveries <-chan amqp.Delivery
	send := func(i string) error { return w.Consume(ctx, i) }
	if w.S.C.Broker != "" {
		conn, e := amqp.Dial(w.S.C.Broker)
		if e != nil {
			return e
		}
		defer conn.Close()
		ch, e := conn.Channel()
		if e != nil {
			return e
		}
		defer ch.Close()
		if _, e = ch.QueueDeclare(queue, true, false, false, false, nil); e != nil {
			return e
		}
		if e = ch.Confirm(false); e != nil {
			return e
		}
		returned := ch.NotifyReturn(make(chan amqp.Return, 1))
		if e = ch.Qos(20, 0, false); e != nil {
			return e
		}
		deliveries, e = ch.Consume(queue, "", false, false, false, false, nil)
		if e != nil {
			return e
		}
		send = func(i string) error {
			timeout, cancel := context.WithTimeout(ctx, 4*time.Second)
			defer cancel()
			confirm, err := ch.PublishWithDeferredConfirmWithContext(
				timeout,
				"",
				queue,
				true,
				false,
				amqp.Publishing{DeliveryMode: amqp.Persistent, MessageId: i, Body: []byte(i)},
			)
			if err != nil {
				return err
			}
			if confirm == nil {
				return errors.New("confirm unavailable")
			}
			ok, err := confirm.WaitContext(timeout)
			if err != nil {
				return err
			}
			if !ok {
				return errors.New("nack")
			}
			select {
			case <-returned:
				return errors.New("unrouted")
			default:
				return nil
			}
		}
	}
	tick := time.NewTicker(450 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case x, ok := <-deliveries:
			if !ok {
				return errors.New("channel closed")
			}
			if uuid.Validate(string(x.Body)) != nil {
				_ = x.Reject(false)
				continue
			}
			if err := w.Consume(ctx, string(x.Body)); err != nil {
				_ = x.Nack(false, true)
				return err
			}
			if err := x.Ack(false); err != nil {
				return err
			}
		case <-tick.C:
			if e := w.drain(ctx, send); e != nil {
				return e
			}
		}
	}
}
