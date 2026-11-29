import { apiFetch } from "@/lib/api";

// Downloads go through apiFetch so the session cookie and CSRF header travel with them and errors surface as toasts.
export async function downloadFile(path: string, filename: string): Promise<void> {
  const blob = await apiFetch<Blob>(path);
  const url = window.URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.URL.revokeObjectURL(url);
}

export const downloadCsv = downloadFile;

export async function downloadPost(path: string, body: unknown, filename: string): Promise<void> {
  const blob = await apiFetch<Blob>(path, { method: "POST", body: JSON.stringify(body) });
  const url = window.URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.URL.revokeObjectURL(url);
}
