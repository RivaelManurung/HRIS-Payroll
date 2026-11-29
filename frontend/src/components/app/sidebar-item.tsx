"use client";

import { Suspense, useEffect, useState } from "react";
import Link from "next/link";
import { usePathname, useSearchParams } from "next/navigation";
import { ChevronDown } from "lucide-react";
import { activeChild, type NavItem } from "@/lib/roles";

interface SidebarItemProps {
  item: NavItem;
  active: boolean;
  pendingCount: number;
}

function Children({ item }: { item: NavItem }) {
  const pathname = usePathname();
  const search = useSearchParams();
  const current = activeChild(item, pathname, search);
  return (
    <ul className="mt-0.5 mb-1 ml-[19px] space-y-0.5 border-l border-border pl-2">
      {item.children?.map((c) => (
        <li key={c.href}>
          <Link
            href={c.href}
            aria-current={c.href === current ? "page" : undefined}
            className={`block rounded-md px-2.5 py-1 text-sm leading-5 transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring ${
              c.href === current ? "bg-accent font-medium text-accent-foreground" : "text-muted-foreground hover:bg-accent hover:text-foreground"
            }`}
          >
            {c.name}
          </Link>
        </li>
      ))}
    </ul>
  );
}

export function SidebarItem({ item, active, pendingCount }: SidebarItemProps) {
  const Icon = item.icon;
  const hasChildren = Boolean(item.children?.length);
  const [open, setOpen] = useState(active);

  useEffect(() => {
    if (active) setOpen(true);
  }, [active]);

  return (
    <div>
      <div className="relative">
        <Link
          href={item.href}
          aria-current={active ? "page" : undefined}
          className={`flex items-center gap-2.5 rounded-lg px-2.5 py-1.5 text-sm leading-5 transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring ${hasChildren ? "pr-9" : ""} ${
            active ? "bg-primary text-primary-foreground font-medium" : "text-muted-foreground hover:bg-accent hover:text-foreground"
          }`}
        >
          <Icon className={`size-[18px] shrink-0 ${active ? "text-primary-foreground" : "text-muted-foreground"}`} strokeWidth={1.6} />
          <span className="truncate">{item.name}</span>
          {item.badge === "approvals" && pendingCount > 0 && (
            <span className={`ml-auto min-w-5 h-5 px-1.5 rounded-md border text-sm flex items-center justify-center ${active ? "border-primary-foreground/40 text-primary-foreground" : "border-border bg-card text-muted-foreground"}`}>
              {pendingCount}
            </span>
          )}
        </Link>
        {hasChildren && (
          <button
            type="button"
            aria-label={`${open ? "Tutup" : "Buka"} submenu ${item.name}`}
            aria-expanded={open}
            onClick={() => setOpen((v) => !v)}
            className={`absolute right-1.5 top-1/2 -translate-y-1/2 rounded-md p-1 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring ${active ? "text-primary-foreground/80 hover:text-primary-foreground" : "text-muted-foreground hover:text-foreground"}`}
          >
            <ChevronDown className={`size-4 transition-transform ${open ? "" : "-rotate-90"}`} />
          </button>
        )}
      </div>
      {hasChildren && open && (
        <Suspense fallback={null}>
          <Children item={item} />
        </Suspense>
      )}
    </div>
  );
}
