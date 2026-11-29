// Turns whatever an error carries into text a user can act on. Raw technical text (database messages, HTTP
// status lines, JS errors) must never reach the screen; the server's own curated Indonesian messages may.

const TECHNICAL = /pq:|sqlstate|\bsql\b|violates|constraint|duplicate key|null value|relation "|syntax error|invalid input syntax|panic|goroutine|stack trace|\bHTTP\s*\d{3}\b|Not Found|Internal Server|Bad Gateway|Service Unavailable|Gateway Time|Unexpected token|is not valid JSON|Failed to fetch|NetworkError|Load failed|TypeError|ReferenceError|SyntaxError|is not a function|is not defined|is not iterable|Cannot read propert|Cannot access|reading '|undefined|\bnull\b|\bnil\b|ECONN|ETIMEDOUT|context deadline|deadline exceeded|\berror:/i;

const BY_STATUS: Record<number, string> = {
  400: "Data yang Anda kirim belum benar. Periksa isian lalu coba lagi.",
  401: "Sesi Anda sudah berakhir. Silakan masuk lagi.",
  403: "Anda tidak memiliki akses untuk melakukan ini.",
  404: "Data yang dicari tidak ditemukan. Mungkin sudah dihapus atau dipindahkan.",
  405: "Tindakan ini tidak tersedia.",
  409: "Data sudah berubah atau bentrok dengan data lain. Muat ulang halaman lalu coba lagi.",
  413: "Ukuran data atau berkas terlalu besar.",
  422: "Data belum bisa diproses. Periksa isian lalu coba lagi.",
  429: "Terlalu banyak percobaan. Tunggu sebentar lalu coba lagi.",
  501: "Fitur ini belum tersedia.",
  502: "Server sedang tidak dapat dihubungi. Coba lagi sebentar lagi.",
  503: "Layanan sedang sibuk atau dalam pemeliharaan. Coba lagi sebentar lagi.",
  504: "Server terlalu lama merespons. Coba lagi sebentar lagi.",
};

export const NETWORK_MESSAGE = "Tidak dapat terhubung ke server. Periksa koneksi internet Anda lalu coba lagi.";
export const GENERIC_MESSAGE = "Terjadi kendala. Coba lagi, dan hubungi admin bila masalah berlanjut.";
const SERVER_MESSAGE = "Terjadi gangguan di server kami. Coba lagi sebentar lagi, dan hubungi admin bila masalah berlanjut.";

/** True when the text looks like something a person wrote for users rather than a machine message. */
export function isUserFacing(text: string | undefined | null): text is string {
  if (!text) return false;
  const t = text.trim();
  return t.length > 0 && t.length <= 300 && !TECHNICAL.test(t);
}

export function friendlyApiMessage(status: number, serverMessage?: string | null): string {
  if (isUserFacing(serverMessage)) return serverMessage.trim();
  if (BY_STATUS[status]) return BY_STATUS[status];
  if (status >= 500) return SERVER_MESSAGE;
  if (status >= 400) return GENERIC_MESSAGE;
  return GENERIC_MESSAGE;
}

/** For messages that did not come from apiFetch, such as a thrown JS error shown in a toast. */
export function friendlyMessage(value: unknown, fallback: string = GENERIC_MESSAGE): string {
  const text = value instanceof Error ? value.message : typeof value === "string" ? value : "";
  if (/Failed to fetch|NetworkError|Load failed/i.test(text)) return NETWORK_MESSAGE;
  return isUserFacing(text) ? text.trim() : fallback;
}
