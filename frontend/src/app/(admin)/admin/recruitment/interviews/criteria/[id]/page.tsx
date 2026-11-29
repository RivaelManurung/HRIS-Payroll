"use client";

import { Suspense } from "react";
import { useParams, useSearchParams } from "next/navigation";
import { SimpleForm } from "@/components/app/forms/simple-form";

function Content() {
  const { id } = useParams<{ id: string }>();
  const q = useSearchParams();
  return (
    <SimpleForm
      title="Ubah Kriteria"
      endpoint={`/api/admin/recruitment/criteria/${id}`}
      method="PUT"
      backHref="/admin/recruitment/interviews/criteria"
      submitLabel="Simpan Kriteria"
      initial={{ name: q.get("name") ?? "", position: Number(q.get("position")) || 0, is_active: q.get("active") === "false" ? "false" : "true" }}
      fields={[
        { key: "name", label: "Nama kriteria", kind: "text" },
        { key: "position", label: "Urutan", kind: "number" },
        { key: "is_active", label: "Status", kind: "select", options: [{ value: "true", label: "Aktif" }, { value: "false", label: "Nonaktif (nilai lama tetap terbaca)" }] },
      ]}
      transform={(v) => ({ ...v, is_active: v.is_active === "true" })}
    />
  );
}

export default function EditCriterionPage() {
  return (
    <Suspense fallback={null}>
      <Content />
    </Suspense>
  );
}
