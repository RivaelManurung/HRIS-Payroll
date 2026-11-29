"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { Download, Eye, Upload } from "lucide-react";
import { can, P } from "@/lib/roles";
import { post } from "@/lib/use-list";
import { RecordTable } from "@/components/app/record-table";
import { Field } from "@/components/app/forms/form-parts";
import { SearchPicker, type PickerOption } from "@/components/app/search-picker";
import { PdfPreviewDialog } from "@/components/app/pdf-preview-dialog";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";

interface Version {
  version: string;
  created_at: string;
  created_by: string;
  change_note: string;
  has_letterhead: string;
  is_active: string;
}

interface Detail {
  label: string;
  fields: string[];
  versions: Version[];
  active: { version: number; body: string; signer_name: string; signer_title: string; valid_days: number; has_letterhead: boolean };
}

export default function TemplateDetailPage() {
  const { kind } = useParams<{ kind: string }>();
  const canManage = can(getAuthUser(), P.templatesManage);
  const [d, setD] = useState<Detail | null>(null);
  const [head, setHead] = useState<string | null>(null);
  const [version, setVersion] = useState("");
  const [personType, setPersonType] = useState<"none" | "employee" | "candidate">("none");
  const [person, setPerson] = useState<PickerOption | null>(null);
  const [printing, setPrinting] = useState(false);
  const [downloadingSample, setDownloadingSample] = useState(false);
  const [previewModalOpen, setPreviewModalOpen] = useState(false);
  const [previewPdfUrl, setPreviewPdfUrl] = useState<string | null>(null);
  const [previewFilename, setPreviewFilename] = useState("pratinjau.pdf");

  const load = useCallback(async () => {
    try {
      const res = await apiFetch<Detail>(`/api/admin/templates/${kind}`);
      setD(res);
      if (res.active.has_letterhead) {
        const blob = await apiFetch<Blob>(`/api/admin/templates/${kind}/versions/${res.active.version}/letterhead`);
        setHead(URL.createObjectURL(blob));
      } else {
        setHead(null);
      }
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Gagal memuat templat");
    }
  }, [kind]);

  useEffect(() => {
    load();
  }, [load]);

  if (!d) return <p className="text-sm text-muted-foreground">Memuat...</p>;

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

  const generatePdf = async (downloadDirectly: boolean = false) => {
    if (personType !== "none" && !person) return void toast.error("Pilih orang yang akan dipakai pada cetak uji.");
    setPrinting(true);
    try {
      const blob = await apiFetch<Blob>(`/api/admin/templates/${kind}/preview`, {
        method: "POST",
        body: JSON.stringify({ version: Number(version) || 0, person_type: personType, person_id: person?.id ?? "" }),
      });
      const filename = `pratinjau-${kind}-v${version || d.active.version}.pdf`;
      const url = URL.createObjectURL(blob);
      setPreviewPdfUrl(url);
      setPreviewFilename(filename);

      if (downloadDirectly) {
        const a = document.createElement("a");
        a.href = url;
        a.download = filename;
        document.body.appendChild(a);
        a.click();
        a.remove();
        toast.success("Cetak uji diunduh");
      } else {
        setPreviewModalOpen(true);
      }
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Gagal membuat cetak uji");
    } finally {
      setPrinting(false);
    }
  };

  const activate = async (v: string) => {
    if (await post(`/api/admin/templates/${kind}/versions/${v}/activate`, {})) await load();
  };

  return (
    <div className="w-full space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">{d.label}</h2>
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
          {canManage && (
            <Button asChild size="sm" className="h-9 gap-1.5">
              <Link href={`/admin/templates/${kind}/new`}>
                <Upload className="size-4" />
                Unggah Versi Baru (.docx)
              </Link>
            </Button>
          )}
        </div>
      </div>
      <Card>
        <CardHeader><CardTitle>Versi aktif: v{d.active.version}</CardTitle></CardHeader>
        <CardContent className="space-y-4">
          {/* Letterhead is private: it is fetched with the session and shown from a local blob URL. */}
          {/* eslint-disable-next-line @next/next/no-img-element */}
          {head && <img src={head} alt="Kop surat" className="max-h-28 rounded border border-border" />}
          <pre className="whitespace-pre-wrap rounded-lg bg-muted/50 p-4 text-sm text-foreground font-sans">{d.active.body}</pre>
          <p className="text-sm text-muted-foreground">Penandatangan: {d.active.signer_name}, {d.active.signer_title}. Batas jawab {d.active.valid_days} hari.</p>
          <div className="flex flex-wrap gap-1.5">
            {d.fields.map((f) => <Badge key={f} variant="outline" className="font-medium">{`{{${f}}}`}</Badge>)}
          </div>
        </CardContent>
      </Card>
      <Card>
        <CardHeader><CardTitle>Cetak uji</CardTitle></CardHeader>
        <CardContent className="grid grid-cols-1 md:grid-cols-3 gap-5">
          <Field id="p-version" label="Versi" hint="Kosongkan untuk memakai versi aktif.">
            <Select value={version || "active"} onValueChange={(v) => setVersion(v === "active" ? "" : v)}>
              <SelectTrigger id="p-version" className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value="active">Versi aktif (v{d.active.version})</SelectItem>
                {d.versions.map((v) => <SelectItem key={v.version} value={v.version}>v{v.version}: {v.change_note}</SelectItem>)}
              </SelectContent>
            </Select>
          </Field>
          <Field id="p-type" label="Isi dengan data">
            <Select value={personType} onValueChange={(v) => { setPersonType(v as typeof personType); setPerson(null); }}>
              <SelectTrigger id="p-type" className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value="none">Data contoh</SelectItem>
                <SelectItem value="employee">Karyawan tertentu</SelectItem>
                <SelectItem value="candidate">Kandidat tertentu</SelectItem>
              </SelectContent>
            </Select>
          </Field>
          {personType !== "none" && (
            <Field id="p-person" label={personType === "employee" ? "Karyawan" : "Kandidat"}>
              <SearchPicker id="p-person" value={person} onChange={setPerson} placeholder="Cari nama" endpoint={(q) => `/api/admin/templates/people?type=${personType}&q=${encodeURIComponent(q)}`} />
            </Field>
          )}
          <div className="md:col-span-3 flex flex-wrap items-center gap-3">
            <Button
              onClick={() => generatePdf(false)}
              disabled={printing}
              className="h-9 gap-1.5"
            >
              <Eye className="size-4" />
              {printing ? "Membuat PDF..." : "Pratinjau PDF"}
            </Button>
            <Button
              variant="outline"
              onClick={() => generatePdf(true)}
              disabled={printing}
              className="h-9 gap-1.5 bg-card text-foreground hover:bg-muted/50"
            >
              <Download className="size-4" />
              Unduh Langsung
            </Button>
            <p className="text-sm text-muted-foreground">Hasil cetak diberi tanda air PRATINJAU dan dicatat di log audit. Bagian yang tidak diketahui memakai data contoh.</p>
          </div>
        </CardContent>
      </Card>

      <PdfPreviewDialog
        open={previewModalOpen}
        onOpenChange={setPreviewModalOpen}
        title={`Pratinjau ${d.label} (v${version || d.active.version})`}
        pdfUrl={previewPdfUrl}
        filename={previewFilename}
        subtitle="Dokumen contoh dengan tanda air PRATINJAU untuk uji cetak"
      />
      <RecordTable<Version>
        rows={d.versions}
        rowKey={(r) => r.version}
        empty="Belum ada versi."
        columns={[
          { header: "Versi", cell: (r) => <span className="font-medium text-foreground">v{r.version}</span> },
          { header: "Dibuat", cell: (r) => r.created_at },
          { header: "Oleh", cell: (r) => r.created_by || "-" },
          { header: "Catatan perubahan", cell: (r) => r.change_note },
          { header: "Status", cell: (r) => (r.is_active === "true" ? <Badge variant="outline" className="font-medium bg-success/10 text-success border-success/30">Aktif</Badge> : "-") },
          { header: "Aksi", cell: (r) => canManage && r.is_active !== "true" ? <Button size="sm" variant="outline" className="bg-card" onClick={() => activate(r.version)}>Aktifkan</Button> : null },
        ]}
      />
    </div>
  );
}
