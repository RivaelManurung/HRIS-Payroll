"use client";

import { SimpleForm } from "@/components/app/forms/simple-form";

export default function NewCyclePage() {
  const year = new Date().getFullYear();
  return (
    <SimpleForm
      title="Siklus KPI Baru"
      endpoint="/api/admin/kpi/cycles"
      backHref="/admin/kpi"
      submitLabel="Buat Siklus"
      successMessage="Siklus dibuat. Tugaskan KPI ke karyawan di halaman siklus."
      initial={{ period_type: "annual", year }}
      fields={[
        { key: "name", label: "Nama siklus", kind: "text", hint: `Contoh: KPI Tahunan ${year}.` },
        { key: "period_type", label: "Jenis periode", kind: "select", options: [{ value: "quarterly", label: "Kuartalan" }, { value: "semester", label: "Semester" }, { value: "annual", label: "Tahunan" }] },
        { key: "year", label: "Tahun", kind: "number", hint: "Tindakan disiplin yang berlaku pada tahun ini ikut memengaruhi nilai akhir." },
      ]}
      transform={(v) => ({ name: v.name, period_type: v.period_type, year: Number(v.year) })}
    />
  );
}
