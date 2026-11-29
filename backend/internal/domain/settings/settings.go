package settings

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

type Type string

const (
	Int     Type = "int"
	Bool    Type = "bool"
	Decimal Type = "decimal" // up to 4 decimal places; percentages are stored as 2 for 2%
	Money   Type = "money"   // whole rupiah
	Text    Type = "text"    // short string checked against Definition.Pattern; empty means unset
	Enum    Type = "enum"    // one of Definition.Options
)

type Definition struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Group   string   `json:"group"`
	Type    Type     `json:"type"`
	Unit    string   `json:"unit,omitempty"`
	Default any      `json:"default"`
	Min     float64  `json:"min"`
	Max     float64  `json:"max"`
	Help    string   `json:"help,omitempty"`
	Pattern string   `json:"pattern,omitempty"`
	Options []Option `json:"options,omitempty"`
}

// Option is one allowed value of an Enum setting with its display text.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Definitions is the registry: only keys listed here can be stored, so the UI and the API stay in step.
var Definitions = []Definition{
	{Key: "payroll.overtime_hourly_divisor", Label: "Pembagi upah lembur per jam", Group: "Lembur", Type: Int, Unit: "jam per bulan", Default: 173, Min: 100, Max: 300,
		Help: "Upah sejam = upah sebulan dibagi angka ini."},
	{Key: "overtime.saturday_is_rest_day", Label: "Sabtu dihitung hari istirahat", Group: "Lembur", Type: Bool, Default: true,
		Help: "Aktif untuk 5 hari kerja. Nonaktifkan bila Sabtu hari kerja."},
	{Key: "overtime.workday_first_hour", Label: "Pengali jam lembur pertama (hari kerja)", Group: "Lembur", Type: Decimal, Unit: "kali", Default: 1.5, Min: 1, Max: 10},
	{Key: "overtime.workday_next_hours", Label: "Pengali jam lembur berikutnya (hari kerja)", Group: "Lembur", Type: Decimal, Unit: "kali", Default: 2.0, Min: 1, Max: 10},
	{Key: "overtime.rest_first_8_hours", Label: "Pengali 8 jam pertama (hari istirahat)", Group: "Lembur", Type: Decimal, Unit: "kali", Default: 2.0, Min: 1, Max: 10},
	{Key: "overtime.rest_9th_hour", Label: "Pengali jam ke-9 (hari istirahat)", Group: "Lembur", Type: Decimal, Unit: "kali", Default: 3.0, Min: 1, Max: 10},
	{Key: "overtime.rest_10th_plus", Label: "Pengali jam ke-10 dan seterusnya (hari istirahat)", Group: "Lembur", Type: Decimal, Unit: "kali", Default: 4.0, Min: 1, Max: 10},
	{Key: "payroll.unpaid_leave_divisor", Label: "Pembagi potongan cuti tidak berbayar", Group: "Payroll", Type: Int, Unit: "hari kerja", Default: 21, Min: 1, Max: 31,
		Help: "Potongan sehari = gaji pokok dibagi angka ini."},
	{Key: "bpjs.jkk_risk_class", Label: "Kelas risiko JKK perusahaan", Group: "BPJS", Type: Int, Unit: "kelas", Default: 1, Min: 1, Max: 5,
		Help: "Tarif dan batas upah BPJS mengikuti aturan berlaku (menu Tarif); perusahaan hanya memilih kelas risiko JKK."},
	{Key: "payroll.bank_debit_account", Label: "Rekening debit transfer gaji", Group: "Payroll", Type: Text, Default: "", Pattern: `^[0-9]{8,20}$`,
		Help: "Nomor rekening perusahaan yang didebet pada berkas transfer bank. Wajib diisi sebelum berkas transfer dapat diunduh."},
	{Key: "payroll.segregation_of_duties", Label: "Pemisahan tugas payroll", Group: "Payroll", Type: Bool, Default: true,
		Help: "Bila aktif, orang yang me-review tidak boleh menyetujui, dan orang yang menyetujui tidak boleh menandai dibayar pada periode yang sama."},
	{Key: "payroll.non_npwp_surcharge", Label: "Tambahan tarif PPh 21 tanpa NPWP", Group: "Pajak", Type: Decimal, Unit: "%", Default: 20.0, Min: 0, Max: 100},
	{Key: "loan.max_deduction_percent", Label: "Batas potongan utang per gaji", Group: "Pinjaman", Type: Decimal, Unit: "% penghasilan bruto", Default: 50.0, Min: 0, Max: 100,
		Help: "Total potongan cicilan pinjaman dalam satu periode tidak melebihi persentase ini dari penghasilan bruto."},
	{Key: "thr.multiplier", Label: "THR: jumlah bulan upah", Group: "THR", Type: Decimal, Unit: "bulan", Default: 1.0, Min: 0, Max: 5,
		Help: "Ketentuan umum satu bulan upah untuk masa kerja penuh."},
	{Key: "thr.min_service_months", Label: "THR: masa kerja minimal", Group: "THR", Type: Int, Unit: "bulan", Default: 1, Min: 0, Max: 24},
	{Key: "thr.full_service_months", Label: "THR: masa kerja untuk nilai penuh", Group: "THR", Type: Int, Unit: "bulan", Default: 12, Min: 1, Max: 60,
		Help: "Di bawah angka ini dibayar proporsional."},
	{Key: "thr.include_fixed_allowances", Label: "THR: sertakan tunjangan tetap dalam dasar upah", Group: "THR", Type: Bool, Default: true},
	{Key: "contract.pkwt_max_months", Label: "Durasi PKWT maksimal", Group: "Kontrak", Type: Int, Unit: "bulan", Default: 60, Min: 1, Max: 120},
	{Key: "contract.probation_max_months", Label: "Masa percobaan maksimal", Group: "Kontrak", Type: Int, Unit: "bulan", Default: 3, Min: 1, Max: 12},
	{Key: "contract.expiry_warning_days", Label: "Peringatan kontrak berakhir", Group: "Kontrak", Type: Int, Unit: "hari sebelumnya", Default: 30, Min: 1, Max: 180},
	{Key: "ir.warning_valid_months", Label: "Masa berlaku surat peringatan", Group: "Hubungan industrial", Type: Int, Unit: "bulan", Default: 6, Min: 1, Max: 24},
	{Key: "ir.require_escalation", Label: "Wajib berjenjang (SP1 sebelum SP2, SP2 sebelum SP3)", Group: "Hubungan industrial", Type: Bool, Default: true},
	{Key: "attendance.absence_deduction_enabled", Label: "Potong gaji untuk hari tidak hadir tanpa keterangan", Group: "Kehadiran", Type: Bool, Default: false,
		Help: "Hari kerja tanpa absen dan tanpa cuti disetujui dipotong memakai pembagi potongan cuti tidak berbayar."},
	{Key: "attendance.holiday_clock_policy", Label: "Absen di hari libur", Group: "Kehadiran", Type: Enum, Default: "reject_unless_overtime_approved",
		Options: []Option{{"reject_unless_overtime_approved", "Tolak, kecuali lembur sudah disetujui"}, {"allow", "Izinkan"}},
		Help:    "Berlaku untuk hari libur pada kalender. Hari di luar hari kerja (Minggu, atau Sabtu bila istirahat) selalu menunggu lembur yang disetujui."},
	{Key: "attendance.clock_in_window_before_min", Label: "Absen masuk dibuka sebelum shift", Group: "Kehadiran", Type: Int, Unit: "menit", Default: 120, Min: 0, Max: 720,
		Help: "Karyawan baru bisa absen masuk mulai sekian menit sebelum shift dimulai."},
	{Key: "attendance.clock_out_window_after_min", Label: "Absen pulang ditutup setelah shift", Group: "Kehadiran", Type: Int, Unit: "menit", Default: 360, Min: 0, Max: 1440,
		Help: "Setelah batas ini absen pulang ditolak dan harus dikoreksi HR."},
	{Key: "attendance.min_work_minutes", Label: "Jarak minimum masuk ke pulang", Group: "Kehadiran", Type: Int, Unit: "menit", Default: 30, Min: 0, Max: 480,
		Help: "Absen pulang ditolak bila belum sekian menit sejak absen masuk."},
	{Key: "attendance.late_grace_min", Label: "Toleransi terlambat bawaan", Group: "Kehadiran", Type: Int, Unit: "menit", Default: 10, Min: 0, Max: 120,
		Help: "Dipakai untuk shift yang tidak mengisi toleransi sendiri."},
	{Key: "pipeline.allow_skip", Label: "Boleh melompati tahap pipeline", Group: "Rekrutmen", Type: Bool, Default: false,
		Help: "Bila aktif, kandidat dapat dipindah ke tahap mana pun di depan, bukan hanya tahap berikutnya."},
	{Key: "interview.peer_scores_visible", Label: "Pewawancara boleh melihat nilai pewawancara lain", Group: "Rekrutmen", Type: Bool, Default: false,
		Help: "Hanya terlihat setelah pewawancara mengirim nilainya sendiri, agar penilaian tidak saling memengaruhi."},
	{Key: "security.password_min_length", Label: "Panjang minimal kata sandi", Group: "Keamanan", Type: Int, Unit: "karakter", Default: 10, Min: 8, Max: 64,
		Help: "Berlaku untuk kata sandi baru dan hasil reset. Kata sandi wajib memuat huruf dan angka."},
}

