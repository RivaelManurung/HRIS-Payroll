"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { apiFetch, getAuthUser } from "@/lib/api";
import { CUSTOM_ENTITIES } from "@/lib/custom-entities";
import type { FieldDef } from "@/lib/profile-fields";
import { can } from "@/lib/roles";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { ProfileFormSections, hasCustomFields, type ProfileState } from "./profile-fields";

export interface EntityFields extends ProfileState {
  /** Label of the first required field left empty, if any. */
  missingRequired: () => string | null;
  save: (recordId: string) => Promise<void>;
}

/** Loads the tenant's extra fields for one page (and the saved values of one record) so any form can render and save them. */
export function useEntityFields(entity: string, recordId?: string): EntityFields {
  const [defs, setDefs] = useState<FieldDef[]>([]);
  const [custom, setCustomState] = useState<Record<string, unknown>>({});

  useEffect(() => {
    apiFetch<FieldDef[]>(`/api/admin/custom-fields?entity=${entity}`).then((d) => setDefs(d ?? [])).catch(() => undefined);
    if (recordId) {
      apiFetch<{ values: Record<string, unknown> }>(`/api/admin/custom-values/${entity}/${recordId}`).then((r) => setCustomState(r.values ?? {})).catch(() => undefined);
    }
  }, [entity, recordId]);

  const empty = (v: unknown) => v === undefined || v === null || v === "";
  return {
    profile: {},
    custom,
    defs,
    sensitive: true,
    setProfile: () => undefined,
    setCustom: (key, value) => setCustomState((cur) => ({ ...cur, [key]: value })),
    payload: () => ({ profile: {}, custom }),
    missingRequired: () => defs.find((d) => d.is_required && d.field_type !== "boolean" && empty(custom[d.key]))?.label ?? null,
    save: async (id) => {
      if (defs.length === 0) return;
      await apiFetch(`/api/admin/custom-values/${entity}/${id}`, { method: "PUT", body: JSON.stringify({ values: custom }) });
    },
  };
}

export function EntityFieldSections({ state }: { state: EntityFields }) {
  if (!hasCustomFields(state)) return null;
  return <ProfileFormSections state={state} group="custom" />;
}

function display(def: FieldDef, value: unknown): string {
  if (value === undefined || value === null || value === "") return "-";
  if (def.field_type === "boolean") return value === true ? "Ya" : "Tidak";
  if (def.field_type === "date" && typeof value === "string") {
    const d = new Date(value);
    return isNaN(d.getTime()) ? "-" : d.toLocaleDateString("id-ID", { day: "numeric", month: "long", year: "numeric" });
  }
  return String(value);
}

/** Read-only card on a detail page. Renders nothing when the tenant defined no fields for the page. */
export function CustomValuesCard({ entity, recordId }: { entity: string; recordId: string }) {
  const [defs, setDefs] = useState<FieldDef[]>([]);
  const [values, setValues] = useState<Record<string, unknown>>({});
  useEffect(() => {
    apiFetch<FieldDef[]>(`/api/admin/custom-fields?entity=${entity}`).then((d) => setDefs(d ?? [])).catch(() => undefined);
    apiFetch<{ values: Record<string, unknown> }>(`/api/admin/custom-values/${entity}/${recordId}`).then((r) => setValues(r.values ?? {})).catch(() => undefined);
  }, [entity, recordId]);

  const meta = CUSTOM_ENTITIES[entity];
  if (defs.length === 0 || !meta) return null;
  const canEdit = can(getAuthUser(), meta.manage);
  return (
    <Card>
      <CardHeader className="flex-row items-center justify-between space-y-0">
        <CardTitle>Informasi tambahan</CardTitle>
        {canEdit && <Button asChild variant="outline" size="sm" className="bg-card"><Link href={`/admin/fields/${entity}/${recordId}`}>Ubah</Link></Button>}
      </CardHeader>
      <CardContent>
        <dl className="grid grid-cols-1 sm:grid-cols-3 gap-x-8 gap-y-4">
          {defs.map((d) => (
            <div key={d.key}><dt className="text-sm text-muted-foreground">{d.label}</dt><dd className="mt-0.5 text-sm text-foreground">{display(d, values[d.key])}</dd></div>
          ))}
        </dl>
      </CardContent>
    </Card>
  );
}
