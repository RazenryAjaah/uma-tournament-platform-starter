import { apiFetch, resolveApiBaseUrl } from "@/lib/api/client";
import type { ApiListEnvelope, ApiSuccessEnvelope, RoleCode } from "@/lib/api/types";

export type TournamentStatus =
  | "draft"
  | "configured"
  | "published"
  | "registration_open"
  | "registration_closed"
  | "check_in"
  | "seeding"
  | "draft_phase"
  | "ready"
  | "in_progress"
  | "completed"
  | "archived";

export type RegistrationStatus =
  | "pending"
  | "awaiting_payment"
  | "payment_submitted"
  | "confirmed"
  | "rejected"
  | "cancelled"
  | "withdrawn";

export type PaymentStatus =
  | "unpaid"
  | "proof_submitted"
  | "under_review"
  | "approved"
  | "rejected"
  | "refunded";

export interface RaceConditionPreset {
  track_name: string;
  distance_meters: number;
  distance_type?: string;
  surface: "turf" | "dirt" | string;
  direction: "right" | "left" | "straight" | string;
  ground_condition: "firm" | "good" | "soft" | "heavy" | string;
  weather: "sunny" | "cloudy" | "rainy" | "snowy" | string;
  season: "spring" | "summer" | "autumn" | "winter" | string;
  notes?: string;
}

export interface TournamentRaceConditions {
  default?: RaceConditionPreset;
  rounds?: Record<string, RaceConditionPreset>;
}

export interface TeamMemberDetail {
  user_id: string;
  username: string;
  display_name: string;
  uma_id?: string;
  discord_username?: string;
  member_role: "captain" | "member" | string;
  registration_status?: string;
  participant_status?: string;
  joined_at: string;
}

export interface TeamDetail {
  id: string;
  tournament_id: string;
  name: string;
  tag?: string;
  status: string;
  captain_user_id: string;
  captain_name: string;
  invite_code?: string;
  member_count: number;
  max_size: number;
  registration_status?: string;
  payment_status?: string;
  members: TeamMemberDetail[];
  created_at: string;
}

export interface TeamInvitation {
  id: string;
  team_id: string;
  team_name: string;
  tournament_id: string;
  tournament_title?: string;
  tournament_slug?: string;
  invited_by_user_id: string;
  invited_by_name: string;
  invited_user_id: string;
  invited_username: string;
  invited_display_name: string;
  status: string;
  created_at: string;
  responded_at?: string;
}

export interface Tournament {
  id: string;
  organization_id: string;
  slug: string;
  title: string;
  description: string;
  game_code: string;
  status: TournamentStatus;
  competition_mode: "individual" | "team";
  draft_mode: "none" | "organizer_draft" | "player_draft";
  draft_scope?: "per_match" | "global";
  format_type:
    | "single_elimination"
    | "double_elimination"
    | "round_robin"
    | "swiss"
    | "points_league";
  registration_type: "free" | "paid";
  entry_fee_amount: number;
  entry_fee_currency: string;
  payment_instructions: string;
  max_participants: number;
  max_teams?: number;
  team_size: number;
  race_conditions?: TournamentRaceConditions;
  confirmed_count: number;
  starts_at?: string;
  registration_closes_at?: string;
  check_in_starts_at?: string;
  check_in_ends_at?: string;
  draft_starts_at?: string;
  prize_pool?: string;
  rules_summary?: string;
  discord_guild_id?: string;
  discord_channel_id?: string;
  discord_role_id?: string;
  discord_announce_enabled?: boolean;
  created_by: string;
  created_at: string;
  updated_at: string;
}

export interface PublicTournament {
  id: string;
  organization_name: string;
  slug: string;
  title: string;
  description: string;
  game_code: string;
  status: TournamentStatus;
  competition_mode: "individual" | "team";
  draft_mode: "none" | "organizer_draft" | "player_draft";
  draft_scope?: "per_match" | "global";
  format_type: string;
  registration_type: "free" | "paid";
  entry_fee_amount: number;
  entry_fee_currency: string;
  max_participants: number;
  max_teams?: number;
  team_size: number;
  race_conditions?: TournamentRaceConditions;
  confirmed_count: number;
  starts_at?: string;
  registration_closes_at?: string;
  check_in_starts_at?: string;
  check_in_ends_at?: string;
  draft_starts_at?: string;
  prize_pool?: string;
  rules_summary?: string;
}

