package http

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/lib/pq"

	"sistem-payroll/backend/internal/domain/tax"
)

const maxRuleMoney = 999_999_999_999

var ptkpStatuses = []string{"TK/0", "TK/1", "TK/2", "TK/3", "K/0", "K/1", "K/2", "K/3"}

type terTierDTO struct {
	MinGross int64   `json:"min_gross"`
	MaxGross int64   `json:"max_gross"`
	Rate     float64 `json:"rate"`
}

type bracketDTO struct {
	Layer            int     `json:"layer"`
	MinTaxableIncome int64   `json:"min_taxable_income"`
	MaxTaxableIncome int64   `json:"max_taxable_income"`
	Rate             float64 `json:"rate"`
}

type ptkpDTO struct {
	StatusCode   string `json:"status_code"`
	AnnualAmount int64  `json:"annual_amount"`
	TERCategory  string `json:"ter_category"`
}

// HandleGetTaxRules returns the rule versions in force on ?date (default today) plus every version date.
func (s *Server) HandleGetTaxRules(w http.ResponseWriter, r *http.Request) {
	asOf := time.Time{}
	if d := r.URL.Query().Get("date"); d != "" {
		t, err := time.Parse(dateLayout, d)
		if err != nil {
			writeError(w, http.StatusBadRequest, "Tanggal tidak valid (gunakan YYYY-MM-DD)")
			return
		}
		asOf = t
	} else {
		var today string
		if err := s.DB.QueryRow(`SELECT CURRENT_DATE::text`).Scan(&today); err != nil {
			internalError(w, r, err)
			return
		}
		asOf, _ = time.Parse(dateLayout, today)
	}
	rs, err := loadRuleSetsOn(s.DB, asOf)
	if err != nil {
		rulesError(w, r, err)
		return
	}
	cats := map[string][]terTierDTO{}
	for cat, tiers := range rs.TER {
		for _, t := range tiers {
			cats[cat] = append(cats[cat], terTierDTO{t.MinGross, t.MaxGross, t.Rate})
		}
	}
	brackets := make([]bracketDTO, 0, len(rs.Brackets))
	for _, b := range rs.Brackets {
		brackets = append(brackets, bracketDTO{b.Layer, b.MinTaxableIncome, b.MaxTaxableIncome, b.Rate})
	}
	ptkp := make([]ptkpDTO, 0, len(rs.PTKP))
	for code, amt := range rs.PTKP {
		cat, _ := tax.ResolveTERCategory(code)
		ptkp = append(ptkp, ptkpDTO{code, amt, cat})
	}
	sort.Slice(ptkp, func(i, j int) bool { return ptkp[i].StatusCode < ptkp[j].StatusCode })

	versions := map[string][]string{}
	for kind, table := range ruleTables {
		rows, err := s.DB.Query(`SELECT DISTINCT effective_start::text FROM ` + table + ` ORDER BY 1 DESC`)
		if err != nil {
			internalError(w, r, err)
			return
		}
		for rows.Next() {
			var d string
			if err := rows.Scan(&d); err != nil {
				rows.Close()
				internalError(w, r, err)
				return
			}
			versions[kind] = append(versions[kind], d)
		}
		if err := closeRows(rows); err != nil {
			internalError(w, r, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"as_of":   asOf.Format(dateLayout),
		"ter":     map[string]interface{}{"effective_from": rs.TERFrom, "categories": cats},
		"pasal17": map[string]interface{}{"effective_from": rs.BracketsFrom, "brackets": brackets},
		"ptkp":    map[string]interface{}{"effective_from": rs.PTKPFrom, "values": ptkp},
		"bpjs":    map[string]interface{}{"effective_from": rs.BPJSFrom, "rates": rs.BPJS},
		"biaya_jabatan": map[string]interface{}{
			"effective_from": rs.OccupationalFrom, "rate": rs.Occupational.Rate, "annual_cap": rs.Occupational.AnnualCap, "monthly_cap": rs.Occupational.MonthlyCap,
		},
		"versions": versions,
	})
}

var ruleTables = map[string]string{"ter": "ter_rates", "pasal17": "pph21_brackets", "ptkp": "ptkp_values", "bpjs": "bpjs_rules", "biaya_jabatan": "occupational_cost_rules"}

// HandleAddTaxRuleVersion appends a new version of one rule set. History is never edited: the database refuses it.
func (s *Server) HandleAddTaxRuleVersion(w http.ResponseWriter, r *http.Request) {
	claims := claimsOf(r)
	kind := chi.URLParam(r, "kind")
	table, ok := ruleTables[kind]
	if !ok {
		writeError(w, http.StatusNotFound, "Jenis aturan tidak dikenal")
		return
	}
	var raw struct {
		EffectiveFrom string                  `json:"effective_from"`
		Categories    map[string][]terTierDTO `json:"categories"`
		Brackets      []bracketDTO            `json:"brackets"`
		Values        []ptkpDTO               `json:"values"`
		Rates         *bpjsRates              `json:"rates"`
		Rate          float64                 `json:"rate"`
		MonthlyCap    int64                   `json:"monthly_cap"`
		AnnualCap     int64                   `json:"annual_cap"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&raw); err != nil {
		writeError(w, http.StatusBadRequest, "Data tidak valid")
		return
	}
	from, err := time.Parse(dateLayout, raw.EffectiveFrom)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Tanggal efektif tidak valid (gunakan YYYY-MM-DD)")
		return
	}
	occupational := tax.OccupationalRule{Rate: raw.Rate, MonthlyCap: raw.MonthlyCap, AnnualCap: raw.AnnualCap}
	if kind == "biaya_jabatan" && (!occupational.Valid() || occupational.MonthlyCap > maxRuleMoney || occupational.AnnualCap > maxRuleMoney) {
		writeError(w, http.StatusBadRequest, "Biaya jabatan: tarif harus pecahan 0-1 dan batas bulanan/tahunan bilangan rupiah positif")
		return
	}
	if msg := validateRuleVersion(kind, raw.Categories, raw.Brackets, raw.Values, raw.Rates); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	tx, err := s.DB.Begin()
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext($1))`, "rules:"+kind); err != nil {
		internalError(w, r, err)
		return
	}
	var latest *string
	if err := tx.QueryRow(`SELECT max(effective_start)::text FROM ` + table).Scan(&latest); err != nil {
		internalError(w, r, err)
		return
	}
	if latest != nil && raw.EffectiveFrom <= *latest {
		writeError(w, http.StatusConflict, fmt.Sprintf("Tanggal efektif harus setelah versi terakhir (%s). Versi lama tidak dapat diubah atau disisipi.", *latest))
		return
	}
	var finalized int
	if err := tx.QueryRow(`SELECT count(*) FROM payroll_periods WHERE status IN ('locked','paid') AND end_date >= $1::date`, raw.EffectiveFrom).Scan(&finalized); err != nil {
		internalError(w, r, err)
		return
	}
	if finalized > 0 {
		writeError(w, http.StatusConflict, "Tanggal efektif jatuh pada atau sebelum periode payroll yang sudah dikunci; gunakan tanggal setelah periode terakhir yang terkunci.")
		return
	}
	n, err := insertRuleVersion(tx, kind, from, raw.Categories, raw.Brackets, raw.Values, raw.Rates, occupational)
	if err != nil {
		if pe, isPQ := err.(*pq.Error); isPQ && pe.Code == "23505" {
			writeError(w, http.StatusConflict, "Versi aturan dengan tanggal efektif tersebut sudah ada")
			return
		}
		internalError(w, r, err)
		return
	}
	if err := RecordAuditLogTx(tx, claims.UserID, "ADD_TAX_RULE_VERSION", "RuleSet", kind+":"+raw.EffectiveFrom,
		map[string]interface{}{"kind": kind, "effective_from": raw.EffectiveFrom, "previous": latest, "rows": n, "payload": raw}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]interface{}{"message": "Versi aturan ditambahkan", "kind": kind, "effective_from": raw.EffectiveFrom})
}

