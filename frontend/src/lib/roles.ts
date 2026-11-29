import {
  Home, CheckSquare, RefreshCw, CalendarDays, TrendingUp, Settings2,
  FileText, Calendar, ClipboardList, Users, UserRound, Network, ShieldCheck, UserCog,
  FileSignature, ListChecks, Clock, Scale, UserMinus, Banknote, SlidersHorizontal, ListPlus, Wallet, Gift, HandCoins,
  Receipt, Landmark, HeartPulse, ArrowLeftRight, ClipboardCheck, Megaphone, Columns3, UserSearch,
  CalendarClock, Handshake, Target, BarChart3, ScrollText, UsersRound, type LucideIcon,
} from "lucide-react";
import type { UserSession } from "@/lib/api";

export const P = {
  adminAccess: "admin.access",
  employeesView: "employees.view",
  employeesSensitive: "employees.sensitive",
  employeesSync: "employees.sync",
  employeesManage: "employees.manage",
  fieldsManage: "fields.manage",
  organizationView: "organization.view",
  organizationManage: "organization.manage",
  payrollView: "payroll.view",
  payrollManage: "payroll.manage",
  payrollReview: "payroll.review",
  payrollApprove: "payroll.approve",
  payrollLock: "payroll.lock",
  payrollExport: "payroll.export",
  payrollInputs: "payroll.inputs",
  payrollPay: "payroll.pay",
  payrollSimulate: "payroll.simulate",
  approvalsAll: "approvals.decide_all",
  approvalsTeam: "approvals.decide_team",
  approvalsMoney: "approvals.decide_money",
  leaveManage: "leave.manage",
  kpiView: "kpi.view",
  kpiManage: "kpi.manage",
  settingsView: "settings.view",
  settingsManage: "settings.manage",
  auditView: "audit.view",
  templatesView: "templates.view",
  templatesManage: "templates.manage",
  recruitmentView: "recruitment.view",
  recruitmentManage: "recruitment.manage",
  recruitmentApprove: "recruitment.approve",
  recruitmentInterview: "recruitment.interview",
  reportsView: "reports.view",
  reportsExport: "reports.export",
  attendanceView: "attendance.view",
  attendanceManage: "attendance.manage",
  irView: "ir.view",
  irManage: "ir.manage",
  offboardingView: "offboarding.view",
  offboardingManage: "offboarding.manage",
  contractsView: "contracts.view",
  contractsManage: "contracts.manage",
  taxView: "tax.view",
  taxExport: "tax.export",
  bpjsView: "bpjs.view",
  bpjsExport: "bpjs.export",
  bonusView: "bonus.view",
  bonusManage: "bonus.manage",
  loansView: "loans.view",
  loansManage: "loans.manage",
  loansApprove: "loans.approve",
  loansWaive: "loans.waive",
  compensationView: "compensation.view",
  compensationManage: "compensation.manage",
  rolesManage: "roles.manage",
  usersManage: "users.manage",
} as const;

export function can(session: Pick<UserSession, "permissions"> | null | undefined, permission: string): boolean {
  return Boolean(session?.permissions?.includes(permission));
}

export function canAny(session: Pick<UserSession, "permissions"> | null | undefined, permissions: readonly string[]): boolean {
  return permissions.some((p) => can(session, p));
}

export function homeFor(session: Pick<UserSession, "permissions">): string {
  return can(session, P.adminAccess) ? "/admin" : "/portal";
}

export interface NavChild {
  name: string;
  href: string;
  anyOf?: readonly string[];
}

export interface NavRoute {
  prefix: string;
  anyOf: readonly string[];
}

export interface NavItem {
  name: string;
  href: string;
  icon: LucideIcon;
  /** Visible when the user holds any of these permissions; omitted means everyone. */
  anyOf?: readonly string[];
  /** Hidden when the user holds this permission (employee home vs admin dashboard). */
  hideWith?: string;
  badge?: "approvals";
  /** Extra path prefixes that belong to this entry (detail pages living elsewhere). */
  extra?: readonly string[];
  /** Sub-menu shown under the entry; each child must live under the entry's own route. */
  children?: readonly NavChild[];
  /** Routes that belong to this entry but need their own permission (pages gathered under Pengaturan). */
  extraRoutes?: readonly NavRoute[];
}

