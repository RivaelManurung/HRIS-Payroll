package loan

import (
	"testing"
	"time"
)

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

var oneRow = []Row{{Seq: 1, Due: day(2026, 1, 1), Principal: 1_000_000}}

func TestPenaltyDisabledOrBeforeGrace(t *testing.T) {
	off := PenaltyRule{Kind: PenaltyRatePerDay, Value: 10}
	if got := AccruedPenalty(oneRow, nil, day(2026, 3, 1), 1_000_000, off); got != 0 {
		t.Errorf("disabled rule = %d", got)
	}
	on := PenaltyRule{Enabled: true, Kind: PenaltyRatePerDay, Value: 10, GraceDays: 5}
	if got := AccruedPenalty(oneRow, nil, day(2026, 1, 6), 1_000_000, on); got != 0 {
		t.Errorf("inside grace = %d", got)
	}
}

func TestPenaltyRatePerDay(t *testing.T) {
	r := PenaltyRule{Enabled: true, Kind: PenaltyRatePerDay, Value: 10, GraceDays: 5} // 0.10% per day
	// Late from 6 Jan; on 16 Jan that is 10 days on 1,000,000 = 10,000.
	if got := AccruedPenalty(oneRow, nil, day(2026, 1, 16), 1_000_000, r); got != 10_000 {
		t.Errorf("rate penalty = %d want 10000", got)
	}
}

func TestPenaltyKeepsDaysAlreadyLateAfterPayment(t *testing.T) {
	r := PenaltyRule{Enabled: true, Kind: PenaltyRatePerDay, Value: 10, GraceDays: 5}
	pay := []Payment{{Date: day(2026, 1, 16), Amount: 1_000_000}}
	if got := AccruedPenalty(oneRow, pay, day(2026, 3, 1), 1_000_000, r); got != 10_000 {
		t.Errorf("after payment = %d want 10000 (stops accruing, is not erased)", got)
	}
}

func TestPenaltyPartialPaymentReducesBase(t *testing.T) {
	r := PenaltyRule{Enabled: true, Kind: PenaltyRatePerDay, Value: 10, GraceDays: 0}
	pay := []Payment{{Date: day(2026, 1, 11), Amount: 600_000}}
	// 10 days on 1,000,000 (=10,000) then 10 days on 400,000 (=4,000).
	if got := AccruedPenalty(oneRow, pay, day(2026, 1, 21), 1_000_000, r); got != 14_000 {
		t.Errorf("partial = %d want 14000", got)
	}
}

func TestPenaltyFlatPerMonthAndCap(t *testing.T) {
	r := PenaltyRule{Enabled: true, Kind: PenaltyFlatPerMonth, Value: 50_000, GraceDays: 0}
	// 45 days late = two started 30-day blocks.
	if got := AccruedPenalty(oneRow, nil, day(2026, 2, 15), 1_000_000, r); got != 100_000 {
		t.Errorf("flat = %d want 100000", got)
	}
	r.CapPct = 5
	if got := AccruedPenalty(oneRow, nil, day(2026, 2, 15), 1_000_000, r); got != 50_000 {
		t.Errorf("capped = %d want 50000 (5%% of principal)", got)
	}
}

func TestCapDeduction(t *testing.T) {
	cases := []struct {
		name                                     string
		requested, gross, other, netBefore, want int64
	}{
		{"within the cap", 2_000_000, 10_000_000, 0, 8_000_000, 2_000_000},
		{"cut to half of gross", 6_000_000, 10_000_000, 0, 8_000_000, 5_000_000},
		{"other deductions use the room", 4_000_000, 10_000_000, 2_000_000, 8_000_000, 3_000_000},
		{"never below zero net", 5_000_000, 10_000_000, 0, 1_500_000, 1_500_000},
		{"no room at all", 1_000_000, 10_000_000, 6_000_000, 8_000_000, 0},
		{"nothing requested", 0, 10_000_000, 0, 8_000_000, 0},
	}
	for _, c := range cases {
		if got := CapDeduction(c.requested, c.gross, c.other, c.netBefore, 50); got != c.want {
			t.Errorf("%s: got %d want %d", c.name, got, c.want)
		}
	}
}

func TestOwed(t *testing.T) {
	rows := BuildSchedule(12_000_000, 12, MethodFlat, 1200, day(2026, 1, 1))
	i, p := Owed(rows, 1_000_000, 100_000, day(2026, 3, 15)) // three rows billed: 3,000,000 / 360,000
	if i != 260_000 || p != 2_000_000 {
		t.Errorf("owed = %d, %d want 260000, 2000000", i, p)
	}
	if i, p := Owed(rows, 9_000_000, 9_000_000, day(2026, 3, 15)); i != 0 || p != 0 {
		t.Errorf("overpaid must floor at zero: %d, %d", i, p)
	}
}

func TestAllocateAll(t *testing.T) {
	i, p, pen, ex := AllocateAll(300, 1000, 50, 1200)
	if i != 300 || p != 900 || pen != 0 || ex != 0 {
		t.Errorf("short payment: %d %d %d %d", i, p, pen, ex)
	}
	i, p, pen, ex = AllocateAll(300, 1000, 50, 2000)
	if i != 300 || p != 1000 || pen != 50 || ex != 650 {
		t.Errorf("full payment: %d %d %d %d", i, p, pen, ex)
	}
}

