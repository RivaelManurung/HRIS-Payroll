"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { DatePicker } from "@/components/app/date-picker";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { MoneyInput } from "@/components/ui/money-input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { EntityFieldSections, useEntityFields } from "./entity-fields";
import { Field, FormError } from "./form-parts";

export interface FieldSpec {
  key: string;
  label: string;
  kind: "text" | "textarea" | "number" | "money" | "date" | "datetime" | "select";
  options?: Array<{ value: string; label: string }>;
  hint?: string;
  required?: boolean;
  wide?: boolean;
}

export type FormValues = Record<string, string | number | null>;

interface SimpleFormProps {
  title: string;
  fields: FieldSpec[];
  initial?: FormValues;
  endpoint: string;
  method?: "POST" | "PUT";
  backHref: string;
  submitLabel: string;
  /** Adjusts the payload (for example fixed ids) just before it is sent. */
  extra?: Record<string, unknown>;
  /** Reshapes the values just before sending (for example turning "true" into a boolean). */
  transform?: (values: FormValues) => Record<string, unknown>;
  successMessage?: string;
  /** Page key whose tenant-defined extra fields are shown and saved with the record. */
  entity?: string;
}

export function SimpleForm({ title, fields, initial = {}, endpoint, method = "POST", backHref, submitLabel, extra, successMessage = "Data disimpan", transform, entity }: SimpleFormProps) {
  const router = useRouter();
  const custom = useEntityFields(entity ?? "none");
  const [values, setValues] = useState<FormValues>(initial);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const set = (key: string, v: string | number | null) => setValues((cur) => ({ ...cur, [key]: v }));

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    const missing = fields.find((f) => f.required !== false && (values[f.key] === undefined || values[f.key] === null || values[f.key] === ""));
    if (missing) return setError(`${missing.label} wajib diisi.`);
    const missingExtra = entity ? custom.missingRequired() : null;
    if (missingExtra) return setError(`${missingExtra} wajib diisi.`);
    setSubmitting(true);
    try {
      const res = await apiFetch<{ id?: string }>(endpoint, { method, body: JSON.stringify({ ...(transform ? transform(values) : values), ...extra }) });
      if (entity && res?.id) await custom.save(res.id);
      toast.success(successMessage);
      router.push(backHref);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menyimpan");
      setSubmitting(false);
    }
  };

  const input = (f: FieldSpec) => {
    const id = `f-${f.key}`;
    const v = values[f.key];
    switch (f.kind) {
      case "textarea":
        return <Textarea id={id} value={String(v ?? "")} onChange={(e) => set(f.key, e.target.value)} />;
      case "money":
        return <MoneyInput id={id} value={typeof v === "number" ? v : null} onValueChange={(n) => set(f.key, n)} className="bg-card" />;
      case "number":
        return <Input id={id} inputMode="numeric" value={v === null || v === undefined ? "" : String(v)} onChange={(e) => { const d = e.target.value.replace(/\D/g, ""); set(f.key, d === "" ? null : Number(d)); }} className="bg-card" />;
      case "date":
        return <DatePicker id={id} value={String(v ?? "")} onChange={(d) => set(f.key, d)} />;
      case "datetime": {
        const [date = "", time = "09:00"] = String(v ?? "").split(" ");
        return (
          <div className="flex gap-2">
            <DatePicker id={id} value={date} onChange={(d) => set(f.key, `${d} ${time}`)} />
            <Input aria-label={`${f.label} (jam)`} value={time} onChange={(e) => set(f.key, `${date} ${e.target.value}`)} className="w-24 bg-card" placeholder="HH:MM" />
          </div>
        );
      }
      case "select":
        return (
          <Select value={String(v ?? "")} onValueChange={(x) => set(f.key, x)}>
            <SelectTrigger id={id} className="bg-card"><SelectValue placeholder="Pilih" /></SelectTrigger>
            <SelectContent>{f.options?.map((o) => <SelectItem key={o.value} value={o.value}>{o.label}</SelectItem>)}</SelectContent>
          </Select>
        );
      default:
        return <Input id={id} value={String(v ?? "")} onChange={(e) => set(f.key, e.target.value)} className="bg-card" />;
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">{title}</h2>
      <Card>
        <CardContent className="p-5 grid grid-cols-1 md:grid-cols-2 gap-5">
          {fields.map((f) => (
            <div key={f.key} className={f.wide || f.kind === "textarea" ? "md:col-span-2" : ""}>
              <Field id={`f-${f.key}`} label={f.label} hint={f.hint}>{input(f)}</Field>
            </div>
          ))}
        </CardContent>
      </Card>
      {entity && <EntityFieldSections state={custom} />}
      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => router.push(backHref)}>Batal</Button>
        <Button type="submit" disabled={submitting} className="">{submitting ? "Menyimpan..." : submitLabel}</Button>
      </div>
    </form>
  );
}
