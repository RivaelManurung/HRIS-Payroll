"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Field, FormError, NONE, PersonPicker } from "./form-parts";

interface Department {
  id: string;
  code: string;
  name: string;
  parent_id: string;
  head_external_id: string;
  is_active: boolean;
}

export function DepartmentForm({ id }: { id?: string }) {
  const router = useRouter();
  const [all, setAll] = useState<Department[]>([]);
  const [name, setName] = useState("");
  const [code, setCode] = useState("");
  const [parentId, setParentId] = useState(NONE);
  const [headId, setHeadId] = useState("");
  const [active, setActive] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    apiFetch<Department[]>("/api/admin/departments").then((list) => {
      setAll(list || []);
      const current = list?.find((d) => d.id === id);
      if (current) {
        setName(current.name);
        setCode(current.code);
        setParentId(current.parent_id || NONE);
        setHeadId(current.head_external_id);
        setActive(current.is_active);
      }
    }).catch(() => setError("Gagal memuat departemen"));
  }, [id]);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim()) {
      setError("Nama departemen wajib diisi.");
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      await apiFetch(id ? `/api/admin/departments/${id}` : "/api/admin/departments", {
        method: id ? "PUT" : "POST",
        body: JSON.stringify({ name, code, parent_id: parentId === NONE ? "" : parentId, head_external_id: headId, is_active: active }),
      });
      toast.success("Departemen disimpan");
      router.push("/admin/organization");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menyimpan departemen");
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">{id ? "Ubah Departemen" : "Departemen Baru"}</h2>
      <Card>
        <CardContent className="p-5 grid grid-cols-1 md:grid-cols-2 gap-5">
          <Field id="dept-name" label="Nama departemen">
            <Input id="dept-name" value={name} onChange={(e) => setName(e.target.value)} className="bg-card" />
          </Field>
          <Field id="dept-code" label="Kode">
            <Input id="dept-code" value={code} onChange={(e) => setCode(e.target.value)} placeholder="Contoh ENG" className="bg-card" />
          </Field>
          <Field id="dept-parent" label="Departemen induk">
            <Select value={parentId} onValueChange={setParentId}>
              <SelectTrigger id="dept-parent" className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value={NONE}>Tanpa induk</SelectItem>
                {all.filter((d) => d.id !== id && d.is_active).map((d) => <SelectItem key={d.id} value={d.id}>{d.name}</SelectItem>)}
              </SelectContent>
            </Select>
          </Field>
          <Field id="dept-head" label="Kepala departemen">
            <PersonPicker id="dept-head" value={headId} onChange={setHeadId} />
          </Field>
          {id && (
            <div className="flex items-center gap-2 md:col-span-2">
              <Checkbox id="dept-active" checked={active} onCheckedChange={(v) => setActive(v === true)} />
              <Label htmlFor="dept-active">Departemen aktif</Label>
            </div>
          )}
        </CardContent>
      </Card>
      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => router.push("/admin/organization")}>Batal</Button>
        <Button type="submit" disabled={submitting} className="">
          {submitting ? "Menyimpan..." : id ? "Simpan Perubahan" : "Tambah Departemen"}
        </Button>
      </div>
    </form>
  );
}
