export const GENDER_LABEL: Record<string, string> = { all: "Semua", male: "Laki-laki", female: "Perempuan" };
export const YES_NO = [{ value: "true", label: "Ya" }, { value: "false", label: "Tidak" }];
export const GENDER_OPTIONS = Object.entries(GENDER_LABEL).map(([value, label]) => ({ value, label }));

export const BALANCE_MODE_LABEL: Record<string, string> = {
  accrual: "Akrual (saldo bertambah lewat akrual)",
  annual_grant: "Jatah tahunan (saldo diisi awal tahun)",
  unlimited: "Tanpa batas (tidak memakai saldo, mis. cuti sakit)",
};
export const BALANCE_MODE_OPTIONS = Object.entries(BALANCE_MODE_LABEL).map(([value, label]) => ({ value, label }));
export const BALANCE_MODE_HINT = "Tanpa batas: pengajuan tidak memeriksa saldo dan tidak mencatat pemakaian di buku saldo. Cocok untuk cuti sakit dengan surat dokter.";
export const ALLOW_NEGATIVE_HINT = "Bila Ya, saldo boleh kurang dari nol sampai batas di bawah. Bila Tidak, pengajuan melebihi saldo ditolak. Tidak berlaku untuk mode tanpa batas.";
export const MAX_NEGATIVE_HINT = "Hari terbanyak saldo boleh minus. Isi 0 bila saldo negatif tidak diizinkan.";

/** Negative balance only makes sense for a tracked type; anything else is sent as "not allowed, 0 days". */
export const toLeaveBody = (v: Record<string, string | number | null>): Record<string, unknown> => {
  const mode = String(v.balance_mode || "accrual");
  const allowNegative = v.allow_negative === "true" && mode !== "unlimited";
  return {
    ...leaveBodyBase(v),
    balance_mode: mode,
    allow_negative: allowNegative,
    max_negative: allowNegative ? Number(v.max_negative) || 0 : 0,
  };
};

const leaveBodyBase = (v: Record<string, string | number | null>): Record<string, unknown> => ({
  code: v.code,
  name: v.name,
  max_consecutive_days: Number(v.max_consecutive_days) || 0,
  gender: v.gender,
  is_paid: v.is_paid === "true",
  requires_attachment: v.requires_attachment === "true",
  half_day_allowed: v.half_day_allowed === "true",
  is_active: v.is_active !== "false",
});
