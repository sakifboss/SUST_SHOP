/**
 * Typed fetch wrapper for the Go API.
 *
 * - On the server (Server Components, route handlers) requests go straight to
 *   API_INTERNAL_URL (e.g. http://api:8080).
 * - In the browser requests use relative /api/... URLs; Next.js rewrites (dev)
 *   or Caddy (prod) route them to the API, so cookies stay same-origin.
 * - Errors are parsed from the PLAN §7 shape into ApiError.
 */

export type FieldErrors = Record<string, string>;

export interface PageMeta {
  page: number;
  page_size: number;
  total: number;
  total_pages: number;
}

export interface Paged<T> {
  data: T[];
  meta: PageMeta;
}

interface ErrorBody {
  code?: string;
  message?: string;
  fields?: FieldErrors;
  details?: unknown;
  request_id?: string;
  [key: string]: unknown;
}

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly fields: FieldErrors;
  readonly details: unknown;
  readonly requestId: string | undefined;
  /** The full error object (for extra keys such as order_number). */
  readonly body: ErrorBody;

  constructor(status: number, body: ErrorBody) {
    super(body.message ?? `Request failed with status ${status}`);
    this.name = "ApiError";
    this.status = status;
    this.code = body.code ?? (status === 0 ? "NETWORK_ERROR" : `HTTP_${status}`);
    this.fields = body.fields ?? {};
    this.details = body.details;
    this.requestId = body.request_id;
    this.body = body;
  }
}

export function isApiError(e: unknown): e is ApiError {
  return e instanceof ApiError;
}

export type QueryValue = string | number | boolean | null | undefined;

export interface ApiRequestOptions extends Omit<RequestInit, "body"> {
  /** Query string values; null/undefined/"" are skipped. */
  query?: Record<string, QueryValue>;
  /** JSON body (sets Content-Type). */
  json?: unknown;
  /** Raw body (FormData etc.). */
  body?: BodyInit;
  /** Next.js fetch cache options (server only). */
  next?: { revalidate?: number | false; tags?: string[] };
  /** Sent as X-CSRF-Token (admin mutations). */
  csrfToken?: string;
}

const isServer = typeof window === "undefined";

export function apiBaseUrl(): string {
  if (isServer) {
    return (process.env.API_INTERNAL_URL ?? "http://localhost:8080").replace(/\/+$/, "");
  }
  return "";
}

export function buildUrl(path: string, query?: Record<string, QueryValue>): string {
  if (!path.startsWith("/")) throw new Error(`api-client: path must start with "/": ${path}`);
  const params = new URLSearchParams();
  for (const [k, v] of Object.entries(query ?? {})) {
    if (v === null || v === undefined || v === "") continue;
    params.set(k, String(v));
  }
  const qs = params.toString();
  return `${apiBaseUrl()}${path}${qs ? `?${qs}` : ""}`;
}

async function parseJSON(res: Response): Promise<unknown> {
  const ct = res.headers.get("content-type") ?? "";
  if (!ct.includes("application/json")) return undefined;
  try {
    return await res.json();
  } catch {
    return undefined;
  }
}

/** Performs the request and returns the parsed JSON body (or undefined for 204). */
export async function apiFetch<T = unknown>(path: string, options: ApiRequestOptions = {}): Promise<T> {
  const { query, json, csrfToken, headers, body, ...init } = options;
  const h = new Headers(headers);
  h.set("Accept", "application/json");
  let requestBody: BodyInit | undefined = body;
  if (json !== undefined) {
    h.set("Content-Type", "application/json");
    requestBody = JSON.stringify(json);
  }
  if (csrfToken) h.set("X-CSRF-Token", csrfToken);

  let res: Response;
  try {
    res = await fetch(buildUrl(path, query), {
      ...init,
      headers: h,
      body: requestBody,
      credentials: init.credentials ?? "same-origin",
    });
  } catch (err) {
    throw new ApiError(0, { code: "NETWORK_ERROR", message: err instanceof Error ? err.message : "Network error" });
  }

  if (res.status === 204) return undefined as T;
  const parsed = await parseJSON(res);
  if (!res.ok) {
    const errBody =
      parsed && typeof parsed === "object" && "error" in parsed && parsed.error && typeof parsed.error === "object"
        ? (parsed.error as ErrorBody)
        : {};
    throw new ApiError(res.status, errBody);
  }
  return parsed as T;
}

/** Returns the `data` field of a `{ data }` response. */
export async function apiData<T>(path: string, options?: ApiRequestOptions): Promise<T> {
  const body = await apiFetch<{ data: T }>(path, options);
  return body.data;
}

/** Returns `{ data, meta }` of a paginated response. */
export async function apiPaged<T>(path: string, options?: ApiRequestOptions): Promise<Paged<T>> {
  return apiFetch<Paged<T>>(path, options);
}
