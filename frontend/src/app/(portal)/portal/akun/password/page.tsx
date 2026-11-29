"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { apiFetch, getAuthUser, setAuthSession } from "@/lib/api";
import { homeFor } from "@/lib/roles";
import { Field, FormError } from "@/components/app/forms/form-parts";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";

export default function ChangePasswordPage() {
  const router = useRouter();
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [confirm, setConfirm] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [forced, setForced] = useState(false);
  useEffect(() => setForced(getAuthUser()?.must_change_password === true), []);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (!current) return setError("Kata sandi saat ini wajib diisi.");
    if (next.length < 8) return setError("Kata sandi baru minimal 8 karakter.");
    if (next !== confirm) return setError("Konfirmasi kata sandi tidak sama.");
    setSubmitting(true);
    try {
      await apiFetch("/api/account/password", { method: "POST", body: JSON.stringify({ current_password: current, new_password: next }) });
      const user = getAuthUser();
      if (user) setAuthSession({ ...user, must_change_password: false });
      toast.success("Kata sandi diubah. Sesi lain di perangkat berbeda otomatis keluar.");
      if (forced && user) router.replace(homeFor(user));
      else router.back();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal mengubah kata sandi");
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full max-w-xl space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Ganti Kata Sandi</h2>
      {forced && (
        <p role="status" className="rounded-lg border border-warning/30 bg-warning/10 px-3.5 py-3 text-sm text-warning">
          Akun Anda memakai kata sandi sementara. Ganti kata sandi sekarang untuk melanjutkan; menu lain terkunci sampai selesai.
        </p>
      )}
      <Card>
        <CardContent className="p-5 space-y-5">
          <Field id="pw-current" label="Kata sandi saat ini"><Input id="pw-current" type="password" autoComplete="current-password" value={current} onChange={(e) => setCurrent(e.target.value)} className="bg-card" /></Field>
          <Field id="pw-new" label="Kata sandi baru" hint="Minimal 8 karakter (perusahaan dapat menetapkan lebih panjang), memuat huruf dan angka, dan tidak memuat nama email Anda.">
            <Input id="pw-new" type="password" autoComplete="new-password" value={next} onChange={(e) => setNext(e.target.value)} className="bg-card" />
          </Field>
          <Field id="pw-confirm" label="Ulangi kata sandi baru"><Input id="pw-confirm" type="password" autoComplete="new-password" value={confirm} onChange={(e) => setConfirm(e.target.value)} className="bg-card" /></Field>
        </CardContent>
      </Card>
      <FormError message={error} />
      <div className="flex justify-end gap-2">
        {!forced && <Button type="button" variant="outline" onClick={() => router.back()}>Batal</Button>}
        <Button type="submit" disabled={submitting} className="">{submitting ? "Menyimpan..." : "Ubah Kata Sandi"}</Button>
      </div>
    </form>
  );
}
