import { apiFetch, resolveApiBaseUrl } from "@/lib/api/client";
import type { ApiSuccessEnvelope } from "@/lib/api/types";

export interface UmapyoiCharacter {
  id: number;
  game_id: number;
  name_en: string;
  name_jp: string;
  preferred_url: string;
  thumb_img: string;
  color_main: string;
  color_sub: string;
  category_label_en?: string;
}

export interface TrackCatalogItem {
  id: string;
  track_name: string;
  distance_meters: number;
  distance_type: "sprint" | "mile" | "medium" | "long" | string;
  surface: "turf" | "dirt" | string;
  direction: "right" | "left" | "straight" | string;
  label: string;
}

export interface DraftedTrackCondition {
  track_id?: string;
  track_name: string;
  distance_meters: number;
  distance_type?: string;
  surface: string;
  direction: string;
  ground_condition?: string;
  weather?: string;
  season?: string;
}

export interface DraftTurnEntry {
  participant_id: string;
  user_id?: string;
  team_id?: string;
  team_name?: string;
  display_name: string;
  uma_id?: string;
}

export interface DraftTurn {
  phase:
    | "track_ban"
    | "track_pick"
    | "condition_pick"
    | "pre_ban"
    | "snake_pick"
    | "post_ban"
    | "completed";
  action_type:
    | "track_ban"
    | "track_pick"
    | "condition_pick"
    | "pre_ban"
    | "pick"
    | "post_ban"
    | "";
  round_number: number;
  turn_index: number;
  total_turns: number;
  active_participant_id?: string;
  completed: boolean;
}

export interface DraftSession {
  id: string;
  tournament_id: string;
  match_id?: string;
  draft_scope?: "global" | "per_match" | string;
  draft_mode: "organizer_draft" | "player_draft" | string;
  format_style: "umadrafter" | "standard" | string;
  status: string;
  current_phase:
    | "track_ban"
    | "track_pick"
    | "condition_pick"
    | "pre_ban"
    | "snake_pick"
    | "post_ban"
    | "completed"
    | string;
  include_track_draft?: boolean;
  track_bans_per_team?: number;
  track_pool?: TrackCatalogItem[];
  selected_track?: DraftedTrackCondition;
  pre_bans_per_player: number;
  picks_per_player: number;
  post_bans_per_player: number;
  turn_seconds: number;
  turn_started_at?: string;
  turn_deadline_at?: string;
  paused_remaining_seconds?: number;
  server_now?: string;
  turn_order: DraftTurnEntry[];
  current_turn?: DraftTurn;
  current_round: number;
  current_pick_no: number;
  created_at: string;
}

export interface DraftPick {
  id: string;
  draft_session_id: string;
  pick_number: number;
  round_number: number;
  action_type:
    | "track_ban"
    | "track_pick"
    | "condition_pick"
    | "pre_ban"
    | "pick"
    | "post_ban"
    | string;
  item_category?: "track" | "condition" | "uma" | string;
  participant_id: string;
  team_id?: string;
  participant_name: string;
  target_participant_id?: string;
  picked_item: string;
  umapyoi_chara_id?: number;
  uma_game_id?: number;
  uma_name_en?: string;
  uma_name_jp?: string;
  uma_thumb_img?: string;
  uma_color_main?: string;
  metadata?: Record<string, unknown>;
  picked_by: string;
  notes?: string;
  created_at: string;
}

export interface Stage {
  id: string;
  name: string;
  format_type: string;
  order_index: number;
  status: string;
}

export interface MatchParticipant {
  participant_id: string;
  display_name: string;
  team_name?: string;
  seed_number?: number;
  slot_number: number;
}

export interface Race {
  id: string;
  match_id: string;
  race_number: number;
  title: string;
  track_name: string;
  distance_meters: number;
  surface: string;
  direction?: string;
  ground_condition?: string;
  weather: string;
  season: string;
  status: string;
}

export interface Match {
  id: string;
  stage_id: string;
  round_number: number;
  match_number: number;
  title: string;
  status: string;
  required_races: number;
  winner_participant_id?: string;
  next_match_id?: string;
  scheduled_at?: string;
  participants: MatchParticipant[];
  races: Race[];
}

export interface RaceResultEntry {
  participant_id: string;
  display_name?: string;
  placement: number;
  finish_time?: string;
  bonus_points: number;
  penalty_points: number;
  participation_points: number;
}

