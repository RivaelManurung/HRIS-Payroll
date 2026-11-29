"use client";

import { useEffect, useState } from "react";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { HISTORY_KIND_LABELS, type HistoryEntry, type RecordImage } from "@/lib/attendance-corrections";
import { friendlyMessage } from "@/lib/error-message";
import { Badge } from "@/components/ui/badge";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";

export function imageText(img: RecordImage | null): string {
  if (!img || !img.exists) return "Belum ada catatan";
  return `Masuk ${img.clock_in || "-"} · Pulang ${img.clock_out || "-"} · Terlambat ${img.late_minutes ?? 0} mnt · Pulang cepat ${img.early_leave_minutes ?? 0} mnt`;
}

interface Props {
  recordId: string | null;
  /** "/api/portal" for the employee's own rows, "/api/admin" for staff. */
  base: "/api/portal" | "/api/admin";
  onClose: () => void;
}

export function AttendanceHistoryDialog({ recordId, base, onClose }: Props) {
  const [entries, setEntries] = useState<HistoryEntry[] | null>(null);

  useEffect(() => {
    if (!recordId) return;
    let live = true;
    setEntries(null);
    apiFetch<HistoryEntry[]>(`${base}/attendance/records/${recordId}/history`)
      .then((l) => live && setEntries(l ?? []))
      .catch((e) => {
        if (live) toast.error(friendlyMessage(e, "Riwayat perubahan belum bisa dimuat"));
      });
    return () => {
      live = false;
    };
  }, [recordId, base]);

  return (
    <Dialog open={recordId !== null} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="max-w-2xl">
        <DialogHeader>
          <DialogTitle>Riwayat perubahan absensi</DialogTitle>
          <DialogDescription>Setiap perubahan tersimpan dengan nilai sebelum dan sesudahnya dan tidak dapat diubah.</DialogDescription>
        </DialogHeader>
        <ol className="max-h-[60vh] space-y-3 overflow-y-auto">
          {entries?.map((h) => (
            <li key={h.id} className="rounded-lg border border-border p-3 text-sm">
              <div className="flex flex-wrap items-center gap-2">
                <Badge variant="outline" className="text-sm font-medium">{HISTORY_KIND_LABELS[h.change_kind] ?? "Perubahan"}</Badge>
                <span className="text-muted-foreground">{new Date(h.changed_at).toLocaleString("id-ID")}{h.changed_by_name ? ` · ${h.changed_by_name}` : ""}</span>
              </div>
              <p className="mt-2 text-muted-foreground">Sebelum: <span className="text-foreground">{imageText(h.before)}</span></p>
              <p className="text-muted-foreground">Sesudah: <span className="text-foreground">{imageText(h.after)}</span></p>
            </li>
          ))}
          {entries && entries.length === 0 && <li className="py-6 text-center text-sm text-muted-foreground">Belum ada riwayat perubahan.</li>}
          {!entries && <li className="py-6 text-center text-sm text-muted-foreground">Memuat...</li>}
        </ol>
      </DialogContent>
    </Dialog>
  );
}
