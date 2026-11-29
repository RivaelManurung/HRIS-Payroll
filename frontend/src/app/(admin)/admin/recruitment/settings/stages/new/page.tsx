"use client";

import { useEffect, useState } from "react";
import { apiFetch } from "@/lib/api";
import { SimpleForm } from "@/components/app/forms/simple-form";

interface Stage { stage: string; name: string; kind: string }

export default function NewStagePage() {
  const [stages, setStages] = useState<Stage[]>([]);
  useEffect(() => {
    apiFetch<Stage[]>("/api/admin/recruitment/stage-rules").then((l) => setStages(l ?? [])).catch(() => undefined);
  }, []);
  const working = stages.filter((s) => s.kind !== "hired" && s.kind !== "rejected");
  return (
    <SimpleForm
      title="Tahap Baru"
      endpoint="/api/admin/recruitment/stages"
      backHref="/admin/recruitment/settings?tab=stages"
      submitLabel="Tambah Tahap"
      initial={{ kind: "normal", after: working.length ? working[working.length - 1].stage : "" }}
      fields={[
        { key: "name", label: "Nama tahap", kind: "text", hint: "Contoh: Psikotes, Tes teknis, Reference check." },
        { key: "key", label: "Kode", kind: "text", hint: "Huruf kecil, angka, garis bawah. Tidak dapat diubah setelah dibuat." },
        { key: "kind", label: "Jenis", kind: "select", options: [{ value: "normal", label: "Seleksi umum" }, { value: "interview", label: "Interview (bisa dijadwalkan)" }, { value: "offer", label: "Penawaran (bisa dibuat surat penawaran)" }], hint: "Jenis menentukan apa yang bisa dilakukan di tahap ini." },
        { key: "after", label: "Letakkan setelah", kind: "select", options: working.map((s) => ({ value: s.stage, label: s.name })) },
      ]}
    />
  );
}