export interface TournamentAccess {
  tournament_id: string;
  organization_id?: string;
  is_organizer: boolean;
  my_participant_id?: string;
}

export interface PublicParticipant {
  id: string;
  user_id: string;
  display_name: string;
  uma_id?: string;
  team_name?: string;
  status: string;
  seed_number?: number;
}

export interface PaymentRecord {
  id: string;
  registration_id: string;
  tournament_id: string;
  organization_id: string;
  user_id: string;
  username?: string;
  entry_display_name?: string;
  amount: number;
  currency: string;
  status: PaymentStatus;
  provider?: string;
  provider_order_id?: string;
  provider_payment_type?: string;
  provider_status?: string;
  snap_redirect_url?: string;
  refunded_amount?: number;
  proof_reference?: string;
  proof_note?: string;
  submitted_at?: string;
  verified_by?: string;
  verification_reason?: string;
  verified_at?: string;
  created_at: string;
}

export interface TeamMemberRecord {
  user_id: string;
  username: string;
  display_name: string;
  uma_id?: string;
  member_role: string;
}

export interface TeamRecord {
  id: string;
  tournament_id: string;
  name: string;
  status: "forming" | "complete" | "locked" | "disqualified" | "disbanded";
  captain_user_id?: string;
  members: TeamMemberRecord[];
  created_at: string;
  updated_at: string;
}

export interface ParticipantRecord {
  id: string;
  tournament_id: string;
  registration_id: string;
  user_id: string;
  team_id?: string;
  display_name: string;
  uma_id?: string;
  discord_id?: string;
  discord_username?: string;
  admin_notes?: string;
  status: string;
  seed_number?: number;
  checked_in_at?: string;
  created_at: string;
}

export interface RegistrationRecord {
  id: string;
  tournament_id: string;
  tournament_title?: string;
  tournament_slug?: string;
  tournament_status?: TournamentStatus;
  organization_id: string;
  user_id: string;
  username?: string;
  email?: string;
  entry_display_name: string;
  uma_id?: string;
  discord_id?: string;
  discord_username?: string;
  team_name?: string;
  admin_notes?: string;
  status: RegistrationStatus;
  rejection_reason?: string;
  payment?: PaymentRecord;
  participant?: ParticipantRecord;
  created_at: string;
}

export interface TournamentStaffRole {
  id: string;
  user_id: string;
  username: string;
  display_name: string;
  role_code: RoleCode;
  reason?: string;
  created_at: string;
}

export async function listPublicTournaments(
  page = 1,
  perPage = 20,
): Promise<ApiListEnvelope<PublicTournament>> {
  const res = await apiFetch<ApiListEnvelope<PublicTournament>>(
    `/api/v1/public/tournaments?page=${page}&per_page=${perPage}`,
  );
  return res.data;
}

export async function getPublicTournamentBySlug(
  slug: string,
): Promise<{ tournament: PublicTournament; participants: PublicParticipant[] }> {
  const res = await apiFetch<
    ApiSuccessEnvelope<{ tournament: PublicTournament; participants: PublicParticipant[] }>
  >(`/api/v1/public/tournaments/${encodeURIComponent(slug)}`);
  return res.data.data;
}

export async function listOrgTournaments(
  orgId: string,
  page = 1,
  perPage = 20,
): Promise<ApiListEnvelope<Tournament>> {
  const res = await apiFetch<ApiListEnvelope<Tournament>>(
    `/api/v1/organizations/${orgId}/tournaments?page=${page}&per_page=${perPage}`,
  );
  return res.data;
}

