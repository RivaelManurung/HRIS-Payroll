package rbac

import (
	"errors"
	"regexp"
	"strings"
)

type Permission struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Group string `json:"group"`
}

const (
	AdminAccess          = "admin.access"
	EmployeesView        = "employees.view"
	EmployeesSensitive   = "employees.sensitive"
	EmployeesSync        = "employees.sync"
	EmployeesManage      = "employees.manage"
	FieldsManage         = "fields.manage"
	OrganizationView     = "organization.view"
	OrganizationManage   = "organization.manage"
	PayrollView          = "payroll.view"
	PayrollManage        = "payroll.manage"
	PayrollReview        = "payroll.review"
	PayrollApprove       = "payroll.approve"
	PayrollLock          = "payroll.lock"
	PayrollExport        = "payroll.export"
	PayrollInputs        = "payroll.inputs"
	PayrollPay           = "payroll.pay"
	PayrollSimulate      = "payroll.simulate"
	ApprovalsAll         = "approvals.decide_all"
	ApprovalsTeam        = "approvals.decide_team"
	ApprovalsMoney       = "approvals.decide_money"
	LeaveManage          = "leave.manage"
	KpiView              = "kpi.view"
	KpiManage            = "kpi.manage"
	SettingsView         = "settings.view"
	AuditView            = "audit.view"
	TemplatesView        = "templates.view"
	TemplatesManage      = "templates.manage"
	RecruitmentView      = "recruitment.view"
	RecruitmentManage    = "recruitment.manage"
	RecruitmentApprove   = "recruitment.approve"
	RecruitmentInterview = "recruitment.interview"
	ReportsView          = "reports.view"
	ReportsExport        = "reports.export"
	AttendanceView       = "attendance.view"
	AttendanceManage     = "attendance.manage"
	IRView               = "ir.view"
	IRManage             = "ir.manage"
	OffboardingView      = "offboarding.view"
	OffboardingManage    = "offboarding.manage"
	ContractsView        = "contracts.view"
	ContractsManage      = "contracts.manage"
	TaxView              = "tax.view"
	TaxExport            = "tax.export"
	BPJSView             = "bpjs.view"
	BPJSExport           = "bpjs.export"
	BonusView            = "bonus.view"
	BonusManage          = "bonus.manage"
	LoansView            = "loans.view"
	LoansManage          = "loans.manage"
	LoansApprove         = "loans.approve"
	LoansWaive           = "loans.waive"
	CompensationView     = "compensation.view"
	CompensationManage   = "compensation.manage"
	SettingsManage       = "settings.manage"
	TaxRulesManage       = "tax.rules.manage"
	RolesManage          = "roles.manage"
	UsersManage          = "users.manage"
)

