import { afterEach, describe, expect, it, vi } from "vitest";

import { ApiError, apiData, apiFetch, apiPaged, buildUrl } from "@/lib/api-client";

function jsonResponse(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("buildUrl", () => {
  it("uses a relative URL in the browser and skips empty query values", () => {
    expect(buildUrl("/api/v1/products", { q: "rice", page: 2, category: "", on_sale: undefined, featured: false })).toBe(
      "/api/v1/products?q=rice&page=2&featured=false",
    );
  });

  it("rejects relative paths", () => {
    expect(() => buildUrl("api/v1")).toThrow();
  });
});

describe("apiFetch", () => {
  it("returns data and sends JSON + CSRF headers", async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(200, { data: { id: 1 } }));
    vi.stubGlobal("fetch", fetchMock);

    const data = await apiData<{ id: number }>("/api/v1/x", { method: "POST", json: { a: 1 }, csrfToken: "tok" });
    expect(data).toEqual({ id: 1 });

    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe("/api/v1/x");
    const headers = new Headers(init.headers);
    expect(headers.get("Content-Type")).toBe("application/json");
    expect(headers.get("X-CSRF-Token")).toBe("tok");
    expect(init.body).toBe('{"a":1}');
    expect(init.credentials).toBe("same-origin");
  });

  it("returns paged results", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(jsonResponse(200, { data: [1, 2], meta: { page: 1, page_size: 20, total: 2, total_pages: 1 } })),
    );
    const res = await apiPaged<number>("/api/v1/x");
    expect(res.data).toEqual([1, 2]);
    expect(res.meta.total).toBe(2);
  });

  it("parses the API error shape", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        jsonResponse(409, {
          error: {
            code: "ORDER_ALREADY_PLACED",
            message: "Already placed.",
            fields: { a: "b" },
            request_id: "r1",
            order_number: "ORD-1",
          },
        }),
      ),
    );
    const err = await apiFetch("/api/v1/orders").catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    const e = err as ApiError;
    expect(e.status).toBe(409);
    expect(e.code).toBe("ORDER_ALREADY_PLACED");
    expect(e.fields).toEqual({ a: "b" });
    expect(e.requestId).toBe("r1");
    expect(e.body.order_number).toBe("ORD-1");
  });

  it("handles non-JSON errors and network failures", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("Bad gateway", { status: 502 })));
    await expect(apiFetch("/api/v1/x")).rejects.toMatchObject({ status: 502, code: "HTTP_502" });

    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("Failed to fetch")));
    await expect(apiFetch("/api/v1/x")).rejects.toMatchObject({ status: 0, code: "NETWORK_ERROR" });
  });

  it("returns undefined for 204", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(null, { status: 204 })));
    await expect(apiFetch("/api/v1/x", { method: "DELETE" })).resolves.toBeUndefined();
  });
});
