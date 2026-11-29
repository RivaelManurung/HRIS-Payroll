export const CYCLE_STATUS: Record<string, string> = {
  setup: "Disiapkan",
  self_assessment: "Penilaian diri",
  supervisor_review: "Penilaian atasan",
  calibration: "Kalibrasi",
  finalized: "Final",
};

export const CYCLE_ORDER = ["setup", "self_assessment", "supervisor_review", "calibration", "finalized"];

export const ASSIGNMENT_STATUS: Record<string, string> = {
  assigned: "Belum diisi",
  self_done: "Penilaian diri selesai",
  reviewed: "Dinilai atasan",
  finalized: "Final",
};

export const PERIOD_TYPE: Record<string, string> = { quarterly: "Kuartalan", semester: "Semester", annual: "Tahunan" };

export const NEXT_ACTION: Record<string, { label: string; consequence: string }> = {
  setup: { label: "Mulai penilaian diri", consequence: "Penugasan dikunci. Karyawan mulai mengisi penilaian dirinya." },
  self_assessment: { label: "Mulai penilaian atasan", consequence: "Penilaian diri ditutup dan tidak dapat diubah. Atasan mulai menilai." },
  supervisor_review: { label: "Mulai kalibrasi", consequence: "Penilaian atasan ditutup. Semua penugasan harus sudah dinilai." },
};

export const DISCIPLINE_PENALTY_LABEL: Record<string, string> = { verbal: "Teguran lisan", sp1: "Surat Peringatan 1", sp2: "Surat Peringatan 2", sp3: "Surat Peringatan 3" };