export interface NavSection {
  title: string;
  items: NavItem[];
}

export interface SettingsEntry {
  title: string;
  text: string;
  href: string;
  anyOf: readonly string[];
}

export interface SettingsGroup {
  key: string;
  title: string;
  text: string;
  entries: SettingsEntry[];
}

/** Everything a tenant can configure, grouped once so the sidebar and the Pengaturan page never drift apart. */
export const SETTINGS_GROUPS: SettingsGroup[] = [
  {
    key: "data", title: "Data dan organisasi", text: "Struktur perusahaan dan data tambahan karyawan.",
    entries: [
      { title: "Profil perusahaan", text: "Nama, alamat, kontak, dan NPWP yang dipakai pada surat dan dokumen.", href: "/admin/settings/company", anyOf: [P.settingsView] },
      { title: "Departemen dan kantor", text: "Struktur divisi, kepala, dan lokasi kerja.", href: "/admin/organization", anyOf: [P.organizationView] },
      { title: "Field tambahan", text: "Isian khas perusahaan untuk karyawan, kandidat, kontrak, pinjaman, dan lainnya.", href: "/admin/custom-fields", anyOf: [P.fieldsManage] },
      { title: "Sinkronisasi data", text: "Unggah CSV karyawan dan tinjau perubahannya.", href: "/admin/employee-sync", anyOf: [P.employeesSync] },
    ],
  },
  {
    key: "payroll", title: "Payroll", text: "Parameter perhitungan, tarif regulasi, dan komponen gaji.",
    entries: [
      { title: "Parameter perhitungan", text: "Lembur, pembagi potongan, batas upah, pinjaman, THR, dan tanggal gajian.", href: "/admin/settings", anyOf: [P.settingsView] },
      { title: "Tarif regulasi", text: "Tarif PPh 21, PTKP, dan iuran BPJS.", href: "/admin/settings?tab=rates", anyOf: [P.settingsView] },
      { title: "Komponen gaji", text: "Katalog tunjangan tetap dan variabel: nominal bawaan, kena pajak, dasar BPJS, dan status aktif.", href: "/admin/compensation", anyOf: [P.compensationView] },
    ],
  },
  {
    key: "attendance", title: "Kehadiran dan cuti", text: "Jam kerja dan aturan yang menghubungkan kehadiran dengan payroll.",
    entries: [
      { title: "Shift kerja", text: "Jam masuk, jam pulang, toleransi terlambat, dan penugasan shift.", href: "/admin/attendance?tab=shifts", anyOf: [P.attendanceView] },
      { title: "Kalender libur", text: "Libur nasional, cuti bersama, dan libur perusahaan. Dipakai penjaga absen dan hitungan hari kerja payroll.", href: "/admin/attendance?tab=holidays", anyOf: [P.attendanceView] },
      { title: "Lokasi kerja dan bukti absen", text: "Titik dan radius area absen, penugasan karyawan, perangkat, dan daftar absen yang ditandai untuk ditinjau. Kebijakan lokasi, selfie, perangkat, dan masa simpan ada pada parameter kelompok Kehadiran.", href: "/admin/attendance?tab=locations", anyOf: [P.attendanceView] },
      { title: "Aturan absen", text: "Jendela absen masuk dan pulang, jarak minimum, toleransi, dan absen di hari libur ada pada parameter kelompok Kehadiran.", href: "/admin/settings", anyOf: [P.settingsView] },
      { title: "Jenis cuti", text: "Kuota, batas hari berturut-turut, cuti dibayar atau tidak, lampiran, dan status aktif.", href: "/admin/settings/leave-types", anyOf: [P.settingsView] },
      { title: "Aturan payroll absensi", text: "Potongan terlambat dan pulang lebih awal serta tunjangan kehadiran, berversi tanggal efektif, dengan pratinjau dampak. Aktif bila parameter Absensi memengaruhi payroll dinyalakan.", href: "/admin/attendance/payroll-rules", anyOf: [P.settingsView] },
      { title: "Potongan hari tidak hadir", text: "Aktifkan potongan gaji dan atur pembaginya di parameter perhitungan.", href: "/admin/settings", anyOf: [P.settingsView] },
    ],
  },
  {
    key: "recruitment", title: "Rekrutmen", text: "Alur persetujuan, penilaian interview, dan field khusus rekrutmen.",
    entries: [
      { title: "Alur persetujuan", text: "Siapa yang menyetujui requisition dan penawaran, per departemen dan nominal.", href: "/admin/recruitment/settings", anyOf: [P.recruitmentManage, P.settingsManage] },
      { title: "Tahapan pipeline", text: "Susun tahap seleksi, catatan wajib atau opsional, dan siapa yang boleh memindahkan kandidat.", href: "/admin/recruitment/settings?tab=stages", anyOf: [P.recruitmentManage, P.settingsManage] },
      { title: "Kriteria interview", text: "Kriteria scorecard yang dinilai pewawancara.", href: "/admin/recruitment/settings?tab=criteria", anyOf: [P.recruitmentManage, P.settingsManage] },
      { title: "Field tambahan rekrutmen", text: "Field khusus kandidat, requisition, dan lowongan.", href: "/admin/recruitment/settings?tab=documents", anyOf: [P.recruitmentManage, P.settingsManage] },
    ],
  },
  {
    key: "documents", title: "Dokumen dan surat", text: "Templat surat dengan merge field, kop surat, dan riwayat versi.",
    entries: [
      { title: "Surat penawaran kerja", text: "Isi surat, penandatangan, dan batas jawab.", href: "/admin/templates/offer_letter", anyOf: [P.templatesView] },
      { title: "Surat peringatan", text: "Teguran lisan dan SP1 sampai SP3.", href: "/admin/templates/warning_letter", anyOf: [P.templatesView] },
      { title: "Surat keterangan kerja", text: "Surat resmi untuk karyawan aktif.", href: "/admin/templates/employment_certificate", anyOf: [P.templatesView] },
    ],
  },
  {
    key: "performance", title: "Kinerja dan KPI", text: "Skala nilai, pengali bonus, dan pengaruh tindakan disiplin pada penilaian.",
    entries: [
      { title: "Skala nilai dan pengali bonus", text: "Rentang nilai ke grade dan besar pengali bonus kinerja.", href: "/admin/kpi/settings", anyOf: [P.kpiView] },
      { title: "Hukuman tindakan disiplin", text: "Poin pengurang nilai KPI dan penahanan bonus untuk teguran lisan dan SP1 sampai SP3.", href: "/admin/kpi/settings", anyOf: [P.kpiView] },
      { title: "Templat indikator KPI", text: "Indikator, target, dan bobot per jabatan.", href: "/admin/kpi?tab=templates", anyOf: [P.kpiView] },
    ],
  },
  {
    key: "security", title: "Akses dan keamanan", text: "Siapa boleh melakukan apa, dan jejak perubahan.",
    entries: [
      { title: "Peran dan hak akses", text: "Kumpulan izin per peran, tersimpan di database.", href: "/admin/roles", anyOf: [P.rolesManage] },
      { title: "Pengguna", text: "Akun, peran, dan status aktif.", href: "/admin/users", anyOf: [P.usersManage] },
      { title: "Log audit", text: "Penelusuran semua perubahan penting.", href: "/admin/audit-logs", anyOf: [P.auditView] },
    ],
  },
];

