"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { DOCUMENT_KIND, DOCUMENT_TYPES, EDUCATION_OPTIONS, GENDER_OPTIONS, MAX_DOCUMENT_BYTES, toBase64 } from "@/lib/candidate";
import { downloadFile } from "@/lib/download";
import { formatRupiah, formatTanggal } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { CustomValuesCard } from "@/components/app/forms/entity-fields";
import { Field } from "@/components/app/forms/form-parts";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";

interface Doc {
  id: string;
  kind: string;
  filename: string;
  size_bytes: string;
  uploaded_by: string;
  uploaded_at: string;
  is_current: string;
}

interface Candidate {
  id: string;
  name: string;
  email: string;
  phone: string;
  gender: string;
  birth_date: string;
  city: string;
  education_level: string;
  institution: string;
  major: string;
  current_company: string;
  current_title: string;
  years_experience: string;
  expected_salary: string;
  notice_days: string;
  skills: string;
  linkedin_url: string;
  portfolio_url: string;
  source: string;
  notes: string;
  created_by: string;
  created_at: string;
  documents: Doc[];
  applications: Array<{ id: string; posting: string; department: string; stage: string; stage_name: string }>;
}

const label = (options: Array<[string, string]>, v: string) => options.find(([k]) => k === v)?.[1] ?? "-";
const size = (bytes: string) => `${(Number(bytes) / 1024).toLocaleString("id-ID", { maximumFractionDigits: 0 })} KB`;

function Item({ title, value }: { title: string; value: React.ReactNode }) {
  return <div><dt className="text-xs text-muted-foreground">{title}</dt><dd className="mt-0.5 text-sm text-foreground break-words">{value || "-"}</dd></div>;
}

