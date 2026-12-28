package app

import (
	"context"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var Mismatches = promauto.NewGauge(
	prometheus.GaugeOpts{
		Name: "wallet_reconciliation_mismatches",
		Help: "Accounts or journals failing invariant checks",
	},
)

func (s *Service) Reconcile(ctx context.Context) (int, error) {
	var count int
	err := s.DB.GetContext(
		ctx,
		&count,
		`SELECT (SELECT COUNT(*) FROM (SELECT a.id FROM accounts a LEFT JOIN
entries e ON e.account_id=a.id GROUP BY a.id, a.kind, a.balance HAVING
a.balance<>COALESCE(SUM(IF((a.kind='CLEARING')=(e.side='DEBIT'),
e.amount, -e.amount)), 0)) bad_accounts) + (SELECT COUNT(*) FROM
(SELECT t.id FROM transactions t LEFT JOIN entries e ON
t.id=e.transaction_id GROUP BY t.id, t.amount HAVING COUNT(e.id)<>2 OR
MIN(e.amount)<>t.amount OR MAX(e.amount)<>t.amount) bad_entries)`,
	)
	if err == nil {
		Mismatches.Set(float64(count))
	}
	return count, err
}
