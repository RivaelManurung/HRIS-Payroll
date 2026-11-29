"use client";

import { useEffect, useState } from "react";
import { apiFetch } from "@/lib/api";
import { SimpleForm } from "@/components/app/forms/simple-form";

interface Dept {
  id: string;
  name: string;
  is_active: boolean;
}

export default function NewRequisitionPage() {
  const [depts, setDepts] = useState<Dept[]>([]);
  useEffect(() => {
    apiFetch<Dept[]>("/api/admin/departments").then((l) => setDepts((l || []).filter((d) => d.is_active))).catch(() => undefined);
  }, []);
  return (
    <SimpleForm
      entity="requisition"
      title="Requisition Baru"
      endpoint="/api/admin/recruitment/requisitions"
      backHref="/admin/recruitment/requisitions"
      submitLabel="Ajukan Requisition"
      initial={{ headcount: 1 }}
      fields={[
        { key: "title", label: "Posisi", kind: "text" },
        { key: "department_id", label: "Departemen", kind: "select", options: depts.map((d) => ({ value: d.id, label: d.name })), required: false },
        { key: "headcount", label: "Jumlah kebutuhan", kind: "number" },
        { key: "monthly_budget", label: "Anggaran gaji per bulan (Rp)", kind: "money" },
        { key: "reason", label: "Alasan kebutuhan", kind: "textarea", required: false },
      ]}
    />
  );
}
