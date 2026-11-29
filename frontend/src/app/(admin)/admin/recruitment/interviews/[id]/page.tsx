"use client";

import { useParams } from "next/navigation";
import { getAuthUser } from "@/lib/api";
import { can, P } from "@/lib/roles";
import { InterviewScorecard } from "@/components/app/interview-scorecard";

export default function InterviewScorecardPage() {
  const { id } = useParams<{ id: string }>();
  return <InterviewScorecard id={id} base="/api/admin/recruitment" back="/admin/recruitment/interviews" canEdit={can(getAuthUser(), P.recruitmentManage)} />;
}