const SETTINGS_ANY = Array.from(new Set(SETTINGS_GROUPS.flatMap((g) => g.entries.flatMap((e) => e.anyOf))));

/** Groups and entries the session may open; empty groups are dropped. */
export function settingsFor(session: Pick<UserSession, "permissions">): SettingsGroup[] {
  return SETTINGS_GROUPS.map((g) => ({ ...g, entries: g.entries.filter((e) => canAny(session, e.anyOf)) })).filter((g) => g.entries.length > 0);
}

const modulePath = (slug: string) => `/admin/modules/${slug}`;

const NAV: NavSection[] = [
  {
    title: "Utama",
    items: [
      { name: "Dashboard", href: "/admin", icon: Home, anyOf: [P.adminAccess] },
      { name: "Dashboard", href: "/portal", icon: Home, hideWith: P.adminAccess },
      { name: "Approval", href: "/admin/meja-saya", icon: CheckSquare, anyOf: [P.approvalsAll, P.approvalsMoney], badge: "approvals", extra: ["/portal/approvals"] },
      { name: "Persetujuan Tim", href: "/portal/team", icon: Users, anyOf: [P.approvalsTeam], badge: "approvals", extra: ["/portal/approvals"] },
      { name: "Tim Saya", href: "/admin/attendance/team", icon: UsersRound, anyOf: [P.approvalsTeam] },
    ],
  },
  {
    title: "Akun Saya",
    items: [
      { name: "Slip Gaji", href: "/portal/payslips", icon: FileText },
      { name: "Cuti & Izin", href: "/portal/leave", icon: Calendar },
      { name: "Kehadiran Saya", href: "/portal/attendance", icon: Clock },
      { name: "KPI", href: "/portal/kpi", icon: TrendingUp },
      { name: "Interview Saya", href: "/portal/interviews", icon: CalendarClock, anyOf: [P.recruitmentInterview] },
      { name: "Pengajuan Saya", href: "/portal/requests", icon: ClipboardList, extra: ["/portal/approvals"] },
      { name: "Pinjaman Saya", href: "/portal/loans", icon: HandCoins },
    ],
  },
  {
    title: "SDM",
    items: [
      { name: "Karyawan", href: "/admin/employees", icon: UserRound, anyOf: [P.employeesView], children: [
        { name: "Daftar karyawan", href: "/admin/employees" },
        { name: "Tambah karyawan", href: "/admin/employees/new", anyOf: [P.employeesManage] },
      ] },
      { name: "Organisasi", href: "/admin/organization", icon: Network, anyOf: [P.organizationView], children: [
        { name: "Departemen", href: "/admin/organization" },
        { name: "Kantor", href: "/admin/organization?tab=offices" },
      ] },
      { name: "Kontrak & Mutasi", href: "/admin/contracts", icon: FileSignature, anyOf: [P.contractsView], children: [
        { name: "Kontrak", href: "/admin/contracts" },
        { name: "Mutasi", href: "/admin/contracts?tab=movements" },
      ] },
      { name: "Kehadiran", href: "/admin/attendance", icon: Clock, anyOf: [P.attendanceView], children: [
        { name: "Rekap harian", href: "/admin/attendance" },
        { name: "Tim hari ini", href: "/admin/attendance/team" },
        { name: "Rekap bulanan", href: "/admin/attendance/recap" },
        { name: "Shift", href: "/admin/attendance?tab=shifts" },
        { name: "Kalender libur", href: "/admin/attendance?tab=holidays" },
        { name: "Lokasi kerja", href: "/admin/attendance?tab=locations" },
        { name: "Perlu ditinjau", href: "/admin/attendance?tab=anomalies" },
        { name: "Koreksi absensi", href: "/admin/attendance?tab=corrections" },
        { name: "Aturan payroll absensi", href: "/admin/attendance/payroll-rules", anyOf: [P.settingsView] },
      ] },
      { name: "Cuti", href: "/admin/leave", icon: CalendarDays, anyOf: [P.leaveManage] },
      { name: "Hubungan Industrial", href: "/admin/discipline", icon: Scale, anyOf: [P.irView], children: [
        { name: "Tindakan disiplin", href: "/admin/discipline" },
        { name: "Tindakan baru", href: "/admin/discipline/new", anyOf: [P.irManage] },
      ] },
      { name: "Offboarding", href: "/admin/offboarding", icon: UserMinus, anyOf: [P.offboardingView], children: [
        { name: "Daftar offboarding", href: "/admin/offboarding" },
        { name: "Mulai offboarding", href: "/admin/offboarding/new", anyOf: [P.offboardingManage] },
      ] },
    ],
  },
  {
    title: "Payroll",
    items: [
      { name: "Payroll Run", href: "/admin/payroll", icon: Banknote, anyOf: [P.payrollView] },
      { name: "Simulasi Gaji", href: "/admin/simulation", icon: SlidersHorizontal, anyOf: [P.payrollSimulate] },
      { name: "Input Variabel", href: "/admin/payroll-inputs", icon: ListPlus, anyOf: [P.payrollView] },
      { name: "THR & Bonus", href: "/admin/bonus", icon: Gift, anyOf: [P.bonusView] },
      { name: "Pinjaman", href: "/admin/loans", icon: HandCoins, anyOf: [P.loansView] },
      { name: "Reimbursement", href: "/admin/reimbursements", icon: Receipt, anyOf: [P.approvalsAll, P.approvalsMoney] },
      { name: "Pajak PPh 21", href: "/admin/tax", icon: Landmark, anyOf: [P.taxView], children: [
        { name: "Bulanan", href: "/admin/tax" },
        { name: "Rekap tahunan", href: "/admin/tax?tab=annual" },
      ] },
      { name: "BPJS", href: "/admin/bpjs", icon: HeartPulse, anyOf: [P.bpjsView] },
      { name: "Pencairan & Jurnal", href: "/admin/disbursement", icon: ArrowLeftRight, anyOf: [P.payrollExport] },
    ],
  },
  {
    title: "Rekrutmen",
    items: [
      { name: "Requisition", href: "/admin/recruitment/requisitions", icon: ClipboardCheck, anyOf: [P.recruitmentView] },
      { name: "Lowongan", href: "/admin/recruitment/postings", icon: Megaphone, anyOf: [P.recruitmentView] },
      { name: "Pipeline", href: "/admin/recruitment/pipeline", icon: Columns3, anyOf: [P.recruitmentView] },
      { name: "Kandidat", href: "/admin/recruitment/candidates", icon: UserSearch, anyOf: [P.recruitmentView] },
      { name: "Interview", href: "/admin/recruitment/interviews", icon: CalendarClock, anyOf: [P.recruitmentView] },
      { name: "Offering", href: "/admin/recruitment/offers", icon: Handshake, anyOf: [P.recruitmentView] },
      { name: "Manpower Plan", href: "/admin/recruitment/manpower", icon: Target, anyOf: [P.recruitmentView] },
    ],
  },
  {
    title: "Analitik",
    items: [{ name: "Laporan", href: "/admin/reports", icon: BarChart3, anyOf: [P.reportsView], children: [
        { name: "Headcount", href: "/admin/reports" },
        { name: "Masuk & keluar", href: "/admin/reports?r=turnover" },
        { name: "Biaya tenaga kerja", href: "/admin/reports?r=payroll-cost", anyOf: [P.payrollView] },
        { name: "Pemakaian cuti", href: "/admin/reports?r=leave" },
        { name: "Kontrak berakhir", href: "/admin/reports?r=contracts" },
        { name: "Kehadiran", href: "/admin/reports?r=attendance" },
      ] }],
  },
  {
    title: "Sistem",
    items: [
      { name: "Manajemen KPI", href: "/admin/kpi", icon: TrendingUp, anyOf: [P.kpiView] },
      {
        name: "Pengaturan", href: "/admin/pengaturan", icon: Settings2, anyOf: SETTINGS_ANY,
        children: SETTINGS_GROUPS.map((g) => ({ name: g.title, href: `/admin/pengaturan?g=${g.key}`, anyOf: g.entries.flatMap((e) => e.anyOf) })),
        extraRoutes: [
          { prefix: "/admin/settings", anyOf: [P.settingsView] },
          { prefix: "/admin/compensation", anyOf: [P.compensationView] },
          { prefix: "/admin/custom-fields", anyOf: [P.fieldsManage] },
          { prefix: "/admin/employee-sync", anyOf: [P.employeesSync] },
          { prefix: "/admin/roles", anyOf: [P.rolesManage] },
          { prefix: "/admin/users", anyOf: [P.usersManage] },
          { prefix: "/admin/templates", anyOf: [P.templatesView] },
          { prefix: "/admin/audit-logs", anyOf: [P.auditView] },
          { prefix: "/admin/recruitment/settings", anyOf: [P.recruitmentManage, P.settingsManage] },
        ],
      },
    ],
  },
];