export async function createOrgTournament(
  orgId: string,
  input: {
    slug: string;
    title: string;
    description: string;
    competition_mode: "individual" | "team";
    draft_mode: "none" | "organizer_draft" | "player_draft";
    draft_scope?: "per_match" | "global";
    format_type: string;
    registration_type: "free" | "paid";
    entry_fee_amount: number;
    entry_fee_currency: string;
    payment_instructions: string;
    max_participants: number;
    max_teams?: number;
    team_size: number;
    race_conditions?: TournamentRaceConditions;
  },
): Promise<Tournament> {
  const res = await apiFetch<ApiSuccessEnvelope<Tournament>>(
    `/api/v1/organizations/${orgId}/tournaments`,
    {
      method: "POST",
      body: JSON.stringify(input),
    },
  );
  return res.data.data;
}

export async function getOrgTournamentDetail(
  orgId: string,
  tournamentId: string,
): Promise<{
  tournament: Tournament;
  allowed_next_statuses: TournamentStatus[];
  actor_permissions: string[];
}> {
  const res = await apiFetch<
    ApiSuccessEnvelope<{
      tournament: Tournament;
      allowed_next_statuses: TournamentStatus[];
      actor_permissions: string[];
    }>
  >(`/api/v1/organizations/${orgId}/tournaments/${tournamentId}`);
  return res.data.data;
}

export async function transitionTournamentStatus(
  orgId: string,
  tournamentId: string,
  input: { status: TournamentStatus; reason: string },
): Promise<{ tournament: Tournament; allowed_next_statuses: TournamentStatus[] }> {
  const res = await apiFetch<
    ApiSuccessEnvelope<{ tournament: Tournament; allowed_next_statuses: TournamentStatus[] }>
  >(`/api/v1/organizations/${orgId}/tournaments/${tournamentId}/status`, {
    method: "PATCH",
    body: JSON.stringify(input),
  });
  return res.data.data;
}

export async function registerForTournament(
  tournamentId: string,
  input: { entry_display_name: string; uma_id?: string; team_name?: string },
): Promise<RegistrationRecord> {
  const res = await apiFetch<ApiSuccessEnvelope<RegistrationRecord>>(
    `/api/v1/tournaments/${tournamentId}/registrations`,
    {
      method: "POST",
      body: JSON.stringify(input),
    },
  );
  return res.data.data;
}

export function getExportPlayersCSVUrl(orgId: string, tournamentId: string): string {
  return `${resolveApiBaseUrl()}/api/v1/organizations/${orgId}/tournaments/${tournamentId}/players/export?format=csv`;
}

export function getExportPlayersXLSXUrl(orgId: string, tournamentId: string): string {
  return `${resolveApiBaseUrl()}/api/v1/organizations/${orgId}/tournaments/${tournamentId}/players/export?format=xlsx`;
}

export function getExportPaymentsCSVUrl(orgId: string, tournamentId: string): string {
  return `${resolveApiBaseUrl()}/api/v1/organizations/${orgId}/tournaments/${tournamentId}/payments/export`;
}

export function getExportPaymentsXLSXUrl(orgId: string, tournamentId: string): string {
  return `${resolveApiBaseUrl()}/api/v1/organizations/${orgId}/tournaments/${tournamentId}/payments/export?format=xlsx`;
}

export async function listTournamentTeamDetails(tournamentId: string): Promise<TeamDetail[]> {
  const res = await apiFetch<ApiSuccessEnvelope<TeamDetail[]>>(
    `/api/v1/tournaments/${tournamentId}/teams`,
  );
  return res.data.data;
}

export async function createCaptainTeam(
  tournamentId: string,
  input: { team_name: string; team_tag?: string; entry_display_name: string; uma_id?: string },
): Promise<{ team: TeamDetail; registration: RegistrationRecord }> {
  const res = await apiFetch<
    ApiSuccessEnvelope<{ team: TeamDetail; registration: RegistrationRecord }>
  >(`/api/v1/tournaments/${tournamentId}/teams`, {
    method: "POST",
    body: JSON.stringify(input),
  });
  return res.data.data;
}