func find(key string) (Definition, bool) {
	for _, d := range Definitions {
		if d.Key == key {
			return d, true
		}
	}
	return Definition{}, false
}

// Validate checks a raw JSON value against its definition and returns it in canonical form.
func Validate(key string, raw any) (any, error) {
	d, ok := find(key)
	if !ok {
		return nil, fmt.Errorf("parameter tidak dikenal: %s", key)
	}
	switch d.Type {
	case Text:
		str, ok := raw.(string)
		if !ok {
			return nil, fmt.Errorf("%s harus berupa teks", d.Label)
		}
		str = strings.TrimSpace(str)
		if str != "" && !regexp.MustCompile(d.Pattern).MatchString(str) {
			return nil, fmt.Errorf("%s tidak sesuai format (hanya angka, 8-20 digit)", d.Label)
		}
		return str, nil
	case Enum:
		str, ok := raw.(string)
		for _, o := range d.Options {
			if ok && o.Value == str {
				return str, nil
			}
		}
		return nil, fmt.Errorf("%s tidak valid", d.Label)
	case Bool:
		b, ok := raw.(bool)
		if !ok {
			return nil, fmt.Errorf("%s harus berupa ya/tidak", d.Label)
		}
		return b, nil
	case Int, Money:
		n, ok := number(raw)
		if !ok {
			return nil, fmt.Errorf("%s harus berupa angka", d.Label)
		}
		if n != math.Trunc(n) {
			return nil, fmt.Errorf("%s harus bilangan bulat", d.Label)
		}
		if n < d.Min || n > d.Max {
			return nil, fmt.Errorf("%s harus antara %s dan %s", d.Label, trim(d.Min), trim(d.Max))
		}
		return int(n), nil
	case Decimal:
		n, ok := number(raw)
		if !ok {
			return nil, fmt.Errorf("%s harus berupa angka", d.Label)
		}
		if math.Abs(n*10000-math.Round(n*10000)) > 1e-6 {
			return nil, fmt.Errorf("%s maksimal 4 angka di belakang koma", d.Label)
		}
		if n < d.Min || n > d.Max {
			return nil, fmt.Errorf("%s harus antara %s dan %s", d.Label, trim(d.Min), trim(d.Max))
		}
		return n, nil
	}
	return nil, errors.New("tipe parameter tidak didukung")
}

// Resolve overlays stored values on the defaults. Stored values that no longer validate are ignored.
func Resolve(stored map[string]any) map[string]any {
	out := make(map[string]any, len(Definitions))
	for _, d := range Definitions {
		out[d.Key] = d.Default
		if raw, ok := stored[d.Key]; ok {
			if v, err := Validate(d.Key, raw); err == nil {
				out[d.Key] = v
			}
		}
	}
	return out
}

func number(raw any) (float64, bool) {
	switch v := raw.(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	}
	return 0, false
}

func trim(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}
