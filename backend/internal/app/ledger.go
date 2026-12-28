package app

import (
  "context"
  "database/sql"
  "errors"
  "slices"
  "time"

  d "sakulab/internal/domain"
  "sakulab/internal/ports"
)

type key struct{ user, op, k, hash string }

func (s *Service) lookup(ctx context.Context, k key) (string, error) {
  var r struct{ ID, Hash string }
  e := s.DB.GetContext(
    ctx,
    &r,
    `SELECT resource_id id, payload_digest hash FROM request_keys WHERE
user_id=? AND operation=? AND request_key=?`,
    k.user,
    k.op,
    k.k,
  )
  if errors.Is(e, sql.ErrNoRows) {
    return "", nil
  }
  if e != nil {
    return "", e
  }
  if r.Hash != k.hash {
    return "", d.Fail(409, "KEY_CONFLICT", "Kunci sudah dipakai untuk permintaan lain.")
  }
  return r.ID, nil
}

// Unique key claim and financial updates are committed together. A duplicate reads its
// winner.
func (s *Service) once(
  ctx context.Context,
  k key,
  fn func(ports.Tx, string) error,
) (string, error) {
  rid := id()
  status := 201
  if k.op == "confirm" {
    status = 200
  }
  e := s.DB.Write(ctx, func(t ports.Tx) error {
    if err := t.Exec(`INSERT INTO request_keys(user_id, operation, request_key,
payload_digest, resource_id, response_status) VALUES(?, ?, ?, ?, ?, ?)`, k.user, k.op, k.k, k.hash, rid, status); err != nil {
      return err
    }
    return fn(t, rid)
  })
  if s.DB.IsDuplicate(e) {
    winner, err := s.lookup(ctx, k)
    if winner != "" || err != nil {
      return winner, err
    }
  }
  return rid, e
}

// All callers lock the source first, then both accounts in ascending primary key order.
func post(
  t ports.Tx,
  receipt, from, to string,
  amount int64,
  topup, intent any,
  deadline time.Time,
) error {
  ids := []string{from, to}
  slices.Sort(ids)
  a := map[string]d.Account{}
  for _, i := range ids {
    var row d.Account
    if e := t.Get(&row, `SELECT id, kind, status, currency, balance FROM accounts WHERE id=?
FOR UPDATE`, i); e != nil {
      return e
    }
    a[i] = row
  }
  var now time.Time
  if e := t.Get(&now, "SELECT UTC_TIMESTAMP(6)"); e != nil {
    return e
  }
  if !now.Before(deadline) {
    return expired
  }
  left, right, e := d.Balances(a[from], a[to], amount)
  if e != nil {
    return e
  }
  kind := "TRANSFER"
  if topup != nil {
    kind = "TOP_UP"
  }
  if e = t.Exec(`INSERT INTO transactions(id, top_up_id, intent_id, type, amount)
VALUES(?, ?, ?, ?, ?)`, receipt, topup, intent, kind, amount); e != nil {
    return e
  }
  for _, r := range []struct {
    account, side string
    balance       int64
  }{{from, "DEBIT", left}, {to, "CREDIT", right}} {
    if e = t.Exec(`INSERT INTO entries(id, transaction_id, account_id, side, amount)
VALUES(?, ?, ?, ?, ?)`, id(), receipt, r.account, r.side, amount); e != nil {
      return e
    }
    if e = t.Exec("UPDATE accounts SET balance=? WHERE id=?", r.balance, r.account); e != nil {
      return e
    }
  }
  return t.Exec("INSERT INTO outbox(id,transaction_id) VALUES(?,?)", id(), receipt)
}

var expired = d.Fail(
  410,
  "INTENT_EXPIRED",
  "Waktu konfirmasi habis. Buat pratinjau baru.",
)
