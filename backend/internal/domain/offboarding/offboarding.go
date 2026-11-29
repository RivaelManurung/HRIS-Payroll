package offboarding

import (
	"errors"
	"fmt"
	"math"
	"time"
)

// CanComplete lists what must be settled before an employee can be deactivated.
func CanComplete(openTasks, scheduledLoanInstallments int, isLastAdminCandidate bool, activeAdmins int) error {
	switch {
	case openTasks > 0:
		return fmt.Errorf("Masih ada %d tugas checklist yang belum selesai", openTasks)
	case scheduledLoanInstallments > 0:
		return fmt.Errorf("Masih ada %d cicilan pinjaman terjadwal. Lunasi atau hapuskan sisa pinjaman terlebih dahulu.", scheduledLoanInstallments)
	case isLastAdminCandidate && activeAdmins <= 1:
		return errors.New("Akun Super Admin terakhir tidak dapat dinonaktifkan")
	}
	return nil
}

// LeavePayout suggests the cash value of unused leave: daily rate (salary / divisor) times days.
func LeavePayout(baseSalary int64, divisor int, days float64) int64 {
	if baseSalary <= 0 || divisor <= 0 || days <= 0 {
		return 0
	}
	return int64(math.Round(float64(baseSalary) / float64(divisor) * days))
}

// SeveranceResult holds the complete statutory severance calculation per PP 35/2021.
type SeveranceResult struct {
	ServiceYears       int     `json:"service_years"`
	ServiceMonths      int     `json:"service_months"`
	WageBasis          int64   `json:"wage_basis"`
	UPStandardMonths   int     `json:"up_standard_months"`
	UPMultiplier       float64 `json:"up_multiplier"`
	UPAmount           int64   `json:"up_amount"`
	UPMKStandardMonths int     `json:"upmk_standard_months"`
	UPMKMultiplier     float64 `json:"upmk_multiplier"`
	UPMKAmount         int64   `json:"upmk_amount"`
	UPHAmount          int64   `json:"uph_amount"`
	LeavePayoutAmount  int64   `json:"leave_payout_amount"`
	CompensationAmount int64   `json:"compensation_amount"` // Uang Kompensasi PKWT (Pasal 15 PP 35/2021)
	TotalSeverance     int64   `json:"total_severance"`
	ReasonDescription  string  `json:"reason_description"`
}

// CalculateSeverance calculates Indonesian statutory severance pay pursuant to PP 35/2021.
func CalculateSeverance(wageBasis int64, joinDate, lastDay time.Time, reason string, unusedLeaveDays float64, leaveDivisor int) SeveranceResult {
	res := SeveranceResult{WageBasis: wageBasis}
	if wageBasis <= 0 || lastDay.Before(joinDate) {
		return res
	}

	// Calculate total service in months and years accurately by calendar
	years := lastDay.Year() - joinDate.Year()
	months := int(lastDay.Month()) - int(joinDate.Month())
	totalMonths := years*12 + months
	if lastDay.Day() < joinDate.Day() {
		totalMonths--
	}
	if totalMonths < 0 {
		totalMonths = 0
	}
	res.ServiceMonths = totalMonths
	res.ServiceYears = totalMonths / 12

	// 1. Standard Uang Pesangon (UP) - Pasal 40 ayat (2)
	switch {
	case res.ServiceYears < 1:
		res.UPStandardMonths = 1
	case res.ServiceYears < 2:
		res.UPStandardMonths = 2
	case res.ServiceYears < 3:
		res.UPStandardMonths = 3
	case res.ServiceYears < 4:
		res.UPStandardMonths = 4
	case res.ServiceYears < 5:
		res.UPStandardMonths = 5
	case res.ServiceYears < 6:
		res.UPStandardMonths = 6
	case res.ServiceYears < 7:
		res.UPStandardMonths = 7
	case res.ServiceYears < 8:
		res.UPStandardMonths = 8
	default:
		res.UPStandardMonths = 9
	}

	// 2. Standard Uang Penghargaan Masa Kerja (UPMK) - Pasal 40 ayat (3)
	switch {
	case res.ServiceYears < 3:
		res.UPMKStandardMonths = 0
	case res.ServiceYears < 6:
		res.UPMKStandardMonths = 2
	case res.ServiceYears < 9:
		res.UPMKStandardMonths = 3
	case res.ServiceYears < 12:
		res.UPMKStandardMonths = 4
	case res.ServiceYears < 15:
		res.UPMKStandardMonths = 5
	case res.ServiceYears < 18:
		res.UPMKStandardMonths = 6
	case res.ServiceYears < 21:
		res.UPMKStandardMonths = 7
	case res.ServiceYears < 24:
		res.UPMKStandardMonths = 8
	default:
		res.UPMKStandardMonths = 10
	}

	// 3. Multiplier by termination reason - Pasal 43 - 52
	switch reason {
	case "resign":
		res.ReasonDescription = "Pengunduran diri atas kemauan sendiri (Pasal 48 PP 35/2021)"
		res.UPMultiplier = 0.0
		res.UPMKMultiplier = 0.0

	case "contract_end":
		res.ReasonDescription = "Berakhirnya jangka waktu perjanjian kerja PKWT (Pasal 15 PP 35/2021)"
		res.UPMultiplier = 0.0
		res.UPMKMultiplier = 0.0
		// Kompensasi PKWT = (Masa Kerja dalam bulan / 12) * Upah 1 bulan
		if totalMonths >= 1 {
			res.CompensationAmount = int64(math.Round(float64(totalMonths) / 12.0 * float64(wageBasis)))
		}

	case "termination", "sp3":
		res.ReasonDescription = "Pelanggaran perjanjian kerja setelah SP3 (Pasal 52 ayat 1 PP 35/2021)"
		res.UPMultiplier = 0.5
		res.UPMKMultiplier = 1.0

	case "efficiency_loss", "efisiensi":
		res.ReasonDescription = "Efisiensi karena perusahaan mengalami kerugian (Pasal 43 ayat 1 PP 35/2021)"
		res.UPMultiplier = 0.5
		res.UPMKMultiplier = 1.0

	case "retirement", "pensiun":
		res.ReasonDescription = "Mencapai usia pensiun (Pasal 56 PP 35/2021)"
		res.UPMultiplier = 1.75
		res.UPMKMultiplier = 1.0

	case "deceased", "meninggal":
		res.ReasonDescription = "Pekerja meninggal dunia (Pasal 57 PP 35/2021)"
		res.UPMultiplier = 2.0
		res.UPMKMultiplier = 1.0

	default:
		res.ReasonDescription = "Pemutusan Hubungan Kerja Standar"
		res.UPMultiplier = 1.0
		res.UPMKMultiplier = 1.0
	}

	res.UPAmount = int64(math.Round(float64(res.UPStandardMonths) * res.UPMultiplier * float64(wageBasis)))
	res.UPMKAmount = int64(math.Round(float64(res.UPMKStandardMonths) * res.UPMKMultiplier * float64(wageBasis)))

	// 4. UPH: Unused leave payout
	res.LeavePayoutAmount = LeavePayout(wageBasis, leaveDivisor, unusedLeaveDays)
	res.UPHAmount = res.LeavePayoutAmount

	// 5. Total
	res.TotalSeverance = res.UPAmount + res.UPMKAmount + res.UPHAmount + res.CompensationAmount
	return res
}
