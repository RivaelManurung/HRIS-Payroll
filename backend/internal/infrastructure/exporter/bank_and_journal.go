package exporter

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"strconv"
)

type BankTransferItem struct {
	EmployeeExternalID string
	EmployeeName       string
	BankName           string
	AccountNumber      string
	AccountHolder      string
	Amount             int64
	Description        string
}

// ErrDebitAccountMissing means a Mandiri file was requested before the company set its source account.
var ErrDebitAccountMissing = errors.New("rekening debit perusahaan belum diisi")

// GenerateBankTransferCSV generates bank transfer instructions compatible with corporate banking portals.
// debitAccount is the company's source account; only the Mandiri layout carries it.
func GenerateBankTransferCSV(bankType, debitAccount string, items []BankTransferItem) ([]byte, error) {
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)

	switch bankType {
	case "BCA":
		// BCA Payroll CSV format
		_ = writer.Write([]string{"RECEIVER_ACCOUNT", "RECEIVER_NAME", "AMOUNT", "TRANSFER_TYPE", "REMARK"})
		for _, item := range items {
			_ = writer.Write([]string{
				item.AccountNumber,
				item.AccountHolder,
				strconv.FormatInt(item.Amount, 10),
				"PAYROLL",
				item.Description,
			})
		}
	case "MANDIRI":
		if debitAccount == "" {
			return nil, ErrDebitAccountMissing
		}
		// Bank Mandiri MCM CSV format
		_ = writer.Write([]string{"DEBIT_ACC", "BENEFICIARY_ACC", "BENEFICIARY_NAME", "AMOUNT", "CURRENCY", "REMARK"})
		for _, item := range items {
			_ = writer.Write([]string{
				debitAccount,
				item.AccountNumber,
				item.AccountHolder,
				strconv.FormatInt(item.Amount, 10),
				"IDR",
				item.Description,
			})
		}
	default:
		// Generic CSV format
		_ = writer.Write([]string{"EMPLOYEE_ID", "NAME", "BANK", "ACCOUNT_NUMBER", "ACCOUNT_HOLDER", "AMOUNT_IDR", "DESCRIPTION"})
		for _, item := range items {
			_ = writer.Write([]string{
				item.EmployeeExternalID,
				item.EmployeeName,
				item.BankName,
				item.AccountNumber,
				item.AccountHolder,
				strconv.FormatInt(item.Amount, 10),
				item.Description,
			})
		}
	}

	writer.Flush()
	return buf.Bytes(), writer.Error()
}

type JournalSummary struct {
	PeriodName              string
	TotalBaseSalary         int64
	TotalFixedAllowances    int64
	TotalVariableAllowances int64
	TotalOvertime           int64
	TotalBonusAndKPI        int64
	TotalEmployerBPJS       int64
	TotalPPh21              int64
	TotalEmployeeBPJS       int64
	TotalLoanDeductions     int64
	TotalUnpaidLeave        int64
	TotalOtherDeductions    int64
	TotalNonTaxableAllow    int64
	TotalNetPayable         int64
	TotalReimbursement      int64
}

// ErrJournalUnbalanced means the payroll items do not reconcile with the cash paid out.
var ErrJournalUnbalanced = errors.New("jurnal tidak seimbang")

// GenerateCondensedJournalCSV builds the double-entry journal. The bank credit is the net pay actually transferred,
// so a payroll whose items do not add up fails here instead of printing a plugged balance.
func GenerateCondensedJournalCSV(summary JournalSummary) ([]byte, error) {
	salaryExpense := summary.TotalBaseSalary + summary.TotalFixedAllowances + summary.TotalVariableAllowances + summary.TotalOvertime + summary.TotalBonusAndKPI
	bpjsPayable := summary.TotalEmployeeBPJS + summary.TotalEmployerBPJS
	totalDebit := salaryExpense + summary.TotalEmployerBPJS + summary.TotalReimbursement + summary.TotalNonTaxableAllow
	totalCredit := summary.TotalPPh21 + bpjsPayable + summary.TotalLoanDeductions + summary.TotalUnpaidLeave + summary.TotalOtherDeductions + summary.TotalNetPayable
	if totalDebit != totalCredit {
		return nil, fmt.Errorf("%w: debit %d, kredit %d", ErrJournalUnbalanced, totalDebit, totalCredit)
	}

	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	row := func(code, name string, debit, credit int64, note string) {
		_ = writer.Write([]string{"", code, name, strconv.FormatInt(debit, 10), strconv.FormatInt(credit, 10), note})
	}
	_ = writer.Write([]string{"DATE", "ACCOUNT_CODE", "ACCOUNT_NAME", "DEBIT (IDR)", "CREDIT (IDR)", "NOTES"})

	row("510100", "Beban Gaji & Tunjangan", salaryExpense, 0, "Beban Gaji Karyawan "+summary.PeriodName)
	row("510200", "Beban Iuran BPJS Perusahaan", summary.TotalEmployerBPJS, 0, "Iuran BPJS JHT, JP, JKK, JKM, Kes Ditanggung Perusahaan")
	if summary.TotalReimbursement > 0 {
		row("510300", "Beban Klaim Reimbursement", summary.TotalReimbursement, 0, "Penggantian Operasional / Medis Karyawan")
	}
	if summary.TotalNonTaxableAllow > 0 {
		row("510400", "Beban Tunjangan Non-Pajak", summary.TotalNonTaxableAllow, 0, "Tunjangan yang dibayarkan di luar penghasilan kena pajak")
	}

	row("210100", "Hutang PPh Pasal 21", 0, summary.TotalPPh21, "Titipan Pemotongan PPh 21 Karyawan")
	row("210200", "Hutang Iuran BPJS (Karyawan + Perusahaan)", 0, bpjsPayable, "Kewajiban Setor BPJS ke Kas Negara")
	if summary.TotalLoanDeductions > 0 {
		row("110400", "Piutang Karyawan (Cicilan Pinjaman)", 0, summary.TotalLoanDeductions, "Pelunasan Sebagian Pinjaman Karyawan")
	}
	if summary.TotalUnpaidLeave > 0 {
		row("510150", "Potongan Cuti Tidak Berbayar", 0, summary.TotalUnpaidLeave, "Pengurang beban gaji")
	}
	if summary.TotalOtherDeductions > 0 {
		row("210300", "Hutang Potongan Karyawan Lain", 0, summary.TotalOtherDeductions, "Potongan manual dan penyesuaian pengurangan")
	}
	row("110100", "Kas dan Bank (Payroll Clearing)", 0, summary.TotalNetPayable, "Total transfer gaji bersih")
	_ = writer.Write([]string{"TOTAL", "", "TOTAL JOURNAL ENTRIES", strconv.FormatInt(totalDebit, 10), strconv.FormatInt(totalCredit, 10), "BALANCED"})

	writer.Flush()
	return buf.Bytes(), writer.Error()
}
