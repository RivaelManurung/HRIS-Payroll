import { afterEach, describe, expect, it, vi } from "vitest";

function stubBrowser(token: string | null) {
  const store = new Map<string, string>();
  if (token) store.set("payroll_token", token);
  vi.stubGlobal("window", {});
  vi.stubGlobal("localStorage", {
    getItem: (k: string) => store.get(k) ?? null,
    setItem: (k: string, v: string) => store.set(k, v),
    removeItem: (k: string) => store.delete(k),
  });
  return store;
}

afterEach(() => vi.unstubAllGlobals());

describe("logoutSession", () => {
  it("calls the server with the bearer token and clears local state", async () => {
    const store = stubBrowser("tok");
    const fetchMock = vi.fn().mockResolvedValue({ ok: true });
    vi.stubGlobal("fetch", fetchMock);
    const { logoutSession } = await import("./api");
    await logoutSession();
    const [url, init] = fetchMock.mock.calls[0];
    expect(String(url)).toMatch(/\/api\/auth\/logout$/);
    expect(init.headers.Authorization).toBe("Bearer tok");
    expect(store.has("payroll_token")).toBe(false);
  });

  it("clears local state even when the server is unreachable", async () => {
    const store = stubBrowser("tok");
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("offline")));
    const { logoutSession } = await import("./api");
    await logoutSession();
    expect(store.has("payroll_token")).toBe(false);
  });
});
