import { apiFetch } from "@/lib/api/client";
import type { ApiHealthResponse, ApiReadinessResponse } from "@/lib/api/types";

export interface PlatformStatusSnapshot {
  apiReachable: boolean;
  health?: ApiHealthResponse;
  readiness?: ApiReadinessResponse;
  requestId?: string | null;
  errorMessage?: string;
}

export async function fetchPlatformStatus(): Promise<PlatformStatusSnapshot> {
  try {
    const [healthRes, readyRes] = await Promise.all([
      apiFetch<ApiHealthResponse>("/health"),
      apiFetch<ApiReadinessResponse>("/ready"),
    ]);

    return {
      apiReachable: true,
      health: healthRes.data,
      readiness: readyRes.data,
      requestId: readyRes.requestId,
    };
  } catch (err) {
    return {
      apiReachable: false,
      errorMessage:
        err instanceof Error ? err.message : "Backend API could not be reached.",
    };
  }
}
