"use client";

import { useParams } from "next/navigation";
import { CandidateForm } from "@/components/app/forms/candidate-form";

export default function EditCandidatePage() {
  const { id } = useParams<{ id: string }>();
  return <CandidateForm id={id} />;
}
