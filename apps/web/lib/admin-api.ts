/**
 * Browser client for /api/v1/admin/*. The session cookie is HttpOnly and sent
 * automatically (same origin). The CSRF token lives only in memory: it is set
 * from /auth/login or /auth/me and added as X-CSRF-Token to every mutation.
 */
import { apiFetch, type ApiRequestOptions, type Paged, type QueryValue } from "@/lib/api-client";

let csrfToken: string | null = null;

export function setCsrfToken(token: string | null): void {
  csrfToken = token;
}

export function getCsrfToken(): string | null {
  return csrfToken;
}

const MUTATIONS = new Set(["POST", "PUT", "PATCH", "DELETE"]);

/** Low-level admin request: adds credentials and, for mutations, the CSRF header. */
export function adminRequest<T>(path: string, options: ApiRequestOptions = {}): Promise<T> {
  const method = (options.method ?? "GET").toUpperCase();
  return apiFetch<T>(`/api/v1/admin${path}`, {
    ...options,
    method,
    credentials: "same-origin",
    cache: "no-store",
    csrfToken: MUTATIONS.has(method) ? (csrfToken ?? undefined) : undefined,
  });
}

async function data<T>(path: string, options?: ApiRequestOptions): Promise<T> {
  // 204 No Content (e.g. logout) has no body.
  const body = await adminRequest<{ data: T } | undefined>(path, options);
  return body?.data as T;
}

export const adminApi = {
  get: <T>(path: string, query?: Record<string, QueryValue>) => data<T>(path, { query }),
  paged: <T>(path: string, query?: Record<string, QueryValue>) => adminRequest<Paged<T>>(path, { query }),
  post: <T>(path: string, json?: unknown) => data<T>(path, { method: "POST", json: json ?? {} }),
  put: <T>(path: string, json: unknown) => data<T>(path, { method: "PUT", json }),
  patch: <T>(path: string, json: unknown) => data<T>(path, { method: "PATCH", json }),
  delete: (path: string) => adminRequest<void>(path, { method: "DELETE" }),
  upload: <T>(path: string, body: FormData) => data<T>(path, { method: "POST", body }),
};
