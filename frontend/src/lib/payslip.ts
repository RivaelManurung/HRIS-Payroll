import { apiFetch } from "@/lib/api";

export interface Payslip {
  id: string;
  period_name: string;
  year: number;
  month: number;
  net_income: number;
  gross_income: number;
  view_status: string;
  published_at: string;
}

export async function downloadPayslipPdf(payslip: Pick<Payslip, "id" | "period_name">): Promise<void> {
  const blob = await apiFetch<Blob>(`/api/portal/payslips/${payslip.id}/pdf`);
  const url = window.URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = `Slip_Gaji_${payslip.period_name.replace(/\s+/g, "_")}.pdf`;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.URL.revokeObjectURL(url);
}
