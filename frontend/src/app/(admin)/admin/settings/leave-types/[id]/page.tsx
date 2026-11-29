"use client";

import { Suspense } from "react";
import { useParams, useSearchParams } from "next/navigation";
import { GENDER_OPTIONS, YES_NO, toLeaveBody } from "@/lib/leave-types";
import { SimpleForm } from "@/components/app/forms/simple-form";

function Content() {
  const { id } = useParams<{ id: string }>();
  const q = useSearchParams();
  return (
    <SimpleForm
      title={`Ubah ${q.get("name") ?? "Jenis Cuti"}`}
      endpoint={`/api/admin/leave-types/${id}`}
      method="PUT"
      backHref="/admin/settings/leave-types"
      submitLabel="Simpan Perubahan"
      initial={{ code: q.get("code") ?? "", name: q.get("name") ?? "", max_consecutive_days: Number(q.get("max")) || 1, gender: q.get("gender") ?? "all", is_paid: q.get("paid") ?? "true", requires_attachment: q.get("attachment") ?? "false", half_day_allowed: q.get("half") ?? "false", is_active: q.get("active") ?? "true" }}
      transform={toLeaveBody}
      fields={[
        { key: "name", label: "Nama jenis cuti", kind: "text" },
        { key: "max_consecutive_days", label: "Maksimal hari berturut-turut", kind: "number" },
        { key: "gender", label: "Berlaku untuk", kind: "select", options: GENDER_OPTIONS },
        { key: "is_paid", label: "Cuti dibayar", kind: "select", options: YES_NO },
        { key: "requires_attachment", label: "Wajib lampiran", kind: "select", options: YES_NO },
        { key: "half_day_allowed", label: "Boleh setengah hari", kind: "select", options: YES_NO },
        { key: "is_active", label: "Status", kind: "select", options: [{ value: "true", label: "Aktif" }, { value: "false", label: "Nonaktif (tidak dapat diajukan, riwayat tetap)" }], hint: "Kode tidak dapat diubah supaya riwayat cuti tetap konsisten." },
      ]}
    />
  );
}

export default function EditLeaveTypePage() {
  return (
    <Suspense fallback={null}>
      <Content />
    </Suspense>
  );
}
