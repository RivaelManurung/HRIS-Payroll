"use client";

import { GENDER_OPTIONS, YES_NO, toLeaveBody } from "@/lib/leave-types";
import { SimpleForm } from "@/components/app/forms/simple-form";

export default function NewLeaveTypePage() {
  return (
    <SimpleForm
      title="Jenis Cuti Baru"
      endpoint="/api/admin/leave-types"
      backHref="/admin/settings/leave-types"
      submitLabel="Simpan Jenis Cuti"
      initial={{ max_consecutive_days: 5, gender: "all", is_paid: "true", requires_attachment: "false", half_day_allowed: "false" }}
      transform={toLeaveBody}
      fields={[
        { key: "code", label: "Kode", kind: "text", hint: "Huruf besar, angka, garis bawah. Tidak dapat diubah setelah dibuat." },
        { key: "name", label: "Nama jenis cuti", kind: "text" },
        { key: "max_consecutive_days", label: "Maksimal hari berturut-turut", kind: "number" },
        { key: "gender", label: "Berlaku untuk", kind: "select", options: GENDER_OPTIONS },
        { key: "is_paid", label: "Cuti dibayar", kind: "select", options: YES_NO, hint: "Cuti dibayar mengurangi saldo cuti karyawan." },
        { key: "requires_attachment", label: "Wajib lampiran", kind: "select", options: YES_NO },
        { key: "half_day_allowed", label: "Boleh setengah hari", kind: "select", options: YES_NO },
      ]}
    />
  );
}
