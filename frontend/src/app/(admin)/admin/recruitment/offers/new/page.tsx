"use client";

import { useEffect, useState } from "react";
import { apiFetch } from "@/lib/api";
import { SimpleForm } from "@/components/app/forms/simple-form";

interface App { id: string; candidate: string; posting: string; stage: string; stage_kind: string }

export default function NewOfferPage() {
  const [apps, setApps] = useState<App[]>([]);
  useEffect(() => {
    apiFetch<App[]>("/api/admin/recruitment/applications").then((l) => setApps((l || []).filter((a) => a.stage_kind === "offer"))).catch(() => undefined);
  }, []);
  return (
    <SimpleForm
      title="Penawaran Baru"
      endpoint="/api/admin/recruitment/offers"
      backHref="/admin/recruitment/offers"
      submitLabel="Buat Penawaran"
      fields={[
        { key: "application_id", label: "Kandidat", kind: "select", options: apps.map((a) => ({ value: a.id, label: `${a.candidate} - ${a.posting}` })), hint: "Hanya kandidat pada tahap offering." },
        { key: "monthly_salary", label: "Gaji pokok per bulan (Rp)", kind: "money" },
        { key: "start_date", label: "Tanggal mulai bekerja", kind: "date" },
      ]}
    />
  );
}
