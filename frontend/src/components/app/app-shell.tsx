"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { Fragment } from "react";
import { ArrowLeft, ChevronsUpDown, LayoutGrid, KeyRound, LogOut, PanelLeft, Search, Check } from "lucide-react";
import { apiFetch, getAuthUser, clearAuthSession, logoutSession, setAuthSession, PASSWORD_PAGE, UserSession } from "@/lib/api";
import { activeItem, canAccess, homeFor, matchedPrefix, navFor, setDisabledMenus } from "@/lib/roles";
import { usePendingCount } from "@/lib/approvals";
import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import { SidebarItem } from "@/components/app/sidebar-item";
import {
  CommandDialog, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList,
} from "@/components/ui/command";
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel,
  DropdownMenuSeparator, DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  Breadcrumb, BreadcrumbItem, BreadcrumbLink, BreadcrumbList, BreadcrumbPage, BreadcrumbSeparator,
} from "@/components/ui/breadcrumb";
import { LogoMark } from "@/components/app/logo";
import { NotificationBell } from "@/components/app/notification-bell";
import { toast } from "sonner";

const COMPANY = "PT Nusantara Digital";

interface Crumb {
  label: string;
  href?: string;
}

const SUBPAGE_LABEL: Record<string, string> = {
  offer_letter: "Surat penawaran kerja",
  warning_letter: "Surat peringatan",
  employment_certificate: "Surat keterangan kerja",
  new: "Baru", edit: "Ubah", departments: "Departemen", offices: "Kantor",
  approvals: "Detail", leave: "Cuti", overtime: "Lembur", reimbursement: "Reimbursement", loan: "Pinjaman",
};
const MODULE_PREFIX = "/admin/modules/";
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

function buildCrumbs(sections: ReturnType<typeof navFor>, pathname: string): Crumb[] {
  const item = activeItem(sections, pathname);
  const section = sections.find((s) => s.items.includes(item as NonNullable<typeof item>));
  if (item && section) {
    const crumbs: Crumb[] = [{ label: section.title }, { label: item.name, href: item.href }];
    const rest = pathname.slice((matchedPrefix(item, pathname) ?? item.href).length).split("/").filter(Boolean);
    rest.filter((seg) => !UUID.test(seg)).forEach((seg) => crumbs.push({ label: SUBPAGE_LABEL[seg] ?? decodeURIComponent(seg) }));
    return crumbs;
  }
  return [{ label: "Dashboard" }];
}