export async function joinTeamByInviteCode(
  tournamentId: string,
  input: { invite_code: string; entry_display_name: string; uma_id?: string },
): Promise<{ team: TeamDetail; registration: RegistrationRecord }> {
  const res = await apiFetch<
    ApiSuccessEnvelope<{ team: TeamDetail; registration: RegistrationRecord }>
  >(`/api/v1/tournaments/${tournamentId}/teams/join`, {
    method: "POST",
    body: JSON.stringify(input),
  });
  return res.data.data;
}

export async function inviteUserToTeam(
  tournamentId: string,
  teamId: string,
  identifier: string,
): Promise<TeamInvitation> {
  const res = await apiFetch<ApiSuccessEnvelope<TeamInvitation>>(
    `/api/v1/tournaments/${tournamentId}/teams/${teamId}/invite`,
    {
      method: "POST",
      body: JSON.stringify({ identifier }),
    },
  );
  return res.data.data;
}

export async function listMyTeamInvitations(): Promise<TeamInvitation[]> {
  const res = await apiFetch<ApiSuccessEnvelope<TeamInvitation[]>>(
    "/api/v1/me/team-invitations",
  );
  return res.data.data;
}

export async function respondTeamInvitation(
  invitationId: string,
  input: { decision: "accept" | "decline"; entry_display_name?: string; uma_id?: string },
): Promise<{ status: string; team?: TeamDetail; registration?: RegistrationRecord }> {
  const res = await apiFetch<
    ApiSuccessEnvelope<{ status: string; team?: TeamDetail; registration?: RegistrationRecord }>
  >(`/api/v1/team-invitations/${invitationId}/respond`, {
    method: "POST",
    body: JSON.stringify(input),
  });
  return res.data.data;
}

export async function removeTeamMember(
  tournamentId: string,
  teamId: string,
  memberUserId: string,
): Promise<void> {
  await apiFetch(
    `/api/v1/tournaments/${tournamentId}/teams/${teamId}/members/${memberUserId}`,
    { method: "DELETE" },
  );
}

export async function resolveMyTournamentAccess(
  tournamentId: string,
): Promise<TournamentAccess> {
  const res = await apiFetch<ApiSuccessEnvelope<TournamentAccess>>(
    `/api/v1/tournaments/${tournamentId}/access`,
  );
  return res.data.data;
}

export async function updateTournamentSchedule(
  orgId: string,
  tournamentId: string,
  input: {
    starts_at?: string | null;
    registration_closes_at?: string | null;
    check_in_starts_at?: string | null;
    check_in_ends_at?: string | null;
    draft_starts_at?: string | null;
    prize_pool?: string;
    rules_summary?: string;
  },
): Promise<Tournament> {
  const res = await apiFetch<ApiSuccessEnvelope<Tournament>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/schedule`,
    { method: "PATCH", body: JSON.stringify(input) },
  );
  return res.data.data;
}

export async function listMyRegistrations(): Promise<RegistrationRecord[]> {
  const res = await apiFetch<ApiSuccessEnvelope<RegistrationRecord[]>>(
    "/api/v1/me/registrations",
  );
  return res.data.data;
}

export async function submitPaymentProof(
  registrationId: string,
  input: { proof_reference: string; proof_note: string },
): Promise<PaymentRecord> {
  const res = await apiFetch<ApiSuccessEnvelope<PaymentRecord>>(
    `/api/v1/registrations/${registrationId}/payment-proof`,
    {
      method: "POST",
      body: JSON.stringify(input),
    },
  );
  return res.data.data;
}

export async function listTournamentRegistrations(
  orgId: string,
  tournamentId: string,
): Promise<RegistrationRecord[]> {
  const res = await apiFetch<ApiSuccessEnvelope<RegistrationRecord[]>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/registrations`,
  );
  return res.data.data;
}

