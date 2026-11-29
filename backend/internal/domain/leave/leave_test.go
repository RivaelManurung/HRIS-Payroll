package leave_test

import (
	"testing"
	"time"

	"sistem-payroll/backend/internal/domain/leave"
)

func TestLeaveEngine(t *testing.T) {
	t.Run("1. Balance calculation from append-only ledger", func(t *testing.T) {
		ledger := []leave.LedgerEntry{
			{TransactionType: "accrual", Amount: 12.0},
			{TransactionType: "usage", Amount: -2.0},
			{TransactionType: "usage", Amount: -1.0},
			{TransactionType: "adjustment", Amount: 1.0},
			{TransactionType: "carry_over", Amount: 3.0},
			{TransactionType: "expiry", Amount: -3.0},
		}
		balance := leave.CalculateBalance(ledger)
		// 12 - 2 - 1 + 1 + 3 - 3 = 10.0
		if balance != 10.0 {
			t.Errorf("Expected balance 10.0, got %.1f", balance)
		}
	})

	t.Run("2. Working days counting excluding weekends and Indonesian national holidays", func(t *testing.T) {
		// Monday 2024-04-08 to Friday 2024-04-12
		start := time.Date(2024, 4, 8, 0, 0, 0, 0, time.UTC) // Monday
		end := time.Date(2024, 4, 12, 0, 0, 0, 0, time.UTC)  // Friday

		// Suppose 2024-04-10 and 2024-04-11 are Idul Fitri holidays
		holidays := map[string]bool{
			"2024-04-10": true,
			"2024-04-11": true,
		}

		days, err := leave.CountWorkingDays(start, end, false, holidays)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		// 5 calendar days - 2 holidays = 3 working days
		if days != 3.0 {
			t.Errorf("Expected 3.0 working days, got %.1f", days)
		}
	})

	t.Run("3. Half-day leave returns 0.5 days", func(t *testing.T) {
		start := time.Date(2024, 5, 6, 0, 0, 0, 0, time.UTC)
		end := start
		days, err := leave.CountWorkingDays(start, end, true, nil)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		if days != 0.5 {
			t.Errorf("Expected 0.5 days for half-day, got %.1f", days)
		}
	})

	t.Run("4. Overlap detection with existing requests", func(t *testing.T) {
		existing := []leave.Interval{
			{
				ID:        "REQ-001",
				StartDate: time.Date(2024, 6, 10, 0, 0, 0, 0, time.UTC),
				EndDate:   time.Date(2024, 6, 14, 0, 0, 0, 0, time.UTC),
				Status:    "approved",
			},
		}

		// Overlapping range (6-12 to 6-18)
		hasOverlap, msg := leave.CheckOverlap(existing, time.Date(2024, 6, 12, 0, 0, 0, 0, time.UTC), time.Date(2024, 6, 18, 0, 0, 0, 0, time.UTC))
		if !hasOverlap {
			t.Errorf("Expected overlap detected, but got false")
		}
		if msg == "" {
			t.Errorf("Expected overlap explanation message")
		}

		// Non-overlapping range (6-20 to 6-25)
		noOverlap, _ := leave.CheckOverlap(existing, time.Date(2024, 6, 20, 0, 0, 0, 0, time.UTC), time.Date(2024, 6, 25, 0, 0, 0, 0, time.UTC))
		if noOverlap {
			t.Errorf("Expected no overlap for disjoint dates")
		}
	})

	t.Run("5. Validate balance rejection on insufficient days", func(t *testing.T) {
		err := leave.ValidateBalance(3.0, 5.0, true)
		if err == nil {
			t.Errorf("Expected error for insufficient balance")
		}

		// Unpaid leave can exceed current balance
		errUnpaid := leave.ValidateBalance(0.0, 5.0, false)
		if errUnpaid != nil {
			t.Errorf("Unpaid leave should not be blocked by zero balance: %v", errUnpaid)
		}
	})

	t.Run("6. Unpaid leave deduction calculation", func(t *testing.T) {
		deduction := leave.CalculateUnpaidLeaveDeduction(10500000, 21, 2.0)
		// (10,500,000 / 21) * 2 = 1,000,000
		if deduction != 1000000 {
			t.Errorf("Expected unpaid leave deduction 1,000,000, got %d", deduction)
		}
	})
}

