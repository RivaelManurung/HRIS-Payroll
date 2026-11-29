"use client";

import { useEffect, useState } from "react";
import { apiFetch } from "@/lib/api";
import { SimpleForm } from "@/components/app/forms/simple-form";

interface Role { id: string; name: string }

export default function NewRolePage() {
  const [roles, setRoles] = useState<Role[]>([]);
  useEffect(() => {
    apiFetch<{ roles: Role[] }>("/api/admin/roles").then((r) => setRoles(r.roles ?? [])).catch(() => undefined);
  }, []);
  return (
    <SimpleForm
      title="Peran Baru"
      endpoint="/api/admin/roles"
      backHref="/admin/roles"
      submitLabel="Buat Peran"
      successMessage="Peran dibuat. Atur hak aksesnya di halaman peran."
      fields={[
        { key: "name", label: "Nama peran", kind: "text", hint: "2 sampai 60 karakter, contoh: Staf Rekrutmen." },
        { key: "description", label: "Deskripsi", kind: "textarea", required: false, wide: true },
        { key: "copy_from", label: "Salin hak akses dari", kind: "select", required: false, options: [{ value: "none", label: "Mulai kosong" }, ...roles.map((r) => ({ value: r.id, label: r.name }))], hint: "Hak akses yang tidak Anda miliki tidak ikut disalin." },
      ]}
      initial={{ copy_from: "none" }}
      transform={(v) => ({ name: v.name, description: v.description ?? "", copy_from: v.copy_from === "none" ? "" : v.copy_from })}
    />
  );
}
