package http

import (
	"database/sql"
	"fmt"
	"time"

	"sistem-payroll/backend/internal/domain/bpjs"
	"sistem-payroll/backend/internal/domain/payroll"
	"sistem-payroll/backend/internal/domain/tax"
)

// ruleMissingError means a statutory rule set has no version effective on the requested date.
type ruleMissingError struct {
	Kind string
	AsOf time.Time
}

func (e *ruleMissingError) Error() string {
	return fmt.Sprintf("Aturan %s belum tersedia untuk tanggal %s. Tambahkan versi aturan dengan tanggal efektif yang sesuai sebelum menghitung.", e.Kind, e.AsOf.Format(dateLayout))
}

// bpjsRates is one effective-dated row of bpjs_rules; rates are fractions (0.02 = 2%).
type bpjsRates struct {
	JHTEmployee float64    `json:"jht_employee_rate"`
	JHTEmployer float64    `json:"jht_employer_rate"`
	JPEmployee  float64    `json:"jp_employee_rate"`
	JPEmployer  float64    `json:"jp_employer_rate"`
	JPCeiling   int64      `json:"jp_wage_ceiling"`
	JKMEmployer float64    `json:"jkm_employer_rate"`
	JKK         [5]float64 `json:"jkk_risk_class_rates"`
	KesEmployee float64    `json:"kesehatan_employee_rate"`
	KesEmployer float64    `json:"kesehatan_employer_rate"`
	KesCeiling  int64      `json:"kesehatan_wage_ceiling"`
}

func (b bpjsRates) rule(jkkClass int) bpjs.Rule {
	return bpjs.Rule{
		JHTEmployeeRate: b.JHTEmployee, JHTEmployerRate: b.JHTEmployer,
		JPEmployeeRate: b.JPEmployee, JPEmployerRate: b.JPEmployer, JPWageCeiling: b.JPCeiling,
		JKMEmployerRate: b.JKMEmployer, JKKRiskClassRate: b.JKK[jkkClass-1],
		KesehatanEmployeeRate: b.KesEmployee, KesehatanEmployerRate: b.KesEmployer, KesehatanWageCeiling: b.KesCeiling,
	}
}

// ruleSets is every statutory rule set in force on one date, each with the effective date of the version used.
type ruleSets struct {
	AsOf             time.Time
	TER              map[string][]tax.TERTier
	TERFrom          string
	Brackets         []tax.TaxBracket
	BracketsFrom     string
	PTKP             map[string]int64
	PTKPFrom         string
	BPJS             bpjsRates
	BPJSFrom         string
	Occupational     tax.OccupationalRule
	OccupationalFrom string
}

// latestRuleVersion returns the newest effective_start on or before asOf. table is always one of the four constants below.
func latestRuleVersion(q execer, table string, asOf time.Time) (string, error) {
	var from sql.NullString
	err := q.QueryRow(`SELECT max(effective_start)::text FROM `+table+` WHERE effective_start <= $1::date`, asOf.Format(dateLayout)).Scan(&from)
	if err != nil {
		return "", err
	}
	if !from.Valid {
		return "", &ruleMissingError{Kind: ruleKindLabel[table], AsOf: asOf}
	}
	return from.String, nil
}

var ruleKindLabel = map[string]string{
	"ter_rates": "tarif TER", "pph21_brackets": "tarif Pasal 17", "ptkp_values": "PTKP", "bpjs_rules": "BPJS", "occupational_cost_rules": "biaya jabatan",
}

