import { P } from "@/lib/roles";

export interface CustomEntity {
  key: string;
  label: string;
  /** Permission needed to edit the values on that page; mirrors the server. */
  manage: string;
  /** Page that shows one record, where the extra fields are displayed. */
  back: (id: string) => string;
}

export const CUSTOM_ENTITIES: Record<string, CustomEntity> = {
  candidate: { key: "candidate", label: "Kandidat", manage: P.recruitmentManage, back: (id) => `/admin/recruitment/candidates/${id}` },
  requisition: { key: "requisition", label: "Requisition", manage: P.recruitmentManage, back: () => "/admin/recruitment/requisitions" },
  posting: { key: "posting", label: "Lowongan", manage: P.recruitmentManage, back: () => "/admin/recruitment/postings" },
  contract: { key: "contract", label: "Kontrak", manage: P.contractsManage, back: (id) => `/admin/contracts/${id}` },
  loan: { key: "loan", label: "Pinjaman", manage: P.loansManage, back: (id) => `/admin/loans/${id}` },
  discipline: { key: "discipline", label: "Hubungan Industrial", manage: P.irManage, back: (id) => `/admin/discipline/${id}` },
  offboarding: { key: "offboarding", label: "Offboarding", manage: P.offboardingManage, back: (id) => `/admin/offboarding/${id}` },
};
