package app

import (
  "context"
  "database/sql"
  "errors"
  "fmt"
  "time"

  d "sakulab/internal/domain"
  "sakulab/internal/ports"
)

type Intent struct {
  ID          string    `json:"id"`
  Recipient   string    `json:"recipient"`
  Amount      int64     `json:"amount"`
  Currency    string    `json:"currency"`
  Status      string    `json:"status"`
  Expires     time.Time `json:"expires_at"               db:"expires_at"`
  Transaction *string   `json:"transaction_id,omitempty" db:"transaction_id"`
}

func (s *Service) CreateIntent(
  ctx context.Context,
  u, k, recipient string,
  amount int64,
) (Intent, error) {
  if e := d.Amount(amount); e != nil {
    return Intent{}, e
  }
  if !d.Handle.MatchString(recipient) {
    return Intent{}, d.Invalid
  }
  rid, e := s.once(
    ctx,
    key{u, "intent", k, digest(fmt.Sprintf("%s/%d", recipient, amount))},
    func(t ports.Tx, i string) error {
      var r struct{ Sender, Recipient string }
      err := t.Get(&r, `SELECT a.id sender, b.id recipient FROM accounts a JOIN users u ON
u.handle=? JOIN accounts b ON b.user_id=u.id WHERE a.user_id=? AND
a.status='ACTIVE' AND b.status='ACTIVE' AND a.id<>b.id`, recipient, u)
      if errors.Is(err, sql.ErrNoRows) {
        return d.Fail(
          422,
          "INVALID_RECIPIENT",
          "Penerima tidak tersedia atau sama dengan pengirim.",
        )
      }
      if err != nil {
        return err
      }
      return t.Exec(`INSERT INTO transfer_intents(id, sender_id, recipient_id, amount,
expires_at) VALUES(?, ?, ?, ?, UTC_TIMESTAMP(6)+INTERVAL 5 MINUTE)`, i, r.Sender, r.Recipient, amount)
    },
  )
  if e != nil {
    return Intent{}, e
  }
  return s.Intent(ctx, u, rid)
}

func (s *Service) Intent(ctx context.Context, u, i string) (Intent, error) {
  var r Intent
  e := s.DB.GetContext(
    ctx,
    &r,
    `SELECT i.id, i.amount, i.currency, i.expires_at, p.handle recipient,
IF(i.status='OPEN' AND i.expires_at<=UTC_TIMESTAMP(6), 'EXPIRED',
i.status) status, t.id transaction_id FROM transfer_intents i JOIN
accounts a ON i.sender_id=a.id JOIN accounts b ON i.recipient_id=b.id
JOIN users p ON p.id=b.user_id LEFT JOIN transactions t ON
t.intent_id=i.id WHERE i.id=? AND a.user_id=?`,
    i,
    u,
  )
  return r, missing(e)
}

func (s *Service) Confirm(
  ctx context.Context,
  a Actor,
  k, i, pin string,
) (Receipt, error) {
  key := key{a.ID, "confirm", k, digest(i)}
  if prev, e := s.lookup(ctx, key); e != nil {
    return Receipt{}, e
  } else if prev != "" {
    return s.Receipt(ctx, a.ID, prev)
  }
  if _, e := s.Intent(ctx, a.ID, i); e != nil {
    return Receipt{}, e
  }
  if e := s.verifyPIN(ctx, a.ID, pin); e != nil {
    return Receipt{}, e
  }
  rid, e := s.once(ctx, key, func(t ports.Tx, rid string) error {
    var r struct {
      Sender, Recipient, Status string
      Amount                    int64
      Expires                   time.Time
    }
    var valid int
    if e := t.Get(&valid, `SELECT IFNULL(u.locked_until<=UTC_TIMESTAMP(6), 1) FROM users u JOIN
sessions s ON s.user_id=u.id WHERE u.id=? AND s.id=? AND s.revoked_at
IS NULL AND s.expires_at>UTC_TIMESTAMP(6) FOR UPDATE`, a.ID, a.SID); e != nil {
      return missing(e)
    }
    if valid != 1 {
      return d.Limited
    }
    // The sender is immutable and ownership was verified above. Lock only the intent at
    // this step.
    if e := t.Get(&r, `SELECT sender_id sender, recipient_id recipient, amount, status,
expires_at expires FROM transfer_intents WHERE id=? FOR UPDATE`, i); e != nil {
      return missing(e)
    }
    if r.Status == "POSTED" {
      return d.Fail(409, "ALREADY_POSTED", "Transfer sudah tercatat. Periksa bukti.")
    }
    if r.Status != "OPEN" {
      return expired
    }
    if e := post(t, rid, r.Sender, r.Recipient, r.Amount, nil, i, r.Expires); e != nil {
      return e
    }
    return t.Exec("UPDATE transfer_intents SET status='POSTED' WHERE id=?", i)
  })
  if e != nil {
    return Receipt{}, e
  }
  return s.Receipt(ctx, a.ID, rid)
}
