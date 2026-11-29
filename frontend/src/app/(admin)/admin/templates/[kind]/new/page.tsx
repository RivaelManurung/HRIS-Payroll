"use client";

import { useEffect, useRef, useState } from "react";
import { useParams, useRouter } from "next/navigation";
import Link from "next/link";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { Field, FormError } from "@/components/app/forms/form-parts";
import { PdfPreviewDialog } from "@/components/app/pdf-preview-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import {
  Upload,
  FileText,
  CheckCircle2,
  AlertCircle,
  ArrowRight,
  Plus,
  Trash2,
  Eye,
  Download,
  Sparkles,
  ArrowLeft,
  RefreshCw,
  FileCheck,
} from "lucide-react";

interface Detail {
  label: string;
  fields: string[];
  active: {
    body: string;
    signer_name: string;
    signer_title: string;
    valid_days: number;
    has_letterhead: boolean;
  };
}

interface DetectedPlaceholder {
  placeholder: string;
  clean_text: string;
  suggested_field: string;
}

interface ParseDocxResponse {
  filename: string;
  text: string;
  detected_placeholders: DetectedPlaceholder[];
  available_fields: string[];
}

interface MappingItem {
  id: string;
  placeholder: string;
  targetField: string;
}

const FIELD_LABELS: Record<string, string> = {
  nomor_surat: "Nomor Surat",
  tanggal_surat: "Tanggal Surat",
  nama: "Nama Karyawan / Kandidat",
  id_karyawan: "ID Karyawan / NIK",
  jabatan: "Jabatan",
  posisi: "Posisi / Jabatan",
  departemen: "Departemen",
  gaji: "Gaji Pokok",
  gaji_terbilang: "Gaji (Terbilang)",
  tanggal_mulai: "Tanggal Mulai Kerja",
  batas_jawab: "Batas Akhir Konfirmasi",
  perusahaan: "Nama Perusahaan",
  jenis_tindakan: "Jenis Tindakan (SP 1, SP 2, SP 3)",
  tanggal_terbit: "Tanggal Terbit",
  berlaku_sampai: "Masa Berlaku Sampai",
  pelanggaran: "Uraian Pelanggaran",
  tanggal_masuk: "Tanggal Masuk",
  status_kerja: "Status Kerja (PKWTT / PKWT)",
};

const MAX_IMAGE_BYTES = 1024 * 1024;

function toBase64(buffer: ArrayBuffer): string {
  let binary = "";
  new Uint8Array(buffer).forEach((b) => (binary += String.fromCharCode(b)));
  return btoa(binary);
}

