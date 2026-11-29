package leave

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

// Interval represents a date range for an existing leave request
type Interval struct {
	ID        string
	StartDate time.Time
	EndDate   time.Time
	Status    string // pending, approved
}

// LedgerEntry represents a row in the append-only balance ledger
type LedgerEntry struct {
	TransactionType string  // accrual, usage, adjustment, carry_over, expiry
	Amount          float64 // positive or negative
}

// CalculateBalance computes the current balance from the sum of all ledger entries
// Mutable balance numbers are never stored directly in the database.
func CalculateBalance(entries []LedgerEntry) float64 {
	var balance float64
	for _, e := range entries {
		balance += e.Amount
	}
	return balance
}

// CountWorkingDays counts business days between startDate and endDate inclusive,
// excluding Saturdays, Sundays, and dates present in the holidays map ("YYYY-MM-DD").
func CountWorkingDays(startDate, endDate time.Time, isHalfDay bool, holidays map[string]bool) (float64, error) {
	if endDate.Before(startDate) {
		return 0, errors.New("end date cannot be before start date")
	}

	if isHalfDay {
		// Half day leave is considered 0.5 working days
		return 0.5, nil
	}

	var count float64
	// Truncate to midnight UTC to ensure accurate day iteration
	curr := time.Date(startDate.Year(), startDate.Month(), startDate.Day(), 0, 0, 0, 0, time.UTC)
	end := time.Date(endDate.Year(), endDate.Month(), endDate.Day(), 0, 0, 0, 0, time.UTC)

	for !curr.After(end) {
		weekday := curr.Weekday()
		dateKey := curr.Format("2006-01-02")

		// Skip weekends (Saturday and Sunday)
		if weekday != time.Saturday && weekday != time.Sunday {
			// Skip holidays & Cuti Bersama
			if !holidays[dateKey] {
				count += 1.0
			}
		}

		curr = curr.AddDate(0, 0, 1)
	}

	return count, nil
}

// CheckOverlap determines if a new leave range conflicts with any active requests
func CheckOverlap(existing []Interval, newStart, newEnd time.Time) (bool, string) {
	start := time.Date(newStart.Year(), newStart.Month(), newStart.Day(), 0, 0, 0, 0, time.UTC)
	end := time.Date(newEnd.Year(), newEnd.Month(), newEnd.Day(), 0, 0, 0, 0, time.UTC)

	for _, item := range existing {
		if item.Status != "approved" && item.Status != "pending" {
			continue
		}
		itemStart := time.Date(item.StartDate.Year(), item.StartDate.Month(), item.StartDate.Day(), 0, 0, 0, 0, time.UTC)
		itemEnd := time.Date(item.EndDate.Year(), item.EndDate.Month(), item.EndDate.Day(), 0, 0, 0, 0, time.UTC)

		// Overlap condition: max(start1, start2) <= min(end1, end2)
		if !start.After(itemEnd) && !itemStart.After(end) {
			return true, fmt.Sprintf("Bentrok dengan pengajuan cuti aktif (%s s/d %s)", itemStart.Format("02/01/2006"), itemEnd.Format("02/01/2006"))
		}
	}
	return false, ""
}

// ValidateBalance checks whether the requested paid days exceed the current ledger balance
func ValidateBalance(currentBalance float64, requestedDays float64, isPaid bool) error {
	if !isPaid {
		// Unpaid leave does not deduct from or require an active balance
		return nil
	}
	if requestedDays <= 0 {
		return errors.New("durasi cuti harus lebih besar dari 0 hari")
	}
	if requestedDays > currentBalance {
		return fmt.Errorf("saldo cuti tidak mencukupi (sisa: %.1f hari, diajukan: %.1f hari)", currentBalance, requestedDays)
	}
	return nil
}

// Balance modes of a leave type. Unlimited types never touch the ledger.
const (
	ModeAccrual     = "accrual"
	ModeAnnualGrant = "annual_grant"
	ModeUnlimited   = "unlimited"
)

// BalancePolicy is how one leave type treats the employee's balance.
type BalancePolicy struct {
	IsPaid        bool
	Mode          string
	AllowNegative bool
	MaxNegative   float64
}