export default function CandidateDetailPage() {
  const { id } = useParams<{ id: string }>();
  const canManage = can(getAuthUser(), P.recruitmentManage);
  const [c, setC] = useState<Candidate | null>(null);
  const [kind, setKind] = useState("cv");
  const [uploading, setUploading] = useState(false);

  const load = useCallback(() => apiFetch<Candidate>(`/api/admin/recruitment/candidates/${id}`).then(setC).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat kandidat")), [id]);
  useEffect(() => {
    load();
  }, [load]);

  const upload = async (file: File | undefined) => {
    if (!file) return;
    if (!DOCUMENT_TYPES.includes(file.type)) return void toast.error("Berkas harus berupa PDF, Word, PNG, atau JPG.");
    if (file.size > MAX_DOCUMENT_BYTES) return void toast.error("Ukuran berkas maksimal 5 MB.");
    setUploading(true);
    try {
      await apiFetch(`/api/admin/recruitment/candidates/${id}/documents`, { method: "POST", body: JSON.stringify({ kind, filename: file.name, content_type: file.type, data_base64: toBase64(await file.arrayBuffer()) }) });
      toast.success("Berkas diunggah");
      await load();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Gagal mengunggah berkas");
    } finally {
      setUploading(false);
    }
  };

  if (!c) return <p className="text-sm text-muted-foreground">Memuat...</p>;
  return (
    <div className="w-full space-y-4">
      <section className="rounded-xl border border-border bg-gradient-to-br from-primary/10 via-accent to-card px-6 py-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-2xl font-semibold tracking-tight text-foreground">{c.name}</h2>
            <p className="mt-1 text-sm text-muted-foreground">{[c.current_title, c.current_company].filter(Boolean).join(" di ") || "Pekerjaan saat ini belum diisi"}{c.city ? ` · ${c.city}` : ""}</p>
          </div>
          {canManage && <Button asChild variant="outline" size="sm" className="h-8 bg-card"><Link href={`/admin/recruitment/candidates/${id}/edit`}>Ubah</Link></Button>}
        </div>
      </section>

      <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
        <div className="lg:col-span-2 space-y-4">
          <Card>
            <CardHeader><CardTitle>Profil</CardTitle></CardHeader>
            <CardContent>
              <dl className="grid grid-cols-1 sm:grid-cols-3 gap-x-8 gap-y-4">
                <Item title="Email" value={c.email} />
                <Item title="Telepon" value={c.phone} />
                <Item title="Jenis kelamin" value={c.gender ? label(GENDER_OPTIONS, c.gender) : ""} />
                <Item title="Tanggal lahir" value={c.birth_date ? formatTanggal(c.birth_date) : ""} />
                <Item title="Pendidikan" value={[c.education_level ? label(EDUCATION_OPTIONS, c.education_level) : "", c.major, c.institution].filter(Boolean).join(" · ")} />
                <Item title="Pengalaman" value={c.years_experience ? `${c.years_experience} tahun` : ""} />
                <Item title="Ekspektasi gaji" value={c.expected_salary && Number(c.expected_salary) > 0 ? formatRupiah(Number(c.expected_salary)) : ""} />
                <Item title="Masa pemberitahuan" value={c.notice_days ? `${c.notice_days} hari` : ""} />
                <Item title="Sumber" value={c.source} />
                <Item title="LinkedIn" value={c.linkedin_url ? <a href={c.linkedin_url} target="_blank" rel="noopener noreferrer" className="text-warning hover:underline">{c.linkedin_url}</a> : ""} />
                <Item title="Portofolio" value={c.portfolio_url ? <a href={c.portfolio_url} target="_blank" rel="noopener noreferrer" className="text-warning hover:underline">{c.portfolio_url}</a> : ""} />
                <Item title="Dibuat oleh" value={`${c.created_by}, ${formatTanggal(c.created_at)}`} />
                <div className="sm:col-span-3"><Item title="Keahlian" value={c.skills} /></div>
                <div className="sm:col-span-3"><Item title="Catatan rekruter" value={<span className="whitespace-pre-wrap">{c.notes}</span>} /></div>
              </dl>
            </CardContent>
          </Card>
          <CustomValuesCard entity="candidate" recordId={c.id} />
        </div>

        <div className="space-y-4">
          <Card>
            <CardHeader><CardTitle>Berkas</CardTitle></CardHeader>
            <CardContent className="space-y-3">
              {c.documents.map((d) => (
                <div key={d.id} className="flex items-start justify-between gap-2 text-sm">
                  <div className="min-w-0">
                    <button type="button" className="text-left font-medium text-foreground hover:underline break-all"
                      onClick={() => downloadFile(`/api/admin/recruitment/candidates/${id}/documents/${d.id}`, d.filename).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal mengunduh berkas"))}>{d.filename}</button>
                    <p className="text-muted-foreground">{DOCUMENT_KIND[d.kind] ?? d.kind} · {size(d.size_bytes)} · {d.uploaded_at}{d.uploaded_by ? ` · ${d.uploaded_by}` : ""}</p>
                  </div>
                  {d.is_current === "true" && <Badge variant="outline" className="shrink-0 bg-success/10 text-success border-success/30 font-medium">Terbaru</Badge>}
                </div>
              ))}
              {c.documents.length === 0 && <p className="text-sm text-muted-foreground">Belum ada berkas.</p>}
              {canManage && (
                <div className="space-y-3 border-t border-border pt-3">
                  <Field id="d-kind" label="Jenis berkas">
                    <Select value={kind} onValueChange={setKind}>
                      <SelectTrigger id="d-kind" className="bg-card"><SelectValue /></SelectTrigger>
                      <SelectContent>{Object.entries(DOCUMENT_KIND).map(([v, l]) => <SelectItem key={v} value={v}>{l}</SelectItem>)}</SelectContent>
                    </Select>
                  </Field>
                  <Field id="d-file" label="Unggah berkas" hint="PDF, Word, PNG, atau JPG, maksimal 5 MB. Berkas lama tetap tersimpan sebagai riwayat.">
                    <Input id="d-file" type="file" disabled={uploading} accept=".pdf,.doc,.docx,.png,.jpg,.jpeg" onChange={(e) => { upload(e.target.files?.[0]); e.target.value = ""; }} className="h-auto bg-card py-2" />
                  </Field>
                </div>
              )}
            </CardContent>
          </Card>
          <Card>
            <CardHeader><CardTitle>Lamaran</CardTitle></CardHeader>
            <CardContent className="space-y-2">
              {c.applications.map((a) => (
                <div key={a.id} className="flex items-center justify-between gap-2 text-sm">
                  <div><p className="text-foreground">{a.posting.replace(/^Lowongan /, "")}</p><p className="text-muted-foreground">{a.department || "Tanpa departemen"}</p></div>
                  <Badge variant="outline" className="font-medium">{a.stage_name || a.stage}</Badge>
                </div>
              ))}
              {c.applications.length === 0 && <p className="text-sm text-muted-foreground">Belum melamar lowongan apa pun.</p>}
            </CardContent>
          </Card>
        </div>
      </div>
    </div>
  );
}
