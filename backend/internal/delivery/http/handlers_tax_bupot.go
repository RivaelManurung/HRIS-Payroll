package http

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"sistem-payroll/backend/internal/domain/payroll"
	"sistem-payroll/backend/internal/domain/tax"
	"sistem-payroll/backend/internal/infrastructure/auth"
	"sistem-payroll/backend/internal/infrastructure/pdf"
	"sistem-payroll/backend/internal/infrastructure/security"
)

// HandleTax1721A1 generates statutory Form 1721-A1 PDF for an employee's annual tax
func (s *Server) HandleTax1721A1(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	empID := r.URL.Query().Get("employee_id")
	if empID == "" {
		writeError(w, http.StatusBadRequest, "Parameter employee_id wajib diisi")
		return
	}

	yearStr := r.URL.Query().Get("year")
	year, err := strconv.Atoi(yearStr)
	if err != nil || year < 2000 || year > 2100 {
		year = time.Now().Year()
	}

	// 1. Load Company Profile
	comp, err := s.loadCompany(claims.CompanyID)
	if err != nil {
		writeError(w, http.StatusNotFound, "Perusahaan tidak ditemukan")
		return
	}

	// 2. Load employee & payroll data for the year
	rows, err := s.DB.Query(`
		SELECT es.name, COALESCE(es.job_title, ''), es.ptkp_status, COALESCE(es.npwp, ''),
		       COALESCE(ep.gender, ''), COALESCE(ep.address, ''), COALESCE(ep.nik_enc, ''),
		       pp.month, pi.result_snapshot
		FROM payroll_items pi
		JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id
		JOIN payroll_runs pr ON pr.id = pi.run_id
		JOIN payroll_periods pp ON pp.id = pr.period_id
		LEFT JOIN employee_profiles ep ON ep.company_id = pp.company_id AND ep.employee_external_id = es.employee_external_id
		WHERE pp.company_id = $1 AND pp.year = $2 AND es.employee_external_id = $3
		ORDER BY pp.month ASC`, claims.CompanyID, year, empID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat data payroll karyawan")
		return
	}
	defer rows.Close()

	var (
		empName, jobTitle, ptkpStatus, empNPWP string
		gender, empAddress, nikEnc             string
		minMonth, maxMonth                     int
		hasData                                bool
		sumBase, sumAllowances, sumOvertime    int64
		sumBonus, sumGross, sumOccFee          int64
		sumPension, sumTaxWithheld             int64
		sumEmployerInsurance                   int64
		lastResult                             payroll.CalculationResult
	)

	for rows.Next() {
		hasData = true
		var month int
		var snapJSON []byte
		if err := rows.Scan(&empName, &jobTitle, &ptkpStatus, &empNPWP, &gender, &empAddress, &nikEnc, &month, &snapJSON); err != nil {
			internalError(w, r, err)
			return
		}
		if minMonth == 0 || month < minMonth {
			minMonth = month
		}
		if month > maxMonth {
			maxMonth = month
		}

		var cr payroll.CalculationResult
		if err := json.Unmarshal(snapJSON, &cr); err == nil {
			lastResult = cr
			sumBase += cr.BaseSalary
			sumAllowances += cr.FixedAllowancesTotal + cr.VariableAllowancesTotal
			sumOvertime += cr.OvertimeAmount
			sumBonus += cr.BonusAmount + cr.KpiBonusAmount
			sumGross += cr.GrossIncome

			// Employer insurance (JKK + JKM + BPJS Kes employer)
			sumEmployerInsurance += cr.BPJSResult.JKKEmployer + cr.BPJSResult.JKMEmployer + cr.BPJSResult.KesehatanEmployer
			// Pension deductions (JHT employee + JP employee)
			sumPension += cr.BPJSResult.JHTEmployee + cr.BPJSResult.JPEmployee
			sumTaxWithheld += cr.TaxResult.TaxAmount
		}
	}

	if err := rows.Err(); err != nil {
		internalError(w, r, err)
		return
	}
	if !hasData {
		writeError(w, http.StatusNotFound, fmt.Sprintf("Belum ada hasil payroll karyawan %s pada tahun %d, sehingga bukti potong tidak dapat dibuat", empID, year))
		return
	}
	nik := security.Reveal(nikEnc)
	var missingFields []string
	if nik == "" {
		missingFields = append(missingFields, "NIK")
	}
	if gender == "" {
		missingFields = append(missingFields, "jenis kelamin")
	}
	if len(missingFields) > 0 {
		writeError(w, http.StatusUnprocessableEntity, fmt.Sprintf("Bukti potong tidak dapat dibuat: profil %s (%s) belum memuat %s. Lengkapi profil karyawan terlebih dahulu.", empName, empID, strings.Join(missingFields, ", ")))
		return
	}

	rs, err := loadRuleSetsOn(s.DB, time.Date(year, time.Month(maxMonth)+1, 0, 0, 0, 0, 0, time.UTC))
	if err != nil {
		rulesError(w, r, err)
		return
	}
	monthsCount := maxMonth - minMonth + 1
	if monthsCount <= 0 {
		monthsCount = 12
	}
	sumOccFee = rs.Occupational.Deduction(sumGross, monthsCount)

	totalDeductions := sumOccFee + sumPension
	netIncome := sumGross - totalDeductions
	if netIncome < 0 {
		netIncome = 0
	}
	ptkpVal, ok := rs.PTKP[ptkpStatus]
	if !ok || ptkpVal <= 0 {
		writeError(w, http.StatusUnprocessableEntity, (&tax.UnknownPTKPError{Employee: empName, Status: ptkpStatus}).Error())
		return
	}

	pkp := netIncome - ptkpVal
	if pkp < 0 {
		pkp = 0
	}
	// Round down to thousands
	pkp = (pkp / 1000) * 1000

	annualTaxOwed := sumTaxWithheld
	if lastResult.TaxResult.Method == "DECEMBER_RECONCILIATION" && lastResult.TaxResult.TaxAnnualTotal > 0 {
		annualTaxOwed = lastResult.TaxResult.TaxAnnualTotal
	}

	tx, err := s.DB.Begin()
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer tx.Rollback()
	seq, err := issueDocumentNumber(tx, claims.CompanyID, docKindA1, year, empID, claims.UserID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if err := RecordAuditLogTx(tx, claims.UserID, "DOWNLOAD_1721_A1", "EmployeeSnapshot", empID, map[string]interface{}{"year": year, "number": seq, "rules": rs.versionLabel()}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		internalError(w, r, err)
		return
	}

	data := pdf.Form1721A1Data{
		TaxYear:           year,
		PeriodStartMonth:  minMonth,
		PeriodEndMonth:    maxMonth,
		BupotNumber:       fmt.Sprintf("1.1-12.%02d-%07d", year%100, seq),
		CompanyNPWP:       comp.NPWP,
		CompanyName:       comp.LegalName,
		CompanyAddress:    comp.Address + ", " + comp.City,
		EmployeeNIK:       nik,
		EmployeeNPWP:      security.Reveal(empNPWP),
		EmployeeName:      empName,
		EmployeeAddress:   empAddress,
		Gender:            gender,
		PTKPStatus:        ptkpStatus,
		JobTitle:          jobTitle,
		BaseSalary:        sumBase,
		Allowances:        sumAllowances,
		Overtime:          sumOvertime,
		InsuranceEmployer: sumEmployerInsurance,
		BonusTHR:          sumBonus,
		GrossIncome:       sumGross + sumEmployerInsurance,
		OccupationalFee:   sumOccFee,
		PensionDeduction:  sumPension,
		TotalDeductions:   totalDeductions,
		NetIncome:         netIncome,
		PTKPAmount:        ptkpVal,
		TaxableIncomePKP:  pkp,
		AnnualPPh21Owed:   annualTaxOwed,
		PPh21Withheld:     sumTaxWithheld,
		SignedCity:        comp.City,
		SignedDate:        time.Now().Format("02-01-2006"),
		SignerName:        comp.LegalName,
		SignerNPWP:        comp.NPWP,
	}

	pdfBytes, err := pdf.GenerateForm1721A1(data)
	if err != nil {
		internalError(w, r, err)
		return
	}

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"1721_A1_%s_%d.pdf\"", empID, year))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdfBytes)
}