export async function confirmTournamentRegistration(
  orgId: string,
  tournamentId: string,
  registrationId: string,
  reason: string,
): Promise<RegistrationRecord> {
  const res = await apiFetch<ApiSuccessEnvelope<RegistrationRecord>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/registrations/${registrationId}/confirm`,
    {
      method: "POST",
      body: JSON.stringify({ reason }),
    },
  );
  return res.data.data;
}

export async function checkInParticipant(
  orgId: string,
  tournamentId: string,
  participantId: string,
): Promise<ParticipantRecord> {
  const res = await apiFetch<ApiSuccessEnvelope<ParticipantRecord>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/participants/${participantId}/checkin`,
    {
      method: "POST",
    },
  );
  return res.data.data;
}

export async function listTournamentPayments(
  orgId: string,
  tournamentId: string,
): Promise<PaymentRecord[]> {
  const res = await apiFetch<ApiSuccessEnvelope<PaymentRecord[]>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/payments`,
  );
  return res.data.data;
}

export async function verifyTournamentPayment(
  orgId: string,
  tournamentId: string,
  paymentId: string,
  input: { decision: "under_review" | "approved" | "rejected" | "refunded"; reason: string },
): Promise<PaymentRecord> {
  const res = await apiFetch<ApiSuccessEnvelope<PaymentRecord>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/payments/${paymentId}/verify`,
    {
      method: "POST",
      body: JSON.stringify(input),
    },
  );
  return res.data.data;
}

export async function listTournamentStaffRoles(
  orgId: string,
  tournamentId: string,
): Promise<TournamentStaffRole[]> {
  const res = await apiFetch<ApiSuccessEnvelope<TournamentStaffRole[]>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/roles`,
  );
  return res.data.data;
}

export async function grantTournamentStaffRole(
  orgId: string,
  tournamentId: string,
  input: { identifier: string; role_code: RoleCode; reason: string },
): Promise<TournamentStaffRole> {
  const res = await apiFetch<ApiSuccessEnvelope<TournamentStaffRole>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/roles`,
    {
      method: "POST",
      body: JSON.stringify(input),
    },
  );
  return res.data.data;
}

export async function updateOrgTournament(
  orgId: string,
  tournamentId: string,
  input: {
    title: string;
    description: string;
    competition_mode: "individual" | "team";
    draft_mode: "none" | "organizer_draft" | "player_draft";
    draft_scope?: "per_match" | "global";
    format_type: string;
    registration_type: "free" | "paid";
    entry_fee_amount: number;
    entry_fee_currency: string;
    payment_instructions: string;
    max_participants: number;
    max_teams?: number;
    team_size: number;
    race_conditions?: TournamentRaceConditions;
  },
): Promise<Tournament> {
  const res = await apiFetch<ApiSuccessEnvelope<Tournament>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}`,
    { method: "PATCH", body: JSON.stringify(input) },
  );
  return res.data.data;
}

export async function deleteOrgTournament(
  orgId: string,
  tournamentId: string,
  options?: { force?: boolean; reason?: string },
): Promise<void> {
  const qs = new URLSearchParams();
  if (options?.force) qs.set("force", "true");
  if (options?.reason?.trim()) qs.set("reason", options.reason.trim());
  const suffix = qs.toString() ? `?${qs.toString()}` : "";
  await apiFetch(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}${suffix}`,
    { method: "DELETE" },
  );
}

export async function rejectTournamentRegistration(
  orgId: string,
  tournamentId: string,
  registrationId: string,
  reason: string,
): Promise<RegistrationRecord> {
  const res = await apiFetch<ApiSuccessEnvelope<RegistrationRecord>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/registrations/${registrationId}/reject`,
    { method: "POST", body: JSON.stringify({ reason }) },
  );
  return res.data.data;
}

export async function withdrawMyRegistration(
  registrationId: string,
  reason: string,
): Promise<RegistrationRecord> {
  const res = await apiFetch<ApiSuccessEnvelope<RegistrationRecord>>(
    `/api/v1/registrations/${registrationId}/withdraw`,
    { method: "POST", body: JSON.stringify({ reason }) },
  );
  return res.data.data;
}

export async function updateParticipant(
  orgId: string,
  tournamentId: string,
  participantId: string,
  input: { seed_number?: number; status?: string; reason?: string },
): Promise<ParticipantRecord> {
  const res = await apiFetch<ApiSuccessEnvelope<ParticipantRecord>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/participants/${participantId}`,
    { method: "PATCH", body: JSON.stringify(input) },
  );
  return res.data.data;
}

