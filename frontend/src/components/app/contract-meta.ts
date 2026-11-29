export const CONTRACT_TYPE: Record<string, string> = {
  pkwt: "PKWT (kontrak)",
  pkwtt: "PKWTT (tetap)",
  probation: "Masa percobaan",
  intern: "Magang",
};

export const CONTRACT_STATE: Record<string, { label: string; className: string }> = {
  active: { label: "Berjalan", className: "bg-success/10 text-success border-success/30" },
  upcoming: { label: "Akan datang", className: "bg-sky-50 text-sky-700 border-sky-200" },
  ended: { label: "Berakhir", className: "bg-muted/50 text-muted-foreground border-border" },
};

export const MOVEMENT_KIND: Record<string, string> = { promotion: "Promosi", transfer: "Transfer", demotion: "Demosi", change: "Perubahan data" };

export const CHANGE_LABEL: Record<string, string> = { job_title: "Jabatan", department: "Departemen", office: "Kantor", manager: "Atasan" };