var Catalog = []Permission{
	{AdminAccess, "Masuk ke ruang kerja admin", "Umum"},
	{EmployeesView, "Melihat daftar dan profil karyawan", "Karyawan"},
	{EmployeesSensitive, "Melihat NPWP dan rekening tanpa disamarkan", "Karyawan"},
	{EmployeesSync, "Sinkronisasi data karyawan", "Karyawan"},
	{EmployeesManage, "Menambah dan mengubah data karyawan", "Karyawan"},
	{FieldsManage, "Mengatur field kustom karyawan", "Karyawan"},
	{OrganizationView, "Melihat departemen dan kantor", "Organisasi"},
	{OrganizationManage, "Mengelola departemen dan kantor", "Organisasi"},
	{PayrollView, "Melihat periode dan hasil payroll", "Payroll"},
	{PayrollManage, "Membuat periode dan menghitung payroll", "Payroll"},
	{PayrollReview, "Menandai payroll selesai direview", "Payroll"},
	{PayrollApprove, "Menyetujui atau mengembalikan payroll", "Payroll"},
	{PayrollLock, "Mengunci periode dan menerbitkan slip gaji", "Payroll"},
	{PayrollExport, "Mengunduh berkas bank dan jurnal", "Payroll"},
	{PayrollInputs, "Mengelola input variabel payroll", "Payroll"},
	{PayrollPay, "Menandai payroll sudah dibayar", "Payroll"},
	{PayrollSimulate, "Menjalankan simulasi gaji", "Payroll"},
	{ApprovalsAll, "Memutuskan semua pengajuan", "Persetujuan"},
	{ApprovalsTeam, "Memutuskan pengajuan anggota tim", "Persetujuan"},
	{ApprovalsMoney, "Memutuskan reimbursement dan pinjaman", "Persetujuan"},
	{LeaveManage, "Mengelola cuti seluruh karyawan", "Cuti"},
	{KpiView, "Melihat manajemen KPI", "KPI"},
	{KpiManage, "Mengelola siklus, templat, dan finalisasi KPI", "KPI"},
	{SettingsView, "Melihat pengaturan dan tarif", "Sistem"},
	{AuditView, "Melihat log audit", "Sistem"},
	{TemplatesView, "Melihat templat dokumen", "Sistem"},
	{TemplatesManage, "Mengelola templat dokumen", "Sistem"},
	{RecruitmentView, "Melihat rekrutmen", "Rekrutmen"},
	{RecruitmentManage, "Mengelola rekrutmen", "Rekrutmen"},
	{RecruitmentApprove, "Menyetujui requisition dan penawaran", "Rekrutmen"},
	{RecruitmentInterview, "Mewawancarai kandidat yang ditugaskan", "Rekrutmen"},
	{ReportsView, "Melihat laporan", "Analitik"},
	{ReportsExport, "Mengekspor laporan", "Analitik"},
	{AttendanceView, "Melihat kehadiran", "Karyawan"},
	{AttendanceManage, "Mengelola shift dan koreksi kehadiran", "Karyawan"},
	{IRView, "Melihat hubungan industrial", "Karyawan"},
	{IRManage, "Mengelola tindakan disiplin", "Karyawan"},
	{OffboardingView, "Melihat offboarding", "Karyawan"},
	{OffboardingManage, "Mengelola offboarding", "Karyawan"},
	{ContractsView, "Melihat kontrak dan mutasi", "Karyawan"},
	{ContractsManage, "Membuat kontrak dan mutasi", "Karyawan"},
	{TaxView, "Melihat laporan PPh 21", "Payroll"},
	{TaxExport, "Mengunduh laporan PPh 21", "Payroll"},
	{BPJSView, "Melihat laporan BPJS", "Payroll"},
	{BPJSExport, "Mengunduh laporan BPJS", "Payroll"},
	{BonusView, "Melihat THR dan bonus", "Payroll"},
	{BonusManage, "Membuat dan menerapkan THR dan bonus", "Payroll"},
	{LoansView, "Melihat pinjaman karyawan", "Payroll"},
	{LoansManage, "Membuat dan menutup pinjaman", "Payroll"},
	{LoansApprove, "Menyetujui pengajuan, tunda cicilan, dan pembayaran pinjaman", "Payroll"},
	{LoansWaive, "Menghapus denda, memberi diskon pelunasan, dan menghapus buku pinjaman", "Payroll"},
	{CompensationView, "Melihat kompensasi karyawan", "Payroll"},
	{CompensationManage, "Mengelola komponen dan kompensasi", "Payroll"},
	{SettingsManage, "Mengubah parameter payroll", "Sistem"},
	{TaxRulesManage, "Menambah versi aturan pajak dan BPJS (berlaku untuk semua perusahaan)", "Sistem"},
	{RolesManage, "Mengelola peran dan hak akses", "Sistem"},
	{UsersManage, "Mengelola pengguna", "Sistem"},
}

