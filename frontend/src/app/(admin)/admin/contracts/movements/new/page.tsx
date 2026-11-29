"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { format } from "date-fns";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { MOVEMENT_KIND } from "@/components/app/contract-meta";
import { DatePicker } from "@/components/app/date-picker";
import { Field, FormError, NONE, PersonPicker } from "@/components/app/forms/form-parts";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";

interface Option {
  id: string;
  name: string;
  is_active: boolean;
}

interface Person {
  job_title: string;
  department_id: string;
  office_id: string;
  supervisor_id: string;
}

const KEEP = "__keep";

export default function NewMovementPage() {
  const router = useRouter();
  const [employee, setEmployee] = useState("");
  const [current, setCurrent] = useState<Person | null>(null);
  const [kind, setKind] = useState("promotion");
  const [effective, setEffective] = useState(format(new Date(), "yyyy-MM-dd"));
  const [title, setTitle] = useState("");
  const [dept, setDept] = useState(KEEP);
  const [office, setOffice] = useState(KEEP);
  const [manager, setManager] = useState<string | null>(null);
  const [notes, setNotes] = useState("");
  const [departments, setDepartments] = useState<Option[]>([]);
  const [offices, setOffices] = useState<Option[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    apiFetch<Option[]>("/api/admin/departments").then((l) => setDepartments((l || []).filter((d) => d.is_active))).catch(() => undefined);
    apiFetch<Option[]>("/api/admin/offices").then((l) => setOffices((l || []).filter((o) => o.is_active))).catch(() => undefined);
  }, []);

  const pick = async (ext: string) => {
    setEmployee(ext);
    if (!ext) return setCurrent(null);
    try {
      const p = await apiFetch<Person>(`/api/admin/people/${encodeURIComponent(ext)}`);
      setCurrent(p);
      setTitle(p.job_title);
      setManager(p.supervisor_id);
    } catch {
      setError("Gagal memuat data karyawan");
    }
  };

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (!employee || !current) return setError("Pilih karyawan.");
    const body: Record<string, unknown> = { employee_external_id: employee, kind, effective_date: effective, notes };
    if (title.trim() !== current.job_title) body.job_title = title;
    if (dept !== KEEP) body.department_id = dept === NONE ? "" : dept;
    if (office !== KEEP) body.office_id = office === NONE ? "" : office;
    if (manager !== null && manager !== current.supervisor_id) body.manager_external_id = manager;
    setSubmitting(true);
    try {
      await apiFetch("/api/admin/movements", { method: "POST", body: JSON.stringify(body) });
      toast.success("Mutasi diterapkan");
      router.push("/admin/contracts?tab=movements");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menyimpan mutasi");
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Mutasi Baru</h2>
      <Card>
        <CardContent className="p-5 grid grid-cols-1 md:grid-cols-2 gap-5">
          <Field id="m-emp" label="Karyawan"><PersonPicker id="m-emp" value={employee} onChange={pick} /></Field>
          <Field id="m-kind" label="Jenis mutasi">
            <Select value={kind} onValueChange={setKind}>
              <SelectTrigger id="m-kind" className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent>{Object.entries(MOVEMENT_KIND).map(([v, l]) => <SelectItem key={v} value={v}>{l}</SelectItem>)}</SelectContent>
            </Select>
          </Field>
          <Field id="m-date" label="Berlaku sejak" hint="Hari ini atau sebelumnya. Perubahan langsung diterapkan."><DatePicker id="m-date" value={effective} onChange={setEffective} /></Field>
          <Field id="m-title" label="Jabatan"><Input id="m-title" value={title} onChange={(e) => setTitle(e.target.value)} disabled={!current} className="bg-card" /></Field>
          <Field id="m-dept" label="Departemen">
            <Select value={dept} onValueChange={setDept} disabled={!current}>
              <SelectTrigger id="m-dept" className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value={KEEP}>Tidak berubah</SelectItem>
                <SelectItem value={NONE}>Tanpa departemen</SelectItem>
                {departments.map((d) => <SelectItem key={d.id} value={d.id}>{d.name}</SelectItem>)}
              </SelectContent>
            </Select>
          </Field>
          <Field id="m-office" label="Kantor">
            <Select value={office} onValueChange={setOffice} disabled={!current}>
              <SelectTrigger id="m-office" className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value={KEEP}>Tidak berubah</SelectItem>
                <SelectItem value={NONE}>Tanpa kantor</SelectItem>
                {offices.map((o) => <SelectItem key={o.id} value={o.id}>{o.name}</SelectItem>)}
              </SelectContent>
            </Select>
          </Field>
          <Field id="m-manager" label="Atasan langsung"><PersonPicker id="m-manager" value={manager ?? ""} onChange={setManager} excludeId={employee} /></Field>
          <Field id="m-notes" label="Catatan"><Input id="m-notes" value={notes} onChange={(e) => setNotes(e.target.value)} className="bg-card" /></Field>
        </CardContent>
      </Card>
      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => router.push("/admin/contracts?tab=movements")}>Batal</Button>
        <Button type="submit" disabled={submitting} className="">{submitting ? "Menyimpan..." : "Terapkan Mutasi"}</Button>
      </div>
    </form>
  );
}
