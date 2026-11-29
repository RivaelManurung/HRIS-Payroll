"use client";

import { useEffect, useState } from "react";
import { ChevronsUpDown, Search } from "lucide-react";
import { apiFetch } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";

export interface PickerOption {
  id: string;
  name: string;
  detail: string;
}

interface SearchPickerProps {
  id?: string;
  /** Builds the search URL for the typed text. */
  endpoint: (query: string) => string;
  value: PickerOption | null;
  onChange: (option: PickerOption) => void;
  placeholder?: string;
}

/** Search-as-you-type picker for people or any record: results are fetched from the server, never preloaded in bulk. */
export function SearchPicker({ id, endpoint, value, onChange, placeholder = "Cari dan pilih" }: SearchPickerProps) {
  const [open, setOpen] = useState(false);
  const [q, setQ] = useState("");
  const [results, setResults] = useState<PickerOption[]>([]);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (!open) return;
    setLoading(true);
    const t = setTimeout(() => {
      apiFetch<PickerOption[]>(endpoint(q)).then((l) => setResults(l ?? [])).catch(() => setResults([])).finally(() => setLoading(false));
    }, 250);
    return () => clearTimeout(t);
    // endpoint is rebuilt on each render; the typed text is what should retrigger the search
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [q, open]);

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button id={id} type="button" variant="outline" role="combobox" aria-expanded={open} className="w-full justify-between bg-card font-normal">
          <span className={value ? "text-foreground" : "text-muted-foreground"}>{value ? `${value.name}${value.detail ? ` · ${value.detail}` : ""}` : placeholder}</span>
          <ChevronsUpDown className="size-4 text-muted-foreground" />
        </Button>
      </PopoverTrigger>
      <PopoverContent align="start" className="w-[var(--radix-popover-trigger-width)] p-2">
        <div className="relative">
          <Search className="absolute left-2.5 top-2.5 size-4 text-muted-foreground" />
          <Input autoFocus aria-label="Cari" value={q} onChange={(e) => setQ(e.target.value)} placeholder="Ketik nama..." className="h-9 bg-card pl-8" />
        </div>
        <ul className="mt-2 max-h-64 overflow-y-auto">
          {results.map((r) => (
            <li key={r.id}>
              <button type="button" onClick={() => { onChange(r); setOpen(false); }} className="w-full rounded-md px-2 py-1.5 text-left hover:bg-muted/50 focus-visible:outline-none focus-visible:bg-muted/50">
                <span className="block text-sm text-foreground">{r.name}</span>
                {r.detail && <span className="block text-sm text-muted-foreground">{r.detail}</span>}
              </button>
            </li>
          ))}
          {!loading && results.length === 0 && <li className="px-2 py-3 text-center text-sm text-muted-foreground">Tidak ada hasil.</li>}
          {loading && <li className="px-2 py-3 text-center text-sm text-muted-foreground">Mencari...</li>}
        </ul>
      </PopoverContent>
    </Popover>
  );
}
