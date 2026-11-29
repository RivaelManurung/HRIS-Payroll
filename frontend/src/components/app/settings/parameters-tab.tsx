"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { can, P } from "@/lib/roles";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { MoneyInput } from "@/components/ui/money-input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";

interface Definition {
  key: string;
  label: string;
  group: string;
  type: "int" | "bool" | "decimal" | "money" | "text" | "enum" | "longtext";
  unit?: string;
  default: number | boolean | string;
  min: number;
  max: number;
  help?: string;
  options?: Array<{ value: string; label: string }>;
  legal?: boolean;
}

type Values = Record<string, number | boolean | string>;

interface Response {
  definitions: Definition[];
  values: Values;
  warnings?: Array<{ key: string; message: string }>;
}

const GROUP_ORDER = ["Payroll", "BPJS", "Pajak", "Lembur", "Kehadiran", "THR", "Pinjaman", "Kontrak", "Hubungan industrial"];

export function ParametersTab() {
  const canEdit = can(getAuthUser(), P.settingsManage);
  const [defs, setDefs] = useState<Definition[]>([]);
  const [saved, setSaved] = useState<Values>({});
  const [draft, setDraft] = useState<Values>({});
  const [saving, setSaving] = useState(false);
  const [warnings, setWarnings] = useState<Array<{ key: string; message: string }>>([]);

  const load = useCallback(async () => {
    try {
      const res = await apiFetch<Response>("/api/admin/settings");
      setDefs(res.definitions);
      setSaved(res.values);
      setDraft(res.values);
      setWarnings(res.warnings ?? []);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal memuat parameter");
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const groups = useMemo(() => {
    const map = new Map<string, Definition[]>();
    defs.forEach((d) => map.set(d.group, [...(map.get(d.group) ?? []), d]));
    return Array.from(map.entries()).sort((a, b) => GROUP_ORDER.indexOf(a[0]) - GROUP_ORDER.indexOf(b[0]));
  }, [defs]);

  const changed = defs.filter((d) => draft[d.key] !== saved[d.key]);

  const save = async () => {
    setSaving(true);
    try {
      const values = Object.fromEntries(changed.map((d) => [d.key, draft[d.key]]));
      await apiFetch("/api/admin/settings", { method: "PUT", body: JSON.stringify({ values }) });
      toast.success("Parameter disimpan. Hitung ulang periode yang masih terbuka agar hasilnya mengikuti.");
      await load();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal menyimpan parameter");
    } finally {
      setSaving(false);
    }
  };

  const setValue = (key: string, v: number | boolean | string) => setDraft((d) => ({ ...d, [key]: v }));

  const field = (d: Definition) => {
    const value = draft[d.key];
    if (d.type === "bool") {
      return (
        <div className="flex items-center gap-2">
          <Checkbox id={d.key} checked={value === true} disabled={!canEdit} onCheckedChange={(v) => setValue(d.key, v === true)} />
          <Label htmlFor={d.key}>{d.label}</Label>
        </div>
      );
    }
    return (
      <div className="space-y-1.5">
        <Label htmlFor={d.key} className="text-xs font-medium text-foreground">
          {d.label}
          {d.unit ? <span className="ml-1 text-xs font-normal text-muted-foreground">({d.unit})</span> : null}
          {d.legal ? <span className="ml-1 text-[10px] font-normal text-muted-foreground">(maksimum {d.max} sesuai hukum)</span> : null}
        </Label>
        {d.type === "money" ? (
          <MoneyInput
            id={d.key}
            value={typeof value === "number" ? value : null}
            disabled={!canEdit}
            onValueChange={(v) => setValue(d.key, v ?? 0)}
            max={d.max}
            className="bg-card"
          />
        ) : d.type === "enum" ? (
          <Select value={typeof value === "string" ? value : ""} disabled={!canEdit} onValueChange={(v) => setValue(d.key, v)}>
            <SelectTrigger id={d.key} className="bg-card"><SelectValue /></SelectTrigger>
            <SelectContent>{d.options?.map((o) => <SelectItem key={o.value} value={o.value}>{o.label}</SelectItem>)}</SelectContent>
          </Select>
        ) : d.type === "longtext" ? (
          <>
            <Textarea
              id={d.key}
              rows={8}
              maxLength={d.max}
              disabled={!canEdit}
              className="bg-card text-xs"
              value={typeof value === "string" ? value : ""}
              onChange={(e) => setValue(d.key, e.target.value)}
            />
            <p className={`text-[11px] ${typeof value === "string" && value.trim().length < d.min ? "text-destructive" : "text-muted-foreground"}`}>
              {typeof value === "string" ? value.trim().length : 0} / {d.max} karakter (minimal {d.min})
            </p>
          </>
        ) : d.type === "text" ? (
          <Input
            id={d.key}
            inputMode="numeric"
            disabled={!canEdit}
            className="bg-card font-mono text-xs"
            value={typeof value === "string" ? value : ""}
            onChange={(e) => setValue(d.key, e.target.value.replace(/\D/g, ""))}
          />
        ) : (
          <Input
            id={d.key}
            inputMode="decimal"
            disabled={!canEdit}
            className="bg-card font-mono text-xs"
            value={String(value ?? "").replace(".", ",")}
            onChange={(e) => {
              const n = Number(e.target.value.replace(",", "."));
              if (e.target.value === "") return setValue(d.key, 0);
              if (Number.isFinite(n)) setValue(d.key, d.type === "int" ? Math.trunc(n) : n);
            }}
          />
        )}
        {d.help && <p className="text-[11px] text-muted-foreground leading-normal">{d.help}</p>}
      </div>
    );
  };

  return (
    <div className="space-y-6">
      {warnings.length > 0 && (
        <div role="alert" className="rounded-xl border border-warning/30 bg-warning/10 p-4 text-xs text-foreground">
          <p className="font-semibold">Nilai tersimpan melebihi batas hukum</p>
          <ul className="mt-1 list-disc space-y-0.5 pl-4">
            {warnings.map((w) => <li key={w.key}>{w.message} Simpan ulang nilai yang sah untuk menghilangkan peringatan ini.</li>)}
          </ul>
        </div>
      )}
      <div className="grid grid-cols-1 md:grid-cols-2 gap-5">
        {groups.map(([group, items]) => (
          <Card key={group} className="rounded-xl border-border shadow-sm flex flex-col justify-between">
            <CardHeader className="pb-3 border-b border-border bg-muted/50">
              <div className="flex items-center justify-between">
                <CardTitle className="text-sm font-semibold text-foreground">{group}</CardTitle>
                <span className="text-[11px] text-muted-foreground font-medium">{items.length} parameter</span>
              </div>
            </CardHeader>
            <CardContent className="p-4 space-y-4">
              {items.map((d) => (
                <div key={d.key}>{field(d)}</div>
              ))}
            </CardContent>
          </Card>
        ))}
      </div>

      {canEdit && (
        <div className="sticky bottom-4 z-10 flex items-center justify-between rounded-xl border border-border bg-card/95 p-4 shadow-lg backdrop-blur-sm">
          <div>
            <p className="text-xs font-semibold text-foreground">
              {changed.length > 0 ? `${changed.length} parameter telah diubah` : "Parameter tersinkronisasi"}
            </p>
            <p className="text-[11px] text-muted-foreground">
              {changed.length > 0
                ? "Simpan perubahan agar diterapkan pada kalkulasi payroll berikutnya."
                : "Semua nilai parameter tersimpan di server."}
            </p>
          </div>
          <div className="flex items-center gap-2">
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={changed.length === 0 || saving}
              onClick={() => setDraft(saved)}
              className="h-8 text-xs"
            >
              Batalkan
            </Button>
            <Button
              type="button"
              size="sm"
              disabled={changed.length === 0 || saving}
              onClick={save}
              className="h-8 text-xs"
            >
              {saving ? "Menyimpan..." : `Simpan ${changed.length ? `(${changed.length})` : ""} Perubahan`}
            </Button>
          </div>
        </div>
      )}
    </div>
  );
}
