package app

import (
  "context"
  "database/sql"
  "encoding/json"
  "errors"
  "strconv"
  "strings"
  "time"

  d "sakulab/internal/domain"
  "sakulab/internal/ports"
)

type TopUp struct {
  ID          string    `json:"id"`
  Amount      int64     `json:"amount"`
  Currency    string    `json:"currency"`
  Status      string    `json:"status"`
  Ref         string    `json:"payment_ref"              db:"payment_ref"`
  Expires     time.Time `json:"expires_at"               db:"expires_at"`
  Transaction *string   `json:"transaction_id,omitempty" db:"transaction_id"`
}
type Event struct {
  ID       string `json:"event_id"`
  Ref      string `json:"payment_ref"`
  Amount   int64  `json:"amount"`
  Currency string `json:"currency"`
  Result   string `json:"result"`
}

func (s *Service) CreateTopUp(ctx context.Context, u, k string, n int64) (TopUp, error) {
  if !s.C.Local {
    return TopUp{}, d.Fail(503, "PROVIDER_DISABLED", "Simulator tidak aktif.")
  }
  if e := d.Amount(n); e != nil {
    return TopUp{}, e
  }
  rid, e := s.once(
    ctx,
    key{u, "funding", k, digest(strconv.FormatInt(n, 10))},
    func(t ports.Tx, i string) error {
      var account string
      if e := t.Get(&account, "SELECT id FROM accounts WHERE user_id=? AND status='ACTIVE'", u); e != nil {
        return missing(e)
      }
      return t.Exec(`INSERT INTO top_ups(id, account_id, payment_ref, amount, expires_at)
VALUES(?, ?, ?, ?, UTC_TIMESTAMP(6)+INTERVAL 15 MINUTE)`, i, account, "mock-"+i, n)
    },
  )
  if e != nil {
    return TopUp{}, e
  }
  return s.TopUp(ctx, u, rid)
}

func (s *Service) TopUp(ctx context.Context, u, i string) (TopUp, error) {
  var r TopUp
  e := s.DB.GetContext(
    ctx,
    &r,
    `SELECT f.id, f.amount, f.currency, f.payment_ref, f.expires_at,
IF(f.status='PENDING' AND f.expires_at<=UTC_TIMESTAMP(6), 'EXPIRED',
f.status) status, t.id transaction_id FROM top_ups f JOIN accounts a
ON a.id=f.account_id LEFT JOIN transactions t ON t.top_up_id=f.id
WHERE f.id=? AND a.user_id=?`,
    i,
    u,
  )
  return r, missing(e)
}

func (s *Service) Receive(ctx context.Context, in Event) (string, error) {
  if !s.C.Local {
    return "", d.NotFound
  }
  if in.Currency != "IDR" || d.Amount(in.Amount) != nil ||
    strings.TrimSpace(in.ID) == "" ||
    len(in.ID) > 100 ||
    in.Ref == "" ||
    len(in.Ref) > 100 ||
    (in.Result != "FAILED" && in.Result != "SUCCEEDED") {
    return "", d.Invalid
  }
  raw, _ := json.Marshal(in)
  finger := digest(string(raw))
  var result string
  err := s.DB.Write(ctx, func(t ports.Tx) error {
    result = "DUPLICATE"
    var f struct {
      ID, Status, Account, Currency string
      Amount                        int64
      Expires                       time.Time
    }
    e := t.Get(&f, `SELECT id, status, account_id account, currency, amount, expires_at
expires FROM top_ups WHERE provider='mock' AND payment_ref=? FOR
UPDATE`, in.Ref)
    var fid any
    if e == nil {
      fid = f.ID
    } else if !errors.Is(e, sql.ErrNoRows) {
      return e
    }
    event := id()
    review := func(reason string) error {
      result = "REVIEW"
      return t.Exec(`INSERT INTO reviews(id, event_id, reason, evidence_digest) VALUES(?,
?, ?, ?) ON DUPLICATE KEY UPDATE id=id`, id(), event, reason, finger)
    }
    e = t.Exec(`INSERT INTO payment_events(id, top_up_id, event_id, payload_digest,
result) VALUES(?, ?, ?, ?, ?)`, event, fid, in.ID, finger, in.Result)
    if s.DB.IsDuplicate(e) {
      var old struct{ ID, Hash string }
      if e = t.Get(&old, `SELECT id, payload_digest hash FROM payment_events WHERE
provider='mock' AND event_id=?`, in.ID); e != nil {
        return e
      }
      if old.Hash == finger {
        return nil
      }
      event = old.ID
      return review("EVENT_CONFLICT")
    }
    if e != nil {
      return e
    }
    if fid == nil {
      return review("UNKNOWN_REFERENCE")
    }
    set := func(st string) error { return t.Exec("UPDATE top_ups SET status=? WHERE id=?", st, f.ID) }
    var now time.Time
    if e = t.Get(&now, "SELECT UTC_TIMESTAMP(6)"); e != nil {
      return e
    }
    if f.Status == "PENDING" && !now.Before(f.Expires) {
      f.Status = "EXPIRED"
      if e = set(f.Status); e != nil {
        return e
      }
    }
    if f.Amount != in.Amount || f.Currency != in.Currency {
      if f.Status == "PENDING" {
        if e = set("REVIEW"); e != nil {
          return e
        }
      }
      return review("AMOUNT_MISMATCH")
    }
    if f.Status != "PENDING" {
      if (f.Status == "PAID" && in.Result == "SUCCEEDED") ||
        (f.Status == "FAILED" && in.Result == "FAILED") {
        return nil
      }
      if f.Status == "EXPIRED" && in.Result == "SUCCEEDED" {
        return review("LATE_SUCCESS")
      }
      return review("STATE_CONFLICT")
    }
    result = "APPLIED"
    if in.Result == "FAILED" {
      return set("FAILED")
    }
    e = post(t, id(), d.ClearingID, f.Account, f.Amount, f.ID, nil, f.Expires)
    if e == expired {
      if e = set("EXPIRED"); e != nil {
        return e
      }
      return review("LATE_SUCCESS")
    }
    if e == d.Blocked {
      if e = set("REVIEW"); e != nil {
        return e
      }
      return review("ACCOUNT_BLOCKED")
    }
    if e != nil {
      return e
    }
    return set("PAID")
  })
  return result, err
}