func validateRuleVersion(kind string, cats map[string][]terTierDTO, brackets []bracketDTO, values []ptkpDTO, rates *bpjsRates) string {
	switch kind {
	case "ter":
		for _, c := range []string{"A", "B", "C"} {
			tiers := make([]tax.TERTier, 0, len(cats[c]))
			for _, t := range cats[c] {
				if t.Rate < 0 || t.Rate > 1 || t.MinGross < 0 || t.MaxGross > maxRuleMoney {
					return fmt.Sprintf("Tier TER kategori %s memuat angka di luar batas", c)
				}
				tiers = append(tiers, tax.TERTier{MinGross: t.MinGross, MaxGross: t.MaxGross, Rate: t.Rate})
			}
			if err := tax.ValidateTERTiers(tiers); err != nil {
				return fmt.Sprintf("Tabel TER kategori %s tidak valid: %s", c, err.Error())
			}
		}
		if len(cats) != 3 {
			return "Tabel TER harus memuat tepat kategori A, B, dan C"
		}
	case "pasal17":
		bs := make([]tax.TaxBracket, 0, len(brackets))
		for _, b := range brackets {
			if b.MinTaxableIncome < 0 || b.MaxTaxableIncome > maxRuleMoney {
				return "Lapisan tarif memuat angka di luar batas"
			}
			bs = append(bs, tax.TaxBracket{Layer: b.Layer, MinTaxableIncome: b.MinTaxableIncome, MaxTaxableIncome: b.MaxTaxableIncome, Rate: b.Rate})
		}
		if err := tax.ValidateBrackets(bs); err != nil {
			return "Tarif Pasal 17 tidak valid: " + err.Error()
		}
	case "ptkp":
		seen := map[string]bool{}
		for _, v := range values {
			if v.AnnualAmount <= 0 || v.AnnualAmount > maxRuleMoney {
				return "Nilai PTKP " + v.StatusCode + " tidak valid"
			}
			if _, ok := tax.ResolveTERCategory(v.StatusCode); !ok {
				return "Status PTKP tidak didukung: " + v.StatusCode
			}
			if seen[v.StatusCode] {
				return "Status PTKP ganda: " + v.StatusCode
			}
			seen[v.StatusCode] = true
		}
		var missing []string
		for _, st := range ptkpStatuses {
			if !seen[st] {
				missing = append(missing, st)
			}
		}
		if len(missing) > 0 {
			return "Versi PTKP harus memuat semua status; belum ada: " + strings.Join(missing, ", ")
		}
	case "bpjs":
		if rates == nil {
			return "Tarif BPJS wajib diisi"
		}
		all := append([]float64{rates.JHTEmployee, rates.JHTEmployer, rates.JPEmployee, rates.JPEmployer, rates.JKMEmployer, rates.KesEmployee, rates.KesEmployer}, rates.JKK[:]...)
		for _, v := range all {
			if v < 0 || v > 0.2 {
				return "Tarif BPJS harus antara 0 dan 0,2 (pecahan, 0,02 = 2%)"
			}
		}
		if rates.JPCeiling <= 0 || rates.KesCeiling <= 0 || rates.JPCeiling > maxRuleMoney || rates.KesCeiling > maxRuleMoney {
			return "Batas upah BPJS harus bilangan rupiah positif"
		}
	}
	return ""
}

