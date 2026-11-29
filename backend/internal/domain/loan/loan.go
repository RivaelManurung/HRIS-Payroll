package loan

import (
	"errors"
	"fmt"
	"time"
)

type Limits struct {
	MaxTenorMonths    int
	MaxSalaryMultiple float64 // 0 means no limit
	MaxAmount         int64   // 0 means no limit
}

// Schedule splits the principal into n whole-rupiah installments; the remainder lands on the last one.
func Schedule(principal int64, n int) []int64 {
	if n <= 0 || principal < int64(n) {
		return nil
	}
	base := principal / int64(n)
	out := make([]int64, n)
	for i := range out {
		out[i] = base
	}
	out[n-1] += principal - base*int64(n)
	return out
}

// DueMonths returns the first day of each month an installment falls due, starting at start's month.
func DueMonths(start time.Time, n int) []time.Time {
	first := time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, time.UTC)
	out := make([]time.Time, n)
	for i := range out {
		out[i] = first.AddDate(0, i, 0)
	}
	return out
}

func Validate(principal int64, tenor int, baseSalary int64, limits Limits) error {
	switch {
	case principal < 1:
		return errors.New("Nominal pinjaman harus lebih dari nol")
	case tenor < 1:
		return errors.New("Tenor minimal 1 bulan")
	case limits.MaxTenorMonths > 0 && tenor > limits.MaxTenorMonths:
		return fmt.Errorf("Tenor maksimal %d bulan", limits.MaxTenorMonths)
	case principal < int64(tenor):
		return errors.New("Nominal pinjaman terlalu kecil untuk tenor tersebut")
	case limits.MaxAmount > 0 && principal > limits.MaxAmount:
		return fmt.Errorf("Nominal melebihi batas Rp %d untuk jenis pinjaman ini", limits.MaxAmount)
	case limits.MaxSalaryMultiple > 0 && float64(principal) > float64(baseSalary)*limits.MaxSalaryMultiple:
		return fmt.Errorf("Nominal melebihi batas %.4g kali gaji pokok", limits.MaxSalaryMultiple)
	}
	return nil
}

// ValidateStart keeps the first installment from falling in a month that has already passed.
func ValidateStart(start, today time.Time) error {
	first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	if time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, time.UTC).Before(first) {
		return errors.New("bulan mulai potongan tidak boleh sebelum bulan berjalan")
	}
	return nil
}

// ServiceMonths counts whole months of service on a given day.
func ServiceMonths(joined, on time.Time) int {
	m := (on.Year()-joined.Year())*12 + int(on.Month()) - int(joined.Month())
	if on.Day() < joined.Day() {
		m--
	}
	if m < 0 {
		return 0
	}
	return m
}
