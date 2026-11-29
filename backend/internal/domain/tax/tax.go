package tax

import (
	"fmt"
	"math"
)

// TaxBracket represents an Article 17 progressive tax bracket (UU HPP No. 7/2021)
type TaxBracket struct {
	Layer            int
	MinTaxableIncome int64
	MaxTaxableIncome int64 // -1 for unlimited upper bound
	Rate             float64
}

// TERTier represents a single tier in the PMK 168/2023 TER rate table
type TERTier struct {
	MinGross int64
	MaxGross int64 // -1 for unlimited upper bound
	Rate     float64
}

// Result holds the calculated tax figures
type Result struct {
	Method                    string  `json:"method"` // "TER" or "DECEMBER_RECONCILIATION"
	GrossIncome               int64   `json:"gross_income"`
	TERCategory               string  `json:"ter_category,omitempty"` // A, B, C
	TERRate                   float64 `json:"ter_rate,omitempty"`
	BiayaJabatan              int64   `json:"biaya_jabatan"`
	DeductiblePension         int64   `json:"deductible_pension"`
	PTKPAmount                int64   `json:"ptkp_amount"`
	TaxableIncomeAnnual       int64   `json:"taxable_income_annual"`
	TaxAnnualTotal            int64   `json:"tax_annual_total"`
	TaxWithheldPreviousMonths int64   `json:"tax_withheld_previous_months"`
	TaxAmount                 int64   `json:"tax_amount"` // monthly tax to withhold (can be negative in Dec if overpaid)
	NonNPWPSurchargeApplied   bool    `json:"non_npwp_surcharge_applied"`
	NonNPWPSurchargeAmount    int64   `json:"non_npwp_surcharge_amount"`
}

// OccupationalRule is the biaya jabatan deduction (PPh 21 employment-cost allowance). It comes from the effective-dated
// occupational_cost_rules table; both the December reconciliation and the bukti potong use Deduction, so they cannot drift.
type OccupationalRule struct {
	Rate       float64 `json:"rate"` // fraction of gross, 0.05 = 5%
	MonthlyCap int64   `json:"monthly_cap"`
	AnnualCap  int64   `json:"annual_cap"`
}

// Valid reports whether the rule can be applied; a zero rule would silently drop the deduction.
func (r OccupationalRule) Valid() bool {
	return r.Rate > 0 && r.Rate <= 1 && r.MonthlyCap > 0 && r.AnnualCap > 0
}

// Deduction is rate x gross, rounded half up, capped at the smaller of the annual cap and months x the monthly cap.
func (r OccupationalRule) Deduction(gross int64, months int) int64 {
	cap := r.AnnualCap
	if m := int64(months) * r.MonthlyCap; m < cap {
		cap = m
	}
	v := int64(math.Round(float64(gross) * r.Rate))
	if v > cap {
		v = cap
	}
	return v
}

// ResolveTERCategory maps a PTKP status to its TER category under PMK 168/2023 (A: TK/0 TK/1 K/0; B: TK/2 TK/3 K/1 K/2; C: K/3).
// A status outside the table has no category: callers must stop instead of guessing one.
func ResolveTERCategory(ptkpStatus string) (string, bool) {
	switch ptkpStatus {
	case "TK/0", "TK/1", "K/0":
		return "A", true
	case "TK/2", "TK/3", "K/1", "K/2":
		return "B", true
	case "K/3":
		return "C", true
	}
	return "", false
}

// UnknownPTKPError means the employee's PTKP status has no TER category or no PTKP amount.
type UnknownPTKPError struct {
	Employee string
	Status   string
}

func (e *UnknownPTKPError) Error() string {
	status := e.Status
	if status == "" {
		status = "(kosong)"
	}
	return fmt.Sprintf("Status PTKP tidak dikenal untuk karyawan %s: %s. Perbaiki status PTKP di data karyawan (TK/0-3 atau K/0-3) lalu hitung ulang.", e.Employee, status)
}

