package syncadapter

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

type EmployeeRecord struct {
	EmployeeExternalID    string `json:"employee_external_id"`
	Name                  string `json:"name"`
	JobTitle              string `json:"job_title"`
	Department            string `json:"department"`
	ManagerExternalID     string `json:"manager_external_id"`
	JoinDate              string `json:"join_date"`         // YYYY-MM-DD
	EmploymentStatus      string `json:"employment_status"` // permanent, contract, daily
	WorkEmail             string `json:"work_email"`
	NPWP                  string `json:"npwp"`
	PTKPStatus            string `json:"ptkp_status"` // TK/0..TK/3, K/0..K/3
	BPJSKetenagakerjaanNo string `json:"bpjs_ketenagakerjaan_no"`
	BPJSKesehatanNo       string `json:"bpjs_kesehatan_no"`
	BankName              string `json:"bank_name"`
	BankAccountNo         string `json:"bank_account_no"`
	BankAccountHolder     string `json:"bank_account_holder"`
	BaseSalary            int64  `json:"base_salary"`
}

type SyncDiff struct {
	TotalSourceRows  int              `json:"total_source_rows"`
	NewJoiners       []EmployeeRecord `json:"new_joiners"`
	Leavers          []EmployeeRecord `json:"leavers"`
	UpdatedEmployees []EmployeeRecord `json:"updated_employees"`
	UnchangedCount   int              `json:"unchanged_count"`
	ValidationErrors []string         `json:"validation_errors"`
}

type EmployeeSource interface {
	FetchEmployees() ([]EmployeeRecord, []string, error)
}

// CsvEmployeeSource parses CSV/Excel source data
type CsvEmployeeSource struct {
	Data []byte
	Ext  string // ".csv" or ".xlsx"
}

var ptkpRegex = regexp.MustCompile(`^(TK/[0-3]|K/[0-3])$`)

// Validate checks required fields and formats
func (r *EmployeeRecord) Validate(rowIdx int) []string {
	var errs []string
	if strings.TrimSpace(r.EmployeeExternalID) == "" {
		errs = append(errs, fmt.Sprintf("Baris %d: ID Karyawan (employee_external_id) wajib diisi", rowIdx))
	}
	if strings.TrimSpace(r.Name) == "" {
		errs = append(errs, fmt.Sprintf("Baris %d: Nama lengkap wajib diisi", rowIdx))
	}
	if strings.TrimSpace(r.WorkEmail) == "" || !strings.Contains(r.WorkEmail, "@") {
		errs = append(errs, fmt.Sprintf("Baris %d: Email kantor '%s' tidak valid", rowIdx, r.WorkEmail))
	}
	if !ptkpRegex.MatchString(strings.ToUpper(strings.TrimSpace(r.PTKPStatus))) {
		errs = append(errs, fmt.Sprintf("Baris %d: Status PTKP '%s' tidak valid (harus TK/0..3 atau K/0..3)", rowIdx, r.PTKPStatus))
	}
	if _, err := time.Parse("2006-01-02", strings.TrimSpace(r.JoinDate)); err != nil {
		errs = append(errs, fmt.Sprintf("Baris %d: Tanggal bergabung '%s' harus berformat YYYY-MM-DD", rowIdx, r.JoinDate))
	}
	return errs
}

func (s *CsvEmployeeSource) FetchEmployees() ([]EmployeeRecord, []string, error) {
	if len(s.Data) == 0 {
		return nil, nil, errors.New("data file kosong")
	}

	if s.Ext == ".xlsx" || s.Ext == ".xls" {
		return parseExcel(s.Data)
	}
	return parseCSV(s.Data)
}

func parseCSV(data []byte) ([]EmployeeRecord, []string, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.TrimLeadingSpace = true

	rows, err := reader.ReadAll()
	if err != nil {
		return nil, nil, err
	}
	if len(rows) < 2 {
		return nil, nil, errors.New("file CSV harus memiliki header dan minimal 1 baris data")
	}

	return processRows(rows)
}

func parseExcel(data []byte) ([]EmployeeRecord, []string, error) {
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, nil, errors.New("tidak ada sheet dalam file Excel")
	}

	rows, err := f.GetRows(sheets[0])
	if err != nil {
		return nil, nil, err
	}
	if len(rows) < 2 {
		return nil, nil, errors.New("file Excel harus memiliki header dan minimal 1 baris data")
	}

	return processRows(rows)
}