func insertRuleVersion(tx execer, kind string, from time.Time, cats map[string][]terTierDTO, brackets []bracketDTO, values []ptkpDTO, rates *bpjsRates, occupational tax.OccupationalRule) (int, error) {
	d := from.Format(dateLayout)
	n := 0
	switch kind {
	case "ter":
		for cat, tiers := range cats {
			for _, t := range tiers {
				if _, err := tx.Exec(`INSERT INTO ter_rates (category, min_gross, max_gross, rate_percentage, effective_start) VALUES ($1,$2,$3,$4,$5::date)`, cat, t.MinGross, t.MaxGross, t.Rate, d); err != nil {
					return n, err
				}
				n++
			}
		}
	case "pasal17":
		for _, b := range brackets {
			if _, err := tx.Exec(`INSERT INTO pph21_brackets (layer, min_taxable_income, max_taxable_income, rate_percentage, effective_start) VALUES ($1,$2,$3,$4,$5::date)`, b.Layer, b.MinTaxableIncome, b.MaxTaxableIncome, b.Rate, d); err != nil {
				return n, err
			}
			n++
		}
	case "ptkp":
		for _, v := range values {
			if _, err := tx.Exec(`INSERT INTO ptkp_values (status_code, annual_amount, effective_start) VALUES ($1,$2,$3::date)`, v.StatusCode, v.AnnualAmount, d); err != nil {
				return n, err
			}
			n++
		}
	case "biaya_jabatan":
		_, err := tx.Exec(`INSERT INTO occupational_cost_rules (effective_start, rate, monthly_cap, annual_cap) VALUES ($1::date, $2, $3, $4)`,
			d, occupational.Rate, occupational.MonthlyCap, occupational.AnnualCap)
		return 1, err
	case "bpjs":
		_, err := tx.Exec(`INSERT INTO bpjs_rules (jht_employee_rate, jht_employer_rate, jp_employee_rate, jp_employer_rate, jp_wage_ceiling, jkm_employer_rate,
			jkk_risk_class_1_rate, jkk_risk_class_2_rate, jkk_risk_class_3_rate, jkk_risk_class_4_rate, jkk_risk_class_5_rate,
			kesehatan_employee_rate, kesehatan_employer_rate, kesehatan_wage_ceiling, effective_start)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15::date)`,
			rates.JHTEmployee, rates.JHTEmployer, rates.JPEmployee, rates.JPEmployer, rates.JPCeiling, rates.JKMEmployer,
			rates.JKK[0], rates.JKK[1], rates.JKK[2], rates.JKK[3], rates.JKK[4], rates.KesEmployee, rates.KesEmployer, rates.KesCeiling, d)
		return 1, err
	}
	return n, nil
}
