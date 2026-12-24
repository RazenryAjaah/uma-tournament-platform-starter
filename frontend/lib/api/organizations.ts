import { apiFetch } from "@/lib/api/client";
import type {
  ApiListEnvelope,
  ApiSuccessEnvelope,
  AuditLogRecord,
  Organization,
  OrganizationMember,
  RoleCode,
} from "@/lib/api/types";

export async function listOrganizations(page = 1, perPage = 20): Promise<ApiListEnvelope<Organization>> {
  const res = await apiFetch<ApiListEnvelope<Organization>>(
    `/api/v1/organizations?page=${page}&per_page=${perPage}`,
  );
  return res.data;
}

export async function createOrganization(input: {
  slug: string;
  name: string;
  description: string;
}): Promise<Organization> {
  const res = await apiFetch<ApiSuccessEnvelope<Organization>>("/api/v1/organizations", {
    method: "POST",
    body: JSON.stringify(input),
  });
  return res.data.data;
}

export async function getOrganization(orgId: string): Promise<Organization> {
  const res = await apiFetch<ApiSuccessEnvelope<Organization>>(`/api/v1/organizations/${orgId}`);
  return res.data.data;
}

export async function listOrganizationMembers(orgId: string): Promise<OrganizationMember[]> {
  const res = await apiFetch<ApiSuccessEnvelope<OrganizationMember[]>>(
    `/api/v1/organizations/${orgId}/members`,
  );
  return res.data.data;
}

export async function addOrganizationMember(
  orgId: string,
  input: { identifier: string; role_code: RoleCode; reason: string },
): Promise<OrganizationMember> {
  const res = await apiFetch<ApiSuccessEnvelope<OrganizationMember>>(
    `/api/v1/organizations/${orgId}/members`,
    {
      method: "POST",
      body: JSON.stringify(input),
    },
  );
  return res.data.data;
}

export async function updateOrganizationMemberRole(
  orgId: string,
  userId: string,
  input: { action: "grant" | "revoke"; role_code: RoleCode; reason: string },
): Promise<void> {
  await apiFetch<ApiSuccessEnvelope<{ status: string }>>(
    `/api/v1/organizations/${orgId}/members/${userId}/roles`,
    {
      method: "PATCH",
      body: JSON.stringify(input),
    },
  );
}

export async function listOrganizationAuditLogs(
  orgId: string,
  page = 1,
  perPage = 20,
): Promise<ApiListEnvelope<AuditLogRecord>> {
  const res = await apiFetch<ApiListEnvelope<AuditLogRecord>>(
    `/api/v1/organizations/${orgId}/audit-logs?page=${page}&per_page=${perPage}`,
  );
  return res.data;
}

export async function updateOrganization(
  orgId: string,
  input: { name: string; description: string; status: "active" | "suspended" | "archived" },
): Promise<Organization> {
  const res = await apiFetch<ApiSuccessEnvelope<Organization>>(
    `/api/v1/organizations/${orgId}`,
    { method: "PATCH", body: JSON.stringify(input) },
  );
  return res.data.data;
}

export async function removeOrganizationMember(
  orgId: string,
  userId: string,
  reason = "Removed from organization",
): Promise<void> {
  await apiFetch<ApiSuccessEnvelope<{ status: string }>>(
    `/api/v1/organizations/${orgId}/members/${userId}?reason=${encodeURIComponent(reason)}`,
    { method: "DELETE" },
  );
}

export async function deleteOrganization(
  orgId: string,
  reason = "Deleted organization",
): Promise<void> {
  await apiFetch<ApiSuccessEnvelope<{ status: string }>>(
    `/api/v1/organizations/${orgId}?reason=${encodeURIComponent(reason)}`,
    { method: "DELETE" },
  );
}
