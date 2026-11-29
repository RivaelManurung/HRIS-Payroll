import { afterEach, describe, expect, it, vi } from "vitest";

function stubBrowser(initial: Record<string, string> = {}) {
  const store = new Map<string, string>(Object.entries(initial));
  vi.stubGlobal("window", { location: { pathname: "/admin", assign: vi.fn() } });
  vi.stubGlobal("localStorage", {
    getItem: (k: string) => store.get(k) ?? null,
    setItem: (k: string, v: string) => store.set(k, v),
    removeItem: (k: string) => store.delete(k),
  });
  return store;
}

const jsonResponse = (body: unknown, status = 200) =>
  ({ ok: status < 400, status, statusText: "", headers: new Headers({ "Content-Type": "application/json" }), json: async () => body }) as unknown as Response;

afterEach(() => vi.unstubAllGlobals());

describe("logoutSession", () => {
  it("asks the server to end the session with the cookie and clears local state", async () => {
    const store = stubBrowser({ payroll_user: "{}" });
    const fetchMock = vi.fn().mockResolvedValue({ ok: true });
    vi.stubGlobal("fetch", fetchMock);
    const { logoutSession } = await import("./api");
    await logoutSession();
    const [url, init] = fetchMock.mock.calls[0];
    expect(String(url)).toMatch(/\/api\/auth\/logout$/);
    expect(init.credentials).toBe("include");
    expect(init.headers["X-Requested-With"]).toBe("XMLHttpRequest");
    expect(init.headers.Authorization).toBeUndefined();
    expect(store.has("payroll_user")).toBe(false);
  });

  it("clears local state even when the server is unreachable", async () => {
    const store = stubBrowser({ payroll_user: "{}" });
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("offline")));
    const { logoutSession } = await import("./api");
    await logoutSession();
    expect(store.has("payroll_user")).toBe(false);
  });
});

describe("apiFetch", () => {
  it("sends credentials and the CSRF header, and never an Authorization header", async () => {
    stubBrowser();
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ ok: true }));
    vi.stubGlobal("fetch", fetchMock);
    const { apiFetch } = await import("./api");
    await apiFetch("/api/x", { method: "POST", body: "{}" });
    const init = fetchMock.mock.calls[0][1];
    expect(init.credentials).toBe("include");
    expect(init.headers.get("X-Requested-With")).toBe("XMLHttpRequest");
    expect(init.headers.has("Authorization")).toBe(false);
  });

  it("never writes a token to localStorage", async () => {
    const store = stubBrowser();
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(jsonResponse({ token: "leak", ok: true })));
    const { apiFetch, setAuthSession } = await import("./api");
    await apiFetch("/api/auth/login", { method: "POST", body: "{}" });
    setAuthSession({ user_id: "1", company_id: "c", employee_external_id: "e", email: "a@b", role: "r", name: "n", permissions: [] });
    expect(Array.from(store.keys())).toEqual(["payroll_user"]);
    expect(Array.from(store.values()).join("")).not.toMatch(/token|leak/i);
  });

  it("sends the user to the password page when the server demands a change", async () => {
    stubBrowser();
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(jsonResponse({ error: "Ganti dulu", code: "PASSWORD_CHANGE_REQUIRED" }, 403)));
    const { apiFetch, PASSWORD_PAGE } = await import("./api");
    await expect(apiFetch("/api/notifications")).rejects.toMatchObject({ status: 403, code: "PASSWORD_CHANGE_REQUIRED" });
    expect((window.location.assign as ReturnType<typeof vi.fn>)).toHaveBeenCalledWith(PASSWORD_PAGE);
  });
});
