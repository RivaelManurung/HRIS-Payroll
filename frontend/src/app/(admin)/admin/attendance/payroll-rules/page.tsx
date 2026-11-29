"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { Plus } from "lucide-react";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { friendlyMessage } from "@/lib/error-message";
import { formatTanggal } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { describeAllowance, describeDeduction, KIND_LABEL, LEGAL_NOTE, METHOD_LABEL, TAX_NOTE, type RuleSet, type RulesResponse } from "@/lib/attendance-payroll";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";

function RuleList({ rules }: { rules: Pick<RuleSet, "deductions" | "allowances"> }) {
  if (rules.deductions.length === 0 && rules.allowances.length === 0) {
    return <p className="text-sm text-muted-foreground">Tidak ada aturan: absensi tidak memotong atau menambah gaji.</p>;
  }
  return (
    <ul className="space-y-2 text-sm">
      {rules.deductions.map((d) => (
        <li key={d.kind}>
          <span className="font-medium text-foreground">Potongan {KIND_LABEL[d.kind].toLowerCase()}</span>
          <span className="block text-muted-foreground">{METHOD_LABEL[d.method]}: {describeDeduction(d)}</span>
        </li>
      ))}
      {rules.allowances.map((a) => (
        <li key={a.name}>
          <span className="font-medium text-foreground">Tunjangan {a.name}</span>
          <span className="block text-muted-foreground">{describeAllowance(a)}</span>
        </li>
      ))}
    </ul>
  );
}

export default function PayrollRulesPage() {
  const [data, setData] = useState<RulesResponse | null>(null);
  const canManage = can(getAuthUser(), P.settingsManage);

  useEffect(() => {
    apiFetch<RulesResponse>("/api/admin/attendance/payroll-rules").then(setData).catch((e) => toast.error(friendlyMessage(e, "Gagal memuat aturan payroll absensi")));
  }, []);

  const on = data?.integration === "rules";
  return (
    <div className="w-full space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="text-xl font-semibold tracking-tight text-foreground">Aturan payroll absensi</h2>
          <p className="text-sm text-muted-foreground">Cara keterlambatan, pulang lebih awal, dan kehadiran memengaruhi gaji. Setiap versi berlaku mulai tanggal efektif dan tidak dapat diubah; koreksi dibuat sebagai versi baru.</p>
        </div>
        {canManage && <Button asChild size="sm" className="h-9 gap-1.5"><Link href="/admin/attendance/payroll-rules/new"><Plus className="size-4" /> Versi aturan baru</Link></Button>}
      </div>

      {data && (
        <p role="status" className={`rounded-lg border px-3.5 py-3 text-sm ${on ? "border-success/30 bg-success/10 text-foreground" : "border-border bg-muted/50 text-foreground"}`}>
          {on
            ? "Aturan ini dipakai saat payroll dihitung."
            : "Aturan belum dipakai: pengaturan Absensi memengaruhi payroll masih mati. Aktifkan di Pengaturan > Parameter perhitungan, kelompok Kehadiran, setelah aturan dan dasar hukumnya siap."}
        </p>
      )}

      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader><CardTitle className="text-base">Berlaku sekarang{data?.current.version ? ` (sejak ${formatTanggal(data.current.version)})` : ""}</CardTitle></CardHeader>
          <CardContent>{data ? <RuleList rules={data.current} /> : <p className="text-sm text-muted-foreground">Memuat...</p>}</CardContent>
        </Card>
        <Card>
          <CardHeader><CardTitle className="text-base">Catatan hukum dan pajak</CardTitle></CardHeader>
          <CardContent className="space-y-2 text-sm text-muted-foreground">
            <p>{LEGAL_NOTE}</p>
            <p>{TAX_NOTE}</p>
            <p>Potongan tidak hadir tanpa keterangan (alpa) tetap diatur lewat pengaturan potong gaji tidak hadir dan tidak digandakan di sini.</p>
          </CardContent>
        </Card>
      </div>

      <Card>
        <CardHeader><CardTitle className="text-base">Riwayat versi</CardTitle></CardHeader>
        <CardContent className="space-y-4">
          {data && data.versions.length === 0 && <p className="text-sm text-muted-foreground">Belum ada versi aturan.</p>}
          {data?.versions.map((v) => (
            <div key={v.version} className="space-y-2 border-b border-border pb-4 last:border-0 last:pb-0">
              <p className="text-sm font-medium text-foreground">
                Mulai {formatTanggal(v.version)}
                {v.version === data.current.version && <Badge variant="outline" className="ml-2 text-sm font-medium">Berlaku</Badge>}
                <span className="ml-2 font-normal text-muted-foreground">dibuat {formatTanggal(v.created_at)}{v.created_by ? ` oleh ${v.created_by}` : ""}</span>
              </p>
              <RuleList rules={v} />
            </div>
          ))}
        </CardContent>
      </Card>
    </div>
  );
}
