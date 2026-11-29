"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import { apiFetch } from "@/lib/api";
import { SimpleForm } from "@/components/app/forms/simple-form";

interface Role { id: string; name: string; description?: string }

export default function EditRolePage() {
  const { id } = useParams<{ id: string }>();
  const [role, setRole] = useState<Role | null | undefined>(undefined);
  useEffect(() => {
    apiFetch<{ roles: Role[] }>("/api/admin/roles").then((r) => setRole(r.roles.find((x) => x.id === id) ?? null)).catch(() => setRole(null));
  }, [id]);
  if (role === undefined) return <p className="text-sm text-muted-foreground">Memuat...</p>;
  if (role === null) return <p className="text-sm text-muted-foreground">Peran tidak ditemukan.</p>;
  return (
    <SimpleForm
      title={`Ubah ${role.name}`}
      endpoint={`/api/admin/roles/${id}`}
      method="PUT"
      backHref="/admin/roles"
      submitLabel="Simpan Peran"
      initial={{ name: role.name, description: role.description ?? "" }}
      fields={[
        { key: "name", label: "Nama peran", kind: "text" },
        { key: "description", label: "Deskripsi", kind: "textarea", required: false, wide: true },
      ]}
    />
  );
}