export default function NewTemplateVersionPage() {
  const { kind } = useParams<{ kind: string }>();
  const router = useRouter();
  const fileInputRef = useRef<HTMLInputElement>(null);
  const bodyRef = useRef<HTMLTextAreaElement>(null);

  const [d, setD] = useState<Detail | null>(null);
  const [body, setBody] = useState("");
  const [rawUploadedText, setRawUploadedText] = useState("");
  const [uploadedFilename, setUploadedFilename] = useState<string | null>(null);
  const [mappings, setMappings] = useState<MappingItem[]>([]);
  const [signer, setSigner] = useState("");
  const [title, setTitle] = useState("");
  const [days, setDays] = useState("7");
  const [note, setNote] = useState("");
  const [head, setHead] = useState<{ b64: string; type: string; name: string } | null>(null);

  const [isDragging, setIsDragging] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // PDF Preview State
  const [previewing, setPreviewing] = useState(false);
  const [previewModalOpen, setPreviewModalOpen] = useState(false);
  const [previewPdfUrl, setPreviewPdfUrl] = useState<string | null>(null);
  const [previewFilename, setPreviewFilename] = useState("pratinjau.pdf");
  const [downloadingSample, setDownloadingSample] = useState(false);

  const back = `/admin/templates/${kind}`;

  useEffect(() => {
    apiFetch<Detail>(`/api/admin/templates/${kind}`)
      .then((r) => {
        setD(r);
        setBody(r.active.body);
        setSigner(r.active.signer_name);
        setTitle(r.active.signer_title);
        setDays(String(r.active.valid_days));
      })
      .catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat templat"));
  }, [kind]);

  if (!d) return <p className="text-sm text-muted-foreground">Memuat data templat...</p>;

  const handleDocxUpload = async (file: File) => {
    if (!file.name.toLowerCase().endsWith(".docx")) {
      setError("Hanya berkas format Microsoft Word (.docx) yang dapat diunggah.");
      toast.error("Format berkas harus .docx");
      return;
    }
    setError(null);
    setUploading(true);

    try {
      const formData = new FormData();
      formData.append("file", file);

      const res = await apiFetch<ParseDocxResponse>(`/api/admin/templates/${kind}/parse-docx`, {
        method: "POST",
        body: formData,
      });

      setUploadedFilename(res.filename);
      setRawUploadedText(res.text);

      // Auto initialize mappings from detected placeholders
      const initialMappings: MappingItem[] = res.detected_placeholders.map((p, idx) => ({
        id: `map-${idx}-${Date.now()}`,
        placeholder: p.placeholder,
        targetField: p.suggested_field || "none",
      }));
      setMappings(initialMappings);

      // Apply mappings automatically to extracted text
      let mappedText = res.text;
      let appliedCount = 0;
      for (const m of initialMappings) {
        if (m.targetField && m.targetField !== "none") {
          mappedText = mappedText.split(m.placeholder).join(`{{${m.targetField}}}`);
          appliedCount++;
        }
      }
      setBody(mappedText);
      setNote(`Diunggah dari dokumen Word: ${res.filename}`);

      if (appliedCount > 0) {
        toast.success(
          `Berkas ${res.filename} berhasil diekstrak dan ${appliedCount} merge field dipetakan secara otomatis.`
        );
      } else {
        toast.success(`Berkas ${res.filename} berhasil diekstrak.`);
      }
    } catch (err) {
      const msg = err instanceof Error ? err.message : "Gagal memproses berkas .docx";
      setError(msg);
      toast.error(msg);
    } finally {
      setUploading(false);
    }
  };

  const handleDrop = (e: React.DragEvent<HTMLDivElement>) => {
    e.preventDefault();
    setIsDragging(false);
    const files = e.dataTransfer.files;
    if (files && files.length > 0) {
      handleDocxUpload(files[0]);
    }
  };

  const handleApplyMappings = () => {
    const baseText = rawUploadedText || body;
    let updatedText = baseText;
    let count = 0;

    for (const m of mappings) {
      if (m.targetField && m.targetField !== "none" && m.placeholder.trim()) {
        updatedText = updatedText.split(m.placeholder).join(`{{${m.targetField}}}`);
        count++;
      }
    }

    setBody(updatedText);
    toast.success(`${count} pemetaan merge field diterapkan ke isi dokumen.`);
  };

  const updateMapping = (id: string, field: string) => {
    setMappings((prev) => prev.map((item) => (item.id === id ? { ...item, targetField: field } : item)));
  };

  const addCustomMapping = () => {
    setMappings((prev) => [
      ...prev,
      {
        id: `custom-${Date.now()}`,
        placeholder: "",
        targetField: "none",
      },
    ]);
  };

  const removeMapping = (id: string) => {
    setMappings((prev) => prev.filter((item) => item.id !== id));
  };

  const insertToken = (fieldName: string) => {
    const el = bodyRef.current;
    const token = `{{${fieldName}}}`;
    if (!el) {
      setBody((prev) => prev + token);
      return;
    }
    const { selectionStart: a, selectionEnd: b } = el;
    setBody(body.slice(0, a) + token + body.slice(b));
    requestAnimationFrame(() => {
      el.focus();
      el.setSelectionRange(a + token.length, a + token.length);
    });
  };

  const pickLetterhead = async (file: File | undefined) => {
    if (!file) return;
    if (!["image/png", "image/jpeg"].includes(file.type)) {
      return setError("Kop surat harus berupa gambar PNG atau JPG.");
    }
    if (file.size > MAX_IMAGE_BYTES) {
      return setError("Ukuran kop surat maksimal 1 MB.");
    }
    setError(null);
    setHead({ b64: toBase64(await file.arrayBuffer()), type: file.type, name: file.name });
  };

  const handlePreviewPdf = async () => {
    if (!body.trim()) {
      toast.error("Isi dokumen belum ada untuk dipratinjau.");
      return;
    }
    setPreviewing(true);
    try {
      const blob = await apiFetch<Blob>(`/api/admin/templates/${kind}/preview`, {
        method: "POST",
        body: JSON.stringify({
          version: 0,
          person_type: "none",
          body,
          signer_name: signer || "HR Manager",
          signer_title: title || "Departemen SDM",
          valid_days: Number(days) || 7,
        }),
      });
      const url = URL.createObjectURL(blob);
      setPreviewPdfUrl(url);
      setPreviewFilename(`pratinjau-${kind}-draft.pdf`);
      setPreviewModalOpen(true);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal membuat pratinjau PDF");
    } finally {
      setPreviewing(false);
    }
  };

  const downloadSampleDocx = async () => {
    setDownloadingSample(true);
    try {
      const blob = await apiFetch<Blob>(`/api/admin/templates/${kind}/sample-docx`);
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `format-template-${kind}.docx`;
      document.body.appendChild(a);
      a.click();
      a.remove();
      toast.success("Berkas contoh template Word (.docx) berhasil diunduh");
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Gagal mengunduh berkas Word");
    } finally {
      setDownloadingSample(false);
    }
  };

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (!body.trim()) return setError("Isi surat wajib diisi.");
    if (!signer.trim() || !title.trim()) return setError("Nama dan jabatan penandatangan wajib diisi.");
    if (!note.trim()) return setError("Catatan perubahan wajib diisi.");

    setSubmitting(true);
    try {
      await apiFetch(`/api/admin/templates/${kind}/versions`, {
        method: "POST",
        body: JSON.stringify({
          body,
          signer_name: signer,
          signer_title: title,
          valid_days: Number(days) || 7,
          change_note: note,
          keep_letterhead: !head && d.active.has_letterhead,
          letterhead_base64: head?.b64 ?? "",
          letterhead_type: head?.type ?? "",
        }),
      });
      toast.success("Versi baru dari berkas Word berhasil disimpan dan diaktifkan");
      router.push(back);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menyimpan versi baru");
      setSubmitting(false);
    }
  };

  // Check for any unmapped or invalid {{tokens}}
  const detectedTags = Array.from(body.matchAll(/\{\{\s*([a-zA-Z0-9_]+)\s*\}\}/g)).map((m) => m[1]);
  const unknownTags = detectedTags.filter((t) => !d.fields.includes(t));

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-6 pb-12">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-4 border-b border-border pb-4">
        <div>
          <div className="flex items-center gap-2 text-xs text-muted-foreground mb-1">
            <Link href={back} className="hover:text-foreground flex items-center gap-1">
              <ArrowLeft className="size-3" />
              Kembali ke {d.label}
            </Link>
          </div>
          <h2 className="text-xl font-semibold tracking-tight text-foreground">
            Unggah Dokumen Word (.docx) & Pemetaan Merge Field
          </h2>
          <p className="text-xs text-muted-foreground mt-0.5">
            Unggah dokumen Microsoft Word untuk membuat versi baru dari templat <strong>{d.label}</strong>.
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={downloadSampleDocx}
            disabled={downloadingSample}
            className="h-9 gap-1.5 border-border text-foreground hover:bg-muted/50"
          >
            <Download className="size-4" />
            {downloadingSample ? "Mengunduh..." : "Unduh Contoh .docx"}
          </Button>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={handlePreviewPdf}
            disabled={previewing || !body.trim()}
            className="h-9 gap-1.5 border-border text-foreground hover:bg-muted/50"
          >
            <Eye className="size-4" />
            {previewing ? "Membuat PDF..." : "Pratinjau PDF"}
          </Button>
        </div>
      </div>

      {/* Step 1: Upload Word File (.docx) */}
      <Card className="border-border shadow-sm">
        <CardHeader className="pb-3">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2">
              <span className="flex size-6 items-center justify-center rounded-full text-xs font-semibold">
                1
              </span>
              <CardTitle className="text-base font-semibold text-foreground">Unggah Berkas Word (.docx)</CardTitle>
            </div>
            {uploadedFilename && (
              <Badge variant="outline" className="gap-1 border-success/30 bg-success/10 text-success">
                <FileCheck className="size-3.5" />
                {uploadedFilename}
              </Badge>
            )}
          </div>
          <CardDescription className="text-xs text-muted-foreground">
            Pilih berkas template surat dalam format .docx. Sistem akan mengekstrak isi teks dan mendeteksi placeholder.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <input
            ref={fileInputRef}
            type="file"
            accept=".docx,application/vnd.openxmlformats-officedocument.wordprocessingml.document"
            className="hidden"
            onChange={(e) => {
              const file = e.target.files?.[0];
              if (file) handleDocxUpload(file);
            }}
          />

          <div
            onDragOver={(e) => {
              e.preventDefault();
              setIsDragging(true);
            }}
            onDragLeave={() => setIsDragging(false)}
            onDrop={handleDrop}
            onClick={() => fileInputRef.current?.click()}
            className={`group relative flex cursor-pointer flex-col items-center justify-center rounded-xl border-2 border-dashed p-8 text-center transition-all ${
              isDragging
                ? "border-blue-500 bg-blue-50/50"
                : uploadedFilename
                ? "border-success/30 bg-success/10/30 hover:bg-success/10/50"
                : "border-border bg-muted/50 hover:border-ring hover:bg-muted/50"
            }`}
          >
            {uploading ? (
              <div className="flex flex-col items-center gap-2">
                <RefreshCw className="size-8 animate-spin text-muted-foreground" />
                <p className="text-sm font-medium text-foreground">Mengekstrak teks & mendeteksi placeholder Word...</p>
                <p className="text-xs text-muted-foreground">Mohon tunggu sebentar</p>
              </div>
            ) : uploadedFilename ? (
              <div className="flex flex-col items-center gap-2">
                <div className="flex size-12 items-center justify-center rounded-full bg-success/15 text-success">
                  <FileText className="size-6" />
                </div>
                <p className="text-sm font-semibold text-foreground">{uploadedFilename}</p>
                <p className="text-xs text-muted-foreground">
                  Teks berhasil diekstrak. Klik atau seret berkas baru jika ingin mengganti dokumen.
                </p>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  className="mt-2 h-8 text-xs"
                  onClick={(e) => {
                    e.stopPropagation();
                    fileInputRef.current?.click();
                  }}
                >
                  Ganti Berkas Word (.docx)
                </Button>
              </div>
            ) : (
              <div className="flex flex-col items-center gap-2">
                <div className="flex size-12 items-center justify-center rounded-full bg-muted text-muted-foreground transition-transform group-hover:scale-105">
                  <Upload className="size-6" />
                </div>
                <p className="text-sm font-semibold text-foreground">
                  Seret & lepas berkas Word (.docx) di sini, atau <span className="text-blue-600 underline">klik untuk memilih</span>
                </p>
                <p className="text-xs text-muted-foreground">Mendukung format Microsoft Word (.docx) hingga 10 MB</p>
              </div>
            )}
          </div>
        </CardContent>
      </Card>

      {/* Step 2: Merge Field Mapping */}
      <Card className="border-border shadow-sm">
        <CardHeader className="pb-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <span className="flex size-6 items-center justify-center rounded-full text-xs font-semibold">
                2
              </span>
              <div>
                <CardTitle className="text-base font-semibold text-foreground">
                  Pemetaan Merge Field (Merge Field Mapping)
                </CardTitle>
                <CardDescription className="text-xs text-muted-foreground mt-0.5">
                  Petakan placeholder dari dokumen Word ke field dinamis sistem payroll.
                </CardDescription>
              </div>
            </div>
            <div className="flex items-center gap-2">
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={addCustomMapping}
                className="h-8 gap-1 text-xs"
              >
                <Plus className="size-3.5" />
                Tambah Pemetaan Manual
              </Button>
              <Button
                type="button"
                size="sm"
                onClick={handleApplyMappings}
                className="h-8 gap-1.5 bg-blue-600 hover:bg-blue-700 text-white text-xs"
              >
                <Sparkles className="size-3.5" />
                Terapkan Pemetaan
              </Button>
            </div>
          </div>
        </CardHeader>
        <CardContent className="space-y-3">
          {mappings.length === 0 ? (
            <div className="rounded-lg border border-dashed border-border bg-muted/50 p-6 text-center">
              <p className="text-sm text-muted-foreground">
                Belum ada placeholder terdeteksi. Unggah berkas .docx di atas atau klik &quot;Tambah Pemetaan Manual&quot;.
              </p>
            </div>
          ) : (
            <div className="overflow-x-auto rounded-lg border border-border">
              <table className="w-full text-left text-xs">
                <thead className="bg-muted/50 text-muted-foreground border-b border-border font-medium">
                  <tr>
                    <th className="py-2.5 px-3">Teks / Placeholder di Word</th>
                    <th className="py-2.5 px-2 text-center w-10"></th>
                    <th className="py-2.5 px-3">Petakan ke Merge Field Sistem</th>
                    <th className="py-2.5 px-3 text-right w-16">Aksi</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-border bg-card">
                  {mappings.map((m) => {
                    const isMapped = m.targetField && m.targetField !== "none";
                    return (
                      <tr key={m.id} className="hover:bg-muted/50">
                        <td className="py-2 px-3">
                          <Input
                            value={m.placeholder}
                            onChange={(e) => {
                              const val = e.target.value;
                              setMappings((prev) =>
                                prev.map((item) => (item.id === m.id ? { ...item, placeholder: val } : item))
                              );
                            }}
                            placeholder="Contoh: [Nama Karyawan] atau NAMA"
                            className="h-8 text-xs font-mono bg-muted/50 border-border"
                          />
                        </td>
                        <td className="py-2 px-2 text-center text-muted-foreground">
                          <ArrowRight className="size-3.5 mx-auto" />
                        </td>
                        <td className="py-2 px-3">
                          <Select
                            value={m.targetField || "none"}
                            onValueChange={(val) => updateMapping(m.id, val)}
                          >
                            <SelectTrigger className="h-8 text-xs bg-card border-border">
                              <SelectValue placeholder="Pilih field sistem" />
                            </SelectTrigger>
                            <SelectContent>
                              <SelectItem value="none" className="text-muted-foreground">
                                (Jangan ganti / Biarkan asli)
                              </SelectItem>
                              {d.fields.map((f) => (
                                <SelectItem key={f} value={f}>
                                  <span className="font-mono font-medium text-foreground">{`{{${f}}}`}</span>
                                  <span className="text-muted-foreground ml-2">
                                    - {FIELD_LABELS[f] || f}
                                  </span>
                                </SelectItem>
                              ))}
                            </SelectContent>
                          </Select>
                        </td>
                        <td className="py-2 px-3 text-right">
                          <Button
                            type="button"
                            variant="ghost"
                            size="icon"
                            onClick={() => removeMapping(m.id)}
                            className="size-7 text-muted-foreground hover:text-destructive hover:bg-destructive/10"
                          >
                            <Trash2 className="size-3.5" />
                          </Button>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}

          <div className="flex items-center justify-between text-xs text-muted-foreground pt-1">
            <span>
              {mappings.filter((m) => m.targetField && m.targetField !== "none").length} dari {mappings.length} placeholder dipetakan.
            </span>
            <span className="text-[11px] text-muted-foreground">
              Klik &quot;Terapkan Pemetaan&quot; untuk memperbarui isi teks di bawah.
            </span>
          </div>
        </CardContent>
      </Card>

      {/* Step 3: Editable Template Body & Quick Tags */}
      <Card className="border-border shadow-sm">
        <CardHeader className="pb-3">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2">
              <span className="flex size-6 items-center justify-center rounded-full text-xs font-semibold">
                3
              </span>
              <CardTitle className="text-base font-semibold text-foreground">Pratinjau & Edit Isi Dokumen</CardTitle>
            </div>
            {unknownTags.length > 0 ? (
              <Badge variant="outline" className="border-destructive/30 bg-destructive/10 text-destructive text-xs gap-1">
                <AlertCircle className="size-3" />
                {unknownTags.length} placeholder tidak valid
              </Badge>
            ) : (
              <Badge variant="outline" className="border-success/30 bg-success/10 text-success text-xs gap-1">
                <CheckCircle2 className="size-3" />
                Semua merge field valid
              </Badge>
            )}
          </div>
          <CardDescription className="text-xs text-muted-foreground">
            Periksa hasil teks yang telah dipetakan. Anda dapat mengedit teks atau mengeklik badge di bawah untuk menyisipkan field pada kursor.
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="rounded-lg bg-muted/50 p-3 border border-border space-y-1.5">
            <p className="text-xs font-medium text-muted-foreground">Sisipkan Merge Field Sistem (klik untuk menempelkan):</p>
            <div className="flex flex-wrap gap-1.5">
              {d.fields.map((f) => (
                <button
                  key={f}
                  type="button"
                  onClick={() => insertToken(f)}
                  className="rounded-md transition-transform active:scale-95 focus:outline-none focus:ring-2 focus:ring-slate-400"
                >
                  <Badge
                    variant="outline"
                    className="font-mono text-xs cursor-pointer bg-card hover:bg-muted hover:border-ring py-0.5 px-2 text-foreground border-border shadow-2xs"
                  >
                    {`{{${f}}}`}
                    <span className="text-[10px] text-muted-foreground font-sans ml-1">
                      ({FIELD_LABELS[f] || f})
                    </span>
                  </Badge>
                </button>
              ))}
            </div>
          </div>

          <Field id="t-body" label="Isi Surat Template (Mendukung Merge Field)">
            <Textarea
              id="t-body"
              ref={bodyRef}
              value={body}
              onChange={(e) => setBody(e.target.value)}
              className="min-h-80 font-sans text-sm leading-relaxed p-4 bg-card"
              placeholder="Isi surat akan muncul di sini setelah berkas .docx diunggah..."
            />
          </Field>

          {unknownTags.length > 0 && (
            <div className="rounded-md border border-destructive/30 bg-destructive/10 p-3 text-xs text-destructive flex items-start gap-2">
              <AlertCircle className="size-4 shrink-0 mt-0.5" />
              <div>
                <p className="font-semibold">Placeholder tidak dikenal dalam templat ini:</p>
                <p className="mt-0.5">
                  {unknownTags.map((t) => `{{${t}}}`).join(", ")}. Harap ganti atau hapus agar dokumen dapat disimpan.
                </p>
              </div>
            </div>
          )}
        </CardContent>
      </Card>

      {/* Step 4: Signer & Template Settings */}
      <Card className="border-border shadow-sm">
        <CardHeader className="pb-3">
          <div className="flex items-center gap-2">
            <span className="flex size-6 items-center justify-center rounded-full text-xs font-semibold">
              4
            </span>
            <CardTitle className="text-base font-semibold text-foreground">
              Informasi Penandatangan & Pengaturan Dokumen
            </CardTitle>
          </div>
        </CardHeader>
        <CardContent className="grid grid-cols-1 md:grid-cols-2 gap-5">
          <Field id="t-signer" label="Nama Penandatangan">
            <Input
              id="t-signer"
              value={signer}
              onChange={(e) => setSigner(e.target.value)}
              placeholder="Contoh: Hendra Wijaya"
              className="bg-card"
            />
          </Field>
          <Field id="t-title" label="Jabatan Penandatangan">
            <Input
              id="t-title"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder="Contoh: Head of Human Resources"
              className="bg-card"
            />
          </Field>
          {kind === "offer_letter" && (
            <Field id="t-days" label="Batas Jawab Konfirmasi (Hari)">
              <Input
                id="t-days"
                inputMode="numeric"
                value={days}
                onChange={(e) => setDays(e.target.value.replace(/\D/g, ""))}
                placeholder="7"
                className="bg-card"
              />
            </Field>
          )}
          <Field
            id="t-head"
            label="Kop Surat (PNG atau JPG, Maksimal 1 MB)"
            hint={
              head
                ? `Dipilih: ${head.name}`
                : d.active.has_letterhead
                ? "Kosongkan untuk memakai kop surat versi aktif."
                : "Kosongkan untuk memakai nama perusahaan sebagai kop teks standar."
            }
          >
            <Input
              id="t-head"
              type="file"
              accept="image/png,image/jpeg"
              onChange={(e) => pickLetterhead(e.target.files?.[0])}
              className="h-auto bg-card py-2"
            />
          </Field>
          <div className="md:col-span-2">
            <Field id="t-note" label="Catatan Perubahan Versi">
              <Input
                id="t-note"
                value={note}
                onChange={(e) => setNote(e.target.value)}
                placeholder="Contoh: Diimpor dari template Word resmi Q4"
                className="bg-card"
              />
            </Field>
          </div>
        </CardContent>
      </Card>

      <FormError message={error} />

      {/* Action Footer */}
      <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border pt-4">
        <Button
          type="button"
          variant="outline"
          onClick={handlePreviewPdf}
          disabled={previewing || !body.trim()}
          className="h-9 gap-1.5 border-border text-foreground hover:bg-muted/50"
        >
          <Eye className="size-4" />
          {previewing ? "Membuat Pratinjau..." : "Pratinjau Hasil PDF"}
        </Button>
        <div className="flex items-center gap-2">
          <Button type="button" variant="outline" onClick={() => router.push(back)}>
            Batal
          </Button>
          <Button
            type="submit"
            disabled={submitting || unknownTags.length > 0}
            className="gap-1.5"
          >
            <CheckCircle2 className="size-4" />
            {submitting ? "Menyimpan Versi Baru..." : "Simpan & Aktifkan Versi Baru"}
          </Button>
        </div>
      </div>

      {/* PDF Preview Dialog Modal */}
      <PdfPreviewDialog
        open={previewModalOpen}
        onOpenChange={setPreviewModalOpen}
        title={`Pratinjau Dokumen: ${d.label}`}
        subtitle="Dokumen hasil render dengan data contoh dan penandatangan yang ditentukan"
        pdfUrl={previewPdfUrl}
        filename={previewFilename}
      />
    </form>
  );
}