// CalculateTER calculates monthly PPh 21 using Tarif Efektif Rata-Rata (PMK 168/2023)
// Applicable for regular employees in months January through November.
// TODO-VERIFY: Verify TER rates and categories against PMK 168/2023 Appendix
func CalculateTER(gross int64, category string, tiers []TERTier, hasNPWP bool, surchargeRate float64) (Result, error) {
	if gross <= 0 {
		return Result{
			Method:      "TER",
			GrossIncome: gross,
			TERCategory: category,
			TERRate:     0,
			TaxAmount:   0,
		}, nil
	}

	var appliedRate float64
	found := false
	for _, tier := range tiers {
		if gross >= tier.MinGross && (tier.MaxGross == -1 || gross <= tier.MaxGross) {
			appliedRate = tier.Rate
			found = true
			break
		}
	}
	if !found {
		return Result{}, &NoTERTierError{Category: category, Gross: gross}
	}

	// Calculate base monthly tax = Gross * TER Rate
	baseTax := int64(math.Round(float64(gross) * appliedRate))

	var surcharge int64
	if !hasNPWP && surchargeRate > 0 {
		// Non-NPWP surcharge (historically 20% under Art 21(5a), configurable)
		// TODO-VERIFY: Check whether non-NPWP surcharge applies under NIK-NPWP integration
		surcharge = int64(math.Round(float64(baseTax) * surchargeRate))
	}

	totalTax := baseTax + surcharge

	return Result{
		Method:                  "TER",
		GrossIncome:             gross,
		TERCategory:             category,
		TERRate:                 appliedRate,
		TaxAmount:               totalTax,
		NonNPWPSurchargeApplied: !hasNPWP && surchargeRate > 0,
		NonNPWPSurchargeAmount:  surcharge,
	}, nil
}

// CalculateDecemberReconciliation recalculates tax for the entire year using Article 17 progressive rates.
// It is used in December or when an employee leaves the company mid-year.
// Formula:
// 1. Gross Annual = Sum of all monthly gross incomes in the year
// 2. Biaya Jabatan = OccupationalRule.Deduction of Gross Annual
// 3. Deductible Pension = Employee JHT (2%) + Employee JP (1%) paid during the year
// 4. Net Income Annual = Gross Annual - Biaya Jabatan - Deductible Pension
// 5. PKP (Taxable Income) = max(0, Net Income Annual - PTKP), rounded down to nearest thousand
// 6. Annual Tax = Progressive Article 17 Brackets applied to PKP
// 7. Monthly Tax = Annual Tax - Tax Withheld in Previous Months (can be negative = tax refund)
func CalculateDecemberReconciliation(
	annualGross int64,
	annualDeductiblePension int64,
	ptkpAmount int64,
	taxWithheldPreviousMonths int64,
	brackets []TaxBracket,
	hasNPWP bool,
	surchargeRate float64,
	occupational OccupationalRule,
) Result {
	if annualGross <= 0 {
		return Result{
			Method:                    "DECEMBER_RECONCILIATION",
			GrossIncome:               annualGross,
			TaxWithheldPreviousMonths: taxWithheldPreviousMonths,
			TaxAmount:                 -taxWithheldPreviousMonths, // Refund all withheld if zero gross
		}
	}

	// The reconciliation covers a whole tax year, so the annual cap applies (12 months of the monthly cap).
	biayaJabatan := occupational.Deduction(annualGross, 12)

	// 2. Net Income Annual
	netAnnual := annualGross - biayaJabatan - annualDeductiblePension
	if netAnnual < 0 {
		netAnnual = 0
	}

	// 3. Taxable Income (PKP) = Net Annual - PTKP
	var pkp int64
	if netAnnual > ptkpAmount {
		pkp = netAnnual - ptkpAmount
		// Indonesian tax convention: PKP is rounded down to thousands
		pkp = (pkp / 1000) * 1000
	} else {
		pkp = 0
	}

	// 4. Progressive Article 17 Calculation
	// TODO-VERIFY: Brackets 0-60M (5%), 60-250M (15%), 250-500M (25%), 500M-5B (30%), >5B (35%)
	var totalAnnualTax int64
	remainingPKP := pkp

	for _, b := range brackets {
		if remainingPKP <= 0 {
			break
		}

		var taxableInLayer int64
		layerCapacity := b.MaxTaxableIncome - b.MinTaxableIncome
		if b.MaxTaxableIncome == -1 {
			// Unlimited layer
			taxableInLayer = remainingPKP
		} else if remainingPKP > layerCapacity {
			taxableInLayer = layerCapacity
		} else {
			taxableInLayer = remainingPKP
		}

		layerTax := int64(math.Round(float64(taxableInLayer) * b.Rate))
		totalAnnualTax += layerTax
		remainingPKP -= taxableInLayer
	}

	// Surcharge if no NPWP
	var surcharge int64
	if !hasNPWP && surchargeRate > 0 {
		surcharge = int64(math.Round(float64(totalAnnualTax) * surchargeRate))
		totalAnnualTax += surcharge
	}

	// 5. Final Tax Difference for December = Total Annual Tax - Tax already withheld
	taxDifference := totalAnnualTax - taxWithheldPreviousMonths

	return Result{
		Method:                    "DECEMBER_RECONCILIATION",
		GrossIncome:               annualGross,
		BiayaJabatan:              biayaJabatan,
		DeductiblePension:         annualDeductiblePension,
		PTKPAmount:                ptkpAmount,
		TaxableIncomeAnnual:       pkp,
		TaxAnnualTotal:            totalAnnualTax,
		TaxWithheldPreviousMonths: taxWithheldPreviousMonths,
		TaxAmount:                 taxDifference,
		NonNPWPSurchargeApplied:   !hasNPWP && surchargeRate > 0,
		NonNPWPSurchargeAmount:    surcharge,
	}
}

