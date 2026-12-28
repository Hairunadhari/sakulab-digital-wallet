package store

import (
  "context"
  "database/sql"
  "errors"
  "math/rand/v2"
  "time"

  "github.com/go-sql-driver/mysql"
  "github.com/jmoiron/sqlx"
  "go.opentelemetry.io/otel"

  "sakulab/internal/ports"
)

type DB struct{ *sqlx.DB }

func Open(dsn string) (DB, error) {
  db, e := sqlx.Open("mysql", dsn)
  if e != nil {
    return DB{}, e
  }
  db.SetMaxOpenConns(8)
  db.SetMaxIdleConns(3)
  db.SetConnMaxLifetime(5 * time.Minute)
  return DB{db}, nil
}

func number(err error, n uint16) bool {
  var me *mysql.MySQLError
  return errors.As(err, &me) && me.Number == n
}

type Tx struct {
  ctx context.Context
  tx  *sqlx.Tx
}

func (t Tx) Get(
  dest any,
  q string,
  a ...any,
) error {
  return t.tx.GetContext(t.ctx, dest, q, a...)
}

func (t Tx) Exec(
  q string,
  a ...any,
) error {
  _, e := t.tx.ExecContext(t.ctx, q, a...)
  return e
}

// Retry only transactions known to be rolled back. A commit error can be ambiguous.
func (db DB) Write(ctx context.Context, fn func(ports.Tx) error) error {
  ctx, span := otel.Tracer("wallet").Start(ctx, "mariadb.transaction")
  defer span.End()
  for attempt := 0; ; attempt++ {
    tx, e := db.BeginTxx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
    if e != nil {
      return e
    }
    defer tx.Rollback()
    e = fn(Tx{ctx, tx})
    if e == nil {
      return tx.Commit()
    }
    _ = tx.Rollback()
    if attempt >= 2 || (!number(e, 1213) && !number(e, 1205)) {
      return e
    }
    select {
    case <-ctx.Done():
      return ctx.Err()
    case <-time.After(time.Duration(rand.IntN(20)+5) * time.Millisecond):
    }
  }
}

func (db DB) IsDuplicate(err error) bool { return number(err, 1062) }