export interface RaceResult {
  id: string;
  race_id: string;
  race_title?: string;
  version: number;
  result_status: string;
  verification_status: string;
  evidence_url?: string;
  notes?: string;
  submitted_by: string;
  submitted_by_name?: string;
  submitted_at: string;
  verified_by?: string;
  verification_reason?: string;
  verified_at?: string;
  correction_reason?: string;
  entries: RaceResultEntry[];
}

export interface ScoringConfig {
  id: string;
  team_aggregation: "all_members" | "top_n";
  team_top_n?: number;
  is_locked: boolean;
  active_version: number;
  placement_points: Record<string, number>;
  participation_point: number;
}

export interface Standing {
  standing_type: "individual" | "team";
  participant_id?: string;
  team_id?: string;
  display_name: string;
  rank: number;
  total_points: number;
  races_counted: number;
  first_places: number;
  is_unresolved_tie: boolean;
  updated_at: string;
}

export interface CompetitionSnapshot {
  draft_session?: DraftSession;
  draft_sessions?: DraftSession[];
  draft_picks: DraftPick[];
  stages: Stage[];
  matches: Match[];
  results?: RaceResult[];
  scoring_config?: ScoringConfig;
  individual_standings: Standing[];
  team_standings: Standing[];
}

export async function getPublicCompetition(slug: string): Promise<CompetitionSnapshot> {
  const res = await apiFetch<ApiSuccessEnvelope<CompetitionSnapshot>>(
    `/api/v1/public/tournaments/${encodeURIComponent(slug)}/competition`,
  );
  return res.data.data;
}

export async function getOrgCompetition(
  orgId: string,
  tournamentId: string,
): Promise<CompetitionSnapshot> {
  const res = await apiFetch<ApiSuccessEnvelope<CompetitionSnapshot>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/competition`,
  );
  return res.data.data;
}

export async function listUmapyoiCharacters(
  query = "",
): Promise<{ source: string; total: number; characters: UmapyoiCharacter[] }> {
  const qs = query.trim() ? `?q=${encodeURIComponent(query.trim())}` : "";
  const res = await apiFetch<
    ApiSuccessEnvelope<{ source: string; total: number; characters: UmapyoiCharacter[] }>
  >(`/api/v1/public/umapyoi/characters${qs}`);
  return res.data.data;
}

export async function listUmaMusumeTracks(): Promise<TrackCatalogItem[]> {
  const res = await apiFetch<ApiSuccessEnvelope<TrackCatalogItem[]>>(
    "/api/v1/public/umamusume/tracks",
  );
  return res.data.data;
}

export async function startDraftSession(
  orgId: string,
  tournamentId: string,
  input?: {
    match_id?: string;
    draft_scope?: "per_match" | "global";
    format_style?: "umadrafter" | "standard";
    include_track_draft?: boolean;
    track_bans_per_team?: number;
    track_pool?: TrackCatalogItem[];
    pre_bans_per_player?: number;
    picks_per_player?: number;
    post_bans_per_player?: number;
    turn_seconds?: number;
  },
): Promise<DraftSession> {
  const res = await apiFetch<ApiSuccessEnvelope<DraftSession>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/draft/start`,
    { method: "POST", body: input ? JSON.stringify(input) : undefined },
  );
  return res.data.data;
}

export async function pauseDraftSession(
  orgId: string,
  tournamentId: string,
): Promise<DraftSession> {
  const res = await apiFetch<ApiSuccessEnvelope<DraftSession>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/draft/pause`,
    { method: "POST" },
  );
  return res.data.data;
}

export async function resumeDraftSession(
  orgId: string,
  tournamentId: string,
): Promise<DraftSession> {
  const res = await apiFetch<ApiSuccessEnvelope<DraftSession>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/draft/resume`,
    { method: "POST" },
  );
  return res.data.data;
}

export async function resetDraftSession(
  orgId: string,
  tournamentId: string,
): Promise<void> {
  await apiFetch(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/draft/reset`,
    { method: "POST" },
  );
}

export async function autoPickDraftTurn(
  orgId: string,
  tournamentId: string,
): Promise<DraftPick> {
  const res = await apiFetch<ApiSuccessEnvelope<DraftPick>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/draft/auto-pick`,
    { method: "POST" },
  );
  return res.data.data;
}