func TestValidateLeaveType(t *testing.T) {
	ok := leave.LeaveTypeInput{Code: "STUDY", Name: "Cuti Belajar", MaxConsecutiveDays: 10, Gender: "all"}
	if err := ok.Validate(true); err != nil {
		t.Errorf("a valid type was refused: %v", err)
	}
	for name, mutate := range map[string]func(*leave.LeaveTypeInput){
		"code too short":    func(i *leave.LeaveTypeInput) { i.Code = "A" },
		"code with space":   func(i *leave.LeaveTypeInput) { i.Code = "STUDY X" },
		"empty name":        func(i *leave.LeaveTypeInput) { i.Name = "  " },
		"zero max days":     func(i *leave.LeaveTypeInput) { i.MaxConsecutiveDays = 0 },
		"max days over 365": func(i *leave.LeaveTypeInput) { i.MaxConsecutiveDays = 366 },
		"unknown gender":    func(i *leave.LeaveTypeInput) { i.Gender = "other" },
	} {
		in := ok
		mutate(&in)
		if in.Validate(true) == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	lower := ok
	lower.Code = " study "
	if err := lower.Validate(true); err != nil || lower.Code != "STUDY" {
		t.Errorf("the code is trimmed and upper-cased: %q %v", lower.Code, err)
	}
	edit := ok
	edit.Code = ""
	if err := edit.Validate(false); err != nil {
		t.Errorf("the code is only checked when creating: %v", err)
	}
}

func TestCheckBalance(t *testing.T) {
	paid := leave.BalancePolicy{IsPaid: true, Mode: leave.ModeAccrual}
	negative := leave.BalancePolicy{IsPaid: true, Mode: leave.ModeAccrual, AllowNegative: true, MaxNegative: 3}
	unlimited := leave.BalancePolicy{IsPaid: true, Mode: leave.ModeUnlimited}
	unpaid := leave.BalancePolicy{IsPaid: false, Mode: leave.ModeAccrual}
	cases := []struct {
		name    string
		p       leave.BalancePolicy
		balance float64
		days    float64
		wantErr bool
	}{
		{"enough balance", paid, 5, 5, false},
		{"empty balance is refused", paid, 0, 1, true},
		{"over the balance is refused", paid, 2, 3, true},
		{"negative allowed down to the limit", negative, 1, 4, false},
		{"negative refused beyond the limit", negative, 1, 4.5, true},
		{"already negative, still within the limit", negative, -2, 1, false},
		{"already at the limit", negative, -3, 0.5, true},
		{"unlimited ignores the balance", unlimited, 0, 14, false},
		{"unlimited ignores a negative balance", unlimited, -70, 3, false},
		{"unpaid ignores the balance", unpaid, 0, 5, false},
		{"zero days refused", paid, 5, 0, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := leave.CheckBalance(c.p, c.balance, c.days)
			if (err != nil) != c.wantErr {
				t.Errorf("err=%v wantErr=%v", err, c.wantErr)
			}
		})
	}
}

func TestValidateLeaveTypeBalancePolicy(t *testing.T) {
	base := leave.LeaveTypeInput{Code: "STUDY", Name: "Cuti Belajar", MaxConsecutiveDays: 10, Gender: "all", BalanceMode: leave.ModeAccrual}
	for name, mutate := range map[string]func(*leave.LeaveTypeInput){
		"unknown mode":               func(i *leave.LeaveTypeInput) { i.BalanceMode = "tracked" },
		"limit without permission":   func(i *leave.LeaveTypeInput) { i.MaxNegative = 2 },
		"permission without a limit": func(i *leave.LeaveTypeInput) { i.AllowNegative = true },
		"negative limit":             func(i *leave.LeaveTypeInput) { i.AllowNegative, i.MaxNegative = true, -1 },
		"limit over 365":             func(i *leave.LeaveTypeInput) { i.AllowNegative, i.MaxNegative = true, 400 },
		"unlimited type allowing minus": func(i *leave.LeaveTypeInput) {
			i.BalanceMode, i.AllowNegative, i.MaxNegative = leave.ModeUnlimited, true, 2
		},
	} {
		in := base
		mutate(&in)
		if in.Validate(true) == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	good := base
	good.AllowNegative, good.MaxNegative = true, 2.5
	if err := good.Validate(true); err != nil {
		t.Errorf("a valid negative policy was refused: %v", err)
	}
	empty := base
	empty.BalanceMode = ""
	if err := empty.Validate(true); err != nil || empty.BalanceMode != leave.ModeAccrual {
		t.Errorf("an omitted mode means accrual: %q %v", empty.BalanceMode, err)
	}
}