export function AppShell({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const [user, setUser] = useState<UserSession | null>(null);
  const [sidebarOpen, setSidebarOpen] = useState(true);
  const [paletteOpen, setPaletteOpen] = useState(false);
  const pendingCount = usePendingCount(user?.permissions);
  const [companyName, setCompanyName] = useState(COMPANY);
  const [companies, setCompanies] = useState<Array<{ id: string; name: string }>>([]);
  const [, setMenusLoaded] = useState(0);
  useEffect(() => {
    if (!user) return;
    apiFetch<{ name: string }>("/api/company").then((c) => c?.name && setCompanyName(c.name)).catch(() => undefined);
    apiFetch<Array<{ id: string; name: string }>>("/api/admin/companies").then((comps) => {
      if (Array.isArray(comps) && comps.length > 0) setCompanies(comps);
    }).catch(() => undefined);
    apiFetch<{ disabled: string[] }>("/api/menus").then((m) => { setDisabledMenus(m?.disabled ?? []); setMenusLoaded((n) => n + 1); }).catch(() => undefined);
  }, [user]);

  useEffect(() => {
    const session = getAuthUser();
    if (!session) {
      router.replace("/login");
      return;
    }
    if (!session.permissions) {
      clearAuthSession();
      router.replace("/login");
      return;
    }
    if (!canAccess(session, pathname)) {
      router.replace(homeFor(session));
      return;
    }
    setUser(session);
  }, [router, pathname]);

  useEffect(() => {
    // Role changes and deactivation must show up without a fresh login.
    apiFetch<Omit<UserSession, "permissions"> & { permissions: string[] }>("/api/auth/me")
      .then((me) => {
        const current = getAuthUser();
        if (!current) return;
        const mustChange = me.must_change_password === true;
        const changed =
          JSON.stringify(current.permissions) !== JSON.stringify(me.permissions) ||
          current.role !== me.role ||
          (current.must_change_password === true) !== mustChange;
        if (changed) {
          const next = { ...current, role: me.role, permissions: me.permissions, must_change_password: mustChange };
          setAuthSession(next);
          setUser(next);
        }
        if (mustChange && window.location.pathname !== PASSWORD_PAGE) router.replace(PASSWORD_PAGE);
      })
      .catch(() => {
        clearAuthSession();
        router.replace("/login");
      });
  }, [router]);

  useEffect(() => {
    setSidebarOpen(window.matchMedia("(min-width: 1024px)").matches);
  }, []);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setPaletteOpen((o) => !o);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  if (!user) return null;

  const sections = navFor(user);
  const crumbs = buildCrumbs(sections, pathname);
  const activeHref = activeItem(sections, pathname)?.href;
  const isDeepPage = pathname !== homeFor(user) && !sections.some((sec) => sec.items.some((i) => i.href === pathname));
  const goBack = () => {
    if (window.history.length > 1) router.back();
    else router.push(pathname.split("/").slice(0, -1).join("/") || homeFor(user));
  };
  const initial = (user.name || "A").trim().charAt(0).toUpperCase();

  const go = (href: string) => {
    setPaletteOpen(false);
    router.push(href);
  };

  const handleLogout = async () => {
    await logoutSession();
    router.push("/login");
  };

  const handleSwitchCompany = async (targetCompanyId: string, targetName: string) => {
    try {
      await apiFetch("/api/admin/companies/switch", {
        method: "POST",
        body: JSON.stringify({ company_id: targetCompanyId }),
      });
      const me = await apiFetch<UserSession>("/api/auth/me");
      setAuthSession(me);
      setUser(me);
      setCompanyName(targetName);
      toast.success(`Beralih ke ${targetName}`);
      window.location.reload();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal beralih organisasi");
    }
  };

  return (
    <div className="min-h-screen flex bg-background antialiased text-foreground">
      {sidebarOpen && (
        <aside className="w-[264px] shrink-0 sticky top-0 h-screen flex flex-col bg-card border-r border-border select-none">
          <div className="px-3 pt-3 pb-1">
            <DropdownMenu>
              <DropdownMenuTrigger className="w-full flex items-center gap-2.5 rounded-lg px-2 py-2 text-left hover:bg-accent transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
                <LogoMark className="size-8 shrink-0 text-primary" />
                <span className="flex-1 truncate text-sm font-semibold text-foreground">{companyName}</span>
                <ChevronsUpDown className="size-4 text-muted-foreground" />
              </DropdownMenuTrigger>
              <DropdownMenuContent align="start" className="w-64">
                <DropdownMenuLabel className="text-xs text-muted-foreground font-normal">Pilih Organisasi / Perusahaan</DropdownMenuLabel>
                {companies.length > 0 ? (
                  companies.map((c) => {
                    const isCurrent = user?.company_id === c.id || companyName === c.name;
                    return (
                      <DropdownMenuItem
                        key={c.id}
                        className="justify-between cursor-pointer"
                        onClick={() => !isCurrent && handleSwitchCompany(c.id, c.name)}
                      >
                        <span className="font-medium text-foreground truncate">{c.name}</span>
                        {isCurrent && <Check className="size-4 text-success shrink-0" />}
                      </DropdownMenuItem>
                    );
                  })
                ) : (
                  <DropdownMenuItem className="justify-between">{companyName} <Check className="size-4" /></DropdownMenuItem>
                )}
              </DropdownMenuContent>
            </DropdownMenu>

            <button
              onClick={() => setPaletteOpen(true)}
              className="mt-2 w-full flex items-center gap-2 rounded-lg border border-border bg-card px-3 py-2 text-sm text-muted-foreground hover:border-border focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <Search className="size-4" />
              <span className="flex-1 text-left">Cari</span>
              <kbd className="rounded border border-border bg-muted px-1.5 py-0.5 text-[10px] text-muted-foreground">⌘ K</kbd>
            </button>
          </div>

          <nav className="flex-1 overflow-y-auto px-3 pb-2" aria-label="Navigasi utama">
            {sections.map((section) => (
              <div key={section.title} className="pt-2.5">
                <p className="px-2 pb-1 text-[13px] font-semibold text-foreground">{section.title}</p>
                <div>
                  {section.items.map((item) => (
                    <SidebarItem key={item.href} item={item} active={item.href === activeHref} pendingCount={pendingCount} />
                  ))}
                </div>
              </div>
            ))}
          </nav>

          <div className="p-3 border-t border-border">
            <DropdownMenu>
              <DropdownMenuTrigger className="w-full flex items-center gap-2.5 rounded-lg px-2 py-2 text-left hover:bg-accent transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
                <Avatar className="size-8">
                  <AvatarFallback className="bg-primary text-primary-foreground font-medium text-xs">{initial}</AvatarFallback>
                </Avatar>
                <span className="min-w-0 flex-1">
                  <span className="block text-[13px] font-medium text-foreground truncate">{user.name}</span>
                  <span className="block text-xs text-muted-foreground truncate">{user.role}</span>
                </span>
              </DropdownMenuTrigger>
              <DropdownMenuContent side="top" align="start" className="w-56">
                <DropdownMenuLabel className="font-normal">
                  <span className="block text-sm font-medium">{user.name}</span>
                  <span className="block text-xs text-muted-foreground truncate">{user.email}</span>
                </DropdownMenuLabel>
                <DropdownMenuSeparator />
                <DropdownMenuItem onSelect={() => router.push("/portal/akun/password")}>
                  <KeyRound className="size-4" /> Ganti kata sandi
                </DropdownMenuItem>
                <DropdownMenuItem onSelect={handleLogout} className="text-destructive focus:text-destructive">
                  <LogOut className="size-4" /> Keluar
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        </aside>
      )}

      <div className="flex-1 min-w-0 flex flex-col">
        <header className="h-14 shrink-0 flex items-center justify-between gap-4 px-6 bg-card border-b border-border">
          <div className="flex items-center gap-3 min-w-0">
            <Button variant="ghost" size="icon" onClick={() => setSidebarOpen((o) => !o)} aria-label="Tampilkan atau sembunyikan menu" className="size-8 text-muted-foreground">
              <PanelLeft className="size-[18px]" />
            </Button>
            <Breadcrumb>
              <BreadcrumbList className="flex-nowrap text-[13px]">
                {crumbs.map((c, i) => (
                  <Fragment key={`${c.label}-${i}`}>
                    {i > 0 && <BreadcrumbSeparator />}
                    <BreadcrumbItem>
                      {i === crumbs.length - 1 ? (
                        <BreadcrumbPage className="font-medium text-foreground">{c.label}</BreadcrumbPage>
                      ) : c.href ? (
                        <BreadcrumbLink asChild><Link href={c.href}>{c.label}</Link></BreadcrumbLink>
                      ) : (
                        <span className="text-muted-foreground">{c.label}</span>
                      )}
                    </BreadcrumbItem>
                  </Fragment>
                ))}
              </BreadcrumbList>
            </Breadcrumb>
          </div>
          <div className="flex items-center gap-2">
            <Button variant="outline" size="sm" onClick={() => setPaletteOpen(true)} className="h-8 gap-1.5 text-[13px] bg-card">
              <LayoutGrid className="size-4" /> Jelajahi Menu
            </Button>
            <NotificationBell />
          </div>
        </header>
        <main className="flex-1 p-6">
          {isDeepPage && (
            <Button type="button" variant="ghost" size="sm" onClick={goBack} className="-ml-2 mb-3 h-8 gap-1.5 text-sm text-muted-foreground">
              <ArrowLeft className="size-4" /> Kembali
            </Button>
          )}
          {children}
        </main>
      </div>

      <CommandDialog open={paletteOpen} onOpenChange={setPaletteOpen}>
        <CommandInput placeholder="Cari menu..." />
        <CommandList>
          <CommandEmpty>Menu tidak ditemukan.</CommandEmpty>
          {sections.map((section) => (
            <CommandGroup key={section.title} heading={section.title}>
              {section.items.map((item) => (
                <CommandItem key={item.href} value={`${section.title} ${item.name}`} onSelect={() => go(item.href)}>
                  <item.icon className="size-4 text-muted-foreground" /> {item.name}
                </CommandItem>
              ))}
            </CommandGroup>
          ))}
        </CommandList>
      </CommandDialog>
    </div>
  );
}
