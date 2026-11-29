import { getAuthToken, API_BASE_URL } from "@/lib/api";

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

// The PDF route needs the bearer token, so a plain link cannot open it.
export async function downloadPayslipPdf(payslip: Pick<Payslip, "id" | "period_name">): Promise<void> {
  const res = await fetch(`${API_BASE_URL}/api/portal/payslips/${payslip.id}/pdf`, {
    headers: { Authorization: `Bearer ${getAuthToken()}` },
  });
  if (!res.ok) throw new Error("Gagal mengunduh slip gaji");
  const url = window.URL.createObjectURL(await res.blob());
  const a = document.createElement("a");
  a.href = url;
  a.download = `Slip_Gaji_${payslip.period_name.replace(/\s+/g, "_")}.pdf`;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.URL.revokeObjectURL(url);
}
