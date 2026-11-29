import { describe, expect, it } from "vitest";
import { groupPermissionsByMenu, type PermissionDef } from "./rbac-menus";
import { P } from "./roles";

const catalog: PermissionDef[] = [
  { key: P.adminAccess, label: "Masuk admin", group: "Umum" },
  { key: P.payrollView, label: "Melihat payroll", group: "Payroll" },
  { key: P.payrollManage, label: "Mengelola payroll", group: "Payroll" },
  { key: P.payrollExport, label: "Ekspor", group: "Payroll" },
  { key: P.loansView, label: "Melihat pinjaman", group: "Payroll" },
  { key: P.auditView, label: "Log audit", group: "Sistem" },
  { key: "unknown.thing", label: "Tak dikenal", group: "Lain" },
];

describe("groupPermissionsByMenu", () => {
  const map = groupPermissionsByMenu(catalog);
  const cards = map.sections.flatMap((s) => s.menus);
  const find = (name: string) => cards.find((c) => c.name === name);

  it("gives each permission exactly one owner", () => {
    const placed = [...cards.flatMap((c) => [...c.access, ...c.actions]), ...map.other].map((p) => p.key);
    expect(placed.sort()).toEqual(catalog.map((p) => p.key).sort());
  });
  it("lists the permission that opens a menu as its access and the rest of the group as actions", () => {
    const run = find("Payroll Run");
    expect(run?.access.map((p) => p.key)).toContain(P.payrollView);
    expect(run?.actions.map((p) => p.key)).toContain(P.payrollManage);
    expect(find("Pinjaman")?.access.map((p) => p.key)).toEqual([P.loansView]);
  });
  it("sends unclaimed permissions to the leftover list", () => {
    expect(map.other.map((p) => p.key)).toContain("unknown.thing");
  });
});
