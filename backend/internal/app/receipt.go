package app

import (
  "context"
  "time"
)

type Receipt struct {
  ID           string    `json:"id"`
  Type         string    `json:"type"`
  Direction    string    `json:"direction"`
  Amount       int64     `json:"amount"`
  Currency     string    `json:"currency"`
  Status       string    `json:"status"`
  Counterparty string    `json:"counterparty"`
  Posted       time.Time `json:"posted_at"    db:"posted_at"`
}

const receiptSQL = `SELECT t.id, t.type, IF(e.side='CREDIT', 'IN', 'OUT') direction,
t.amount, t.currency, 'POSTED' status, COALESCE(u.handle, 'Mock')
counterparty, t.posted_at FROM entries e JOIN accounts a ON
e.account_id=a.id JOIN transactions t ON t.id=e.transaction_id JOIN
entries other ON other.transaction_id=t.id AND
other.account_id<>e.account_id JOIN accounts b ON
b.id=other.account_id LEFT JOIN users u ON u.id=b.user_id WHERE
a.user_id=?`

func (s *Service) Receipt(ctx context.Context, u, i string) (Receipt, error) {
  var r Receipt
  e := s.DB.GetContext(ctx, &r, receiptSQL+" AND t.id=?", u, i)
  return r, missing(e)
}
