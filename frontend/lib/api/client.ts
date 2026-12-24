import type { ApiErrorEnvelope, ApiFieldError } from "@/lib/api/types";

export class ApiClientError extends Error {
  readonly status: number;
  readonly code: string;
  readonly requestId?: string;
  readonly details?: ApiFieldError[];

  constructor(
    message: string,
    options: {
      status: number;
      code: string;
      requestId?: string;
      details?: ApiFieldError[];
    },
  ) {
    super(message);
    this.name = "ApiClientError";
    this.status = options.status;
    this.code = options.code;
    this.requestId = options.requestId;
    this.details = options.details;
  }
}

/**
 * Resolves the API base URL without exposing internal hostnames to browsers.
 * Server Components use API_INTERNAL_BASE_URL (e.g. http://backend:8080 inside Docker).
 * Client Components use same-origin Next.js proxy (/api/v1/*) when NEXT_PUBLIC_API_BASE_URL
 * is "same-origin" or empty, or call NEXT_PUBLIC_API_BASE_URL directly when a full URL is set.
 */
export function resolveApiBaseUrl(): string {
  if (typeof window === "undefined") {
    const raw = (
      process.env.API_INTERNAL_BASE_URL ||
      process.env.NEXT_PUBLIC_API_BASE_URL ||
      "http://localhost:8080"
    ).trim();
    if (!raw || raw.toLowerCase() === "same-origin") {
      return "http://backend:8080";
    }
    return raw.replace(/\/+$/, "");
  }
  const publicBase = (process.env.NEXT_PUBLIC_API_BASE_URL || "").trim();
  if (!publicBase || publicBase.toLowerCase() === "same-origin") {
    return "";
  }
  return publicBase.replace(/\/+$/, "");
}

export async function apiFetch<T>(
  path: string,
  init: RequestInit = {},
): Promise<{ data: T; status: number; requestId: string | null }> {
  const url = `${resolveApiBaseUrl()}${path.startsWith("/") ? path : `/${path}`}`;
  const headers = new Headers(init.headers);
  headers.set("Accept", "application/json");
  if (init.body && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }

  const response = await fetch(url, {
    ...init,
    headers,
    credentials: init.credentials ?? "include",
    cache: init.cache ?? "no-store",
  });

  const requestId = response.headers.get("X-Request-ID");
  const contentType = response.headers.get("Content-Type") || "";
  const isJson = contentType.includes("application/json");

  if (!response.ok) {
    if (isJson) {
      const payload = (await response.json()) as Partial<ApiErrorEnvelope>;
      if (payload.error) {
        throw new ApiClientError(payload.error.message || "API request failed", {
          status: response.status,
          code: payload.error.code || "api_error",
          requestId: payload.error.request_id || requestId || undefined,
          details: payload.error.details,
        });
      }
    }
    throw new ApiClientError(`API request failed with status ${response.status}`, {
      status: response.status,
      code: "http_error",
      requestId: requestId || undefined,
    });
  }

  const data = (await response.json()) as T;
  return { data, status: response.status, requestId };
}