// NoTERTierError means no TER tier covers the gross; treating it as zero tax would silently under-withhold.
type NoTERTierError struct {
	Category string
	Gross    int64
	Employee string
}

func (e *NoTERTierError) Error() string {
	who := ""
	if e.Employee != "" {
		who = " untuk karyawan " + e.Employee
	}
	return fmt.Sprintf("Tarif TER tidak ditemukan%s: kategori %s, penghasilan Rp %s. Periksa tabel tarif TER.", who, e.Category, formatRupiah(e.Gross))
}

func formatRupiah(v int64) string {
	s := fmt.Sprintf("%d", v)
	neg := false
	if v < 0 {
		neg, s = true, s[1:]
	}
	out := ""
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out += "."
		}
		out += string(c)
	}
	if neg {
		out = "-" + out
	}
	return out
}

// ValidateTERTiers checks that tiers (ordered by MinGross) start at 0, touch without overlap or gap, and end open.
func ValidateTERTiers(tiers []TERTier) error {
	if len(tiers) == 0 {
		return fmt.Errorf("tabel TER kosong")
	}
	if tiers[0].MinGross != 0 {
		return fmt.Errorf("tier pertama dimulai dari %d, bukan 0", tiers[0].MinGross)
	}
	for i := 1; i < len(tiers); i++ {
		prev := tiers[i-1]
		if prev.MaxGross == -1 {
			return fmt.Errorf("tier tak terbatas bukan tier terakhir")
		}
		if tiers[i].MinGross != prev.MaxGross+1 {
			return fmt.Errorf("tier %d-%d diikuti tier mulai %d (tumpang tindih atau celah)", prev.MinGross, prev.MaxGross, tiers[i].MinGross)
		}
	}
	if tiers[len(tiers)-1].MaxGross != -1 {
		return fmt.Errorf("tier terakhir harus tak terbatas (-1)")
	}
	return nil
}

// ValidateBrackets checks Pasal 17 layers (ordered by Layer): numbered from 1, starting at 0, touching without
// gap or overlap, rising rates, and an open last layer.
func ValidateBrackets(brackets []TaxBracket) error {
	if len(brackets) == 0 {
		return fmt.Errorf("lapisan tarif Pasal 17 kosong")
	}
	for i, b := range brackets {
		if b.Layer != i+1 {
			return fmt.Errorf("lapisan harus bernomor berurutan mulai 1 (ditemukan %d pada urutan %d)", b.Layer, i+1)
		}
		if b.Rate < 0 || b.Rate > 1 {
			return fmt.Errorf("tarif lapisan %d di luar 0-100%%", b.Layer)
		}
		if i == 0 && b.MinTaxableIncome != 0 {
			return fmt.Errorf("lapisan 1 dimulai dari %d, bukan 0", b.MinTaxableIncome)
		}
		if i > 0 {
			prev := brackets[i-1]
			if prev.MaxTaxableIncome == -1 {
				return fmt.Errorf("lapisan tak terbatas bukan lapisan terakhir")
			}
			if b.MinTaxableIncome != prev.MaxTaxableIncome+1 {
				return fmt.Errorf("lapisan %d dimulai dari %d, seharusnya %d (tumpang tindih atau celah)", b.Layer, b.MinTaxableIncome, prev.MaxTaxableIncome+1)
			}
			if b.Rate < prev.Rate {
				return fmt.Errorf("tarif lapisan %d lebih rendah dari lapisan sebelumnya", b.Layer)
			}
		}
		if b.MaxTaxableIncome != -1 && b.MaxTaxableIncome < b.MinTaxableIncome {
			return fmt.Errorf("batas atas lapisan %d lebih kecil dari batas bawahnya", b.Layer)
		}
	}
	if brackets[len(brackets)-1].MaxTaxableIncome != -1 {
		return fmt.Errorf("lapisan terakhir harus tak terbatas (-1)")
	}
	return nil
}
