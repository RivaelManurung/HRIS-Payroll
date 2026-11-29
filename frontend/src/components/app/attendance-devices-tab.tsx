"use client";

import { useCallback, useEffect, useState } from "react";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import type { AdminDevice } from "@/lib/attendance-admin";
import { friendlyMessage } from "@/lib/error-message";
import { ConfirmDialog } from "@/components/app/confirm-dialog";
import { SearchPicker, type PickerOption } from "@/components/app/search-picker";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

const dateTime = (iso: string) => new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" }).format(new Date(iso));

export function AttendanceDevicesTab({ canManage }: { canManage: boolean }) {
  const [person, setPerson] = useState<PickerOption | null>(null);
  const [items, setItems] = useState<AdminDevice[] | null>(null);
  const [target, setTarget] = useState<AdminDevice | null>(null);

  const load = useCallback(async () => {
    if (!person) return setItems(null);
    try {
      const res = await apiFetch<{ items: AdminDevice[] }>(`/api/admin/attendance/devices?employee_external_id=${encodeURIComponent(person.id)}`);
      setItems(res.items ?? []);
    } catch (e) {
      toast.error(friendlyMessage(e, "Gagal memuat perangkat"));
    }
  }, [person]);

  useEffect(() => {
    load();
  }, [load]);

  const change = async (d: AdminDevice, action: "revoke" | "allow") => {
    try {
      await apiFetch(`/api/admin/attendance/devices/${d.id}/${action}`, { method: "POST" });
      toast.success(action === "revoke" ? "Perangkat dicabut" : "Perangkat diizinkan kembali");
      setTarget(null);
      await load();
    } catch (e) {
      toast.error(friendlyMessage(e, "Gagal mengubah perangkat"));
    }
  };

  return (
    <div className="space-y-4">
      <div className="max-w-md space-y-2">
        <label htmlFor="dev-person" className="text-sm font-medium text-foreground">Karyawan</label>
        <SearchPicker id="dev-person" value={person} onChange={setPerson} placeholder="Cari karyawan" endpoint={(q) => `/api/admin/templates/people?q=${encodeURIComponent(q)}`} />
        <p className="text-sm text-muted-foreground">Perangkat dikenali dari pengenal acak di peramban. Mencabut perangkat membuat absen berikutnya dari perangkat itu ditandai untuk ditinjau; absen tidak ditolak.</p>
      </div>
      {items && (
        <div className="overflow-hidden rounded-xl border border-border bg-card">
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead>Perangkat</TableHead>
                <TableHead>Pertama terlihat</TableHead>
                <TableHead>Terakhir dipakai</TableHead>
                <TableHead>Status</TableHead>
                {canManage && <TableHead className="text-right">Aksi</TableHead>}
              </TableRow>
            </TableHeader>
            <TableBody>
              {items.map((d) => (
                <TableRow key={d.id}>
                  <TableCell className="font-medium text-foreground">{d.label || "Perangkat"}</TableCell>
                  <TableCell>{dateTime(d.first_seen)}</TableCell>
                  <TableCell>{dateTime(d.last_seen)}</TableCell>
                  <TableCell>
                    <Badge variant="outline" className={`text-sm font-medium ${d.status === "bound" ? "border-success/30 bg-success/10 text-success" : "border-destructive/30 bg-destructive/10 text-destructive"}`}>{d.status === "bound" ? "Terikat" : "Dicabut"}</Badge>
                  </TableCell>
                  {canManage && (
                    <TableCell className="text-right">
                      {d.status === "bound" ? <Button variant="outline" size="sm" onClick={() => setTarget(d)}>Cabut</Button> : <Button variant="outline" size="sm" onClick={() => change(d, "allow")}>Izinkan</Button>}
                    </TableCell>
                  )}
                </TableRow>
              ))}
              {items.length === 0 && <TableRow className="hover:bg-transparent"><TableCell colSpan={canManage ? 5 : 4} className="py-12 text-center text-sm text-muted-foreground">Belum ada perangkat terdaftar untuk karyawan ini.</TableCell></TableRow>}
            </TableBody>
          </Table>
        </div>
      )}
      <ConfirmDialog
        open={target !== null}
        onOpenChange={(o) => !o && setTarget(null)}
        title="Cabut perangkat?"
        description={target ? `Absen berikutnya dari ${target.label || "perangkat ini"} akan ditandai untuk ditinjau dengan tingkat tinggi. Karyawan tetap bisa absen, dan perangkat dapat diizinkan kembali.` : ""}
        confirmLabel="Cabut"
        destructive
        onConfirm={() => (target ? change(target, "revoke") : undefined)}
      />
    </div>
  );
}
