package attendance

import (
	"errors"
	"fmt"
	"time"
)

const (
	StatusPresent = "present"
	StatusLate    = "late"
	StatusLeave   = "leave"
	StatusAbsent  = "absent"
	StatusOff     = "off"
	StatusPending = "pending"
)

// LateMinutes counts from the shift start once the grace period has been exceeded.
func LateMinutes(clockInMin, startMin, graceMin int) int {
	if clockInMin <= startMin+graceMin {
		return 0
	}
	return clockInMin - startMin
}

func EarlyLeaveMinutes(clockOutMin, endMin int) int {
	if clockOutMin >= endMin {
		return 0
	}
	return endMin - clockOutMin
}

func Status(workday, onLeave, clockedIn bool, lateMinutes int, dayOver bool) string {
	switch {
	case clockedIn && lateMinutes > 0:
		return StatusLate
	case clockedIn:
		return StatusPresent
	case onLeave:
		return StatusLeave
	case !workday:
		return StatusOff
	case dayOver:
		return StatusAbsent
	}
	return StatusPending
}

func MinutesOfDay(t time.Time, loc *time.Location) int {
	l := t.In(loc)
	return l.Hour()*60 + l.Minute()
}

func WorkedMinutes(in, out time.Time) int {
	if !out.After(in) {
		return 0
	}
	return int(out.Sub(in).Minutes())
}

// ParseClock reads "HH:MM" into minutes after midnight.
func ParseClock(s string) (int, error) {
	var h, m int
	if _, err := fmt.Sscanf(s, "%02d:%02d", &h, &m); err != nil || len(s) != 5 || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, errors.New("Jam harus berformat HH:MM")
	}
	return h*60 + m, nil
}

// CountAbsent counts workdays on or after the join date with neither a clock-in nor approved leave.
func CountAbsent(workdays []time.Time, joined time.Time, clockedIn map[string]bool, onLeave func(time.Time) bool) int {
	n := 0
	for _, d := range workdays {
		if d.Before(joined) || clockedIn[d.Format("2006-01-02")] || onLeave(d) {
			continue
		}
		n++
	}
	return n
}
