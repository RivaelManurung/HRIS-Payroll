"use client";

import { useEffect, useState } from "react";
import { apiFetch } from "@/lib/api";
import { STANDARD_SECTIONS, type FieldDef, type StandardField } from "@/lib/profile-fields";
import { DatePicker } from "@/components/app/date-picker";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { Field, NONE } from "./form-parts";

interface ProfileResponse {
  profile: Record<string, string>;
  custom: Record<string, unknown>;
  defs: FieldDef[];
  sensitive_visible: boolean;
}

export interface ProfileState {
  profile: Record<string, string>;
  custom: Record<string, unknown>;
  defs: FieldDef[];
  sensitive: boolean;
  setProfile: (key: string, value: string) => void;
  setCustom: (key: string, value: unknown) => void;
  /** Masked values must never be sent back, so sensitive fields are left out without permission. */
  payload: () => { profile: Record<string, string>; custom: Record<string, unknown> };
}

export function useProfile(ext?: string, canSensitive = false): ProfileState {
  const [profile, setProfileState] = useState<Record<string, string>>({});
  const [custom, setCustomState] = useState<Record<string, unknown>>({});
  const [defs, setDefs] = useState<FieldDef[]>([]);
  const [sensitive, setSensitive] = useState(canSensitive);

  useEffect(() => {
    if (ext) {
      apiFetch<ProfileResponse>(`/api/admin/people/${encodeURIComponent(ext)}/profile`)
        .then((r) => {
          setProfileState(r.profile ?? {});
          setCustomState(r.custom ?? {});
          setDefs(r.defs ?? []);
          setSensitive(r.sensitive_visible);
        })
        .catch(() => undefined);
    } else {
      apiFetch<FieldDef[]>("/api/admin/custom-fields").then((d) => setDefs(d ?? [])).catch(() => undefined);
    }
  }, [ext]);

  const payload = () => {
    const p = { ...profile };
    const c: Record<string, unknown> = {};
    if (!sensitive) {
      delete p.nik;
      delete p.kk_number;
    }
    for (const d of defs) {
      if (d.is_sensitive && !sensitive) continue;
      if (custom[d.key] !== undefined) c[d.key] = custom[d.key];
    }
    return { profile: p, custom: c };
  };

  return {
    profile, custom, defs, sensitive,
    setProfile: (k, v) => setProfileState((s) => ({ ...s, [k]: v })),
    setCustom: (k, v) => setCustomState((s) => ({ ...s, [k]: v })),
    payload,
  };
}

function StandardInput({ field, state }: { field: StandardField; state: ProfileState }) {
  const id = `p-${field.key}`;
  const value = state.profile[field.key] ?? "";
  const locked = field.sensitive && !state.sensitive;
  if (field.kind === "select") {
    return (
      <Select value={value || NONE} onValueChange={(v) => state.setProfile(field.key, v === NONE ? "" : v)}>
        <SelectTrigger id={id} className="bg-card"><SelectValue /></SelectTrigger>
        <SelectContent>
          <SelectItem value={NONE}>Belum diisi</SelectItem>
          {field.options?.map(([v, l]) => <SelectItem key={v} value={v}>{l}</SelectItem>)}
        </SelectContent>
      </Select>
    );
  }
  if (field.kind === "date") return <DatePicker id={id} value={value} onChange={(v) => state.setProfile(field.key, v)} />;
  if (field.kind === "textarea") return <Textarea id={id} value={value} onChange={(e) => state.setProfile(field.key, e.target.value)} />;
  return (
    <Input id={id} value={value} disabled={locked} onChange={(e) => state.setProfile(field.key, e.target.value)} className="bg-card"
      placeholder={locked ? "Hanya untuk yang berwenang" : undefined} />
  );
}

export function CustomInput({ def, state }: { def: FieldDef; state: ProfileState }) {
  const id = `c-${def.key}`;
  const value = state.custom[def.key];
  const locked = def.is_sensitive && !state.sensitive;
  switch (def.field_type) {
    case "boolean":
      return (
        <div className="flex items-center gap-2 pt-1">
          <Checkbox id={id} checked={value === true} disabled={locked} onCheckedChange={(v) => state.setCustom(def.key, v === true)} />
          <Label htmlFor={id} className="font-normal">Ya</Label>
        </div>
      );
    case "select":
      return (
        <Select value={typeof value === "string" && value ? value : NONE} disabled={locked} onValueChange={(v) => state.setCustom(def.key, v === NONE ? "" : v)}>
          <SelectTrigger id={id} className="bg-card"><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem value={NONE}>Belum diisi</SelectItem>
            {def.options.map((o) => <SelectItem key={o} value={o}>{o}</SelectItem>)}
          </SelectContent>
        </Select>
      );
    case "date":
      return <DatePicker id={id} value={typeof value === "string" ? value : ""} disabled={locked} onChange={(v) => state.setCustom(def.key, v)} />;
    case "number":
      return <Input id={id} inputMode="decimal" disabled={locked} value={value === undefined || value === null ? "" : String(value)} className="bg-card"
        onChange={(e) => { const raw = e.target.value.replace(",", "."); state.setCustom(def.key, raw === "" ? "" : Number.isFinite(Number(raw)) ? Number(raw) : value); }} />;
    default:
      return <Input id={id} disabled={locked} value={typeof value === "string" ? value : ""} onChange={(e) => state.setCustom(def.key, e.target.value)} className="bg-card" />;
  }
}

export function hasCustomFields(state: ProfileState): boolean {
  return state.defs.length > 0;
}

export function ProfileFormSections({ state, group }: { state: ProfileState; group: "standard" | "custom" }) {
  const sections = new Map<string, FieldDef[]>();
  state.defs.forEach((d) => sections.set(d.section, [...(sections.get(d.section) ?? []), d]));

  return (
    <>
      {group === "standard" && STANDARD_SECTIONS.map((section) => (
        <Card key={section.title}>
          <CardHeader><CardTitle>{section.title}</CardTitle></CardHeader>
          <CardContent className="grid grid-cols-1 md:grid-cols-2 gap-5">
            {section.fields.map((f) => (
              <div key={f.key} className={f.kind === "textarea" ? "md:col-span-2" : ""}>
                <Field id={`p-${f.key}`} label={f.label}><StandardInput field={f} state={state} /></Field>
              </div>
            ))}
          </CardContent>
        </Card>
      ))}
      {group === "custom" && Array.from(sections.entries()).map(([title, defs]) => (
        <Card key={title}>
          <CardHeader><CardTitle>{title}</CardTitle></CardHeader>
          <CardContent className="grid grid-cols-1 md:grid-cols-2 gap-5">
            {defs.map((d) => (
              <Field key={d.key} id={`c-${d.key}`} label={`${d.label}${d.is_required ? " *" : ""}`}><CustomInput def={d} state={state} /></Field>
            ))}
          </CardContent>
        </Card>
      ))}
    </>
  );
}
