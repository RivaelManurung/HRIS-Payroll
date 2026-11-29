"use client";

import { useParams } from "next/navigation";
import { InterviewScorecard } from "@/components/app/interview-scorecard";

export default function MyInterviewScorecardPage() {
  const { id } = useParams<{ id: string }>();
  return <InterviewScorecard id={id} base="/api/portal" back="/portal/interviews" canEdit />;
}
