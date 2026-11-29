"use client";

import { useState } from "react";
import { useParams, useRouter } from "next/navigation";
import { toast } from "sonner";
import { CUSTOM_ENTITIES } from "@/lib/custom-entities";
import { EntityFieldSections, useEntityFields } from "@/components/app/forms/entity-fields";
import { FormError } from "@/components/app/forms/form-parts";
import { Button } from "@/components/ui/button";

export default function EditCustomValuesPage() {
  const { entity, id } = useParams<{ entity: string; id: string }>();
  const router = useRouter();
  const meta = CUSTOM_ENTITIES[entity];
  const state = useEntityFields(entity, id);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  if (!meta) return <p className="text-sm text-muted-foreground">Halaman tidak mendukung field tambahan.</p>;

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    const missing = state.missingRequired();
    if (missing) return setError(`${missing} wajib diisi.`);
    setSubmitting(true);
    try {
      await state.save(id);
      toast.success("Informasi tambahan disimpan");
      router.push(meta.back(id));
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menyimpan");
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Informasi Tambahan {meta.label}</h2>
      <EntityFieldSections state={state} />
      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => router.push(meta.back(id))}>Batal</Button>
        <Button type="submit" disabled={submitting} className="">{submitting ? "Menyimpan..." : "Simpan"}</Button>
      </div>
    </form>
  );
}
