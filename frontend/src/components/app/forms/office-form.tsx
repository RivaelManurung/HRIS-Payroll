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
import { Textarea } from "@/components/ui/textarea";
import { Field, FormError } from "./form-parts";

interface Office {
  id: string;
  code: string;
  name: string;
  city: string;
  address: string;
  is_active: boolean;
}

export function OfficeForm({ id }: { id?: string }) {
  const router = useRouter();
  const [name, setName] = useState("");
  const [code, setCode] = useState("");
  const [city, setCity] = useState("");
  const [address, setAddress] = useState("");
  const [active, setActive] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (!id) return;
    apiFetch<Office[]>("/api/admin/offices").then((list) => {
      const current = list?.find((o) => o.id === id);
      if (current) {
        setName(current.name);
        setCode(current.code);
        setCity(current.city);
        setAddress(current.address);
        setActive(current.is_active);
      }
    }).catch(() => setError("Gagal memuat kantor"));
  }, [id]);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim()) {
      setError("Nama kantor wajib diisi.");
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      await apiFetch(id ? `/api/admin/offices/${id}` : "/api/admin/offices", {
        method: id ? "PUT" : "POST",
        body: JSON.stringify({ name, code, city, address, is_active: active }),
      });
      toast.success("Kantor disimpan");
      router.push("/admin/organization?tab=offices");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menyimpan kantor");
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">{id ? "Ubah Kantor" : "Kantor Baru"}</h2>
      <Card>
        <CardContent className="p-5 grid grid-cols-1 md:grid-cols-2 gap-5">
          <Field id="office-name" label="Nama kantor">
            <Input id="office-name" value={name} onChange={(e) => setName(e.target.value)} className="bg-card" />
          </Field>
          <Field id="office-code" label="Kode">
            <Input id="office-code" value={code} onChange={(e) => setCode(e.target.value)} className="bg-card" />
          </Field>
          <Field id="office-city" label="Kota">
            <Input id="office-city" value={city} onChange={(e) => setCity(e.target.value)} className="bg-card" />
          </Field>
          <div className="md:col-span-2">
            <Field id="office-address" label="Alamat">
              <Textarea id="office-address" value={address} onChange={(e) => setAddress(e.target.value)} />
            </Field>
          </div>
          {id && (
            <div className="flex items-center gap-2 md:col-span-2">
              <Checkbox id="office-active" checked={active} onCheckedChange={(v) => setActive(v === true)} />
              <Label htmlFor="office-active">Kantor aktif</Label>
            </div>
          )}
        </CardContent>
      </Card>
      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => router.push("/admin/organization?tab=offices")}>Batal</Button>
        <Button type="submit" disabled={submitting} className="">
          {submitting ? "Menyimpan..." : id ? "Simpan Perubahan" : "Tambah Kantor"}
        </Button>
      </div>
    </form>
  );
}