let disabledMenus: ReadonlySet<string> = new Set();

/** Menus the company switched off. Hiding is a convenience; the server still checks permissions on every route. */
export function setDisabledMenus(keys: readonly string[]): void {
  disabledMenus = new Set(keys);
}

export function allNavSections(): readonly NavSection[] {
  return NAV;
}

export function navFor(session: Pick<UserSession, "permissions">): NavSection[] {
  const visible = (i: NavItem) =>
    (!i.anyOf || canAny(session, i.anyOf)) && (!i.hideWith || !can(session, i.hideWith)) && !disabledMenus.has(i.href);
  const withChildren = (i: NavItem): NavItem => {
    const kids = i.children?.filter((c) => !c.anyOf || canAny(session, c.anyOf));
    return { ...i, children: kids && kids.length > 1 ? kids : undefined };
  };
  return NAV.map((s) => ({ ...s, items: s.items.filter(visible).map(withChildren) })).filter((s) => s.items.length > 0);
}

/** Query keys that tell the children of one entry apart (tab, r ...). */
function distinguishingKeys(children: readonly NavChild[]): string[] {
  return Array.from(new Set(children.flatMap((c) => Array.from(new URLSearchParams(c.href.split("?")[1] ?? "").keys()))));
}

/** The most specific child of an entry for the current URL. A child without a query is the default and only wins while no sibling's key is present. */
export function activeChild(item: NavItem, pathname: string, search: URLSearchParams): string | undefined {
  const kids = item.children ?? [];
  const keys = distinguishingKeys(kids);
  let best: { href: string; score: number } | undefined;
  for (const c of kids) {
    const [path, query = ""] = c.href.split("?");
    if (!isActivePath(pathname, path)) continue;
    const want = new URLSearchParams(query);
    const entries = Array.from(want.entries());
    const queryOk = entries.length > 0 ? entries.every(([k, v]) => search.get(k) === v) : keys.every((k) => !search.has(k));
    if (!queryOk) continue;
    const score = path.length * 10 + entries.length;
    if (!best || score > best.score) best = { href: c.href, score };
  }
  return best?.href;
}

