package contract

import (
	"errors"
	"fmt"
	"time"
)

type Type string

const (
	PKWT      Type = "pkwt"
	PKWTT     Type = "pkwtt"
	Probation Type = "probation"
	Intern    Type = "intern"
)

type Limits struct {
	PKWTMaxMonths      int
	ProbationMaxMonths int
}

func addMonths(t time.Time, n int) time.Time { return t.AddDate(0, n, 0) }

// Validate checks the type against its dates and tenant limits.
func Validate(kind Type, start time.Time, end *time.Time, limits Limits) error {
	if end != nil && end.Before(start) {
		return errors.New("Tanggal berakhir tidak boleh sebelum tanggal mulai")
	}
	switch kind {
	case PKWTT:
		if end != nil {
			return errors.New("PKWTT tidak memiliki tanggal berakhir")
		}
	case PKWT:
		if end == nil {
			return errors.New("PKWT wajib memiliki tanggal berakhir")
		}
		if limits.PKWTMaxMonths > 0 && end.After(addMonths(start, limits.PKWTMaxMonths)) {
			return fmt.Errorf("PKWT maksimal %d bulan", limits.PKWTMaxMonths)
		}
	case Probation:
		if end == nil {
			return errors.New("Masa percobaan wajib memiliki tanggal berakhir")
		}
		if limits.ProbationMaxMonths > 0 && end.After(addMonths(start, limits.ProbationMaxMonths)) {
			return fmt.Errorf("Masa percobaan maksimal %d bulan", limits.ProbationMaxMonths)
		}
	case Intern:
		if end == nil {
			return errors.New("Magang wajib memiliki tanggal berakhir")
		}
	default:
		return errors.New("Jenis kontrak tidak dikenal")
	}
	return nil
}

// Overlaps reports whether two date ranges share a day; a nil end means open-ended.
func Overlaps(aStart time.Time, aEnd *time.Time, bStart time.Time, bEnd *time.Time) bool {
	aBeforeBEnds := bEnd == nil || !aStart.After(*bEnd)
	bBeforeAEnds := aEnd == nil || !bStart.After(*aEnd)
	return aBeforeBEnds && bBeforeAEnds
}

// DaysLeft counts days from today to the end date; ok is false for open-ended contracts.
func DaysLeft(end *time.Time, today time.Time) (int, bool) {
	if end == nil {
		return 0, false
	}
	return int(end.Sub(today).Hours() / 24), true
}

// EmploymentStatus is the employee status implied by a contract type.
func EmploymentStatus(kind Type) string {
	switch kind {
	case PKWTT:
		return "permanent"
	case Probation:
		return "probation"
	case Intern:
		return "intern"
	}
	return "contract"
}
