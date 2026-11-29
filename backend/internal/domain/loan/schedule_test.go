package loan

import (
	"reflect"
	"testing"
	"time"
)

var scheduleStart = time.Date(2026, time.December, 15, 0, 0, 0, 0, time.UTC)

func principals(rows []Row) []int64 {
	out := make([]int64, len(rows))
	for i, r := range rows {
		out[i] = r.Principal
	}
	return out
}

func interests(rows []Row) []int64 {
	out := make([]int64, len(rows))
	for i, r := range rows {
		out[i] = r.Interest
	}
	return out
}

func sum(xs []int64) int64 {
	var s int64
	for _, x := range xs {
		s += x
	}
	return s
}

func TestBuildScheduleNone(t *testing.T) {
	rows := BuildSchedule(1_000_000, 3, MethodNone, 0, scheduleStart)
	if got, want := principals(rows), []int64{333_333, 333_333, 333_334}; !reflect.DeepEqual(got, want) {
		t.Fatalf("principal = %v, want %v", got, want)
	}
	if got := sum(interests(rows)); got != 0 {
		t.Fatalf("interest = %d, want 0", got)
	}
	due := DueMonths(scheduleStart, 3)
	for i, r := range rows {
		if r.Seq != i+1 || !r.Due.Equal(due[i]) {
			t.Fatalf("row %d: seq=%d due=%v", i, r.Seq, r.Due)
		}
	}
}

func TestBuildScheduleFlat(t *testing.T) {
	rows := BuildSchedule(12_000_000, 12, MethodFlat, 1200, scheduleStart)
	for i, r := range rows {
		if r.Principal != 1_000_000 || r.Interest != 120_000 || r.Total() != 1_120_000 {
			t.Fatalf("row %d = %+v", i, r)
		}
	}

	rows = BuildSchedule(1_000_000, 3, MethodFlat, 1200, scheduleStart)
	if got := sum(interests(rows)); got != 30_000 {
		t.Fatalf("total interest = %d, want 30000", got)
	}
	if got, want := interests(rows), []int64{10_000, 10_000, 10_000}; !reflect.DeepEqual(got, want) {
		t.Fatalf("interest = %v, want %v", got, want)
	}
}

func TestBuildScheduleFlatRemainderOnLast(t *testing.T) {
	rows := BuildSchedule(1_000_000, 1, MethodFlat, 1250, scheduleStart)
	if len(rows) != 1 || rows[0].Interest != 10_417 || rows[0].Principal != 1_000_000 {
		t.Fatalf("rows = %+v", rows)
	}

	rows = BuildSchedule(1_000_000, 3, MethodFlat, 1250, scheduleStart)
	if got := sum(interests(rows)); got != 31_250 {
		t.Fatalf("total interest = %d, want 31250", got)
	}
	if rows[0].Interest != 10_416 || rows[2].Interest != 10_418 {
		t.Fatalf("interest = %v, remainder must land on the last row", interests(rows))
	}
}

func TestBuildScheduleAnnuity(t *testing.T) {
	rows := BuildSchedule(12_000_000, 12, MethodAnnuity, 1200, scheduleStart)
	if len(rows) != 12 {
		t.Fatalf("len = %d", len(rows))
	}
	if rows[0].Principal != 946_185 || rows[0].Interest != 120_000 {
		t.Fatalf("row 1 = %+v", rows[0])
	}
	for i := 0; i < 11; i++ {
		if rows[i].Total() != 1_066_185 {
			t.Fatalf("row %d total = %d, want 1066185", i+1, rows[i].Total())
		}
	}
	if got := sum(principals(rows)); got != 12_000_000 {
		t.Fatalf("principal sum = %d", got)
	}
}

func TestBuildScheduleZeroRateFallsBackToNone(t *testing.T) {
	want := BuildSchedule(1_000_000, 3, MethodNone, 0, scheduleStart)
	for _, m := range []Method{MethodAnnuity, MethodFlat} {
		rows := BuildSchedule(1_000_000, 3, m, 0, scheduleStart)
		if !reflect.DeepEqual(principals(rows), principals(want)) || sum(interests(rows)) != 0 {
			t.Fatalf("%s: rows = %+v", m, rows)
		}
	}
}

func TestBuildScheduleInvalid(t *testing.T) {
	cases := []struct {
		principal int64
		tenor     int
	}{{1_000_000, 0}, {0, 3}, {2, 3}}
	for _, c := range cases {
		if rows := BuildSchedule(c.principal, c.tenor, MethodNone, 0, scheduleStart); rows != nil {
			t.Fatalf("(%d,%d) = %v, want nil", c.principal, c.tenor, rows)
		}
	}
}

func TestMethodValid(t *testing.T) {
	for _, m := range []Method{MethodNone, MethodFlat, MethodAnnuity} {
		if !m.Valid() {
			t.Fatalf("%s should be valid", m)
		}
	}
	if Method("X").Valid() {
		t.Fatal("unknown method must be invalid")
	}
}