export function isActivePath(pathname: string, href: string): boolean {
  if (href === "/admin" || href === "/portal") return pathname === href;
  return pathname === href || pathname.startsWith(`${href}/`);
}

/** The single most specific menu item for a path, so nested routes never light up two entries. */
export function matchedPrefix(item: NavItem, pathname: string): string | undefined {
  return [item.href, ...(item.extra ?? []), ...(item.extraRoutes ?? []).map((r) => r.prefix)].find((prefix) => isActivePath(pathname, prefix));
}

export function activeItem(sections: NavSection[], pathname: string): NavItem | undefined {
  return sections
    .flatMap((s) => s.items)
    .filter((i) => matchedPrefix(i, pathname))
    .sort((a, b) => (matchedPrefix(b, pathname)?.length ?? 0) - (matchedPrefix(a, pathname)?.length ?? 0))[0];
}

export function canAccess(session: Pick<UserSession, "permissions">, pathname: string): boolean {
  if (!pathname.startsWith("/admin") && !pathname.startsWith("/portal")) return true;
  return navFor(session).some((sec) =>
    sec.items.some((i) =>
      [i.href, ...(i.extra ?? [])].some((p) => isActivePath(pathname, p)) || (i.extraRoutes ?? []).some((r) => isActivePath(pathname, r.prefix) && canAny(session, r.anyOf)),
    ),
  );
}
