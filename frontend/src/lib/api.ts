import { friendlyApiMessage, NETWORK_MESSAGE } from "@/lib/error-message";

export const API_BASE_URL = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8088";

export interface UserSession {
  user_id: string;
  company_id: string;
  employee_external_id: string;
  email: string;
  role: string;
  name: string;
  permissions: string[];
  /** Set after login with a temporary password; the server blocks everything else until it is changed. */
  must_change_password?: boolean;
}

export const PASSWORD_PAGE = "/portal/akun/password";

// The JWT lives in an httpOnly cookie the server sets; only the non-secret profile used to render the UI is stored here.
export function setAuthSession(user: UserSession) {
  if (typeof window === "undefined") return;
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
  localStorage.removeItem("payroll_user");
}

/** Revokes the session on the server (which also clears the cookie), then clears local state even if the call fails. */
export async function logoutSession(): Promise<void> {
  try {
    await fetch(`${API_BASE_URL}/api/auth/logout`, {
      method: "POST",
      credentials: "include",
      headers: { "X-Requested-With": "XMLHttpRequest" },
      keepalive: true,
    });
  } catch {
    // the session still expires on its own
  } finally {
    clearAuthSession();
  }
}

export class ApiError extends Error {
  constructor(message: string, readonly status: number, readonly code?: string) {
    super(message);
  }
}

export async function apiFetch<T>(endpoint: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers || {});
  headers.set("X-Requested-With", "XMLHttpRequest");

  if (!(options.body instanceof FormData) && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }

  let res: Response;
  try {
    res = await fetch(`${API_BASE_URL}${endpoint}`, {
      ...options,
      credentials: "include",
      headers,
    });
  } catch (cause) {
    if (cause instanceof DOMException && cause.name === "AbortError") throw cause;
    throw new ApiError(NETWORK_MESSAGE, 0, "NETWORK");
  }

  if (!res.ok) {
    let serverMessage: string | undefined;
    let code: string | undefined;
    try {
      const errJson = await res.json();
      serverMessage = typeof errJson.error === "string" ? errJson.error : undefined;
      code = errJson.code;
    } catch {
      // the body is not JSON; the status alone decides the message
    }
    const errorMsg = friendlyApiMessage(res.status, serverMessage);
    if (code === "PASSWORD_CHANGE_REQUIRED" && typeof window !== "undefined" && window.location.pathname !== PASSWORD_PAGE) {
      window.location.assign(PASSWORD_PAGE);
    }
    throw new ApiError(errorMsg, res.status, code);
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
