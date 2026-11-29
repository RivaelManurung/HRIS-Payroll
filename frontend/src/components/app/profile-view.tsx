"use client";

import { useEffect, useState } from "react";
import { EyeOff } from "lucide-react";
import { apiFetch } from "@/lib/api";
import { formatTanggal } from "@/lib/formatters";
import { employmentLabel } from "@/lib/employment";
import { STANDARD_SECTIONS, optionLabel, type FieldDef } from "@/lib/profile-fields";

interface PersonSummary {
  employee_external_id: string;
  work_email: string;
  join_date: string;
  employment_status: string;
  department: string;
  office_name: string;
  supervisor_name: string;
  ptkp_status: string;
  npwp: string;
  bpjs_ketenagakerjaan_no: string;
  bpjs_kesehatan_no: string;
  bank_name: string;
  bank_account_no: string;
  bank_account_holder: string;
  sensitive_visible: boolean;
}

interface ProfileResponse {
  profile: Record<string, string>;
  custom: Record<string, unknown>;
  defs: FieldDef[];
}

function Section({ title, items }: { title: string; items: Array<[string, string]> }) {
  return (
    <div className="rounded-xl border border-border bg-card p-5">
      <h3 className="text-sm font-medium text-foreground">{title}</h3>
      <dl className="mt-4 grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-x-8 gap-y-4">
        {items.map(([label, value]) => (
          <div key={label}>
            <dt className="text-sm text-muted-foreground">{label}</dt>
            <dd className="mt-0.5 text-sm text-foreground break-words">{value || "-"}</dd>
          </div>
        ))}
      </dl>
    </div>
  );
}

function customText(def: FieldDef, value: unknown): string {
  if (value === undefined || value === null || value === "") return "";
  if (def.field_type === "boolean") return value === true ? "Ya" : "Tidak";
  if (def.field_type === "date" && typeof value === "string") return formatTanggal(value);
  return String(value);
}

export function ProfileView({ person }: { person: PersonSummary }) {
  const [data, setData] = useState<ProfileResponse | null>(null);

  useEffect(() => {
    apiFetch<ProfileResponse>(`/api/admin/people/${encodeURIComponent(person.employee_external_id)}/profile`).then(setData).catch(() => setData(null));
  }, [person.employee_external_id]);

  const profile = data?.profile ?? {};
  const customSections = new Map<string, FieldDef[]>();
  (data?.defs ?? []).forEach((d) => customSections.set(d.section, [...(customSections.get(d.section) ?? []), d]));

  return (
    <div className="space-y-4">
      <Section title="Kepegawaian" items={[
        ["ID karyawan", person.employee_external_id],
        ["Email kerja", person.work_email],
        ["Tanggal masuk", formatTanggal(person.join_date)],
        ["Status kerja", employmentLabel(person.employment_status)],
        ["Departemen", person.department],
        ["Kantor", person.office_name],
        ["Atasan langsung", person.supervisor_name],
        ["Status PTKP", person.ptkp_status],
      ]} />

      {STANDARD_SECTIONS.map((section) => (
        <Section key={section.title} title={section.title} items={section.fields.map((f): [string, string] => {
          const raw = profile[f.key] ?? "";
          const shown = f.kind === "date" && raw ? formatTanggal(raw) : f.kind === "select" ? optionLabel(f, raw) : raw;
          return [f.label, shown];
        })} />
      ))}

      <Section title="Pajak, BPJS, dan rekening" items={[
        ["NPWP", person.npwp],
        ["BPJS Ketenagakerjaan", person.bpjs_ketenagakerjaan_no],
        ["BPJS Kesehatan", person.bpjs_kesehatan_no],
        ["Bank", person.bank_name],
        ["Nomor rekening", person.bank_account_no],
        ["Nama pemilik rekening", person.bank_account_holder],
      ]} />

      {Array.from(customSections.entries()).map(([title, defs]) => (
        <Section key={title} title={title} items={defs.map((d): [string, string] => [d.label, customText(d, data?.custom[d.key])])} />
      ))}

      {!person.sensitive_visible && (
        <p className="inline-flex items-center gap-1.5 text-sm text-muted-foreground">
          <EyeOff className="size-3.5" /> NIK, nomor KK, NPWP, rekening, dan field sensitif disamarkan. Hanya yang berwenang yang dapat melihat lengkap.
        </p>
      )}
    </div>
  );
}
