"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { format } from "date-fns";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { can, P } from "@/lib/roles";
import { MoneyInput } from "@/components/ui/money-input";
import { DatePicker } from "@/components/app/date-picker";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Field, FormError, NONE, PersonPicker } from "./form-parts";
import { hasCustomFields, ProfileFormSections, useProfile } from "./profile-fields";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";

interface Option {
  id: string;
  name: string;
  is_active: boolean;
}

interface PersonDetail {
  name: string;
  job_title: string;
  department_id: string;
  office_id: string;
  supervisor_id: string;
  join_date: string;
  employment_status: string;
  work_email: string;
  ptkp_status: string;
  is_active: boolean;
  base_salary: number;
  npwp: string;
  bank_name: string;
  bank_account_no: string;
  bank_account_holder: string;
  bpjs_ketenagakerjaan_no: string;
  bpjs_kesehatan_no: string;
  sensitive_visible: boolean;
}

const STATUSES = [
  ["permanent", "Tetap (PKWTT)"],
  ["contract", "Kontrak (PKWT)"],
  ["probation", "Probation"],
  ["intern", "Magang"],
  ["daily", "Harian lepas"],
];
const PTKP = ["TK/0", "TK/1", "TK/2", "TK/3", "K/0", "K/1", "K/2", "K/3"];

