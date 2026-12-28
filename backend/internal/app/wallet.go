package app

import (
	"context"
	"database/sql"
	"errors"

	d "sakulab/internal/domain"
)

type Wallet struct {
	Handle   string `json:"handle"`
	Currency string `json:"currency"`
	Balance  int64  `json:"balance"`
	Status   string `json:"status"`
}

func (s *Service) Wallet(ctx context.Context, user string) (Wallet, error) {
	var w Wallet
	e := s.DB.GetContext(
		ctx,
		&w,
		`SELECT u.handle, a.currency, a.balance, a.status FROM accounts a JOIN
users u ON u.id=a.user_id WHERE u.id=?`,
		user,
	)
	return w, missing(e)
}

func missing(e error) error {
	if errors.Is(e, sql.ErrNoRows) {
		return d.NotFound
	}
	return e
}
