"use client";

import { ALLOW_NEGATIVE_HINT, BALANCE_MODE_HINT, BALANCE_MODE_OPTIONS, GENDER_OPTIONS, MAX_NEGATIVE_HINT, YES_NO, toLeaveBody } from "@/lib/leave-types";
import { SimpleForm } from "@/components/app/forms/simple-form";

export default function NewLeaveTypePage() {
  return (
    <SimpleForm
      title="Jenis Cuti Baru"
      endpoint="/api/admin/leave-types"
      backHref="/admin/settings/leave-types"
      submitLabel="Simpan Jenis Cuti"
      initial={{ max_consecutive_days: 5, gender: "all", is_paid: "true", requires_attachment: "false", half_day_allowed: "false", balance_mode: "accrual", allow_negative: "false", max_negative: 0 }}
      transform={toLeaveBody}
      fields={[
        { key: "code", label: "Kode", kind: "text", hint: "Huruf besar, angka, garis bawah. Tidak dapat diubah setelah dibuat." },
        { key: "name", label: "Nama jenis cuti", kind: "text" },
        { key: "max_consecutive_days", label: "Maksimal hari berturut-turut", kind: "number" },
        { key: "gender", label: "Berlaku untuk", kind: "select", options: GENDER_OPTIONS },
        { key: "is_paid", label: "Cuti dibayar", kind: "select", options: YES_NO, hint: "Cuti dibayar mengurangi saldo cuti karyawan." },
        { key: "requires_attachment", label: "Wajib lampiran", kind: "select", options: YES_NO },
        { key: "half_day_allowed", label: "Boleh setengah hari", kind: "select", options: YES_NO },
        { key: "balance_mode", label: "Mode saldo", kind: "select", options: BALANCE_MODE_OPTIONS, hint: BALANCE_MODE_HINT },
        { key: "allow_negative", label: "Boleh saldo negatif", kind: "select", options: YES_NO, hint: ALLOW_NEGATIVE_HINT },
        { key: "max_negative", label: "Batas saldo negatif (hari)", kind: "number", hint: MAX_NEGATIVE_HINT },
      ]}
    />
  );
}
