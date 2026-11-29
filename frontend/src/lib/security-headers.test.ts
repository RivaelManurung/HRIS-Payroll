import { describe, expect, it } from "vitest";
import { buildSecurityHeaders } from "../../security-headers.mjs";

type Header = { key: string; value: string };
const get = (hs: Header[], key: string) => hs.find((h) => h.key === key)?.value;

describe("buildSecurityHeaders", () => {
  const prod: Header[] = buildSecurityHeaders({ production: true, apiUrl: "https://api.example.com/v1" });
  const dev: Header[] = buildSecurityHeaders({ production: false, apiUrl: "http://localhost:8088" });

  it("forbids framing and sniffing", () => {
    expect(get(prod, "X-Frame-Options")).toBe("DENY");
    expect(get(prod, "X-Content-Type-Options")).toBe("nosniff");
    expect(get(prod, "Content-Security-Policy")).toContain("frame-ancestors 'none'");
  });

  it("allows the API origin only in connect-src", () => {
    expect(get(prod, "Content-Security-Policy")).toContain("connect-src 'self' https://api.example.com;");
  });

  it("sends HSTS and drops unsafe-eval only in production", () => {
    expect(get(prod, "Strict-Transport-Security")).toBeDefined();
    expect(get(prod, "Content-Security-Policy")).not.toContain("unsafe-eval");
    expect(get(dev, "Strict-Transport-Security")).toBeUndefined();
    expect(get(dev, "Content-Security-Policy")).toContain("unsafe-eval");
  });

  it("sets referrer and permissions policies", () => {
    expect(get(prod, "Referrer-Policy")).toBe("strict-origin-when-cross-origin");
    expect(get(prod, "Permissions-Policy")).toContain("camera=()");
  });
});