// Tracks reports whether usage of this type is checked against and written to the ledger.
func (p BalancePolicy) Tracks() bool { return p.IsPaid && p.Mode != ModeUnlimited }

// CheckBalance refuses a request that would take the balance below zero, or below -MaxNegative when the type allows it.
func CheckBalance(p BalancePolicy, currentBalance, requestedDays float64) error {
	if !p.Tracks() {
		return nil
	}
	if requestedDays <= 0 {
		return errors.New("durasi cuti harus lebih besar dari 0 hari")
	}
	floor := 0.0
	if p.AllowNegative {
		floor = -p.MaxNegative
	}
	if currentBalance-requestedDays < floor-0.0001 {
		if p.AllowNegative {
			return fmt.Errorf("saldo cuti tidak mencukupi (sisa: %.1f hari, diajukan: %.1f hari, batas saldo negatif: %.1f hari)", currentBalance, requestedDays, p.MaxNegative)
		}
		return fmt.Errorf("saldo cuti tidak mencukupi (sisa: %.1f hari, diajukan: %.1f hari)", currentBalance, requestedDays)
	}
	return nil
}

// CalculateUnpaidLeaveDeduction computes the payroll deduction for unpaid leave days
// Formula: (Base Salary / workingDaysInMonth) * unpaidDays
// TODO-VERIFY: Working days divisor (default 21 or 22)
func CalculateUnpaidLeaveDeduction(baseSalary int64, workingDaysInMonth int, unpaidDays float64) int64 {
	if baseSalary <= 0 || workingDaysInMonth <= 0 || unpaidDays <= 0 {
		return 0
	}
	dailyRate := float64(baseSalary) / float64(workingDaysInMonth)
	return int64(math.Round(dailyRate * unpaidDays))
}

var leaveTypeCode = regexp.MustCompile(`^[A-Z0-9_]{2,20}$`)

// LeaveTypeInput is what a tenant sets for one kind of leave.
type LeaveTypeInput struct {
	Code               string
	Name               string
	IsPaid             bool
	RequiresAttachment bool
	MaxConsecutiveDays int
	Gender             string // all, male or female
	HalfDayAllowed     bool
	AllowNegative      bool
	MaxNegative        float64
	BalanceMode        string // accrual, annual_grant or unlimited
}

func (in *LeaveTypeInput) Validate(creating bool) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 100 {
		return errors.New("Nama jenis cuti wajib diisi (maksimal 100 karakter)")
	}
	if creating {
		in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
		if !leaveTypeCode.MatchString(in.Code) || in.Code != strings.TrimSpace(in.Code) {
			return errors.New("Kode harus huruf besar, angka, atau garis bawah (2-20 karakter)")
		}
	}
	if in.MaxConsecutiveDays < 1 || in.MaxConsecutiveDays > 365 {
		return errors.New("Batas hari berturut-turut harus 1 sampai 365")
	}
	if in.Gender != "all" && in.Gender != "male" && in.Gender != "female" {
		return errors.New("Berlaku untuk harus semua, laki-laki, atau perempuan")
	}
	if in.BalanceMode == "" {
		in.BalanceMode = ModeAccrual
	}
	switch in.BalanceMode {
	case ModeAccrual, ModeAnnualGrant, ModeUnlimited:
	default:
		return errors.New("Mode saldo harus akrual, jatah tahunan, atau tanpa batas")
	}
	if in.MaxNegative < 0 || in.MaxNegative > 365 || math.Abs(in.MaxNegative*100-math.Round(in.MaxNegative*100)) > 1e-6 {
		return errors.New("Batas saldo negatif harus 0 sampai 365 hari (maksimal 2 angka di belakang koma)")
	}
	if !in.AllowNegative && in.MaxNegative != 0 {
		return errors.New("Batas saldo negatif hanya berlaku bila saldo negatif diizinkan")
	}
	if in.AllowNegative && in.MaxNegative == 0 {
		return errors.New("Isi batas saldo negatif lebih dari 0 hari, atau matikan izin saldo negatif")
	}
	if in.BalanceMode == ModeUnlimited && in.AllowNegative {
		return errors.New("Jenis cuti tanpa batas tidak memakai saldo, sehingga saldo negatif tidak berlaku")
	}
	return nil
}