func TestAllocateAhead(t *testing.T) {
	rows := BuildSchedule(12_000_000, 12, MethodFlat, 1200, day(2026, 1, 1)) // 1,000,000 + 120,000 a month
	asOf := day(2026, 1, 15)                                                 // January is due and paid in full
	i, p, rest := AllocateAhead(rows, 120_000, 1_000_000, asOf, 1_120_000)
	if i != 120_000 || p != 1_000_000 || rest != 0 {
		t.Errorf("one installment ahead: %d %d %d", i, p, rest)
	}
	// A partial amount fills interest of the next installment first.
	i, p, rest = AllocateAhead(rows, 120_000, 1_000_000, asOf, 200_000)
	if i != 120_000 || p != 80_000 || rest != 0 {
		t.Errorf("partial: %d %d %d", i, p, rest)
	}
	// What was already paid ahead is skipped: February is covered, so the money goes to March.
	i, p, rest = AllocateAhead(rows, 240_000, 2_000_000, asOf, 1_120_000)
	if i != 120_000 || p != 1_000_000 || rest != 0 {
		t.Errorf("second advance: %d %d %d", i, p, rest)
	}
	_, _, rest = AllocateAhead(rows, 0, 0, day(2026, 12, 31), 5_000)
	if rest != 5_000 {
		t.Errorf("nothing left to pay ahead must return the whole amount: %d", rest)
	}
}

func TestRecalc(t *testing.T) {
	old := BuildSchedule(9_000_000, 9, MethodNone, 0, day(2026, 5, 1)) // nine rows of 1,000,000
	short := Recalc(old, 6_000_000, ModeShortenTenor, MethodNone, 0)
	if len(short) != 6 || short[0].Principal != 1_000_000 || short[0].Due != day(2026, 5, 1) {
		t.Errorf("shorten tenor: %d rows, first %+v", len(short), short[0])
	}
	reduce := Recalc(old, 6_000_000, ModeReduceInstalment, MethodNone, 0)
	if len(reduce) != 9 || reduce[0].Principal != 666_666 || reduce[8].Principal != 666_672 {
		t.Errorf("reduce installment: %d rows, %d..%d", len(reduce), reduce[0].Principal, reduce[8].Principal)
	}
	var sum int64
	for _, r := range reduce {
		sum += r.Principal
	}
	if sum != 6_000_000 {
		t.Errorf("principal must be preserved: %d", sum)
	}
	// Interest follows the smaller principal. Six months at 12% flat would cost 1,060,000 a month, more
	// than the 1,000,000 paid before, so it takes seven: 6,000,000 * 12% * 7 / 12 = 420,000.
	flat := Recalc(old, 6_000_000, ModeShortenTenor, MethodFlat, 1200)
	var interest int64
	for _, r := range flat {
		interest += r.Interest
	}
	if len(flat) != 7 || interest != 420_000 {
		t.Errorf("flat interest on the remainder = %d over %d rows, want 420000 over 7", interest, len(flat))
	}
	if Recalc(old, 0, ModeShortenTenor, MethodNone, 0) != nil {
		t.Error("nothing left must give no schedule")
	}
	if !ValidMode(ModeReduceInstalment) || ValidMode("x") {
		t.Error("mode validation")
	}
}

func TestRecalcShortenKeepsTheInstallmentForInterestMethods(t *testing.T) {
	flat := BuildSchedule(9_000_000, 9, MethodFlat, 1200, day(2026, 5, 1)) // 1,090,000 a month
	got := Recalc(flat, 6_000_000, ModeShortenTenor, MethodFlat, 1200)
	// 6,000,000 at 12% flat: 60,000 interest a month. Six months is 1,060,000 each; five would be 1,260,000.
	if len(got) != 6 || got[0].Total() != 1_060_000 {
		t.Errorf("flat: %d rows, first %d, want 6 rows of 1,060,000", len(got), got[0].Total())
	}
	annuity := BuildSchedule(12_000_000, 12, MethodAnnuity, 1200, day(2026, 5, 1)) // 1,066,185 a month
	got = Recalc(annuity, 6_000_000, ModeShortenTenor, MethodAnnuity, 1200)
	if len(got) != 6 || got[0].Total() > annuity[0].Total() || got[0].Total() < annuity[0].Total()*9/10 {
		t.Errorf("annuity: %d rows, first %d against %d", len(got), got[0].Total(), annuity[0].Total())
	}
	// An installment too small to ever pay off the balance falls back to the old tenor.
	tiny := []Row{{Seq: 1, Due: day(2026, 5, 1), Principal: 1, Interest: 1}, {Seq: 2, Due: day(2026, 6, 1), Principal: 1, Interest: 1}}
	if got := Recalc(tiny, 1_000_000, ModeShortenTenor, MethodAnnuity, 1200); len(got) != 2 {
		t.Errorf("unreachable target must keep the old tenor, got %d rows", len(got))
	}
}
