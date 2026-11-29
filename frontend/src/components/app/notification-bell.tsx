"use client";

import { useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { Bell } from "lucide-react";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";

interface Notification {
  id: string;
  title: string;
  message: string;
  is_read: boolean;
  link: string;
  created_at: string;
}

const POLL_MS = 60_000;

function formatWaktu(iso: string): string {
  const d = new Date(iso);
  if (isNaN(d.getTime())) return "-";
  return d.toLocaleString("id-ID", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
}

export function NotificationBell() {
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const [items, setItems] = useState<Notification[]>([]);
  const [failed, setFailed] = useState(false);
  const unread = items.filter((n) => !n.is_read).length;

  const load = useCallback(async () => {
    try {
      setItems((await apiFetch<Notification[]>("/api/notifications")) || []);
      setFailed(false);
    } catch {
      setFailed(true);
    }
  }, []);

  useEffect(() => {
    load();
    const timer = setInterval(load, POLL_MS);
    return () => clearInterval(timer);
  }, [load]);

  const markAllRead = async () => {
    try {
      await apiFetch("/api/notifications/read-all", { method: "POST" });
      setItems((list) => list.map((n) => ({ ...n, is_read: true })));
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Gagal memperbarui notifikasi");
    }
  };

  const openItem = async (n: Notification) => {
    if (!n.is_read) {
      setItems((list) => list.map((x) => (x.id === n.id ? { ...x, is_read: true } : x)));
      apiFetch(`/api/notifications/${n.id}/read`, { method: "POST" }).catch(() => load());
    }
    if (n.link) {
      setOpen(false);
      router.push(n.link);
    }
  };

  return (
    <Popover open={open} onOpenChange={(v) => { setOpen(v); if (v) load(); }}>
      <PopoverTrigger asChild>
        <Button variant="ghost" size="icon" aria-label={unread > 0 ? `Notifikasi, ${unread} belum dibaca` : "Notifikasi"} className="relative size-9 text-foreground">
          <Bell className="size-[18px]" />
          {unread > 0 && (
            <span className="absolute -right-0.5 -top-0.5 min-w-4 h-4 px-1 rounded-full bg-warning text-white text-[10px] font-medium flex items-center justify-center">
              {unread > 9 ? "9+" : unread}
            </span>
          )}
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-96 p-0">
        <div className="flex items-center justify-between px-4 py-3 border-b border-border">
          <p className="text-sm font-medium text-foreground">Notifikasi</p>
          {unread > 0 && <button onClick={markAllRead} className="text-sm text-warning hover:underline">Tandai semua dibaca</button>}
        </div>
        <ul className="max-h-96 overflow-y-auto divide-y divide-border">
          {items.map((n) => (
            <li key={n.id}>
              <button type="button" onClick={() => openItem(n)} className={`w-full text-left px-4 py-3 hover:bg-muted/50 focus-visible:outline-none focus-visible:bg-muted/50 ${n.is_read ? "" : "bg-warning/10/50"}`}>
                <div className="flex items-start gap-2">
                  {!n.is_read && <span className="mt-1.5 size-2 shrink-0 rounded-full bg-warning" aria-hidden="true" />}
                  <div className="min-w-0">
                    <p className="text-sm text-foreground">{n.title}</p>
                    {n.message && <p className="text-sm text-muted-foreground mt-0.5 break-words">{n.message}</p>}
                    <p className="text-xs text-muted-foreground mt-1">{formatWaktu(n.created_at)}</p>
                  </div>
                </div>
              </button>
            </li>
          ))}
          {items.length === 0 && (
            <li className="px-4 py-8 text-center text-sm text-muted-foreground">{failed ? "Notifikasi gagal dimuat." : "Belum ada notifikasi."}</li>
          )}
        </ul>
      </PopoverContent>
    </Popover>
  );
}
