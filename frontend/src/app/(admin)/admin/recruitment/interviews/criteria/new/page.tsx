"use client";

import { SimpleForm } from "@/components/app/forms/simple-form";

export default function NewCriterionPage() {
  return (
    <SimpleForm
      title="Kriteria Baru"
      endpoint="/api/admin/recruitment/criteria"
      backHref="/admin/recruitment/interviews/criteria"
      submitLabel="Simpan Kriteria"
      initial={{ position: 6 }}
      fields={[
        { key: "name", label: "Nama kriteria", kind: "text" },
        { key: "position", label: "Urutan", kind: "number" },
      ]}
    />
  );
}
