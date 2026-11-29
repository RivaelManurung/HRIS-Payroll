package exporter

import (
	"errors"
	"strings"
	"testing"
)

func TestMandiriNeedsCompanyDebitAccount(t *testing.T) {
	items := []BankTransferItem{{AccountNumber: "123", AccountHolder: "Budi", Amount: 5000000, Description: "Gaji Payroll"}}
	if _, err := GenerateBankTransferCSV("MANDIRI", "", items); !errors.Is(err, ErrDebitAccountMissing) {
		t.Fatalf("empty debit account must be refused, got %v", err)
	}
	out, err := GenerateBankTransferCSV("MANDIRI", "9988776655", items)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "9988776655,123,Budi,5000000,IDR") || strings.Contains(string(out), "1230098765432") {
		t.Errorf("debit account must come from the caller, not a constant: %s", out)
	}
}

func TestOtherBanksDoNotNeedDebitAccount(t *testing.T) {
	for _, bank := range []string{"BCA", "GENERIC"} {
		if _, err := GenerateBankTransferCSV(bank, "", nil); err != nil {
			t.Errorf("%s: %v", bank, err)
		}
	}
}