// DefaultRolePermissions mirrors the behaviour before permissions existed; migration 005 seeds from the same table.
var DefaultRolePermissions = map[string][]string{
	"Super Admin": allKeys(),
	"HR Payroll": {AdminAccess, EmployeesView, EmployeesSensitive, EmployeesSync, EmployeesManage, OrganizationView, OrganizationManage, PayrollView, PayrollManage,
		PayrollReview, PayrollLock, PayrollExport, PayrollInputs, PayrollSimulate, ApprovalsAll, LeaveManage, KpiView, KpiManage, SettingsView, SettingsManage, CompensationView, CompensationManage, LoansView, LoansManage, LoansApprove, BonusView, BonusManage, TaxView, TaxExport, BPJSView, BPJSExport, ContractsView, ContractsManage, OffboardingView, OffboardingManage, FieldsManage, IRView, IRManage, AttendanceView, AttendanceManage, ReportsView, ReportsExport, RecruitmentView, RecruitmentManage, TemplatesView, TemplatesManage, RecruitmentInterview},
	"Finance":    {AdminAccess, EmployeesView, OrganizationView, PayrollView, PayrollApprove, PayrollExport, PayrollPay, PayrollSimulate, ApprovalsMoney, SettingsView, CompensationView, LoansView, LoansApprove, LoansWaive, BonusView, TaxView, TaxExport, BPJSView, BPJSExport, ReportsView, ReportsExport, RecruitmentView, RecruitmentApprove, RecruitmentInterview},
	"Approver":   {AdminAccess, EmployeesView, OrganizationView, PayrollView, PayrollApprove, ApprovalsMoney, SettingsView},
	"Auditor":    {AdminAccess, EmployeesView, OrganizationView, PayrollView, PayrollSimulate, KpiView, SettingsView, CompensationView, LoansView, BonusView, TaxView, BPJSView, ContractsView, OffboardingView, IRView, AttendanceView, ReportsView, RecruitmentView, AuditView, TemplatesView},
	"Supervisor": {ApprovalsTeam, RecruitmentInterview},
	"Employee":   {},
}

func allKeys() []string {
	keys := make([]string, 0, len(Catalog))
	for _, p := range Catalog {
		keys = append(keys, p.Key)
	}
	return keys
}

func IsValid(key string) bool {
	for _, p := range Catalog {
		if p.Key == key {
			return true
		}
	}
	return false
}

func SetOf(keys []string) map[string]bool {
	set := make(map[string]bool, len(keys))
	for _, k := range keys {
		set[k] = true
	}
	return set
}

// Diff returns permissions present only in next (added) and only in current (removed).
func Diff(current, next []string) (added, removed []string) {
	cur, nxt := SetOf(current), SetOf(next)
	for k := range nxt {
		if !cur[k] {
			added = append(added, k)
		}
	}
	for k := range cur {
		if !nxt[k] {
			removed = append(removed, k)
		}
	}
	return added, removed
}

// MissingFrom lists the wanted permissions the holder does not have.
func MissingFrom(held map[string]bool, wanted []string) []string {
	var missing []string
	for _, k := range wanted {
		if !held[k] {
			missing = append(missing, k)
		}
	}
	return missing
}

var menuKey = regexp.MustCompile(`^/(admin|portal)(/[a-z0-9-]+)*$`)

// ValidMenuKey accepts the route of a sidebar entry and nothing else, so the stored value can never be used to smuggle other text.
func ValidMenuKey(k string) bool { return menuKey.MatchString(k) }

var protectedMenus = map[string]bool{"/admin": true, "/portal": true, "/admin/pengaturan": true, "/admin/roles": true}

// IsProtectedMenu marks entries that stay visible so a tenant cannot lock itself out of the screens that undo the change.
func IsProtectedMenu(k string) bool { return protectedMenus[k] }

func ValidateRoleName(name string) error {
	name = strings.TrimSpace(name)
	if len(name) < 2 || len(name) > 60 {
		return errors.New("Nama peran harus 2 sampai 60 karakter")
	}
	return nil
}