export async function generateRoundRobin(
  orgId: string,
  tournamentId: string,
  input: { stage_name: string; races_per_match: number },
): Promise<Stage> {
  const res = await apiFetch<ApiSuccessEnvelope<Stage>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/stages/round-robin`,
    { method: "POST", body: JSON.stringify(input) },
  );
  return res.data.data;
}

export async function generatePointsLeague(
  orgId: string,
  tournamentId: string,
  input: { stage_name: string; rounds_count: number; races_per_round: number },
): Promise<Stage> {
  const res = await apiFetch<ApiSuccessEnvelope<Stage>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/stages/points-league`,
    { method: "POST", body: JSON.stringify(input) },
  );
  return res.data.data;
}

export async function scheduleMatch(
  orgId: string,
  tournamentId: string,
  matchId: string,
  scheduledAt: string | null,
): Promise<Match> {
  const res = await apiFetch<ApiSuccessEnvelope<Match>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/matches/${matchId}/schedule`,
    { method: "PATCH", body: JSON.stringify({ scheduled_at: scheduledAt }) },
  );
  return res.data.data;
}

export interface DraftActionPayload {
  draft_session_id?: string;
  match_id?: string;
  participant_id?: string;
  target_participant_id?: string;
  action_type?:
    | "track_ban"
    | "track_pick"
    | "condition_pick"
    | "pre_ban"
    | "pick"
    | "post_ban";
  item_category?: "track" | "condition" | "uma";
  picked_item?: string;
  umapyoi_chara_id?: number;
  uma_game_id?: number;
  uma_name_en?: string;
  uma_name_jp?: string;
  uma_thumb_img?: string;
  uma_color_main?: string;
  metadata?: Record<string, unknown>;
  notes?: string;
}

export async function recordDraftPick(
  orgId: string,
  tournamentId: string,
  input: DraftActionPayload,
): Promise<DraftPick> {
  const res = await apiFetch<ApiSuccessEnvelope<DraftPick>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/draft/picks`,
    { method: "POST", body: JSON.stringify(input) },
  );
  return res.data.data;
}

export async function submitTournamentDraftAction(
  tournamentId: string,
  input: DraftActionPayload,
): Promise<DraftPick> {
  const res = await apiFetch<ApiSuccessEnvelope<DraftPick>>(
    `/api/v1/tournaments/${tournamentId}/draft/actions`,
    { method: "POST", body: JSON.stringify(input) },
  );
  return res.data.data;
}

export async function undoLastDraftPick(
  orgId: string,
  tournamentId: string,
): Promise<void> {
  await apiFetch<ApiSuccessEnvelope<{ status: string }>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/draft/undo`,
    { method: "POST" },
  );
}

export async function completeDraftSession(
  orgId: string,
  tournamentId: string,
): Promise<DraftSession> {
  const res = await apiFetch<ApiSuccessEnvelope<DraftSession>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/draft/complete`,
    { method: "POST" },
  );
  return res.data.data;
}

export async function generateSingleElimination(
  orgId: string,
  tournamentId: string,
  input: { stage_name: string; races_per_match: number },
): Promise<Stage> {
  const res = await apiFetch<ApiSuccessEnvelope<Stage>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/stages/single-elimination`,
    { method: "POST", body: JSON.stringify(input) },
  );
  return res.data.data;
}

export async function addRaceToMatch(
  orgId: string,
  tournamentId: string,
  matchId: string,
  input: {
    title?: string;
    track_name: string;
    distance_meters: number;
    surface: string;
    weather: string;
    season: string;
  },
): Promise<Race> {
  const res = await apiFetch<ApiSuccessEnvelope<Race>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/matches/${matchId}/races`,
    { method: "POST", body: JSON.stringify(input) },
  );
  return res.data.data;
}

export async function submitRaceResult(
  orgId: string,
  tournamentId: string,
  raceId: string,
  input: { evidence_url: string; notes?: string; entries: RaceResultEntry[] },
): Promise<RaceResult> {
  const res = await apiFetch<ApiSuccessEnvelope<RaceResult>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/races/${raceId}/results`,
    { method: "POST", body: JSON.stringify(input) },
  );
  return res.data.data;
}

export async function verifyRaceResult(
  orgId: string,
  tournamentId: string,
  resultId: string,
  input: { decision: "approved" | "rejected"; reason: string },
): Promise<RaceResult> {
  const res = await apiFetch<ApiSuccessEnvelope<RaceResult>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/results/${resultId}/verify`,
    { method: "POST", body: JSON.stringify(input) },
  );
  return res.data.data;
}

