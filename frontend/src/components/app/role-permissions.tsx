"use client";

import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import type { MenuCard, MenuPermissionMap, PermissionDef } from "@/lib/rbac-menus";

interface RolePermissionsProps {
  map: MenuPermissionMap;
  selected: ReadonlySet<string>;
  /** Permissions the actor may not hand out (not held by them) or that are locked for this role. */
  isDisabled: (key: string) => boolean;
  onChange: (next: Set<string>) => void;
}

function PermissionRow({ p, checked, disabled, onToggle }: { p: PermissionDef; checked: boolean; disabled: boolean; onToggle: () => void }) {
  return (
    <div className="flex items-start gap-2">
      <Checkbox id={`perm-${p.key}`} checked={checked} disabled={disabled} onCheckedChange={onToggle} className="mt-0.5" />
      <Label htmlFor={`perm-${p.key}`} className="font-normal leading-snug">
        <span className="block text-sm text-foreground">{p.label}</span>
        <span className="block text-sm text-muted-foreground">{p.key}</span>
      </Label>
    </div>
  );
}

function MenuBlock({ menu, selected, isDisabled, onChange }: { menu: MenuCard } & Omit<RolePermissionsProps, "map">) {
  const all = [...menu.access, ...menu.actions];
  const editable = all.filter((p) => !isDisabled(p.key));
  const granted = all.filter((p) => selected.has(p.key)).length;
  const toggle = (key: string) => {
    const next = new Set(selected);
    if (next.has(key)) next.delete(key);
    else next.add(key);
    onChange(next);
  };
  const setAll = (on: boolean) => {
    const next = new Set(selected);
    editable.forEach((p) => (on ? next.add(p.key) : next.delete(p.key)));
    onChange(next);
  };
  const allOn = editable.length > 0 && editable.every((p) => selected.has(p.key));
  return (
    <section className="rounded-lg border border-border bg-card p-4">
      <div className="flex items-center justify-between gap-3">
        <div>
          <h4 className="text-sm font-medium text-foreground">{menu.name}</h4>
          <p className="text-sm text-muted-foreground">{granted} dari {all.length} izin aktif</p>
        </div>
        {editable.length > 0 && (
          <button type="button" onClick={() => setAll(!allOn)} className="text-sm text-warning hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring rounded">
            {allOn ? "Kosongkan" : "Pilih semua"}
          </button>
        )}
      </div>
      {menu.access.length > 0 && (
        <div className="mt-3 space-y-2">
          <p className="text-sm font-medium text-muted-foreground">Boleh membuka menu</p>
          {menu.access.map((p) => <PermissionRow key={p.key} p={p} checked={selected.has(p.key)} disabled={isDisabled(p.key)} onToggle={() => toggle(p.key)} />)}
        </div>
      )}
      {menu.actions.length > 0 && (
        <div className="mt-3 space-y-2">
          <p className="text-sm font-medium text-muted-foreground">Boleh melakukan</p>
          {menu.actions.map((p) => <PermissionRow key={p.key} p={p} checked={selected.has(p.key)} disabled={isDisabled(p.key)} onToggle={() => toggle(p.key)} />)}
        </div>
      )}
    </section>
  );
}

export function RolePermissions({ map, selected, isDisabled, onChange }: RolePermissionsProps) {
  return (
    <div className="space-y-6">
      {map.sections.map((s) => (
        <div key={s.title} className="space-y-3">
          <h3 className="text-sm font-medium uppercase tracking-wider text-muted-foreground">{s.title}</h3>
          <div className="grid grid-cols-1 xl:grid-cols-2 gap-3">
            {s.menus.map((m) => <MenuBlock key={m.href} menu={m} selected={selected} isDisabled={isDisabled} onChange={onChange} />)}
          </div>
        </div>
      ))}
      {map.other.length > 0 && (
        <div className="space-y-3">
          <h3 className="text-sm font-medium uppercase tracking-wider text-muted-foreground">Lainnya</h3>
          <section className="rounded-lg border border-border bg-card p-4 space-y-2">
            {map.other.map((p) => (
              <PermissionRow key={p.key} p={p} checked={selected.has(p.key)} disabled={isDisabled(p.key)} onToggle={() => {
                const next = new Set(selected);
                if (next.has(p.key)) next.delete(p.key);
                else next.add(p.key);
                onChange(next);
              }} />
            ))}
          </section>
        </div>
      )}
    </div>
  );
}