// HandleTaxBPA1 generates monthly withholding slip (Form 1721-VIII) PDF
func (s *Server) HandleTaxBPA1(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	empID := r.URL.Query().Get("employee_id")
	periodID := r.URL.Query().Get("period")
	if empID == "" || periodID == "" {
		writeError(w, http.StatusBadRequest, "Parameter employee_id dan period wajib diisi")
		return
	}
	taxYear := today().Year()
	if v := r.URL.Query().Get("year"); v != "" {
		y, err := strconv.Atoi(v)
		if err != nil || y < 2000 || y > 2100 {
			writeError(w, http.StatusBadRequest, "Tahun pajak tidak valid")
			return
		}
		taxYear = y
	}

	comp, err := s.loadCompany(claims.CompanyID)
	if err != nil {
		writeError(w, http.StatusNotFound, "Perusahaan tidak ditemukan")
		return
	}

	var (
		empName, jobTitle, ptkpStatus, empNPWP, nikEnc string
		month, year                                    int
		snapJSON                                       []byte
	)

	err = s.DB.QueryRow(`
		SELECT es.name, COALESCE(es.job_title, ''), es.ptkp_status, COALESCE(es.npwp, ''), COALESCE(ep.nik_enc, ''),
		       pp.month, pp.year, pi.result_snapshot
		FROM payroll_items pi
		JOIN employee_snapshots es ON es.id = pi.employee_snapshot_id
		JOIN payroll_runs pr ON pr.id = pi.run_id
		JOIN payroll_periods pp ON pp.id = pr.period_id
		LEFT JOIN employee_profiles ep ON ep.company_id = pp.company_id AND ep.employee_external_id = es.employee_external_id
		WHERE pp.company_id = $1 AND (pp.id::text = $2 OR (pp.month::text = $2 AND pp.year = $4)) AND es.employee_external_id = $3
		ORDER BY pr.run_at DESC LIMIT 1`,
		claims.CompanyID, periodID, empID, taxYear).Scan(&empName, &jobTitle, &ptkpStatus, &empNPWP, &nikEnc, &month, &year, &snapJSON)
	if err != nil {
		writeError(w, http.StatusNotFound, "Data payroll tidak ditemukan untuk periode ini")
		return
	}

	nik := security.Reveal(nikEnc)
	if nik == "" {
		writeError(w, http.StatusUnprocessableEntity, fmt.Sprintf("Bukti potong tidak dapat dibuat: profil %s (%s) belum memuat NIK. Lengkapi profil karyawan terlebih dahulu.", empName, empID))
		return
	}
	var cr payroll.CalculationResult
	_ = json.Unmarshal(snapJSON, &cr)

	data := pdf.FormBPA1Data{
		BupotNumber:    fmt.Sprintf("BP-21.%02d%02d-%s", year%100, month, empID),
		Month:          month,
		Year:           year,
		CompanyName:    comp.LegalName,
		CompanyNPWP:    comp.NPWP,
		CompanyAddress: comp.Address + ", " + comp.City,
		EmployeeID:     empID,
		EmployeeNIK:    nik,
		EmployeeNPWP:   security.Reveal(empNPWP),
		EmployeeName:   empName,
		JobTitle:       jobTitle,
		PTKPStatus:     ptkpStatus,
		TERCategory:    cr.TaxResult.TERCategory,
		TERRate:        cr.TaxResult.TERRate,
		GrossIncome:    cr.GrossIncome,
		TaxAmount:      cr.TaxResult.TaxAmount,
		SignerName:     comp.LegalName,
		SignedCity:     comp.City,
		SignedDate:     today().Format("02-01-2006"),
	}

	pdfBytes, err := pdf.GenerateFormBPA1(data)
	if err != nil {
		internalError(w, r, err)
		return
	}

	if err := RecordAuditLogTx(s.DB, claims.UserID, "DOWNLOAD_BPA1", "EmployeeSnapshot", empID, map[string]interface{}{"period": periodID}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"BPA1_%s_%02d_%d.pdf\"", empID, month, year))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdfBytes)
}

