import { apiFetch } from "@/lib/api/client";
import type { ApiSuccessEnvelope, AuthResult, Principal, User } from "@/lib/api/types";

export async function registerAccount(input: {
  email: string;
  username: string;
  display_name: string;
  uma_id?: string;
  password: string;
}): Promise<AuthResult> {
  const res = await apiFetch<ApiSuccessEnvelope<AuthResult>>("/api/v1/auth/register", {
    method: "POST",
    body: JSON.stringify(input),
  });
  return res.data.data;
}

export async function updateMyProfile(input: {
  display_name: string;
  uma_id: string;
}): Promise<User> {
  const res = await apiFetch<ApiSuccessEnvelope<User>>("/api/v1/me/profile", {
    method: "PATCH",
    body: JSON.stringify(input),
  });
  return res.data.data;
}

export async function loginAccount(input: {
  email: string;
  password: string;
}): Promise<AuthResult> {
  const res = await apiFetch<ApiSuccessEnvelope<AuthResult>>("/api/v1/auth/login", {
    method: "POST",
    body: JSON.stringify(input),
  });
  return res.data.data;
}

export async function logoutAccount(): Promise<void> {
  await apiFetch<ApiSuccessEnvelope<{ status: string }>>("/api/v1/auth/logout", {
    method: "POST",
  });
}

export async function fetchCurrentPrincipal(): Promise<Principal> {
  const res = await apiFetch<ApiSuccessEnvelope<Principal>>("/api/v1/auth/me", {
    method: "GET",
  });
  return res.data.data;
}

export async function fetchSessionState(): Promise<{
  authenticated: boolean;
  principal: Principal | null;
}> {
  const res = await apiFetch<
    ApiSuccessEnvelope<{ authenticated: boolean; principal: Principal | null }>
  >("/api/v1/auth/session", { method: "GET" });
  return res.data.data;
}
