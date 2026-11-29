"use client";

import { Suspense } from "react";
import { useParams, useSearchParams } from "next/navigation";
import { SimpleForm } from "@/components/app/forms/simple-form";

function Content() {
  const { id } = useParams<{ id: string }>();
  const q = useSearchParams();
  const year = Number(q.get("year")) || new Date().getFullYear();
  const planned = q.get("planned");
  return (
    <SimpleForm
      title={`Rencana ${q.get("name") ?? "Departemen"} ${year}`}
      endpoint="/api/admin/recruitment/manpower"
      method="PUT"
      backHref="/admin/recruitment/manpower"
      submitLabel="Simpan Rencana"
      extra={{ year, department_id: id }}
      initial={{ planned_headcount: planned ? Number(planned) : null }}
      fields={[{ key: "planned_headcount", label: "Rencana jumlah karyawan", kind: "number" }]}
    />
  );
}

export default function EditManpowerPage() {
  return (
    <Suspense fallback={null}>
      <Content />
    </Suspense>
  );
}