// HandleTaxEBupot generates standard DJP e-Bupot 21/26 CSV
func (s *Server) HandleTaxEBupot(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	periodID := r.URL.Query().Get("period")
	if periodID == "" {
		writeError(w, http.StatusBadRequest, "Parameter period wajib diisi")
		return
	}

	comp, err := s.loadCompany(claims.CompanyID)
	if err != nil {
		writeError(w, http.StatusNotFound, "Perusahaan tidak ditemukan")
		return
	}

	period, rows, code, msg := s.loadReportRows(claims.CompanyID, periodID)
	if code != 0 {
		writeError(w, code, msg)
		return
	}

	if comp.NPWP == "" {
		writeError(w, http.StatusUnprocessableEntity, "Berkas e-Bupot tidak dapat dibuat: NPWP perusahaan belum diisi di profil perusahaan")
		return
	}
	identities, err := loadIdentities(s.DB, claims.CompanyID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	var incomplete []string
	for _, item := range rows {
		if security.Reveal(item.NPWP) == "" && identities[item.Ext].NIK == "" {
			incomplete = append(incomplete, fmt.Sprintf("%s (%s)", item.Name, item.Ext))
		}
	}
	if len(incomplete) > 0 {
		writeError(w, http.StatusUnprocessableEntity, "Berkas e-Bupot tidak dapat dibuat: karyawan berikut belum memiliki NPWP maupun NIK: "+strings.Join(incomplete, ", "))
		return
	}

	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"ebupot21_%04d%02d.csv\"", period.Year, period.Month))

	cw := csv.NewWriter(w)
	// DJP Online e-Bupot 21/26 standard import format
	_ = cw.Write([]string{
		"Masa Pajak", "Tahun Pajak", "Pembetulan", "NPWP Pemotong", "Nama Pemotong",
		"Identitas Penerima (NPWP/NIK)", "Nama Penerima", "Kode Objek Pajak",
		"Jumlah Penghasilan Bruto", "Tarif Pajak (%)", "Jumlah PPh Dipotong", "Metode Potong",
	})

	for _, item := range rows {
		taxRes := item.Calc.TaxResult
		idNum := security.Reveal(item.NPWP)
		if idNum == "" {
			idNum = identities[item.Ext].NIK
		}

		ratePct := fmt.Sprintf("%.2f", taxRes.TERRate*100)
		_ = cw.Write([]string{
			fmt.Sprintf("%02d", period.Month),
			strconv.Itoa(period.Year),
			"0",
			csvSafe(comp.NPWP),
			csvSafe(comp.LegalName),
			csvSafe(idNum),
			csvSafe(item.Name),
			"21-100-01", // Kode Objek Pajak: Pegawai Tetap
			strconv.FormatInt(item.Calc.GrossIncome, 10),
			ratePct,
			strconv.FormatInt(taxRes.TaxAmount, 10),
			taxRes.Method,
		})
	}

	cw.Flush()
	if err := RecordAuditLogTx(s.DB, claims.UserID, "EXPORT_EBUPOT_CSV", "PayrollPeriod", period.ID, map[string]interface{}{"rows": len(rows)}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
}
