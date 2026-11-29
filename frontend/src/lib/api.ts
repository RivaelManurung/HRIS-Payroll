export const API_BASE_URL = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8088";

export interface UserSession {
  user_id: string;
  company_id: string;
  employee_external_id: string;
  email: string;
  role: string;
  name: string;
  permissions: string[];
}

export function getAuthToken(): string | null {
  if (typeof window === "undefined") return null;
  return localStorage.getItem("payroll_token");
}

export function setAuthSession(token: string, user: UserSession) {
  if (typeof window === "undefined") return;
  localStorage.setItem("payroll_token", token);
  localStorage.setItem("payroll_user", JSON.stringify(user));
}

export function getAuthUser(): UserSession | null {
  if (typeof window === "undefined") return null;
  const userStr = localStorage.getItem("payroll_user");
  if (!userStr) return null;
  try {
    return JSON.parse(userStr);
  } catch {
    return null;
  }
}

export function clearAuthSession() {
  if (typeof window === "undefined") return;
  localStorage.removeItem("payroll_token");
  localStorage.removeItem("payroll_user");
}

/** Revokes the token on the server, then clears local state; local state is cleared even if the call fails. */
export async function logoutSession(): Promise<void> {
  const token = getAuthToken();
  try {
    if (token) {
      await fetch(`${API_BASE_URL}/api/auth/logout`, {
        method: "POST",
        headers: { Authorization: `Bearer ${token}` },
        keepalive: true,
      });
    }
  } catch {
    // the token still expires on its own
  } finally {
    clearAuthSession();
  }
}

export async function apiFetch<T>(endpoint: string, options: RequestInit = {}): Promise<T> {
  const token = getAuthToken();
  const headers = new Headers(options.headers || {});
  
  if (token && !headers.has("Authorization")) {
    headers.set("Authorization", `Bearer ${token}`);
  }

  if (!(options.body instanceof FormData) && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }

  const res = await fetch(`${API_BASE_URL}${endpoint}`, {
    ...options,
    headers,
  });

  if (!res.ok) {
    let errorMsg = `HTTP ${res.status}: ${res.statusText}`;
    try {
      const errJson = await res.json();
      if (errJson.error) errorMsg = errJson.error;
    } catch {
      // ignore
    }
    throw new Error(errorMsg);
  }

  // Handle blob or json
  const contentType = res.headers.get("Content-Type");
  if (
    contentType &&
    (contentType.includes("application/pdf") ||
      contentType.includes("text/csv") ||
      contentType.includes("spreadsheetml") ||
      contentType.includes("wordprocessingml") ||
      contentType.includes("application/octet-stream") ||
      contentType.includes("application/zip") ||
      contentType.startsWith("image/"))
  ) {
    return (await res.blob()) as unknown as T;
  }

  return res.json();
}
