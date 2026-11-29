"use client";

import { useEffect, useState } from "react";
import { apiFetch } from "@/lib/api";
import { SimpleForm } from "@/components/app/forms/simple-form";

interface Posting { id: string; title: string; status: string }
interface Candidate { id: string; name: string; email: string }

export default function NewApplicationPage() {
  const [postings, setPostings] = useState<Posting[]>([]);
  const [candidates, setCandidates] = useState<Candidate[]>([]);
  useEffect(() => {
    apiFetch<Posting[]>("/api/admin/recruitment/postings").then((l) => setPostings((l || []).filter((p) => p.status === "open"))).catch(() => undefined);
    apiFetch<Candidate[]>("/api/admin/recruitment/candidates?q=").then((l) => setCandidates(l || [])).catch(() => undefined);
  }, []);
  return (
    <SimpleForm
      title="Tambah Lamaran"
      endpoint="/api/admin/recruitment/applications"
      backHref="/admin/recruitment/pipeline"
      submitLabel="Tambah ke Pipeline"
      fields={[
        { key: "posting_id", label: "Lowongan", kind: "select", options: postings.map((p) => ({ value: p.id, label: p.title })) },
        { key: "candidate_id", label: "Kandidat", kind: "select", options: candidates.map((c) => ({ value: c.id, label: `${c.name} (${c.email})` })) },
      ]}
    />
  );
}