export function EmployeeForm({ ext }: { ext?: string }) {
  const router = useRouter();
  const me = getAuthUser();
  const canSensitive = can(me, P.employeesSensitive);
  const [departments, setDepartments] = useState<Option[]>([]);
  const [offices, setOffices] = useState<Option[]>([]);

  const [externalId, setExternalId] = useState("");
  const [name, setName] = useState("");
  const [jobTitle, setJobTitle] = useState("");
  const [departmentId, setDepartmentId] = useState(NONE);
  const [officeId, setOfficeId] = useState(NONE);
  const [managerId, setManagerId] = useState("");
  const [joinDate, setJoinDate] = useState(format(new Date(), "yyyy-MM-dd"));
  const [status, setStatus] = useState("permanent");
  const [email, setEmail] = useState("");
  const [ptkp, setPtkp] = useState("TK/0");
  const [active, setActive] = useState(true);
  const [salaryValue, setSalaryValue] = useState<number | null>(null);
  const [originalSalary, setOriginalSalary] = useState(0);
  const [salaryDate, setSalaryDate] = useState(format(new Date(), "yyyy-MM-dd"));
  const [npwp, setNpwp] = useState("");
  const [bank, setBank] = useState("");
  const [account, setAccount] = useState("");
  const [holder, setHolder] = useState("");
  const [bpjsTk, setBpjsTk] = useState("");
  const [bpjsKes, setBpjsKes] = useState("");
  const profileState = useProfile(ext, canSensitive);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    apiFetch<Option[]>("/api/admin/departments").then((l) => setDepartments((l || []).filter((d) => d.is_active))).catch(() => undefined);
    apiFetch<Option[]>("/api/admin/offices").then((l) => setOffices((l || []).filter((o) => o.is_active))).catch(() => undefined);
  }, []);

  useEffect(() => {
    if (ext) return;
    const q = new URLSearchParams(window.location.search);
    if (q.get("name")) setName(q.get("name") ?? "");
    if (q.get("email")) setEmail(q.get("email") ?? "");
    const salary = Number(q.get("salary"));
    if (Number.isSafeInteger(salary) && salary > 0) setSalaryValue(salary);
    if (/^\d{4}-\d{2}-\d{2}$/.test(q.get("join") ?? "")) setJoinDate(q.get("join") ?? "");
  }, [ext]);

  useEffect(() => {
    if (!ext) return;
    apiFetch<PersonDetail>(`/api/admin/people/${encodeURIComponent(ext)}`)
      .then((p) => {
        setName(p.name);
        setJobTitle(p.job_title);
        setDepartmentId(p.department_id || NONE);
        setOfficeId(p.office_id || NONE);
        setManagerId(p.supervisor_id);
        setJoinDate(p.join_date);
        setStatus(p.employment_status);
        setEmail(p.work_email);
        setPtkp(p.ptkp_status);
        setActive(p.is_active);
        setSalaryValue(p.base_salary);
        setBpjsTk(p.bpjs_ketenagakerjaan_no ?? "");
        setBpjsKes(p.bpjs_kesehatan_no ?? "");
        setOriginalSalary(p.base_salary);
        if (p.sensitive_visible) {
          setNpwp(p.npwp);
          setBank(p.bank_name);
          setAccount(p.bank_account_no);
          setHolder(p.bank_account_holder);
        }
      })
      .catch(() => setError("Gagal memuat data karyawan"));
  }, [ext]);

  const salaryChanged = Boolean(ext) && salaryValue !== null && salaryValue !== originalSalary;

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (!name.trim()) return setError("Nama karyawan wajib diisi.");
    if (!ext && !externalId.trim()) return setError("ID karyawan wajib diisi.");
    if (salaryValue === null || salaryValue < 1) return setError("Gaji pokok wajib diisi.");

    const body: Record<string, unknown> = {
      name, job_title: jobTitle, join_date: joinDate, employment_status: status, work_email: email, ptkp_status: ptkp,
      department_id: departmentId === NONE ? "" : departmentId,
      office_id: officeId === NONE ? "" : officeId,
      manager_external_id: managerId,
      base_salary: salaryValue,
    };
    if (ext) {
      body.is_active = active;
      if (salaryChanged) body.salary_effective_date = salaryDate;
      else delete body.base_salary;
    } else {
      body.employee_external_id = externalId.trim();
    }
    body.bpjs_ketenagakerjaan_no = bpjsTk;
    body.bpjs_kesehatan_no = bpjsKes;
    if (canSensitive) Object.assign(body, { npwp, bank_name: bank, bank_account_no: account, bank_account_holder: holder });

    setSubmitting(true);
    try {
      await apiFetch(ext ? `/api/admin/people/${encodeURIComponent(ext)}` : "/api/admin/people", {
        method: ext ? "PUT" : "POST",
        body: JSON.stringify(body),
      });
      const target = ext ?? externalId.trim();
      await apiFetch(`/api/admin/people/${encodeURIComponent(target)}/profile`, { method: "PUT", body: JSON.stringify(profileState.payload()) });
      toast.success(ext ? "Data karyawan diperbarui" : "Karyawan ditambahkan");
      router.push(`/admin/employees/${encodeURIComponent(ext ?? externalId.trim())}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menyimpan karyawan");
      setSubmitting(false);
    }
  };

  const back = ext ? `/admin/employees/${encodeURIComponent(ext)}` : "/admin/employees";

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">{ext ? "Ubah Karyawan" : "Karyawan Baru"}</h2>

      <Tabs defaultValue="work">
        <TabsList className="h-auto flex-wrap justify-start">
          <TabsTrigger value="work">Kepegawaian</TabsTrigger>
          <TabsTrigger value="personal">Data Pribadi</TabsTrigger>
          <TabsTrigger value="finance">Pajak, BPJS & Rekening</TabsTrigger>
          {hasCustomFields(profileState) && <TabsTrigger value="custom">Field Tambahan</TabsTrigger>}
        </TabsList>

        <TabsContent value="work" className="mt-4 space-y-4">
      <Card>
        <CardHeader><CardTitle>Identitas dan penempatan</CardTitle></CardHeader>
        <CardContent className="grid grid-cols-1 md:grid-cols-2 gap-5">
          <Field id="emp-id" label="ID karyawan">
            <Input id="emp-id" value={ext ?? externalId} disabled={Boolean(ext)} onChange={(e) => setExternalId(e.target.value)} className="bg-card" />
          </Field>
          <Field id="emp-name" label="Nama lengkap">
            <Input id="emp-name" value={name} onChange={(e) => setName(e.target.value)} className="bg-card" />
          </Field>
          <Field id="emp-title" label="Jabatan">
            <Input id="emp-title" value={jobTitle} onChange={(e) => setJobTitle(e.target.value)} className="bg-card" />
          </Field>
          <Field id="emp-email" label="Email kerja">
            <Input id="emp-email" type="email" value={email} onChange={(e) => setEmail(e.target.value)} className="bg-card" />
          </Field>
          <Field id="emp-dept" label="Departemen">
            <Select value={departmentId} onValueChange={setDepartmentId}>
              <SelectTrigger id="emp-dept" className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value={NONE}>Tanpa departemen</SelectItem>
                {departments.map((d) => <SelectItem key={d.id} value={d.id}>{d.name}</SelectItem>)}
              </SelectContent>
            </Select>
          </Field>
          <Field id="emp-office" label="Kantor">
            <Select value={officeId} onValueChange={setOfficeId}>
              <SelectTrigger id="emp-office" className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value={NONE}>Tanpa kantor</SelectItem>
                {offices.map((o) => <SelectItem key={o.id} value={o.id}>{o.name}</SelectItem>)}
              </SelectContent>
            </Select>
          </Field>
          <Field id="emp-manager" label="Atasan langsung">
            <PersonPicker id="emp-manager" value={managerId} onChange={setManagerId} excludeId={ext} />
          </Field>
          <Field id="emp-join" label="Tanggal masuk">
            <DatePicker id="emp-join" value={joinDate} onChange={setJoinDate} />
          </Field>
          <Field id="emp-status" label="Status kerja">
            <Select value={status} onValueChange={setStatus}>
              <SelectTrigger id="emp-status" className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent>{STATUSES.map(([v, l]) => <SelectItem key={v} value={v}>{l}</SelectItem>)}</SelectContent>
            </Select>
          </Field>
          <Field id="emp-ptkp" label="Status PTKP">
            <Select value={ptkp} onValueChange={setPtkp}>
              <SelectTrigger id="emp-ptkp" className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent>{PTKP.map((v) => <SelectItem key={v} value={v}>{v}</SelectItem>)}</SelectContent>
            </Select>
          </Field>
          {ext && (
            <div className="flex items-center gap-2 md:col-span-2">
              <Checkbox id="emp-active" checked={active} onCheckedChange={(v) => setActive(v === true)} />
              <Label htmlFor="emp-active">Karyawan aktif</Label>
            </div>
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader><CardTitle>Gaji</CardTitle></CardHeader>
        <CardContent className="grid grid-cols-1 md:grid-cols-2 gap-5">
          <Field id="emp-salary" label="Gaji pokok (Rp per bulan)" hint={ext ? "Mengubah gaji membuat riwayat baru, gaji lama tidak ditimpa." : undefined}>
            <MoneyInput id="emp-salary" value={salaryValue} onValueChange={setSalaryValue} placeholder="Contoh 12.500.000" className="bg-card" />
          </Field>
          {salaryChanged && (
            <Field id="emp-salary-date" label="Berlaku mulai">
              <DatePicker id="emp-salary-date" value={salaryDate} onChange={setSalaryDate} />
            </Field>
          )}
        </CardContent>
      </Card>

        </TabsContent>

        <TabsContent value="personal" className="mt-4 space-y-4">
          <ProfileFormSections state={profileState} group="standard" />
        </TabsContent>

        <TabsContent value="finance" className="mt-4 space-y-4">
      <Card>
        <CardHeader><CardTitle>BPJS</CardTitle></CardHeader>
        <CardContent className="grid grid-cols-1 md:grid-cols-2 gap-5">
          <Field id="emp-bpjs-tk" label="Nomor BPJS Ketenagakerjaan"><Input id="emp-bpjs-tk" value={bpjsTk} onChange={(e) => setBpjsTk(e.target.value)} className="bg-card" /></Field>
          <Field id="emp-bpjs-kes" label="Nomor BPJS Kesehatan"><Input id="emp-bpjs-kes" value={bpjsKes} onChange={(e) => setBpjsKes(e.target.value)} className="bg-card" /></Field>
        </CardContent>
      </Card>

      {canSensitive && (
        <Card>
          <CardHeader><CardTitle>Pajak dan rekening</CardTitle></CardHeader>
          <CardContent className="grid grid-cols-1 md:grid-cols-2 gap-5">
            <Field id="emp-npwp" label="NPWP">
              <Input id="emp-npwp" value={npwp} onChange={(e) => setNpwp(e.target.value)} className="bg-card" />
            </Field>
            <Field id="emp-bank" label="Bank">
              <Input id="emp-bank" value={bank} onChange={(e) => setBank(e.target.value)} className="bg-card" />
            </Field>
            <Field id="emp-account" label="Nomor rekening">
              <Input id="emp-account" value={account} onChange={(e) => setAccount(e.target.value)} className="bg-card" />
            </Field>
            <Field id="emp-holder" label="Nama pemilik rekening">
              <Input id="emp-holder" value={holder} onChange={(e) => setHolder(e.target.value)} className="bg-card" />
            </Field>
          </CardContent>
        </Card>
      )}
        </TabsContent>

        <TabsContent value="custom" className="mt-4 space-y-4">
          <ProfileFormSections state={profileState} group="custom" />
        </TabsContent>
      </Tabs>

      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => router.push(back)}>Batal</Button>
        <Button type="submit" disabled={submitting} className="">
          {submitting ? "Menyimpan..." : ext ? "Simpan Perubahan" : "Tambah Karyawan"}
        </Button>
      </div>
    </form>
  );
}
