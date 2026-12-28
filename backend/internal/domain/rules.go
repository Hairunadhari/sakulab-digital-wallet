// Package domain contains business rules without transport or database dependencies.
package domain

import "regexp"

const ClearingID = "00000000-0000-0000-0000-000000000001"
const MaxBalance int64 = 9007199254740991

var Handle = regexp.MustCompile("^[a-z0-9_]{3,24}$")
var PIN = regexp.MustCompile("^[0-9]{6}$")

type Fault struct {
	Status        int
	Code, Message string
}

func (e *Fault) Error() string                 { return e.Code }
func Fail(status int, code, msg string) *Fault { return &Fault{status, code, msg} }

var (
	Invalid         = Fail(400, "INVALID_REQUEST", "Periksa format dan isi permintaan.")
	Unauthenticated = Fail(401, "UNAUTHENTICATED", "Sesi atau kredensial tidak valid.")
	Forbidden       = Fail(403, "FORBIDDEN", "Akses ditolak.")
	NotFound        = Fail(404, "NOT_FOUND", "Data tidak ditemukan.")
	Limited         = Fail(
		429,
		"RATE_LIMITED",
		"Terlalu banyak percobaan. Coba lagi nanti.",
	)
	Blocked      = Fail(422, "ACCOUNT_BLOCKED", "Akun ini tidak dapat bertransaksi.")
	Insufficient = Fail(
		422,
		"INSUFFICIENT_FUNDS",
		"Saldo tidak cukup untuk transfer ini.",
	)
)

func Amount(n int64) error {
	if n < 1 || n > 1000000 {
		return Fail(422, "INVALID_AMOUNT", "Masukkan Rp1 sampai Rp1.000.000.")
	}
	return nil
}

type Account struct {
	ID, Kind, Status, Currency string
	Balance                    int64
}

// The clearing asset is debit-normal. Customer liabilities are credit-normal.
func Balances(from, to Account, amount int64) (int64, int64, error) {
	if e := Amount(amount); e != nil {
		return 0, 0, e
	}
	if from.ID == to.ID || from.Status != "ACTIVE" || to.Status != "ACTIVE" ||
		from.Currency != "IDR" ||
		to.Currency != "IDR" ||
		to.Kind != "CUSTOMER" {
		return 0, 0, Blocked
	}
	debit := from.Balance - amount
	if from.ID == ClearingID && from.Kind == "CLEARING" {
		debit = from.Balance + amount
	} else if from.Kind != "CUSTOMER" {
		return 0, 0, Blocked
	}
	if debit < 0 {
		return 0, 0, Insufficient
	}
	if from.Balance > MaxBalance || to.Balance > MaxBalance-amount || debit > MaxBalance {
		return 0, 0, Blocked
	}
	return debit, to.Balance + amount, nil
}
