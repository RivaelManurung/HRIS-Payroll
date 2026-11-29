"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { DOCUMENT_TYPES, EDUCATION_OPTIONS, GENDER_OPTIONS, MAX_DOCUMENT_BYTES, toBase64, type CandidateFields } from "@/lib/candidate";
import { DatePicker } from "@/components/app/date-picker";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { MoneyInput } from "@/components/ui/money-input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { EntityFieldSections, useEntityFields } from "./entity-fields";
import { Field, FormError, NONE } from "./form-parts";

import { Sparkles, Upload } from "lucide-react";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog";
import { Label } from "@/components/ui/label";

const EMPTY: CandidateFields = {
  name: "", email: "", phone: "", gender: "", birth_date: "", city: "", education_level: "", institution: "", major: "", current_company: "", current_title: "",
  years_experience: "", expected_salary: "", notice_days: "", skills: "", linkedin_url: "", portfolio_url: "", source: "", notes: "",
};

const digits = (v: string) => v.replace(/\D/g, "");

export function CandidateForm({ id }: { id?: string }) {
  const router = useRouter();
  const custom = useEntityFields("candidate", id);
  const [f, setF] = useState<CandidateFields>(EMPTY);
  const [cv, setCv] = useState<File | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [parserOpen, setParserOpen] = useState(false);
  const [rawCvText, setRawCvText] = useState("");
  const [parsing, setParsing] = useState(false);

  const set = <K extends keyof CandidateFields>(key: K, value: CandidateFields[K]) => setF((cur) => ({ ...cur, [key]: value }));
  const back = id ? `/admin/recruitment/candidates/${id}` : "/admin/recruitment/candidates";

  useEffect(() => {
    if (!id) return;
    apiFetch<CandidateFields>(`/api/admin/recruitment/candidates/${id}`).then((r) => setF({ ...EMPTY, ...r })).catch(() => setError("Gagal memuat kandidat"));
  }, [id]);

  const handleParseCv = async () => {
    if (!rawCvText.trim()) {
      toast.error("Silakan tempel teks CV atau resume terlebih dahulu.");
      return;
    }
    setParsing(true);
    try {
      const parsed = await apiFetch<Partial<CandidateFields>>("/api/admin/recruitment/parse-cv", {
        method: "POST",
        body: JSON.stringify({ raw_text: rawCvText }),
      });
      setF((cur) => ({
        ...cur,
        name: parsed.name || cur.name,
        email: parsed.email || cur.email,
        phone: parsed.phone || cur.phone,
        current_title: parsed.current_title || cur.current_title,
        skills: parsed.skills || cur.skills,
        education_level: parsed.education_level || cur.education_level,
        institution: parsed.institution || cur.institution,
        years_experience: parsed.years_experience !== undefined ? String(parsed.years_experience) : cur.years_experience,
        source: parsed.source || cur.source || "CV Parser",
      }));
      toast.success("Data berhasil diekstrak dari CV dan diisikan ke formulir!");
      setParserOpen(false);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Gagal mengekstrak data dari CV");
    } finally {
      setParsing(false);
    }
  };

  const pickCv = (file: File | undefined) => {
    if (!file) return setCv(null);
    if (!DOCUMENT_TYPES.includes(file.type)) return setError("CV harus berupa PDF, Word, PNG, atau JPG.");
    if (file.size > MAX_DOCUMENT_BYTES) return setError("Ukuran CV maksimal 5 MB.");
    setError(null);
    setCv(file);
  };

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (!f.name.trim()) return setError("Nama lengkap wajib diisi.");
    if (!f.email.includes("@")) return setError("Email wajib diisi dengan benar.");
    const missingExtra = custom.missingRequired();
    if (missingExtra) return setError(`${missingExtra} wajib diisi.`);
    setSubmitting(true);
    try {
      const body = { ...f, years_experience: Number(f.years_experience) || 0, expected_salary: Number(f.expected_salary) || 0, notice_days: Number(f.notice_days) || 0 };
      const res = await apiFetch<{ id: string }>(id ? `/api/admin/recruitment/candidates/${id}` : "/api/admin/recruitment/candidates", { method: id ? "PUT" : "POST", body: JSON.stringify(body) });
      await custom.save(res.id);
      if (cv) {
        await apiFetch(`/api/admin/recruitment/candidates/${res.id}/documents`, {
          method: "POST",
          body: JSON.stringify({ kind: "cv", filename: cv.name, content_type: cv.type, data_base64: toBase64(await cv.arrayBuffer()) }),
        });
      }
      toast.success("Kandidat disimpan");
      router.push(`/admin/recruitment/candidates/${res.id}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menyimpan kandidat");
      setSubmitting(false);
    }
  };

  const text = (key: keyof CandidateFields, label: string, extra?: { hint?: string; placeholder?: string }) => (
    <Field id={`c-${key}`} label={label} hint={extra?.hint}>
      <Input id={`c-${key}`} value={f[key]} onChange={(e) => set(key, e.target.value)} placeholder={extra?.placeholder} className="bg-card" />
    </Field>
  );

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">{id ? "Ubah Kandidat" : "Kandidat Baru"}</h2>
        <Dialog open={parserOpen} onOpenChange={setParserOpen}>
          <DialogTrigger asChild>
            <Button type="button" variant="outline" size="sm" className="h-9 gap-1.5 text-sm bg-card border-warning/30 text-warning hover:bg-accent">
              <Sparkles className="size-4 text-warning" /> Ekstrak Otomatis dari CV
            </Button>
          </DialogTrigger>
          <DialogContent className="max-w-xl">
            <DialogHeader>
              <DialogTitle>Ekstrak Otomatis Data Kandidat dari CV</DialogTitle>
              <DialogDescription>
                Tempelkan teks riwayat hidup (CV), resume, atau profil LinkedIn kandidat untuk diekstrak secara instan ke dalam formulir.
              </DialogDescription>
            </DialogHeader>
            <div className="space-y-3 py-2">
              <Label htmlFor="cv-text">Teks CV / Resume</Label>
              <Textarea
                id="cv-text"
                rows={10}
                placeholder="Tempelkan isi teks CV di sini... (Nama, email, nomor telepon, pengalaman, institusi pendidikan, keahlian)"
                value={rawCvText}
                onChange={(e) => setRawCvText(e.target.value)}
              />
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setParserOpen(false)}>Batal</Button>
              <Button type="button" onClick={handleParseCv} disabled={parsing} className="">
                {parsing ? "Menganalisis..." : "Ekstrak & Isi Formulir"}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      </div>
      <Card>
        <CardHeader><CardTitle>Data pribadi</CardTitle></CardHeader>
        <CardContent className="grid grid-cols-1 md:grid-cols-2 gap-5">
          {text("name", "Nama lengkap")}
          {text("email", "Email")}
          {text("phone", "Telepon", { hint: "Disimpan dalam format 62...", placeholder: "0812 3456 7890" })}
          <Field id="c-gender" label="Jenis kelamin">
            <Select value={f.gender || NONE} onValueChange={(v) => set("gender", v === NONE ? "" : v)}>
              <SelectTrigger id="c-gender" className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent><SelectItem value={NONE}>Belum diisi</SelectItem>{GENDER_OPTIONS.map(([v, l]) => <SelectItem key={v} value={v}>{l}</SelectItem>)}</SelectContent>
            </Select>
          </Field>
          <Field id="c-birth_date" label="Tanggal lahir"><DatePicker id="c-birth_date" value={f.birth_date} onChange={(v) => set("birth_date", v)} /></Field>
          {text("city", "Kota domisili")}
        </CardContent>
      </Card>
      <Card>
        <CardHeader><CardTitle>Pendidikan</CardTitle></CardHeader>
        <CardContent className="grid grid-cols-1 md:grid-cols-3 gap-5">
          <Field id="c-education_level" label="Jenjang">
            <Select value={f.education_level || NONE} onValueChange={(v) => set("education_level", v === NONE ? "" : v)}>
              <SelectTrigger id="c-education_level" className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent><SelectItem value={NONE}>Belum diisi</SelectItem>{EDUCATION_OPTIONS.map(([v, l]) => <SelectItem key={v} value={v}>{l}</SelectItem>)}</SelectContent>
            </Select>
          </Field>
          {text("institution", "Institusi")}
          {text("major", "Jurusan")}
        </CardContent>
      </Card>
      <Card>
        <CardHeader><CardTitle>Pekerjaan dan keahlian</CardTitle></CardHeader>
        <CardContent className="grid grid-cols-1 md:grid-cols-2 gap-5">
          {text("current_company", "Perusahaan saat ini")}
          {text("current_title", "Jabatan saat ini")}
          <Field id="c-years_experience" label="Pengalaman kerja (tahun)"><Input id="c-years_experience" inputMode="numeric" value={f.years_experience} onChange={(e) => set("years_experience", digits(e.target.value))} className="bg-card" /></Field>
          <Field id="c-notice_days" label="Masa pemberitahuan (hari)" hint="Berapa lama kandidat perlu sebelum dapat mulai bekerja."><Input id="c-notice_days" inputMode="numeric" value={f.notice_days} onChange={(e) => set("notice_days", digits(e.target.value))} className="bg-card" /></Field>
          <Field id="c-expected_salary" label="Ekspektasi gaji per bulan (Rp)">
            <MoneyInput id="c-expected_salary" value={f.expected_salary ? Number(f.expected_salary) : null} onValueChange={(n) => set("expected_salary", n === null ? "" : String(n))} className="bg-card" />
          </Field>
          <div className="md:col-span-2"><Field id="c-skills" label="Keahlian" hint="Pisahkan dengan koma."><Textarea id="c-skills" value={f.skills} onChange={(e) => set("skills", e.target.value)} /></Field></div>
        </CardContent>
      </Card>
      <Card>
        <CardHeader><CardTitle>Tautan, sumber, dan berkas</CardTitle></CardHeader>
        <CardContent className="grid grid-cols-1 md:grid-cols-2 gap-5">
          {text("linkedin_url", "LinkedIn", { placeholder: "https://www.linkedin.com/in/..." })}
          {text("portfolio_url", "Portofolio", { placeholder: "https://" })}
          {text("source", "Sumber kandidat", { hint: "Contoh: LinkedIn, referral karyawan, job fair." })}
          <Field id="c-cv" label={id ? "Unggah CV versi baru (opsional)" : "CV (opsional)"} hint={cv ? `Dipilih: ${cv.name}` : "PDF, Word, PNG, atau JPG, maksimal 5 MB. Versi lama tetap tersimpan."}>
            <Input id="c-cv" type="file" accept=".pdf,.doc,.docx,.png,.jpg,.jpeg" onChange={(e) => pickCv(e.target.files?.[0])} className="h-auto bg-card py-2" />
          </Field>
          <div className="md:col-span-2"><Field id="c-notes" label="Catatan rekruter"><Textarea id="c-notes" value={f.notes} onChange={(e) => set("notes", e.target.value)} /></Field></div>
        </CardContent>
      </Card>
      <EntityFieldSections state={custom} />
      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => router.push(back)}>Batal</Button>
        <Button type="submit" disabled={submitting} className="">{submitting ? "Menyimpan..." : id ? "Simpan Perubahan" : "Simpan Kandidat"}</Button>
      </div>
    </form>
  );
}
