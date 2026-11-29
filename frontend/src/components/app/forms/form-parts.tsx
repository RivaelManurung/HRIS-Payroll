"use client";

import { useEffect, useState } from "react";
import { Check, ChevronsUpDown } from "lucide-react";
import { apiFetch } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from "@/components/ui/command";
import { Label } from "@/components/ui/label";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";

export const NONE = "none";

export function Field({ id, label, children, hint }: { id: string; label: string; children: React.ReactNode; hint?: string }) {
  return (
    <div className="space-y-2">
      <Label htmlFor={id}>{label}</Label>
      {children}
      {hint && <p className="text-sm text-muted-foreground">{hint}</p>}
    </div>
  );
}

export function FormError({ message }: { message: string | null }) {
  if (!message) return null;
  return <p role="alert" className="whitespace-pre-line rounded-lg border border-destructive/30 bg-destructive/10 px-3.5 py-3 text-sm text-destructive">{message}</p>;
}

interface PersonOption {
  employee_external_id: string;
  name: string;
}

interface PersonPickerProps {
  id: string;
  value: string;
  onChange: (externalId: string) => void;
  excludeId?: string;
  placeholder?: string;
}

// Search-as-you-type so the dropdown never loads every employee.
export function PersonPicker({ id, value, onChange, excludeId, placeholder = "Pilih karyawan" }: PersonPickerProps) {
  const [open, setOpen] = useState(false);
  const [term, setTerm] = useState("");
  const [options, setOptions] = useState<PersonOption[]>([]);
  const [label, setLabel] = useState("");

  useEffect(() => {
    if (!open) return;
    const t = setTimeout(() => {
      const qs = new URLSearchParams({ active: "true" });
      if (term) qs.set("q", term);
      apiFetch<{ items: PersonOption[] }>(`/api/admin/people?${qs}`)
        .then((res) => setOptions((res.items || []).filter((p) => p.employee_external_id !== excludeId)))
        .catch(() => setOptions([]));
    }, 250);
    return () => clearTimeout(t);
  }, [open, term, excludeId]);

  useEffect(() => {
    if (!value) {
      setLabel("");
      return;
    }
    apiFetch<PersonOption>(`/api/admin/people/${encodeURIComponent(value)}`)
      .then((p) => setLabel(`${p.name} (${value})`))
      .catch(() => setLabel(value));
  }, [value]);

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button id={id} type="button" variant="outline" role="combobox" aria-expanded={open} className="w-full justify-between bg-card font-normal">
          <span className={value ? "" : "text-muted-foreground"}>{value ? label : placeholder}</span>
          <ChevronsUpDown className="size-4 opacity-50" />
        </Button>
      </PopoverTrigger>
      <PopoverContent className="w-80 p-0" align="start">
        <Command shouldFilter={false}>
          <CommandInput placeholder="Cari nama atau ID" value={term} onValueChange={setTerm} />
          <CommandList>
            <CommandEmpty>Tidak ditemukan.</CommandEmpty>
            <CommandGroup>
              {value && (
                <CommandItem value="__clear" onSelect={() => { onChange(""); setOpen(false); }}>Kosongkan pilihan</CommandItem>
              )}
              {options.map((p) => (
                <CommandItem key={p.employee_external_id} value={p.employee_external_id} onSelect={() => { onChange(p.employee_external_id); setOpen(false); }}>
                  <Check className={`size-4 ${p.employee_external_id === value ? "opacity-100" : "opacity-0"}`} />
                  {p.name} <span className="ml-2 text-sm text-muted-foreground">{p.employee_external_id}</span>
                </CommandItem>
              ))}
            </CommandGroup>
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  );
}