func processRows(rows [][]string) ([]EmployeeRecord, []string, error) {
	header := rows[0]
	colMap := make(map[string]int)
	for i, col := range header {
		clean := strings.ToLower(strings.TrimSpace(col))
		clean = strings.ReplaceAll(clean, " ", "_")
		colMap[clean] = i
	}

	getVal := func(row []string, key string) string {
		idx, ok := colMap[key]
		if !ok || idx >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[idx])
	}

	var records []EmployeeRecord
	var validationErrors []string

	for i := 1; i < len(rows); i++ {
		row := rows[i]
		if len(row) == 0 || (len(row) == 1 && strings.TrimSpace(row[0]) == "") {
			continue
		}

		salaryStr := getVal(row, "base_salary")
		var salary int64
		if salaryStr != "" {
			s := strings.ReplaceAll(salaryStr, ",", "")
			s = strings.ReplaceAll(s, ".", "")
			salary, _ = strconv.ParseInt(s, 10, 64)
		}

		rec := EmployeeRecord{
			EmployeeExternalID:    getVal(row, "employee_external_id"),
			Name:                  getVal(row, "name"),
			JobTitle:              getVal(row, "job_title"),
			Department:            getVal(row, "department"),
			ManagerExternalID:     getVal(row, "manager_external_id"),
			JoinDate:              getVal(row, "join_date"),
			EmploymentStatus:      getVal(row, "employment_status"),
			WorkEmail:             getVal(row, "work_email"),
			NPWP:                  getVal(row, "npwp"),
			PTKPStatus:            strings.ToUpper(getVal(row, "ptkp_status")),
			BPJSKetenagakerjaanNo: getVal(row, "bpjs_ketenagakerjaan_no"),
			BPJSKesehatanNo:       getVal(row, "bpjs_kesehatan_no"),
			BankName:              getVal(row, "bank_name"),
			BankAccountNo:         getVal(row, "bank_account_no"),
			BankAccountHolder:     getVal(row, "bank_account_holder"),
			BaseSalary:            salary,
		}

		errs := rec.Validate(i + 1)
		if len(errs) > 0 {
			validationErrors = append(validationErrors, errs...)
		}
		records = append(records, rec)
	}

	return records, validationErrors, nil
}

// ApiEmployeeSource is the placeholder for an external HR/master system client.
type ApiEmployeeSource struct {
	BaseURL string
	APIKey  string
}

// FetchEmployees is not implemented: no external HR API integration exists, and returning sample people would import
// fabricated employees and salaries.
func (s *ApiEmployeeSource) FetchEmployees() ([]EmployeeRecord, []string, error) {
	return nil, nil, errors.New("integrasi API sistem HR eksternal belum dikonfigurasi")
}

// GenerateDiff computes diffs between incoming source data and existing snapshots
func GenerateDiff(existing []EmployeeRecord, incoming []EmployeeRecord) SyncDiff {
	existMap := make(map[string]EmployeeRecord)
	for _, e := range existing {
		existMap[e.EmployeeExternalID] = e
	}

	incomingMap := make(map[string]EmployeeRecord)
	var newJoiners []EmployeeRecord
	var updated []EmployeeRecord
	var unchanged int

	for _, inc := range incoming {
		incomingMap[inc.EmployeeExternalID] = inc
		old, exists := existMap[inc.EmployeeExternalID]
		if !exists {
			newJoiners = append(newJoiners, inc)
		} else {
			// Check if details changed
			if old.Department != inc.Department ||
				old.JobTitle != inc.JobTitle ||
				old.ManagerExternalID != inc.ManagerExternalID ||
				old.PTKPStatus != inc.PTKPStatus ||
				old.BaseSalary != inc.BaseSalary ||
				old.BankAccountNo != inc.BankAccountNo {
				updated = append(updated, inc)
			} else {
				unchanged++
			}
		}
	}

	var leavers []EmployeeRecord
	for extID, old := range existMap {
		if _, stillPresent := incomingMap[extID]; !stillPresent {
			leavers = append(leavers, old)
		}
	}

	return SyncDiff{
		TotalSourceRows:  len(incoming),
		NewJoiners:       newJoiners,
		Leavers:          leavers,
		UpdatedEmployees: updated,
		UnchangedCount:   unchanged,
	}
}
