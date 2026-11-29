"use client";

import { useEffect, useState } from "react";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { SimpleForm, type FormValues } from "@/components/app/forms/simple-form";

const FIELDS = ["name", "legal_name", "address", "city", "phone", "email", "npwp", "website"] as const;

export default function CompanyProfilePage() {
  const [initial, setInitial] = useState<FormValues | null>(null);
  useEffect(() => {
    apiFetch<Record<string, string>>("/api/admin/company").then((c) => setInitial(Object.fromEntries(FIELDS.map((k) => [k, c[k] ?? ""])))).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat profil perusahaan"));
  }, []);
  if (!initial) return <p className="text-sm text-muted-foreground">Memuat...</p>;
  return (
    <SimpleForm
      title="Profil Perusahaan"
      endpoint="/api/admin/company"
      method="PUT"
      backHref="/admin/pengaturan"
      submitLabel="Simpan Profil"
      successMessage="Profil perusahaan disimpan"
      initial={initial}
      fields={[
        { key: "name", label: "Nama perusahaan", kind: "text", hint: "Tampil di sidebar, surat, dan slip gaji." },
        { key: "legal_name", label: "Nama badan hukum", kind: "text", required: false },
        { key: "address", label: "Alamat", kind: "textarea", required: false, hint: "Dicetak di bawah nama perusahaan pada surat tanpa kop gambar." },
        { key: "city", label: "Kota", kind: "text", required: false },
        { key: "phone", label: "Telepon", kind: "text", required: false },
        { key: "email", label: "Email", kind: "text", required: false },
        { key: "npwp", label: "NPWP perusahaan", kind: "text", required: false, hint: "15 atau 16 digit." },
        { key: "website", label: "Situs web", kind: "text", required: false },
      ]}
    />
  );
}
