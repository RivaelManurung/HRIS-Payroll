"use client";

import { Suspense, useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Eye, FileText, Plus, Users } from "lucide-react";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { downloadFile } from "@/lib/download";
import { formatTanggal } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { DISCIPLINE_KIND, DISCIPLINE_STATE } from "@/components/app/discipline-meta";
import { UrlTabs } from "@/components/app/url-tabs";
import { PdfPreviewDialog } from "@/components/app/pdf-preview-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Textarea } from "@/components/ui/textarea";

interface Row {
  id: string;
  employee_id: string;
  employee_name: string;
  kind: string;
  issued_date: string;
  valid_until: string;
  state: string;
  created_by: string;
}

interface BipartiteMeeting {
  id: string;
  case_number: string;
  meeting_date: string;
  agenda: string;
  employer_reps: string;
  employee_reps: string;
  employee_external_id?: string;
  dispute_type: string;
  summary: string;
  agreement_status: string;
  agreement_terms?: string;
}

const DISPUTE_TYPES: Record<string, string> = {
  hak: "Perselisihan Hak",
  perselisihan_hak: "Perselisihan Hak",
  kepentingan: "Perselisihan Kepentingan",
  phk: "Perselisihan PHK",
  antar_sp: "Perselisihan Antar SP/SB",
};

function DisciplineTab() {
  const router = useRouter();
  const canManage = can(getAuthUser(), P.irManage);
  const [state, setState] = useState("active");
  const [items, setItems] = useState<Row[]>([]);

  useEffect(() => {
    apiFetch<Row[]>(`/api/admin/discipline?state=${state}`).then((l) => setItems(l || [])).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat data"));
  }, [state]);

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <Select value={state} onValueChange={setState}>
          <SelectTrigger aria-label="Filter status" className="h-9 w-40 bg-card text-sm"><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem value="active">Berlaku</SelectItem>
            <SelectItem value="expired">Kedaluwarsa</SelectItem>
            <SelectItem value="revoked">Dicabut</SelectItem>
            <SelectItem value="all">Semua</SelectItem>
          </SelectContent>
        </Select>
        {canManage && (
          <Button asChild size="sm" className="h-9 gap-1.5 text-sm">
            <Link href="/admin/discipline/new"><Plus className="size-4" /> Tindakan baru</Link>
          </Button>
        )}
      </div>
      <div className="rounded-xl border border-border bg-card overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Karyawan</TableHead>
              <TableHead>Tindakan</TableHead>
              <TableHead>Diterbitkan</TableHead>
              <TableHead>Berlaku sampai</TableHead>
              <TableHead>Status</TableHead>
              <TableHead>Dibuat oleh</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {items.map((r) => {
              const st = DISCIPLINE_STATE[r.state] ?? DISCIPLINE_STATE.expired;
              const go = () => router.push(`/admin/discipline/${r.id}`);
              return (
                <TableRow key={r.id} tabIndex={0} onClick={go} onKeyDown={(e) => e.key === "Enter" && go()} className="cursor-pointer focus-visible:outline-none focus-visible:bg-accent">
                  <TableCell><span className="font-medium text-foreground">{r.employee_name}</span><span className="ml-2 text-sm text-muted-foreground">{r.employee_id}</span></TableCell>
                  <TableCell>{DISCIPLINE_KIND[r.kind] ?? r.kind}</TableCell>
                  <TableCell>{formatTanggal(r.issued_date)}</TableCell>
                  <TableCell>{formatTanggal(r.valid_until)}</TableCell>
                  <TableCell><Badge variant="outline" className={`text-sm font-medium ${st.className}`}>{st.label}</Badge></TableCell>
                  <TableCell>{r.created_by}</TableCell>
                </TableRow>
              );
            })}
            {items.length === 0 && (
              <TableRow className="hover:bg-transparent"><TableCell colSpan={6} className="py-12 text-center text-sm text-muted-foreground">Tidak ada tindakan disiplin pada filter ini.</TableCell></TableRow>
            )}
          </TableBody>
        </Table>
      </div>
    </div>
  );
}

