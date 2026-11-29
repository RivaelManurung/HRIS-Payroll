export function formatRupiah(amount: number | bigint | undefined | null): string {
  if (amount === undefined || amount === null) return "Rp 0";
  const num = typeof amount === "bigint" ? Number(amount) : amount;
  if (num < 0) {
    return `-Rp ${Math.abs(num).toLocaleString("id-ID")}`;
  }
  return `Rp ${num.toLocaleString("id-ID")}`;
}

export function formatDateIndo(dateStr: string | Date | undefined | null): string {
  if (!dateStr) return "-";
  const d = new Date(dateStr);
  if (isNaN(d.getTime())) return "-";
  
  const day = String(d.getDate()).padStart(2, "0");
  const month = String(d.getMonth() + 1).padStart(2, "0");
  const year = d.getFullYear();
  return `${day}/${month}/${year}`;
}

export function formatMonthName(monthNumber: number): string {
  const months = [
    "Januari", "Februari", "Maret", "April", "Mei", "Juni",
    "Juli", "Agustus", "September", "Oktober", "November", "Desember"
  ];
  return months[monthNumber - 1] || "";
}

export function formatTanggal(dateStr: string | Date | undefined | null): string {
  if (!dateStr) return "-";
  const d = new Date(dateStr);
  if (isNaN(d.getTime())) return "-";
  return d.toLocaleDateString("id-ID", { day: "numeric", month: "short", year: "numeric" });
}

export function formatRupiahCompact(amount: number | undefined | null): string {
  const n = Number(amount) || 0;
  const fmt = (v: number) => v.toLocaleString("id-ID", { maximumFractionDigits: 1 });
  if (Math.abs(n) >= 1_000_000_000) return `Rp ${fmt(n / 1_000_000_000)} M`;
  if (Math.abs(n) >= 1_000_000) return `Rp ${fmt(n / 1_000_000)} jt`;
  return `Rp ${n.toLocaleString("id-ID")}`;
}