func loadRuleSetsOn(q execer, asOf time.Time) (ruleSets, error) {
	rs := ruleSets{AsOf: asOf, TER: map[string][]tax.TERTier{}, PTKP: map[string]int64{}}
	date := asOf.Format(dateLayout)
	var err error

	if rs.TERFrom, err = latestRuleVersion(q, "ter_rates", asOf); err != nil {
		return rs, err
	}
	rows, err := q.Query(`SELECT category, min_gross, max_gross, rate_percentage FROM ter_rates WHERE effective_start = $1::date ORDER BY min_gross`, rs.TERFrom)
	if err != nil {
		return rs, err
	}
	for rows.Next() {
		var cat string
		var t tax.TERTier
		if err := rows.Scan(&cat, &t.MinGross, &t.MaxGross, &t.Rate); err != nil {
			rows.Close()
			return rs, err
		}
		rs.TER[cat] = append(rs.TER[cat], t)
	}
	if err := closeRows(rows); err != nil {
		return rs, err
	}

	if rs.BracketsFrom, err = latestRuleVersion(q, "pph21_brackets", asOf); err != nil {
		return rs, err
	}
	rows, err = q.Query(`SELECT layer, min_taxable_income, max_taxable_income, rate_percentage FROM pph21_brackets WHERE effective_start = $1::date ORDER BY layer`, rs.BracketsFrom)
	if err != nil {
		return rs, err
	}
	for rows.Next() {
		var b tax.TaxBracket
		if err := rows.Scan(&b.Layer, &b.MinTaxableIncome, &b.MaxTaxableIncome, &b.Rate); err != nil {
			rows.Close()
			return rs, err
		}
		rs.Brackets = append(rs.Brackets, b)
	}
	if err := closeRows(rows); err != nil {
		return rs, err
	}

	if _, err = latestRuleVersion(q, "ptkp_values", asOf); err != nil {
		return rs, err
	}
	rows, err = q.Query(`SELECT DISTINCT ON (status_code) status_code, annual_amount, effective_start::text FROM ptkp_values
		WHERE effective_start <= $1::date ORDER BY status_code, effective_start DESC`, date)
	if err != nil {
		return rs, err
	}
	for rows.Next() {
		var code, from string
		var amount int64
		if err := rows.Scan(&code, &amount, &from); err != nil {
			rows.Close()
			return rs, err
		}
		rs.PTKP[code] = amount
		if from > rs.PTKPFrom {
			rs.PTKPFrom = from
		}
	}
	if err := closeRows(rows); err != nil {
		return rs, err
	}

	if rs.BPJSFrom, err = latestRuleVersion(q, "bpjs_rules", asOf); err != nil {
		return rs, err
	}
	b := &rs.BPJS
	err = q.QueryRow(`SELECT jht_employee_rate, jht_employer_rate, jp_employee_rate, jp_employer_rate, jp_wage_ceiling, jkm_employer_rate,
			jkk_risk_class_1_rate, jkk_risk_class_2_rate, jkk_risk_class_3_rate, jkk_risk_class_4_rate, jkk_risk_class_5_rate,
			kesehatan_employee_rate, kesehatan_employer_rate, kesehatan_wage_ceiling
		FROM bpjs_rules WHERE effective_start = $1::date`, rs.BPJSFrom).Scan(
		&b.JHTEmployee, &b.JHTEmployer, &b.JPEmployee, &b.JPEmployer, &b.JPCeiling, &b.JKMEmployer,
		&b.JKK[0], &b.JKK[1], &b.JKK[2], &b.JKK[3], &b.JKK[4], &b.KesEmployee, &b.KesEmployer, &b.KesCeiling)
	if err != nil {
		return rs, err
	}

	if rs.OccupationalFrom, err = latestRuleVersion(q, "occupational_cost_rules", asOf); err != nil {
		return rs, err
	}
	err = q.QueryRow(`SELECT rate::float8, monthly_cap, annual_cap FROM occupational_cost_rules WHERE effective_start = $1::date`, rs.OccupationalFrom).
		Scan(&rs.Occupational.Rate, &rs.Occupational.MonthlyCap, &rs.Occupational.AnnualCap)
	return rs, err
}

func closeRows(rows *sql.Rows) error {
	err := rows.Err()
	rows.Close()
	return err
}

// loadRulesBundleOn builds the engine's rules for a period ending at asOf. Any read failure is an error because a
// silently empty TER or bracket table would compute zero tax.
func loadRulesBundleOn(q execer, companyID string, asOf time.Time) (payroll.RulesBundle, error) {
	cfg, err := loadSettingsOn(q, companyID)
	if err != nil {
		return payroll.RulesBundle{}, err
	}
	rs, err := loadRuleSetsOn(q, asOf)
	if err != nil {
		return payroll.RulesBundle{}, err
	}
	class := int(num(cfg, "bpjs.jkk_risk_class"))
	if class < 1 || class > 5 {
		class = 1
	}
	return payroll.RulesBundle{
		BPJSRule:             rs.BPJS.rule(class),
		TERTiers:             rs.TER,
		TaxBrackets:          rs.Brackets,
		PTKPValues:           rs.PTKP,
		Occupational:         rs.Occupational,
		NonNpwpSurchargeRate: num(cfg, "payroll.non_npwp_surcharge") / 100,
		UnpaidLeaveDivisor:   int(num(cfg, "payroll.unpaid_leave_divisor")),
		Settings:             cfg,
		Version: payroll.RulesVersion{
			TER: rs.TERFrom, Pasal17: rs.BracketsFrom, PTKP: rs.PTKPFrom, BPJS: rs.BPJSFrom, Occupational: rs.OccupationalFrom, JKKClass: class,
		},
	}, nil
}

// versionLabel is the rule versions in one audit-friendly value.
func (rs ruleSets) versionLabel() map[string]string {
	return map[string]string{"ter": rs.TERFrom, "pasal17": rs.BracketsFrom, "ptkp": rs.PTKPFrom, "bpjs": rs.BPJSFrom, "biaya_jabatan": rs.OccupationalFrom}
}