export async function listTournamentTeams(
  orgId: string,
  tournamentId: string,
): Promise<TeamRecord[]> {
  const res = await apiFetch<ApiSuccessEnvelope<TeamRecord[]>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/teams`,
  );
  return res.data.data;
}

export async function updateTournamentTeam(
  orgId: string,
  tournamentId: string,
  teamId: string,
  input: { name?: string; status?: TeamRecord["status"] },
): Promise<TeamRecord> {
  const res = await apiFetch<ApiSuccessEnvelope<TeamRecord>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/teams/${teamId}`,
    { method: "PATCH", body: JSON.stringify(input) },
  );
  return res.data.data;
}

export async function revokeTournamentStaffRole(
  orgId: string,
  tournamentId: string,
  assignmentId: string,
  reason = "Revoked via Staff Console",
): Promise<void> {
  await apiFetch(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/roles/${assignmentId}?reason=${encodeURIComponent(reason)}`,
    { method: "DELETE" },
  );
}

export interface PlayerImportRowError {
  row: number;
  message: string;
}

export interface PlayerImportReport {
  total_rows: number;
  created: number;
  updated: number;
  skipped: number;
  errors: PlayerImportRowError[];
}

export function getImportPlayersTemplateUrl(
  orgId: string,
  tournamentId: string,
): string {
  return `${resolveApiBaseUrl()}/api/v1/organizations/${orgId}/tournaments/${tournamentId}/players/import-template`;
}

export async function adminCreatePlayer(
  orgId: string,
  tournamentId: string,
  input: {
    email?: string;
    username?: string;
    entry_display_name: string;
    uma_id?: string;
    discord_id?: string;
    discord_username?: string;
    team_name?: string;
    admin_notes?: string;
    seed_number?: number;
    auto_confirm: boolean;
  },
): Promise<RegistrationRecord> {
  const res = await apiFetch<ApiSuccessEnvelope<RegistrationRecord>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/players`,
    { method: "POST", body: JSON.stringify(input) },
  );
  return res.data.data;
}

export async function adminUpdateRegistration(
  orgId: string,
  tournamentId: string,
  registrationId: string,
  input: {
    entry_display_name?: string;
    uma_id?: string;
    discord_id?: string;
    discord_username?: string;
    team_name?: string;
    admin_notes?: string;
    seed_number?: number;
    participant_status?: string;
    reason?: string;
  },
): Promise<RegistrationRecord> {
  const res = await apiFetch<ApiSuccessEnvelope<RegistrationRecord>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/registrations/${registrationId}`,
    { method: "PATCH", body: JSON.stringify(input) },
  );
  return res.data.data;
}

export async function adminDeleteRegistration(
  orgId: string,
  tournamentId: string,
  registrationId: string,
  reason = "Removed by staff",
): Promise<void> {
  await apiFetch(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/registrations/${registrationId}?reason=${encodeURIComponent(reason)}`,
    { method: "DELETE" },
  );
}

export async function bulkImportPlayersCSV(
  orgId: string,
  tournamentId: string,
  input: {
    csv_content: string;
    mode: "upsert" | "insert_only";
    auto_confirm: boolean;
  },
): Promise<PlayerImportReport> {
  const res = await apiFetch<ApiSuccessEnvelope<PlayerImportReport>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/players/import`,
    { method: "POST", body: JSON.stringify(input) },
  );
  return res.data.data;
}

export async function updateTournamentDiscordConfig(
  orgId: string,
  tournamentId: string,
  input: {
    discord_guild_id: string;
    discord_channel_id: string;
    discord_role_id: string;
    discord_announce_enabled: boolean;
  },
): Promise<Tournament> {
  const res = await apiFetch<ApiSuccessEnvelope<Tournament>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/discord`,
    { method: "PATCH", body: JSON.stringify(input) },
  );
  return res.data.data;
}
