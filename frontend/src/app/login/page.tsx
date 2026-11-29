"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { Eye, EyeOff, Loader2, AlertCircle } from "lucide-react";
import { LogoMark } from "@/components/app/logo";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { homeFor } from "@/lib/roles";
import { apiFetch, PASSWORD_PAGE, setAuthSession, UserSession } from "@/lib/api";

const SHOW_DEMO = process.env.NEXT_PUBLIC_DEMO_LOGIN === "true";
const DEMO_PASSWORD = "password123";
const DEMO_ACCOUNTS = [
  { label: "Super Admin", email: "admin@payroll.com" },
  { label: "HR Payroll", email: "hr@payroll.com" },
  { label: "Finance", email: "finance@payroll.com" },
  { label: "Supervisor", email: "supervisor@payroll.com" },
  { label: "Karyawan", email: "employee@payroll.com" },
];

const HIGHLIGHTS = [
  { title: "PPh 21 TER dan Pasal 17", text: "Mengacu pada PMK 168/2023 dan UU HPP." },
  { title: "BPJS dan file transfer bank", text: "Iuran otomatis, ekspor BCA dan Mandiri siap unggah." },
  { title: "Jejak audit lengkap", text: "Setiap perhitungan tersimpan sebagai snapshot yang tidak berubah." },
];

export default function LoginPage() {
  const router = useRouter();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setError(null);

    try {
      const res = await apiFetch<{ user: UserSession; permissions: string[]; must_change_password?: boolean }>("/api/auth/login", {
        method: "POST",
        body: JSON.stringify({ email, password }),
      });
      const session = { ...res.user, permissions: res.permissions, must_change_password: res.must_change_password === true };
      setAuthSession(session);
      router.push(session.must_change_password ? PASSWORD_PAGE : homeFor(session));
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : "Email atau kata sandi salah.");
      setLoading(false);
    }
  };

  return (
    <div className="min-h-screen grid lg:grid-cols-[minmax(0,5fr)_minmax(0,6fr)] bg-card antialiased">
      <aside className="hidden lg:flex flex-col justify-between bg-accent border-r border-warning/30 text-foreground p-12 xl:p-16">
        <div className="flex items-center gap-3">
          <LogoMark className="size-9 text-primary" />
          <div>
            <span className="text-sm font-semibold tracking-wide text-foreground">SPASIAL HRIS</span>
            <p className="text-sm text-muted-foreground">PT Nusantara Digital</p>
          </div>
        </div>

        <div className="max-w-md">
          <h1 className="text-3xl xl:text-4xl font-semibold tracking-tight text-foreground leading-tight">
            Penggajian yang akurat, patuh regulasi, dan bisa diaudit.
          </h1>
          <p className="mt-4 text-sm text-muted-foreground leading-relaxed">
            Satu ruang kerja untuk data karyawan, cuti, KPI, hingga slip gaji terbit.
          </p>
          <ul className="mt-10 border-t border-warning/30/70">
            {HIGHLIGHTS.map(({ title, text }) => (
              <li key={title} className="py-4 border-b border-warning/30/70">
                <p className="text-sm font-semibold text-foreground">{title}</p>
                <p className="text-sm text-muted-foreground mt-1">{text}</p>
              </li>
            ))}
          </ul>
        </div>

        <p className="text-sm text-muted-foreground">© {new Date().getFullYear()} PT Nusantara Digital. Hak cipta dilindungi.</p>
      </aside>

      <main className="flex items-center justify-center p-6 sm:p-10 bg-background lg:bg-card">
        <div className="w-full max-w-sm">
          <div className="lg:hidden flex items-center gap-3 mb-10">
            <LogoMark className="size-9 text-primary" />
            <div>
              <p className="text-sm font-semibold tracking-wide text-foreground">SPASIAL HRIS</p>
              <p className="text-sm text-muted-foreground">PT Nusantara Digital</p>
            </div>
          </div>

          <h2 className="text-2xl font-semibold tracking-tight text-foreground">Masuk ke akun Anda</h2>
          <p className="mt-2 text-sm text-muted-foreground">
            Gunakan email perusahaan untuk mengakses ruang kerja payroll atau portal karyawan.
          </p>

          <form onSubmit={handleLogin} noValidate className="mt-8 space-y-5">
            {error && (
              <div role="alert" className="flex items-start gap-2 rounded-lg border border-destructive/30 bg-destructive/10 px-3.5 py-3 text-sm text-destructive">
                <AlertCircle className="size-4 mt-0.5 shrink-0" />
                <span>{error}</span>
              </div>
            )}

            <div className="space-y-1.5">
              <Label htmlFor="email">Email kerja</Label>
              <Input
                id="email"
                type="email"
                autoComplete="username"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="nama@perusahaan.com"
                required
                className="h-11 bg-card"
              />
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="password">Kata sandi</Label>
              <div className="relative">
                <Input
                  id="password"
                  type={showPassword ? "text" : "password"}
                  autoComplete="current-password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="Masukkan kata sandi"
                  required
                  className="h-11 bg-card pr-11"
                />
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  onClick={() => setShowPassword((v) => !v)}
                  aria-label={showPassword ? "Sembunyikan kata sandi" : "Tampilkan kata sandi"}
                  className="absolute right-1 top-1/2 -translate-y-1/2 size-10 text-muted-foreground hover:text-foreground"
                >
                  {showPassword ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
                </Button>
              </div>
            </div>

            <Button
              type="submit"
              disabled={loading || !email || !password}
              className="w-full h-11 font-semibold"
            >
              {loading ? (
                <>
                  <Loader2 className="size-4 mr-2 animate-spin" /> Memverifikasi...
                </>
              ) : (
                "Masuk"
              )}
            </Button>
          </form>

          {SHOW_DEMO && (
            <div className="mt-8 pt-6 border-t border-border">
              <p className="text-sm font-semibold uppercase tracking-wider text-muted-foreground mb-3">Akun demo (lingkungan pengembangan)</p>
              <div className="flex flex-wrap gap-2">
                {DEMO_ACCOUNTS.map((a) => (
                  <Button
                    key={a.email}
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={() => {
                      setEmail(a.email);
                      setPassword(DEMO_PASSWORD);
                      setError(null);
                    }}
                    className="bg-card text-sm"
                  >
                    {a.label}
                  </Button>
                ))}
              </div>
            </div>
          )}

          <p className="mt-10 text-center text-sm text-muted-foreground">
            Lupa kata sandi? Hubungi administrator HR perusahaan Anda.
          </p>
        </div>
      </main>
    </div>
  );
}
