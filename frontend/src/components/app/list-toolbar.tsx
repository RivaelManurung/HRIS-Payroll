"use client";

import { useEffect, useState } from "react";
import { Search, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";

interface ListToolbarProps {
  search: string;
  onSearch: (value: string) => void;
  placeholder?: string;
  /** Filters rendered next to the search box. */
  children?: React.ReactNode;
  /** True when any filter differs from its default, which shows the reset button. */
  dirty: boolean;
  onReset: () => void;
  summary?: React.ReactNode;
}

/** Search box with a short delay, a slot for filters, a reset button and a one-line summary of what is shown. */
export function ListToolbar({ search, onSearch, placeholder = "Cari nama, ID, atau keterangan", children, dirty, onReset, summary }: ListToolbarProps) {
  const [text, setText] = useState(search);
  useEffect(() => setText(search), [search]);
  useEffect(() => {
    if (text === search) return;
    const t = setTimeout(() => onSearch(text), 300);
    return () => clearTimeout(t);
  }, [text, search, onSearch]);

  return (
    <div className="space-y-2 border-b border-border px-4 py-3">
      <div className="flex flex-wrap items-center gap-2">
        <div className="relative">
          <Search className="absolute left-2.5 top-2.5 size-4 text-muted-foreground" />
          <Input aria-label="Cari" value={text} onChange={(e) => setText(e.target.value)} placeholder={placeholder} className="h-9 w-72 bg-card pl-8" />
        </div>
        {children}
        {dirty && <Button variant="ghost" size="sm" onClick={() => { setText(""); onReset(); }} className="h-9 gap-1.5 text-muted-foreground"><X className="size-4" /> Reset filter</Button>}
      </div>
      {summary && <p className="text-sm text-muted-foreground">{summary}</p>}
    </div>
  );
}
