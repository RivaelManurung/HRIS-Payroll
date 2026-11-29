"use client";

import { useEffect, useState } from "react";
import { apiFetch } from "@/lib/api";
import { SimpleForm } from "@/components/app/forms/simple-form";

interface Req {
  id: string;
  title: string;
  status: string;
}

export default function NewPostingPage() {
  const [reqs, setReqs] = useState<Req[]>([]);
  useEffect(() => {
    apiFetch<Req[]>("/api/admin/recruitment/requisitions").then((l) => setReqs((l || []).filter((r) => r.status === "approved"))).catch(() => undefined);
  }, []);
  return (
    <SimpleForm
      entity="posting"
      title="Lowongan Baru"
      endpoint="/api/admin/recruitment/postings"
      backHref="/admin/recruitment/postings"
      submitLabel="Publikasikan"
      fields={[
        { key: "requisition_id", label: "Requisition (yang sudah disetujui)", kind: "select", options: reqs.map((r) => ({ value: r.id, label: r.title })) },
        { key: "title", label: "Judul lowongan", kind: "text" },
        { key: "channel", label: "Kanal publikasi", kind: "text", required: false },
        { key: "description", label: "Deskripsi dan kualifikasi", kind: "textarea" },
      ]}
    />
  );
}
