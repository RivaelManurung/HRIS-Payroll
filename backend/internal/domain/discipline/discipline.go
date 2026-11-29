package discipline

import (
	"errors"
	"time"
)

type Kind string

const (
	Verbal Kind = "verbal"
	SP1    Kind = "sp1"
	SP2    Kind = "sp2"
	SP3    Kind = "sp3"
)

// ValidUntil adds months and clamps to the last day of the target month.
func ValidUntil(issued time.Time, months int) time.Time {
	target := time.Date(issued.Year(), issued.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	last := time.Date(target.Year(), target.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	day := issued.Day()
	if day > last {
		day = last
	}
	return time.Date(target.Year(), target.Month(), day, 0, 0, 0, 0, time.UTC)
}

func has(list []Kind, k Kind) bool {
	for _, x := range list {
		if x == k {
			return true
		}
	}
	return false
}

// CheckEscalation requires the previous level to be active before the next is issued, when the tenant asks for it.
func CheckEscalation(kind Kind, active []Kind, require bool) error {
	switch kind {
	case Verbal, SP1:
		return nil
	case SP2:
		if require && !has(active, SP1) {
			return errors.New("SP2 hanya dapat diterbitkan setelah SP1 yang masih berlaku")
		}
		return nil
	case SP3:
		if require && !has(active, SP2) {
			return errors.New("SP3 hanya dapat diterbitkan setelah SP2 yang masih berlaku")
		}
		return nil
	}
	return errors.New("Jenis tindakan tidak dikenal")
}
