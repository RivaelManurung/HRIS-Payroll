"use client";

import { useCallback, useEffect, useState } from "react";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle,
} from "@/components/ui/dialog";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

interface UserRow {
  id: string;
  name: string;
  email: string;
  employee_external_id: string;
  role_id: string;
  role: string;
  is_active: boolean;
}

interface RoleOption {
  id: string;
  name: string;
}

interface UsersResponse {
  users: UserRow[];
  roles: RoleOption[];
}

export default function UsersPage() {
  const me = getAuthUser();
  const [data, setData] = useState<UsersResponse | null>(null);
  const [target, setTarget] = useState<UserRow | null>(null);
  const [busy, setBusy] = useState(false);
  const [resetTarget, setResetTarget] = useState<UserRow | null>(null);
  const [temporary, setTemporary] = useState<{ name: string; password: string } | null>(null);

  const load = useCallback(async () => {
    try {
      setData(await apiFetch<UsersResponse>("/api/admin/users"));
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal memuat pengguna");
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const update = async (user: UserRow, body: { role_id?: string; is_active?: boolean }, message: string) => {
    setBusy(true);
    try {
      await apiFetch(`/api/admin/users/${user.id}`, { method: "PUT", body: JSON.stringify(body) });
      toast.success(message);
      setTarget(null);
      await load();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal menyimpan perubahan");
    } finally {
      setBusy(false);
    }
  };

  const resetPassword = async (user: UserRow) => {
    setBusy(true);
    try {
      const res = await apiFetch<{ temporary_password: string }>(`/api/admin/users/${user.id}/reset-password`, { method: "POST", body: "{}" });
      setResetTarget(null);
      setTemporary({ name: user.name, password: res.temporary_password });
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal mengatur ulang kata sandi");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Pengguna</h2>

      <div className="rounded-xl border border-border bg-card overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Pengguna</TableHead>
              <TableHead>ID karyawan</TableHead>
              <TableHead className="w-56">Peran</TableHead>
              <TableHead>Status</TableHead>
              <TableHead className="text-right">Aksi</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {data?.users.map((u) => {
              const isSelf = u.id === me?.user_id;
              return (
                <TableRow key={u.id}>
                  <TableCell>
                    <p className="text-sm font-medium text-foreground">{u.name}</p>
                    <p className="text-sm text-muted-foreground">{u.email}</p>
                  </TableCell>
                  <TableCell className="text-sm text-muted-foreground">{u.employee_external_id || "-"}</TableCell>
                  <TableCell>
                    <Select
                      value={u.role_id}
                      disabled={isSelf || busy}
                      onValueChange={(roleId) => update(u, { role_id: roleId }, `Peran ${u.name} diperbarui`)}
                    >
                      <SelectTrigger aria-label={`Peran ${u.name}`} className="h-8 bg-card text-sm"><SelectValue /></SelectTrigger>
                      <SelectContent>
                        {data.roles.map((r) => <SelectItem key={r.id} value={r.id} className="text-sm">{r.name}</SelectItem>)}
                      </SelectContent>
                    </Select>
                  </TableCell>
                  <TableCell>
                    <Badge variant="outline" className={`text-sm font-medium ${u.is_active ? "bg-success/10 text-success border-success/30" : "bg-muted/50 text-muted-foreground"}`}>
                      {u.is_active ? "Aktif" : "Nonaktif"}
                    </Badge>
                  </TableCell>
                  <TableCell className="text-right">
                    {isSelf ? (
                      <span className="text-sm text-muted-foreground">Akun Anda</span>
                    ) : u.is_active ? (
                      <span className="inline-flex gap-2">
                        <Button size="sm" variant="outline" disabled={busy} onClick={() => setResetTarget(u)} className="h-8 text-sm bg-card">Reset sandi</Button>
                        <Button size="sm" variant="outline" disabled={busy} onClick={() => setTarget(u)} className="h-8 text-sm text-destructive border-destructive/30 hover:bg-destructive/10">
                          Nonaktifkan
                        </Button>
                      </span>
                    ) : (
                      <Button size="sm" variant="outline" disabled={busy} onClick={() => update(u, { is_active: true }, `${u.name} diaktifkan kembali`)} className="h-8 text-sm">
                        Aktifkan
                      </Button>
                    )}
                  </TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
      </div>

      <Dialog open={resetTarget !== null} onOpenChange={(o) => !o && setResetTarget(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Reset kata sandi {resetTarget?.name}?</DialogTitle>
            <DialogDescription>Kata sandi sementara dibuat dan hanya ditampilkan satu kali. Pengguna langsung keluar dari semua sesi dan wajib menggantinya saat masuk berikutnya; sebelum itu seluruh menu lain terkunci.</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setResetTarget(null)}>Batal</Button>
            <Button disabled={busy} onClick={() => resetTarget && resetPassword(resetTarget)} className="">Reset Kata Sandi</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={temporary !== null} onOpenChange={(o) => !o && setTemporary(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Kata sandi sementara {temporary?.name}</DialogTitle>
            <DialogDescription>Salin sekarang dan sampaikan langsung kepada pemiliknya. Kata sandi ini tidak akan ditampilkan lagi. Pengguna akan diminta menggantinya saat masuk.</DialogDescription>
          </DialogHeader>
          <p className="rounded-lg border border-border bg-muted/50 px-4 py-3 font-mono text-lg tracking-wider text-foreground select-all">{temporary?.password}</p>
          <DialogFooter>
            <Button variant="outline" onClick={() => temporary && navigator.clipboard.writeText(temporary.password).then(() => toast.success("Disalin"))}>Salin</Button>
            <Button onClick={() => setTemporary(null)} className="">Selesai</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={target !== null} onOpenChange={(o) => !o && setTarget(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Nonaktifkan {target?.name}?</DialogTitle>
            <DialogDescription>
              Pengguna langsung keluar dari semua sesi dan tidak bisa masuk lagi sampai diaktifkan kembali. Riwayat dan data payroll tidak dihapus.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setTarget(null)}>Batal</Button>
            <Button
              disabled={busy}
              onClick={() => target && update(target, { is_active: false }, `${target.name} dinonaktifkan`)}
              className="bg-destructive hover:bg-destructive/90 text-white"
            >
              Nonaktifkan
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
