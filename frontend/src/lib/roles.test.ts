import { describe, expect, it } from "vitest";
import { activeChild, can, canAccess, homeFor, navFor, P, settingsFor } from "./roles";

const session = (...permissions: string[]) => ({ permissions });
const names = (s: ReturnType<typeof session>) => navFor(s).flatMap((sec) => sec.items.map((i) => i.name));

describe("permission checks", () => {
  it("checks permissions, never role names", () => {
    expect(can(session(P.payrollView), P.payrollView)).toBe(true);
    expect(can(session(), P.payrollView)).toBe(false);
    expect(can(null, P.payrollView)).toBe(false);
  });
  it("sends staff with admin access to /admin and everyone else to /portal", () => {
    expect(homeFor(session(P.adminAccess))).toBe("/admin");
    expect(homeFor(session())).toBe("/portal");
  });
});

describe("navigation", () => {
  it("shows a menu entry only with its permission", () => {
    expect(names(session(P.adminAccess))).not.toContain("Pengaturan");
    expect(names(session(P.adminAccess, P.auditView))).toContain("Pengaturan");
    expect(names(session(P.adminAccess, P.recruitmentView))).toContain("Requisition");
  });
  it("blocks routes that are not in the user's menu", () => {
    const s = session(P.adminAccess, P.reportsView);
    expect(canAccess(s, "/admin/reports")).toBe(true);
    expect(canAccess(s, "/admin/audit-logs")).toBe(false);
    expect(canAccess(s, "/admin/recruitment/offers")).toBe(false);
  });
  it("lets unrelated paths through", () => {
    expect(canAccess(session(), "/login")).toBe(true);
  });
});

describe("sub-menu", () => {
  const item = navFor(session(P.adminAccess, P.reportsView, P.payrollView)).flatMap((s) => s.items).find((i) => i.name === "Laporan")!;
  const at = (path: string, query = "") => activeChild(item, path, new URLSearchParams(query));

  it("marks the default child only while no sibling key is present", () => {
    expect(at("/admin/reports")).toBe("/admin/reports");
    expect(at("/admin/reports", "r=leave")).toBe("/admin/reports?r=leave");
    expect(at("/admin/reports", "r=unknown")).toBeUndefined();
  });
  it("hides a child the user may not open, and drops a menu left with one child", () => {
    const without = navFor(session(P.adminAccess, P.reportsView)).flatMap((s) => s.items).find((i) => i.name === "Laporan")!;
    expect(without.children?.map((c) => c.name)).not.toContain("Biaya tenaga kerja");
    const emp = navFor(session(P.adminAccess, P.employeesView)).flatMap((s) => s.items).find((i) => i.name === "Karyawan")!;
    expect(emp.children).toBeUndefined();
  });
});

describe("Pengaturan", () => {
  const find = (s: ReturnType<typeof session>) => navFor(s).flatMap((sec) => sec.items).find((i) => i.name === "Pengaturan");
  it("appears when any settings page is allowed and lists only the groups the user can open", () => {
    expect(find(session(P.adminAccess))).toBeUndefined();
    const item = find(session(P.adminAccess, P.templatesView));
    expect(item?.children).toBeUndefined(); // a single group does not need a dropdown
    expect(settingsFor(session(P.templatesView)).map((g) => g.key)).toEqual(["documents"]);
    expect(settingsFor(session(P.rolesManage, P.auditView, P.templatesView)).map((g) => g.key)).toEqual(["documents", "security"]);
  });
  it("lets a page under Pengaturan open only with its own permission", () => {
    const s = session(P.adminAccess, P.templatesView);
    expect(canAccess(s, "/admin/templates/offer_letter")).toBe(true);
    expect(canAccess(s, "/admin/roles")).toBe(false);
    expect(canAccess(s, "/admin/audit-logs")).toBe(false);
    expect(canAccess(session(P.adminAccess, P.rolesManage), "/admin/roles")).toBe(true);
  });
  it("no longer keeps the settings pages as separate menu entries", () => {
    const names = navFor(session(P.adminAccess, P.rolesManage, P.settingsView, P.fieldsManage)).flatMap((sec) => sec.items.map((i) => i.name));
    for (const gone of ["Kompensasi", "Setup Payroll", "Peran & Hak Akses", "Pengguna", "Field Tambahan", "Templat Dokumen", "Log Audit", "Sinkronisasi Data"]) expect(names).not.toContain(gone);
    expect(names).toContain("Pengaturan");
  });
});

describe("attendance menus", () => {
  it("shows Tim Saya to supervisors without attendance.view and lets them open the page", () => {
    const sup = session(P.approvalsTeam);
    expect(names(sup)).toContain("Tim Saya");
    expect(names(sup)).not.toContain("Kehadiran");
    expect(canAccess(sup, "/admin/attendance/team")).toBe(true);
    expect(canAccess(sup, "/admin/attendance/recap")).toBe(false);
    expect(canAccess(sup, "/admin/attendance")).toBe(false);
  });
  it("gives attendance viewers the team, recap and, with settings.view, payroll rules pages", () => {
    const hr = navFor(session(P.adminAccess, P.attendanceView, P.settingsView)).flatMap((sec) => sec.items).find((i) => i.name === "Kehadiran")!;
    const kids = hr.children?.map((c) => c.href) ?? [];
    expect(kids).toContain("/admin/attendance/team");
    expect(kids).toContain("/admin/attendance/recap");
    expect(kids).toContain("/admin/attendance/payroll-rules");
    const viewer = navFor(session(P.adminAccess, P.attendanceView)).flatMap((sec) => sec.items).find((i) => i.name === "Kehadiran")!;
    expect(viewer.children?.map((c) => c.href)).not.toContain("/admin/attendance/payroll-rules");
  });
});
