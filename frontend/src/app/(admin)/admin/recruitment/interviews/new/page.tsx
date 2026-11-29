"use client";

import { useEffect, useState } from "react";
import { format } from "date-fns";
import { apiFetch } from "@/lib/api";
import { SimpleForm } from "@/components/app/forms/simple-form";

interface App { id: string; candidate: string; posting: string; stage: string; stage_kind: string; department: string }
interface Interviewer { id: string; name: string; role: string; department: string }

export default function NewInterviewPage() {
  const [apps, setApps] = useState<App[]>([]);
  const [people, setPeople] = useState<Interviewer[]>([]);
  useEffect(() => {
    apiFetch<App[]>("/api/admin/recruitment/applications").then((l) => setApps((l || []).filter((a) => a.stage_kind === "normal" || a.stage_kind === "interview"))).catch(() => undefined);
    apiFetch<Interviewer[]>("/api/admin/recruitment/interviewers").then((l) => setPeople(l || [])).catch(() => undefined);
  }, []);
  return (
    <SimpleForm
      title="Jadwalkan Interview"
      endpoint="/api/admin/recruitment/interviews"
      backHref="/admin/recruitment/interviews"
      submitLabel="Jadwalkan"
      initial={{ scheduled_at: `${format(new Date(), "yyyy-MM-dd")} 09:00` }}
      fields={[
        { key: "application_id", label: "Kandidat", kind: "select", options: apps.map((a) => ({ value: a.id, label: `${a.candidate} - ${a.posting.replace(/^Lowongan /, "")}${a.department ? ` (${a.department})` : ""}` })), hint: "Hanya kandidat yang sedang berada di tahap seleksi." },
        { key: "scheduled_at", label: "Jadwal", kind: "datetime" },
        { key: "interviewer_user_id", label: "Pewawancara", kind: "select", options: people.map((p) => ({ value: p.id, label: `${p.name} (${p.role}${p.department ? `, ${p.department}` : ""})` })), hint: "Pewawancara melihat dan menilai interview ini dari menu Interview Saya." },
      ]}
    />
  );
}