export async function correctRaceResult(
  orgId: string,
  tournamentId: string,
  resultId: string,
  input: {
    correction_reason: string;
    evidence_url: string;
    entries: RaceResultEntry[];
  },
): Promise<{ result: RaceResult; advancement_impact_warning: boolean }> {
  const res = await apiFetch<
    ApiSuccessEnvelope<{ result: RaceResult; advancement_impact_warning: boolean }>
  >(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/results/${resultId}/correct`,
    { method: "POST", body: JSON.stringify(input) },
  );
  return res.data.data;
}

export async function upsertScoringConfig(
  orgId: string,
  tournamentId: string,
  input: {
    team_aggregation: "all_members" | "top_n";
    team_top_n?: number;
    placement_points: Record<string, number>;
    participation_point: number;
    reason: string;
  },
): Promise<ScoringConfig> {
  const res = await apiFetch<ApiSuccessEnvelope<ScoringConfig>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/scoring`,
    { method: "PUT", body: JSON.stringify(input) },
  );
  return res.data.data;
}

export async function updateRace(
  orgId: string,
  tournamentId: string,
  raceId: string,
  input: {
    title?: string;
    track_name?: string;
    distance_meters?: number;
    surface?: string;
    weather?: string;
    season?: string;
    status?: string;
  },
): Promise<Race> {
  const res = await apiFetch<ApiSuccessEnvelope<Race>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/races/${raceId}`,
    { method: "PATCH", body: JSON.stringify(input) },
  );
  return res.data.data;
}

export async function deleteRace(
  orgId: string,
  tournamentId: string,
  raceId: string,
): Promise<void> {
  await apiFetch(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/races/${raceId}`,
    { method: "DELETE" },
  );
}

export async function resolveStandingsTie(
  orgId: string,
  tournamentId: string,
  input: { participant_id: string; resolved_rank: number; reason: string },
): Promise<Standing> {
  const res = await apiFetch<ApiSuccessEnvelope<Standing>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/standings/resolve-tie`,
    { method: "POST", body: JSON.stringify(input) },
  );
  return res.data.data;
}

/**
 * Connects to the public tournament WebSocket stream with automatic reconnect
 * and invokes onUpdate so the caller can resync authoritative state via REST.
 */
export function subscribeTournamentWS(
  slug: string,
  onUpdate: (eventType: string) => void,
  onStatus?: (connected: boolean) => void,
): () => void {
  if (typeof window === "undefined") return () => {};

  let closed = false;
  let ws: WebSocket | null = null;
  let timer: ReturnType<typeof setTimeout> | null = null;
  let lastVersion = 0;

  const apiBase = resolveApiBaseUrl();
  const wsOrigin = (
    process.env.NEXT_PUBLIC_WS_BASE_URL ||
    apiBase ||
    window.location.origin
  )
    .trim()
    .replace(/\/+$/, "")
    .replace(/^http/, "ws");
  const wsUrl = `${wsOrigin}/ws/v1/public/tournaments/${encodeURIComponent(slug)}`;

  function connect() {
    if (closed) return;
    try {
      ws = new WebSocket(wsUrl);
      ws.onopen = () => {
        onStatus?.(true);
        if (lastVersion > 0) {
          // Resync from REST after reconnect per REALTIME_ARCHITECTURE.md.
          onUpdate("resync");
        }
      };
      ws.onmessage = (evt) => {
        try {
          const msg = JSON.parse(String(evt.data)) as {
            type?: string;
            version?: number;
          };
          if (typeof msg.version === "number" && msg.version <= lastVersion) {
            return;
          }
          if (typeof msg.version === "number") {
            lastVersion = msg.version;
          }
          onUpdate(msg.type || "updated");
        } catch {
          onUpdate("updated");
        }
      };
      ws.onclose = () => {
        onStatus?.(false);
        if (!closed) {
          timer = setTimeout(connect, 3000);
        }
      };
      ws.onerror = () => {
        ws?.close();
      };
    } catch {
      onStatus?.(false);
    }
  }

  connect();

  return () => {
    closed = true;
    if (timer) clearTimeout(timer);
    ws?.close();
  };
}
