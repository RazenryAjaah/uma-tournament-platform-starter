import { apiFetch, resolveApiBaseUrl } from "@/lib/api/client";
import type { ApiSuccessEnvelope } from "@/lib/api/types";

export interface DiscordOAuthConfig {
  enabled: boolean;
  login_url: string;
}

export interface DiscordBotStatus {
  bot_enabled: boolean;
  bot_online: boolean;
  bot_username: string;
  default_channel_configured: boolean;
  oauth_enabled: boolean;
  server_invite_url?: string;
  server_name?: string;
  slash_commands: string[];
}

export interface DiscordDispatchLog {
  id: string;
  tournament_id?: string;
  event_type: string;
  channel_id: string;
  message_id?: string;
  title: string;
  status: "sent" | "failed" | "skipped";
  error_message?: string;
  created_at: string;
}

export async function getDiscordOAuthConfig(): Promise<DiscordOAuthConfig> {
  const res = await apiFetch<ApiSuccessEnvelope<DiscordOAuthConfig>>(
    "/api/v1/auth/discord/config",
  );
  return res.data.data;
}

export function getDiscordOAuthLoginUrl(): string {
  return `${resolveApiBaseUrl()}/api/v1/auth/discord/login`;
}

export async function getPublicDiscordBotStatus(): Promise<DiscordBotStatus> {
  const res = await apiFetch<ApiSuccessEnvelope<DiscordBotStatus>>(
    "/api/v1/public/discord/status",
  );
  return res.data.data;
}

export async function updatePlatformDiscordInvite(input: {
  server_invite_url: string;
  server_name: string;
}): Promise<{ server_invite_url: string; server_name: string }> {
  const res = await apiFetch<
    ApiSuccessEnvelope<{ server_invite_url: string; server_name: string }>
  >("/api/v1/platform/discord-invite", {
    method: "PATCH",
    body: JSON.stringify(input),
  });
  return res.data.data;
}

export async function listTournamentDiscordLogs(
  orgId: string,
  tournamentId: string,
): Promise<DiscordDispatchLog[]> {
  const res = await apiFetch<ApiSuccessEnvelope<DiscordDispatchLog[]>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/discord/logs`,
  );
  return res.data.data;
}

export async function sendTournamentDiscordTest(
  orgId: string,
  tournamentId: string,
): Promise<{ status: string; message_id: string }> {
  const res = await apiFetch<
    ApiSuccessEnvelope<{ status: string; message_id: string }>
  >(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/discord/test`,
    { method: "POST" },
  );
  return res.data.data;
}
