import { apiFetch } from "@/lib/api/client";
import type { ApiSuccessEnvelope } from "@/lib/api/types";

export interface UserNotification {
  id: string;
  user_id: string;
  tournament_id?: string;
  category:
    | "system"
    | "registration"
    | "payment"
    | "check_in"
    | "draft"
    | "match"
    | "result"
    | "announcement";
  title: string;
  message: string;
  action_url?: string;
  read_at?: string;
  created_at: string;
}

export interface TournamentAnnouncement {
  id: string;
  tournament_id: string;
  title: string;
  body: string;
  severity: "info" | "schedule" | "urgent" | "result";
  is_pinned: boolean;
  created_by: string;
  created_by_name?: string;
  created_at: string;
}

export async function listMyNotifications(): Promise<{
  unread_count: number;
  notifications: UserNotification[];
}> {
  const res = await apiFetch<
    ApiSuccessEnvelope<{
      unread_count: number;
      notifications: UserNotification[];
    }>
  >("/api/v1/me/notifications");
  return res.data.data;
}

export async function markNotificationRead(id: string): Promise<void> {
  await apiFetch(`/api/v1/me/notifications/${id}/read`, { method: "POST" });
}

export async function markAllNotificationsRead(): Promise<void> {
  await apiFetch("/api/v1/me/notifications/read-all", { method: "POST" });
}

export async function listPublicAnnouncements(
  slug: string,
): Promise<TournamentAnnouncement[]> {
  const res = await apiFetch<ApiSuccessEnvelope<TournamentAnnouncement[]>>(
    `/api/v1/public/tournaments/${encodeURIComponent(slug)}/announcements`,
  );
  return res.data.data;
}

export async function listOrgAnnouncements(
  orgId: string,
  tournamentId: string,
): Promise<TournamentAnnouncement[]> {
  const res = await apiFetch<ApiSuccessEnvelope<TournamentAnnouncement[]>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/announcements`,
  );
  return res.data.data;
}

export async function createTournamentAnnouncement(
  orgId: string,
  tournamentId: string,
  input: {
    title: string;
    body: string;
    severity: "info" | "schedule" | "urgent" | "result";
    is_pinned: boolean;
  },
): Promise<TournamentAnnouncement> {
  const res = await apiFetch<ApiSuccessEnvelope<TournamentAnnouncement>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/announcements`,
    { method: "POST", body: JSON.stringify(input) },
  );
  return res.data.data;
}

export async function deleteTournamentAnnouncement(
  orgId: string,
  tournamentId: string,
  announcementId: string,
): Promise<void> {
  await apiFetch(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/announcements/${announcementId}`,
    { method: "DELETE" },
  );
}