function BipartiteTab() {
  const canManage = can(getAuthUser(), P.irManage);
  const [meetings, setMeetings] = useState<BipartiteMeeting[]>([]);
  const [open, setOpen] = useState(false);
  const [submitting, setSubmitting] = useState(false);

  // Form states
  const [caseNumber, setCaseNumber] = useState("");
  const [meetingDate, setMeetingDate] = useState(new Date().toISOString().slice(0, 10));
  const [agenda, setAgenda] = useState("");
  const [disputeType, setDisputeType] = useState("phk");
  const [employerReps, setEmployerReps] = useState("Tim Manajemen & HR");
  const [employeeReps, setEmployeeReps] = useState("");
  const [summary, setSummary] = useState("");
  const [agreementStatus, setAgreementStatus] = useState("sepakat");
  const [agreementTerms, setAgreementTerms] = useState("");

  const [previewModalOpen, setPreviewModalOpen] = useState(false);
  const [previewPdfUrl, setPreviewPdfUrl] = useState<string | null>(null);
  const [previewTitle, setPreviewTitle] = useState("Risalah Perundingan Bipartit");
  const [previewFilename, setPreviewFilename] = useState("risalah_bipartit.pdf");

  const load = () => {
    apiFetch<{ items: BipartiteMeeting[] }>("/api/admin/discipline/bipartite")
      .then((data) => setMeetings(data?.items ?? []))
      .catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat pertemuan bipartit"));
  };

  useEffect(() => {
    load();
  }, []);

  const previewPdf = async (id: string, caseNum: string) => {
    try {
      const blob = await apiFetch<Blob>(`/api/admin/discipline/bipartite/${id}/pdf`);
      const url = URL.createObjectURL(blob);
      setPreviewPdfUrl(url);
      setPreviewTitle(`Risalah Bipartit - No. Kasus: ${caseNum}`);
      setPreviewFilename(`Risalah_Bipartit_${caseNum.replace(/[/\\?%*:|"<>]/g, "_")}.pdf`);
      setPreviewModalOpen(true);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Gagal memuat pratinjau Risalah Bipartit");
    }
  };

  const downloadPdf = (id: string, caseNum: string) => {
    const filename = `Risalah_Bipartit_${caseNum.replace(/[/\\?%*:|"<>]/g, "_")}.pdf`;
    downloadFile(`/api/admin/discipline/bipartite/${id}/pdf`, filename)
      .catch((e) => toast.error(e instanceof Error ? e.message : "Gagal mengunduh Risalah Bipartit"));
  };

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!caseNumber || !agenda || !employeeReps || !summary) {
      toast.error("Mohon lengkapi nomor kasus, agenda, wakil pekerja, dan ringkasan perundingan.");
      return;
    }
    setSubmitting(true);
    try {
      await apiFetch("/api/admin/discipline/bipartite", {
        method: "POST",
        body: JSON.stringify({
          case_number: caseNumber,
          meeting_date: meetingDate,
          agenda,
          dispute_type: disputeType,
          employer_reps: employerReps,
          employee_reps: employeeReps,
          summary,
          agreement_status: agreementStatus,
          agreement_terms: agreementTerms,
        }),
      });
      toast.success("Risalah Bipartit berhasil dicatat");
      setOpen(false);
      load();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal mencatat pertemuan");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <p className="text-sm text-muted-foreground">
          Penyelesaian perselisihan hubungan industrial melalui musyawarah bipartit (UU No. 2/2004).
        </p>
        {canManage && (
          <Dialog open={open} onOpenChange={setOpen}>
            <DialogTrigger asChild>
              <Button size="sm" className="h-9 gap-1.5 text-sm">
                <Plus className="size-4" /> Catat Perundingan Baru
              </Button>
            </DialogTrigger>
            <DialogContent className="max-w-xl">
              <form onSubmit={submit}>
                <DialogHeader>
                  <DialogTitle>Catat Perundingan Bipartit</DialogTitle>
                  <DialogDescription>
                    Pencatatan resmi risalah perundingan bipartit antara pihak pengusaha dan pekerja/serikat pekerja.
                  </DialogDescription>
                </DialogHeader>
                <div className="grid grid-cols-2 gap-3 py-3">
                  <div className="space-y-1">
                    <Label htmlFor="case_no">Nomor Risalah / Kasus</Label>
                    <Input id="case_no" placeholder="Contoh: BIP/NDS/2026/003" value={caseNumber} onChange={(e) => setCaseNumber(e.target.value)} required />
                  </div>
                  <div className="space-y-1">
                    <Label htmlFor="mdate">Tanggal Pertemuan</Label>
                    <Input id="mdate" type="date" value={meetingDate} onChange={(e) => setMeetingDate(e.target.value)} required />
                  </div>
                  <div className="space-y-1 col-span-2">
                    <Label htmlFor="agenda">Pokok Perselisihan / Agenda</Label>
                    <Input id="agenda" placeholder="Contoh: Perundingan Kesepakatan Bersama PHK Efisiensi" value={agenda} onChange={(e) => setAgenda(e.target.value)} required />
                  </div>
                  <div className="space-y-1">
                    <Label htmlFor="dispute">Jenis Perselisihan</Label>
                    <Select value={disputeType} onValueChange={setDisputeType}>
                      <SelectTrigger id="dispute"><SelectValue /></SelectTrigger>
                      <SelectContent>
                        <SelectItem value="phk">Perselisihan PHK</SelectItem>
                        <SelectItem value="perselisihan_hak">Perselisihan Hak</SelectItem>
                        <SelectItem value="kepentingan">Perselisihan Kepentingan</SelectItem>
                        <SelectItem value="antar_sp">Perselisihan Antar Serikat</SelectItem>
                      </SelectContent>
                    </Select>
                  </div>
                  <div className="space-y-1">
                    <Label htmlFor="astat">Status Kesepakatan</Label>
                    <Select value={agreementStatus} onValueChange={setAgreementStatus}>
                      <SelectTrigger id="astat"><SelectValue /></SelectTrigger>
                      <SelectContent>
                        <SelectItem value="sepakat">Mencapai Kesepakatan (PB)</SelectItem>
                        <SelectItem value="tidak_sepakat">Tidak Sepakat (Buntu)</SelectItem>
                      </SelectContent>
                    </Select>
                  </div>
                  <div className="space-y-1 col-span-2">
                    <Label htmlFor="empr">Wakil Pengusaha</Label>
                    <Input id="empr" value={employerReps} onChange={(e) => setEmployerReps(e.target.value)} required />
                  </div>
                  <div className="space-y-1 col-span-2">
                    <Label htmlFor="empp">Wakil Pekerja / Pendamping</Label>
                    <Input id="empp" placeholder="Nama pekerja / pengurus serikat" value={employeeReps} onChange={(e) => setEmployeeReps(e.target.value)} required />
                  </div>
                  <div className="space-y-1 col-span-2">
                    <Label htmlFor="summ">Ringkasan Pendapat & Jalannya Pertemuan</Label>
                    <Textarea id="summ" rows={3} placeholder="Uraian pendapat masing-masing pihak dalam perundingan..." value={summary} onChange={(e) => setSummary(e.target.value)} required />
                  </div>
                  <div className="space-y-1 col-span-2">
                    <Label htmlFor="terms">Butir-Butir Kesepakatan (Bila ada)</Label>
                    <Textarea id="terms" rows={2} placeholder="Kompensasi atau kesepakatan tindak lanjut yang disetujui bersama..." value={agreementTerms} onChange={(e) => setAgreementTerms(e.target.value)} />
                  </div>
                </div>
                <DialogFooter>
                  <Button type="button" variant="outline" onClick={() => setOpen(false)}>Batal</Button>
                  <Button type="submit" disabled={submitting}>
                    {submitting ? "Menyimpan..." : "Simpan Risalah"}
                  </Button>
                </DialogFooter>
              </form>
            </DialogContent>
          </Dialog>
        )}
      </div>

      <div className="rounded-xl border border-border bg-card overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>No. Kasus</TableHead>
              <TableHead>Tanggal</TableHead>
              <TableHead>Agenda Perundingan</TableHead>
              <TableHead>Jenis</TableHead>
              <TableHead>Pihak Terlibat</TableHead>
              <TableHead>Hasil</TableHead>
              <TableHead className="text-right w-32">Aksi</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {meetings.map((m) => (
              <TableRow key={m.id}>
                <TableCell className="font-medium text-foreground">{m.case_number}</TableCell>
                <TableCell>{formatTanggal(m.meeting_date)}</TableCell>
                <TableCell className="max-w-xs truncate">{m.agenda}</TableCell>
                <TableCell>
                  <Badge variant="outline" className="bg-muted/50 text-foreground text-xs">
                    {DISPUTE_TYPES[m.dispute_type] ?? m.dispute_type}
                  </Badge>
                </TableCell>
                <TableCell className="text-xs text-muted-foreground">
                  <div><span className="font-medium">Pengusaha:</span> {m.employer_reps}</div>
                  <div><span className="font-medium">Pekerja:</span> {m.employee_reps}</div>
                </TableCell>
                <TableCell>
                  <Badge variant="outline" className={m.agreement_status === "sepakat" ? "bg-success/10 text-success border-success/30 text-xs" : "bg-destructive/10 text-destructive border-destructive/30 text-xs"}>
                    {m.agreement_status === "sepakat" ? "Sepakat" : "Buntu / Gagal"}
                  </Badge>
                </TableCell>
                <TableCell className="text-right">
                  <div className="flex justify-end gap-1.5">
                    <Button
                      variant="outline"
                      size="sm"
                      className="h-8 gap-1 text-xs bg-card text-foreground hover:bg-muted/50"
                      onClick={() => previewPdf(m.id, m.case_number)}
                    >
                      <Eye className="size-3.5" /> Pratinjau
                    </Button>
                    <Button
                      variant="outline"
                      size="sm"
                      className="h-8 gap-1 text-xs bg-card text-blue-700 border-blue-200 hover:bg-blue-50"
                      onClick={() => downloadPdf(m.id, m.case_number)}
                    >
                      <FileText className="size-3.5" /> Unduh
                    </Button>
                  </div>
                </TableCell>
              </TableRow>
            ))}
            {meetings.length === 0 && (
              <TableRow className="hover:bg-transparent">
                <TableCell colSpan={7} className="py-12 text-center text-sm text-muted-foreground">
                  Belum ada perundingan bipartit yang tercatat.
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </div>

      <PdfPreviewDialog
        open={previewModalOpen}
        onOpenChange={setPreviewModalOpen}
        title={previewTitle}
        pdfUrl={previewPdfUrl}
        filename={previewFilename}
        subtitle="Risalah Perundingan Bipartit (UU No. 2/2004) format resmi"
      />
    </div>
  );
}

export default function DisciplinePage() {
  return (
    <Suspense fallback={null}>
      <div className="w-full space-y-4">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Hubungan Industrial & Disiplin</h2>
        <UrlTabs values={["discipline", "bipartite"]}>
          <TabsList>
            <TabsTrigger value="discipline">Tindakan Disiplin (SP)</TabsTrigger>
            <TabsTrigger value="bipartite">Perundingan Bipartit (UU No. 2/2004)</TabsTrigger>
          </TabsList>
          <TabsContent value="discipline" className="mt-4">
            <DisciplineTab />
          </TabsContent>
          <TabsContent value="bipartite" className="mt-4">
            <BipartiteTab />
          </TabsContent>
        </UrlTabs>
      </div>
    </Suspense>
  );
}
