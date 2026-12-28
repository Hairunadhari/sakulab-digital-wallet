package app

import (
  "context"
  "encoding/base64"
  "strings"
  "time"

  "github.com/google/uuid"

  d "sakulab/internal/domain"
)

type Review struct {
  ID     string    `json:"id"`
  Reason string    `json:"reason"`
  At     time.Time `json:"recorded_at"         db:"recorded_at"`
  Top    *string   `json:"top_up_id,omitempty" db:"top_up_id"`
}
type Page[T any] struct {
  Items []T    `json:"items"`
  Next  string `json:"next_cursor,omitempty"`
}

func cursor(scope string, t time.Time, i string) string {
  return base64.RawURLEncoding.EncodeToString(
    []byte(scope + "|" + t.Format(time.RFC3339Nano) + "|" + i),
  )
}

func parse(scope, cur string) (time.Time, string, error) {
  if cur == "" {
    return time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC), "", nil
  }
  raw, e := base64.RawURLEncoding.DecodeString(cur)
  p := strings.Split(string(raw), "|")
  if e != nil || len(p) != 3 || p[0] != scope || uuid.Validate(p[2]) != nil {
    return time.Time{}, "", d.Invalid
  }
  t, e := time.Parse(time.RFC3339Nano, p[1])
  if e != nil {
    return time.Time{}, "", d.Invalid
  }
  return t, p[2], nil
}

func (s *Service) History(
  ctx context.Context,
  u, cur string,
  n int,
) (Page[Receipt], error) {
  p := Page[Receipt]{Items: []Receipt{}}
  t, i, e := parse(u, cur)
  if e != nil {
    return p, e
  }
  e = s.DB.SelectContext(
    ctx,
    &p.Items,
    receiptSQL+" AND (t.posted_at,t.id)<(?,?) ORDER BY t.posted_at DESC,t.id DESC LIMIT ?",
    u,
    t,
    i,
    n+1,
  )
  if len(p.Items) > n {
    r := p.Items[n-1]
    p.Next = cursor(u, r.Posted, r.ID)
    p.Items = p.Items[:n]
  }
  return p, e
}

func (s *Service) Reviews(
  ctx context.Context,
  u, req, cur string,
  n int,
) (Page[Review], error) {
  p := Page[Review]{Items: []Review{}}
  t, i, e := parse("ops"+u, cur)
  if e != nil {
    return p, e
  }
  _, e = s.DB.ExecContext(
    ctx,
    `INSERT INTO audit_log(id, actor_id, action, request_id, outcome)
VALUES(?, ?, 'reviews.list', ?, 'AUTHORIZED')`,
    id(),
    u,
    req,
  )
  if e != nil {
    return p, e
  }
  e = s.DB.SelectContext(
    ctx,
    &p.Items,
    `SELECT r.id, r.reason, r.recorded_at, e.top_up_id FROM reviews r JOIN
payment_events e ON r.event_id=e.id WHERE (r.recorded_at, r.id)<(?, ?)
ORDER BY r.recorded_at DESC, r.id DESC LIMIT ?`,
    t,
    i,
    n+1,
  )
  if len(p.Items) > n {
    r := p.Items[n-1]
    p.Next = cursor("ops"+u, r.At, r.ID)
    p.Items = p.Items[:n]
  }
  return p, e
}
