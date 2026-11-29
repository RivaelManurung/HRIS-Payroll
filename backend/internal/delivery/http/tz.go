package http

import (
	"log/slog"
	"time"

	"sistem-payroll/backend/internal/domain/attendance"
)

const defaultCompanyZone = "Asia/Jakarta"

// now is the single source of "current time" for guards; tests replace Server.Clock.
func (s *Server) now() time.Time {
	if s.Clock != nil {
		return s.Clock()
	}
	return time.Now()
}

// companyZone is the zone that decides a company's business dates. An unreadable or invalid stored value falls
// back to Asia/Jakarta and is logged, so attendance keeps working while the data is fixed.
func (s *Server) companyZone(companyID string) *time.Location {
	return companyZoneOn(s.DB, companyID)
}

func companyZoneOn(q execer, companyID string) *time.Location {
	var name string
	if err := q.QueryRow(`SELECT timezone FROM companies WHERE id = $1`, companyID).Scan(&name); err != nil {
		slog.Warn("company timezone unreadable, using default", "company_id", companyID, "error", err)
		name = defaultCompanyZone
	}
	loc, err := attendance.LoadZone(name)
	if err != nil {
		slog.Warn("company timezone invalid, using default", "company_id", companyID, "zone", name)
		loc, _ = attendance.LoadZone(defaultCompanyZone)
	}
	if loc == nil {
		return time.FixedZone("WIB", 7*3600)
	}
	return loc
}

// businessDate is the company's calendar date at instant t, held as UTC midnight like every date in this package.
func businessDate(t time.Time, loc *time.Location) time.Time { return attendance.WorkDate(t, loc) }
