package payroll

import (
	"errors"
	"strings"
	"unicode/utf8"
)

const MaxAdjustment int64 = 999_999_999_999

// Adjustment is a manual correction to one employee's pay in one period, always with a written reason.
type Adjustment struct {
	Kind   string // "earning" adds taxable income, "deduction" lowers take-home pay
	Label  string
	Amount int64
	Reason string
}

func (a *Adjustment) Validate() error {
	a.Label, a.Reason = strings.TrimSpace(a.Label), strings.TrimSpace(a.Reason)
	if a.Kind != "earning" && a.Kind != "deduction" {
		return errors.New("Jenis penyesuaian harus penambahan atau pengurangan")
	}
	if a.Label == "" || len(a.Label) > 100 {
		return errors.New("Nama penyesuaian wajib diisi (maksimal 100 karakter)")
	}
	if a.Amount < 1 || a.Amount > MaxAdjustment {
		return errors.New("Nominal harus lebih dari nol dan tidak melebihi 999.999.999.999")
	}
	if n := utf8.RuneCountInString(a.Reason); n < 10 || n > 500 {
		return errors.New("Alasan wajib diisi (10 sampai 500 karakter)")
	}
	return nil
}

func SumAdjustments(list []Adjustment) (earnings, deductions int64) {
	for _, a := range list {
		if a.Kind == "earning" {
			earnings += a.Amount
		} else {
			deductions += a.Amount
		}
	}
	return
}

// RecalculationNeedsReason: recalculating a reviewed or approved period sends it back to review, so the reason is recorded.
func RecalculationNeedsReason(s PeriodStatus) bool {
	return s == StatusReviewed || s == StatusApproved
}
