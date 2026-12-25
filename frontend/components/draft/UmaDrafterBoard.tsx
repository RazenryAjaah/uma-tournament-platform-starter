"use client";

import Link from "next/link";
import { useEffect, useMemo, useRef, useState } from "react";
import {
  AlertCircleIcon,
  BanIcon,
  CheckCircle2Icon,
  ClockIcon,
  CloudSunIcon,
  ExternalLinkIcon,
  FastForwardIcon,
  FlagIcon,
  PauseIcon,
  PlayIcon,
  RotateCcwIcon,
  SearchIcon,
  SparklesIcon,
  Trash2Icon,
  UsersIcon,
  Volume2Icon,
  VolumeXIcon,
} from "lucide-react";

import { playAlertChime, useToast } from "@/components/providers/ToastProvider";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { ConfirmActionDialog } from "@/components/ui/confirm-dialog";
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui/empty";
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { Spinner } from "@/components/ui/spinner";
import {
  autoPickDraftTurn,
  completeDraftSession,
  listUmaMusumeTracks,
  listUmapyoiCharacters,
  pauseDraftSession,
  recordDraftPick,
  resetDraftSession,
  resumeDraftSession,
  startDraftSession,
  submitTournamentDraftAction,
  undoLastDraftPick,
  type DraftPick,
  type DraftSession,
  type Match,
  type TrackCatalogItem,
  type UmapyoiCharacter,
} from "@/lib/api/competition";

export interface UmaDrafterBoardProps {
  tournamentId: string;
  tournamentSlug?: string;
  orgId?: string;
  draftMode: string;
  draftScope?: "per_match" | "global" | string;
  draftSession?: DraftSession;
  draftSessions?: DraftSession[];
  matches?: Match[];
  initialMatchId?: string;
  draftPicks: DraftPick[];
  /** Signed-in user's participant ID (for player_draft turns). */
  myParticipantId?: string;
  /** Signed-in user's platform user ID (fallback match against turn_order.user_id). */
  myUserId?: string;
  /** True when viewer holds tournament.ops permission (can start, pause, resume, undo, reset, override, complete). */
  isOrganizer?: boolean;
  /** Called after any draft mutation so parent can refresh authoritative state. */
  onMutated: () => Promise<void>;
}

const PHASE_STEPS = [
  { key: "pre_ban", label: "1. Pre-Ban" },
  { key: "snake_pick", label: "2. Snake Pick" },
  { key: "post_ban", label: "3. Post-Ban" },
  { key: "completed", label: "4. Locked" },
];

const TEAM_TRACK_PHASE_STEPS = [
  { key: "track_ban", label: "1. Ban Track" },
  { key: "track_pick", label: "2. Pick Track" },
  { key: "condition_pick", label: "3. Kondisi Race" },
  { key: "pre_ban", label: "4. Pre-Ban Uma" },
  { key: "snake_pick", label: "5. Snake Pick" },
  { key: "post_ban", label: "6. Post-Ban" },
  { key: "completed", label: "Locked" },
];

function formatClock(sec: number): string {
  const safe = Math.max(0, Math.floor(sec));
  const m = Math.floor(safe / 60);
  const s = safe % 60;
  return `${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
}

function CharacterAvatar({
  src,
  name,
  sizeClass = "size-12",
  grayscale = false,
}: {
  src?: string;
  name: string;
  sizeClass?: string;
  grayscale?: boolean;
}) {
  const [broken, setBroken] = useState(false);
  if (!src || broken) {
    return (
      <div
        className={`flex ${sizeClass} shrink-0 items-center justify-center rounded-full border bg-muted text-xs font-bold uppercase`}
      >
        {name.slice(0, 2)}
      </div>
    );
  }
  return (
    <img
      src={src}
      alt={name}
      loading="lazy"
      onError={() => setBroken(true)}
      className={`${sizeClass} shrink-0 rounded-full border object-cover ${
        grayscale ? "grayscale" : ""
      }`}
    />
  );
}

export function UmaDrafterBoard({
  tournamentId,
  tournamentSlug,
  orgId,
  draftMode,
  draftScope = "per_match",
  draftSession: propDraftSession,
  draftSessions = [],
  matches = [],
  initialMatchId = "",
  draftPicks: allDraftPicks,
  myParticipantId,
  myUserId,
  isOrganizer = false,
  onMutated,
}: UmaDrafterBoardProps) {
  const { pushToast } = useToast();
  const [characters, setCharacters] = useState<UmapyoiCharacter[]>([]);
  const [trackCatalog, setTrackCatalog] = useState<TrackCatalogItem[]>([]);
  const [catalogSource, setCatalogSource] = useState<string>("");
  const [catalogLoading, setCatalogLoading] = useState(true);
  const [search, setSearch] = useState("");
  const [trackSurfaceFilter, setTrackSurfaceFilter] = useState<"all" | "turf" | "dirt">("all");
  const [selectedChar, setSelectedChar] = useState<UmapyoiCharacter | null>(null);
  const [condSeason, setCondSeason] = useState("spring");
  const [condWeather, setCondWeather] = useState("sunny");
  const [condGround, setCondGround] = useState("firm");
  const [notes, setNotes] = useState("");
  const [soundEnabled, setSoundEnabled] = useState(true);
  const [confirmOp, setConfirmOp] = useState<"reset" | "complete" | "autopick" | null>(null);

  // Per-Match vs Global session selector
  const [selectedMatchId, setSelectedMatchId] = useState<string>(initialMatchId);
  const availableSessions = useMemo(() => {
    if (draftSessions.length > 0) return draftSessions;
    return propDraftSession ? [propDraftSession] : [];
  }, [draftSessions, propDraftSession]);

  const draftSession = useMemo(() => {
    if (selectedMatchId) {
      const byMatch = availableSessions.find((s) => s.match_id === selectedMatchId);
      if (byMatch) return byMatch;
      // When user explicitly selected a match that doesn't have a draft session yet, show setup for that match!
      return undefined;
    }
    return availableSessions.find((s) => !s.match_id) ?? availableSessions[0] ?? propDraftSession;
  }, [availableSessions, propDraftSession, selectedMatchId]);

  const draftPicks = useMemo(() => {
    if (!draftSession) return [];
    return allDraftPicks.filter((p) => p.draft_session_id === draftSession.id);
  }, [allDraftPicks, draftSession]);

  // Organizer setup state
  const [includeTrackDraft, setIncludeTrackDraft] = useState(true);
  const [trackBansCount, setTrackBansCount] = useState("1");
  const [preBansCount, setPreBansCount] = useState("1");
  const [picksCount, setPicksCount] = useState("3");
  const [postBansCount, setPostBansCount] = useState("0");
  const [turnSecondsInput, setTurnSecondsInput] = useState("60");

  // Live countdown timer state
  const [remainingSec, setRemainingSec] = useState<number | null>(null);
  const lastTurnKeyRef = useRef<string>("");
  const warnedAtRef = useRef<number | null>(null);

  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    setCatalogLoading(true);
    Promise.all([
      listUmapyoiCharacters("").catch(() => ({ characters: [] as UmapyoiCharacter[], source: "" })),
      listUmaMusumeTracks().catch(() => [] as TrackCatalogItem[]),
    ])
      .then(([umaRes, tracks]) => {
        if (!active) return;
        setCharacters(umaRes.characters);
        setCatalogSource(umaRes.source);
        setTrackCatalog(tracks);
      })
      .finally(() => {
        if (active) setCatalogLoading(false);
      });
    return () => {
      active = false;
    };
  }, []);

  const currentTurn = draftSession?.current_turn;
  const activeParticipantId = currentTurn?.active_participant_id ?? "";
  const activeParticipant = draftSession?.turn_order.find(
    (t) => t.participant_id === activeParticipantId,
  );

  const isMyTurn =
    draftSession?.status === "in_progress" &&
    draftSession?.draft_mode === "player_draft" &&
    !currentTurn?.completed &&
    Boolean(activeParticipant) &&
    ((Boolean(myParticipantId) &&
      activeParticipant?.participant_id === myParticipantId) ||
      (Boolean(myUserId) && activeParticipant?.user_id === myUserId));

  const canActNow =
    draftSession?.status === "in_progress" &&
    !currentTurn?.completed &&
    Boolean(activeParticipant) &&
    (isOrganizer || isMyTurn);

  // Clear stale selection whenever phase or turn changes.
  const turnKey = `${draftSession?.id ?? ""}:${currentTurn?.turn_index ?? 0}:${draftSession?.status ?? ""}`;
  useEffect(() => {
    if (turnKey === lastTurnKeyRef.current) return;
    lastTurnKeyRef.current = turnKey;
    setSelectedChar(null);
    warnedAtRef.current = null;

    if (isMyTurn && currentTurn) {
      if (soundEnabled) playAlertChime("turn");
      pushToast({
        title: "Your Turn in UmaDrafter!",
        description: `Select your ${currentTurn.action_type.replace(/_/g, " ")} before the timer expires.`,
        variant: "success",
      });
    }
  }, [turnKey, isMyTurn, currentTurn, soundEnabled, pushToast]);

  // Synchronized turn countdown timer (accounts for server_now clock offset & pause state).
  useEffect(() => {
    if (!draftSession || draftSession.status === "completed") {
      setRemainingSec(null);
      return;
    }
    if (draftSession.status === "paused") {
      setRemainingSec(
        draftSession.paused_remaining_seconds ?? draftSession.turn_seconds ?? 60,
      );
      return;
    }
    if (!draftSession.turn_deadline_at) {
      setRemainingSec(null);
      return;
    }

    const serverNowMs = draftSession.server_now
      ? new Date(draftSession.server_now).getTime()
      : Date.now();
    const skewMs = Date.now() - serverNowMs;
    const deadlineMs = new Date(draftSession.turn_deadline_at).getTime() + skewMs;

    const tick = () => {
      const left = Math.max(0, Math.ceil((deadlineMs - Date.now()) / 1000));
      setRemainingSec(left);
      if (
        soundEnabled &&
        (left === 10 || left === 5) &&
        warnedAtRef.current !== left
      ) {
        warnedAtRef.current = left;
        playAlertChime("warning");
      }
    };
    tick();
    const id = setInterval(tick, 500);
    return () => clearInterval(id);
  }, [
    draftSession?.status,
    draftSession?.turn_deadline_at,
    draftSession?.paused_remaining_seconds,
    draftSession?.server_now,
    draftSession?.turn_seconds,
    soundEnabled,
  ]);

  const {
    bannedTrackLabels,
    pickedTrackLabel,
    preBannedNames,
    pickedNames,
    postBannedNames,
    pickedByParticipant,
  } = useMemo(() => {
    const tBanned = new Set<string>();
    let tPicked = "";
    const pre = new Set<string>();
    const picked = new Set<string>();
    const post = new Set<string>();
    const byPart = new Map<
      string,
      { preBans: DraftPick[]; picks: DraftPick[]; postBansMade: DraftPick[] }
    >();

    for (const p of draftPicks) {
      if (p.action_type === "track_ban") {
        tBanned.add(p.picked_item.toLowerCase());
        continue;
      }
      if (p.action_type === "track_pick") {
        tPicked = p.picked_item;
        continue;
      }
      if (p.action_type === "condition_pick") {
        continue;
      }
      const key = (p.uma_name_en || p.picked_item).toLowerCase();
      if (!byPart.has(p.participant_id)) {
        byPart.set(p.participant_id, {
          preBans: [],
          picks: [],
          postBansMade: [],
        });
      }
      const bucket = byPart.get(p.participant_id)!;
      if (p.action_type === "pre_ban") {
        pre.add(key);
        bucket.preBans.push(p);
      } else if (p.action_type === "post_ban") {
        post.add(key);
        bucket.postBansMade.push(p);
      } else {
        picked.add(key);
        bucket.picks.push(p);
      }
    }
    return {
      bannedTrackLabels: tBanned,
      pickedTrackLabel: tPicked,
      preBannedNames: pre,
      pickedNames: picked,
      postBannedNames: post,
      pickedByParticipant: byPart,
    };
  }, [draftPicks]);

  const effectiveTrackPool = useMemo(() => {
    const base =
      draftSession?.track_pool && draftSession.track_pool.length > 0
        ? draftSession.track_pool
        : trackCatalog;
    if (trackSurfaceFilter === "all") return base;
    return base.filter((t) => t.surface.toLowerCase() === trackSurfaceFilter);
  }, [draftSession?.track_pool, trackCatalog, trackSurfaceFilter]);

  const filteredCharacters = useMemo(() => {
    const q = search.trim().toLowerCase();
    if (!q) return characters;
    return characters.filter(
      (c) =>
        c.name_en.toLowerCase().includes(q) ||
        c.name_jp.toLowerCase().includes(q) ||
        String(c.game_id).includes(q),
    );
  }, [characters, search]);

  const postBanCandidates = useMemo(() => {
    if (currentTurn?.action_type !== "post_ban") return [];
    return draftPicks.filter((p) => {
      if (p.action_type !== "pick") return false;
      const key = (p.uma_name_en || p.picked_item).toLowerCase();
      if (postBannedNames.has(key)) return false;
      if (
        (draftSession?.turn_order.length ?? 0) > 1 &&
        p.participant_id === activeParticipantId
      ) {
        return false;
      }
      return true;
    });
  }, [currentTurn, draftPicks, postBannedNames, draftSession, activeParticipantId]);

  async function runDraftOp(key: string, fn: () => Promise<string>) {
    setBusy(key);
    setError(null);
    try {
      const msg = await fn();
      if (soundEnabled) playAlertChime("confirm");
      pushToast({ title: "UmaDrafter", description: msg, variant: "success" });
      await onMutated();
    } catch (err) {
      const message = err instanceof Error ? err.message : "Draft operation failed.";
      setError(message);
      pushToast({ title: "Draft Action Blocked", description: message, variant: "error" });
    } finally {
      setBusy(null);
    }
  }

  async function handleSubmitTrackAction(track: TrackCatalogItem) {
    if (!draftSession || !currentTurn) return;
    await runDraftOp("track-action", async () => {
      const actionType = (currentTurn.action_type || "track_pick") as
        | "track_ban"
        | "track_pick";
      const payload = {
        draft_session_id: draftSession.id,
        match_id: draftSession.match_id,
        participant_id: activeParticipantId || undefined,
        action_type: actionType,
        item_category: "track" as const,
        picked_item: track.label,
        metadata: {
          track_id: track.id,
          track_name: track.track_name,
          distance_meters: track.distance_meters,
          distance_type: track.distance_type,
          surface: track.surface,
          direction: track.direction,
        },
        notes,
      };
      if (isOrganizer && orgId) {
        await recordDraftPick(orgId, tournamentId, payload);
      } else {
        await submitTournamentDraftAction(tournamentId, payload);
      }
      setNotes("");
      return `${actionType === "track_ban" ? "Banned Track" : "Locked Track"}: ${track.label}`;
    });
  }

  async function handleSubmitConditionAction() {
    if (!draftSession || !currentTurn) return;
    await runDraftOp("cond-action", async () => {
      const label = `${condSeason.toUpperCase()} · ${condWeather.toUpperCase()} · ${condGround.toUpperCase()}`;
      const payload = {
        draft_session_id: draftSession.id,
        match_id: draftSession.match_id,
        participant_id: activeParticipantId || undefined,
        action_type: "condition_pick" as const,
        item_category: "condition" as const,
        picked_item: label,
        metadata: {
          season: condSeason,
          weather: condWeather,
          ground_condition: condGround,
        },
        notes,
      };
      if (isOrganizer && orgId) {
        await recordDraftPick(orgId, tournamentId, payload);
      } else {
        await submitTournamentDraftAction(tournamentId, payload);
      }
      setNotes("");
      return `Kondisi race dikunci: ${label}`;
    });
  }

  async function handleSubmitAction(
    charToUse: UmapyoiCharacter | null,
    postBanPick?: DraftPick,
  ) {
    if (!draftSession || !currentTurn) return;
    await runDraftOp("action", async () => {
      const payload = postBanPick
        ? {
            draft_session_id: draftSession.id,
            match_id: draftSession.match_id,
            participant_id: activeParticipantId || undefined,
            target_participant_id: postBanPick.participant_id,
            action_type: "post_ban" as const,
            picked_item: postBanPick.uma_name_en || postBanPick.picked_item,
            umapyoi_chara_id: postBanPick.umapyoi_chara_id,
            uma_game_id: postBanPick.uma_game_id,
            uma_name_en: postBanPick.uma_name_en || postBanPick.picked_item,
            uma_name_jp: postBanPick.uma_name_jp,
            uma_thumb_img: postBanPick.uma_thumb_img,
            uma_color_main: postBanPick.uma_color_main,
            notes,
          }
        : {
            draft_session_id: draftSession.id,
            match_id: draftSession.match_id,
            participant_id: activeParticipantId || undefined,
            action_type: (currentTurn.action_type || "pick") as
              | "pre_ban"
              | "pick"
              | "post_ban",
            picked_item: charToUse?.name_en ?? "",
            umapyoi_chara_id: charToUse?.id,
            uma_game_id: charToUse?.game_id,
            uma_name_en: charToUse?.name_en,
            uma_name_jp: charToUse?.name_jp,
            uma_thumb_img: charToUse?.thumb_img,
            uma_color_main: charToUse?.color_main,
            notes,
          };

      if (isOrganizer && orgId) {
        await recordDraftPick(orgId, tournamentId, payload);
      } else {
        await submitTournamentDraftAction(tournamentId, payload);
      }
      setSelectedChar(null);
      setSearch("");
      setNotes("");
      return `${payload.action_type === "pick" ? "Picked" : "Banned"} ${payload.picked_item}.`;
    });
  }

  const timerPct =
    draftSession && remainingSec !== null
      ? Math.min(100, Math.round((remainingSec / Math.max(1, draftSession.turn_seconds)) * 100))
      : 0;
  const isTimerExpired = remainingSec === 0 && draftSession?.status === "in_progress";
  const isTimerCritical = remainingSec !== null && remainingSec <= 10 && draftSession?.status === "in_progress";

  return (
    <div className="flex flex-col gap-5 pb-20">
      {error ? (
        <Alert variant="destructive">
          <AlertCircleIcon aria-hidden="true" />
          <AlertTitle>Draft Error</AlertTitle>
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      ) : null}

      {/* Top Official UmaDrafter Broadcast Header */}
      <Card className="border-emerald-500/25 bg-gradient-to-br from-slate-950 via-card to-emerald-950/20">
        <CardHeader>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex flex-col gap-1">
              <div className="flex flex-wrap items-center gap-2">
                <CardTitle className="flex items-center gap-2 text-lg">
                  <SparklesIcon className="size-4 text-emerald-400" aria-hidden="true" />
                  Official UmaDrafter Board
                </CardTitle>
                <Badge variant="outline" className="capitalize">
                  {draftMode.replace(/_/g, " ")}
                </Badge>
                {catalogSource ? (
                  <Badge variant="secondary" className="font-mono text-[11px]">
                    Umapyoi: {characters.length} Umas
                  </Badge>
                ) : null}
              </div>
              <CardDescription>
                Team Draft Pipeline: Ban/Pick Track &amp; Kondisi Race &rarr; Pre-Ban Uma &rarr;
                Snake Pick Uma (real-time WebSocket &amp; synchronized timer).
              </CardDescription>
            </div>

            <div className="flex flex-wrap items-center gap-2">
              <Button
                variant="ghost"
                size="sm"
                onClick={() => setSoundEnabled((prev) => !prev)}
                aria-label={soundEnabled ? "Mute draft sound" : "Enable draft sound"}
              >
                {soundEnabled ? (
                  <Volume2Icon data-icon="inline-start" aria-hidden="true" />
                ) : (
                  <VolumeXIcon data-icon="inline-start" aria-hidden="true" />
                )}
                {soundEnabled ? "Sound On" : "Muted"}
              </Button>

              {tournamentSlug ? (
                <Button
                  variant="outline"
                  size="sm"
                  render={<Link href={`/t/${tournamentSlug}/draft`} />}
                >
                  Live Draft Room
                  <ExternalLinkIcon data-icon="inline-end" aria-hidden="true" />
                </Button>
              ) : null}

              {isOrganizer && orgId && draftSession ? (
                <>
                  {draftSession.status === "in_progress" ? (
                    <Button
                      variant="outline"
                      size="sm"
                      disabled={busy !== null}
                      onClick={() =>
                        void runDraftOp("pause", async () => {
                          await pauseDraftSession(orgId, tournamentId);
                          return "Draft timer paused.";
                        })
                      }
                    >
                      <PauseIcon data-icon="inline-start" aria-hidden="true" />
                      Pause
                    </Button>
                  ) : draftSession.status === "paused" ? (
                    <Button
                      size="sm"
                      disabled={busy !== null}
                      onClick={() =>
                        void runDraftOp("resume", async () => {
                          await resumeDraftSession(orgId, tournamentId);
                          return "Draft timer resumed.";
                        })
                      }
                    >
                      <PlayIcon data-icon="inline-start" aria-hidden="true" />
                      Resume
                    </Button>
                  ) : null}

                  {draftSession.status === "in_progress" && !currentTurn?.completed ? (
                    <Button
                      variant={isTimerExpired ? "destructive" : "outline"}
                      size="sm"
                      disabled={busy !== null}
                      onClick={() => setConfirmOp("autopick")}
                    >
                      <FastForwardIcon data-icon="inline-start" aria-hidden="true" />
                      Auto-Pick
                    </Button>
                  ) : null}

                  <Button
                    variant="outline"
                    size="sm"
                    disabled={busy !== null || draftPicks.length === 0}
                    onClick={() =>
                      void runDraftOp("undo", async () => {
                        await undoLastDraftPick(orgId, tournamentId);
                        return "Last draft action undone.";
                      })
                    }
                  >
                    <RotateCcwIcon data-icon="inline-start" aria-hidden="true" />
                    Undo
                  </Button>

                  {draftSession.status !== "completed" ? (
                    <Button
                      variant="secondary"
                      size="sm"
                      disabled={busy !== null}
                      onClick={() => setConfirmOp("complete")}
                    >
                      Lock Draft
                    </Button>
                  ) : null}

                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={busy !== null}
                    onClick={() => setConfirmOp("reset")}
                  >
                    <Trash2Icon data-icon="inline-start" aria-hidden="true" />
                    Reset
                  </Button>
                </>
              ) : null}
            </div>
          </div>
        </CardHeader>

        <CardContent className="flex flex-col gap-4">
          {/* Per-Match / Global Draft Session Selector */}
          {matches.length > 0 ? (
            <div className="flex flex-wrap items-center gap-2 rounded-xl border border-border/70 bg-background/50 p-2.5 text-xs">
              <span className="font-semibold text-muted-foreground">Ruang Draft:</span>
              <button
                type="button"
                onClick={() => setSelectedMatchId("")}
                className={`rounded-md px-2.5 py-1 font-medium transition-colors ${
                  selectedMatchId === ""
                    ? "bg-emerald-500/20 text-emerald-300"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                Global Turnamen (Semua Tim)
              </button>
              {matches
                .filter((m) => m.participants.length >= 2)
                .map((m) => {
                  const hasSession = availableSessions.some((s) => s.match_id === m.id);
                  const teamLabels = m.participants
                    .map((p) => p.team_name || p.display_name)
                    .join(" vs ");
                  return (
                    <button
                      key={m.id}
                      type="button"
                      onClick={() => setSelectedMatchId(m.id)}
                      className={`rounded-md px-2.5 py-1 font-medium transition-colors ${
                        selectedMatchId === m.id
                          ? "bg-cyan-500/20 text-cyan-200"
                          : "text-muted-foreground hover:text-foreground"
                      }`}
                    >
                      {m.title}: {teamLabels}
                      {hasSession ? " ●" : ""}
                    </button>
                  );
                })}
            </div>
          ) : null}

          {!draftSession ? (
            isOrganizer && orgId ? (
              <div className="flex flex-col gap-4 rounded-xl border border-dashed p-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="text-sm font-medium">
                    Konfigurasi Team Draft{" "}
                    {selectedMatchId ? "(Per-Match 2 Tim)" : "(Global Semua Tim)"}
                  </div>
                  <label className="inline-flex cursor-pointer items-center gap-2 text-xs text-muted-foreground">
                    <input
                      type="checkbox"
                      checked={includeTrackDraft}
                      onChange={(e) => setIncludeTrackDraft(e.target.checked)}
                      className="size-4 accent-emerald-500"
                    />
                    Sertakan Fase Draft Track &amp; Kondisi Race
                  </label>
                </div>
                <div className="grid grid-cols-2 gap-3 sm:grid-cols-5">
                  {includeTrackDraft ? (
                    <Field>
                      <FieldLabel htmlFor="ud-tbans">Ban Track / Tim</FieldLabel>
                      <Input
                        id="ud-tbans"
                        type="number"
                        min={0}
                        max={5}
                        value={trackBansCount}
                        onChange={(e) => setTrackBansCount(e.target.value)}
                      />
                    </Field>
                  ) : null}
                  <Field>
                    <FieldLabel htmlFor="ud-pre">Pre-Ban Uma / Tim</FieldLabel>
                    <Input
                      id="ud-pre"
                      type="number"
                      min={0}
                      max={10}
                      value={preBansCount}
                      onChange={(e) => setPreBansCount(e.target.value)}
                    />
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="ud-picks">Snake Pick Uma / Tim</FieldLabel>
                    <Input
                      id="ud-picks"
                      type="number"
                      min={1}
                      max={15}
                      value={picksCount}
                      onChange={(e) => setPicksCount(e.target.value)}
                    />
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="ud-post">Post-Ban Uma / Tim</FieldLabel>
                    <Input
                      id="ud-post"
                      type="number"
                      min={0}
                      max={10}
                      value={postBansCount}
                      onChange={(e) => setPostBansCount(e.target.value)}
                    />
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="ud-sec">Timer / Giliran (dtk)</FieldLabel>
                    <Input
                      id="ud-sec"
                      type="number"
                      min={10}
                      max={600}
                      value={turnSecondsInput}
                      onChange={(e) => setTurnSecondsInput(e.target.value)}
                    />
                  </Field>
                </div>
                <div>
                  <Button
                    disabled={busy !== null}
                    onClick={() =>
                      void runDraftOp("start", async () => {
                        await startDraftSession(orgId, tournamentId, {
                          match_id: selectedMatchId || undefined,
                          draft_scope: selectedMatchId
                            ? "per_match"
                            : (draftScope === "global" ? "global" : "global"),
                          format_style: "umadrafter",
                          include_track_draft: includeTrackDraft,
                          track_bans_per_team: includeTrackDraft ? Number(trackBansCount) || 0 : 0,
                          pre_bans_per_player: Number(preBansCount) || 0,
                          picks_per_player: Math.max(1, Number(picksCount) || 3),
                          post_bans_per_player: Number(postBansCount) || 0,
                          turn_seconds: Math.max(10, Number(turnSecondsInput) || 60),
                        });
                        return "Team Draft (Track -> Kondisi -> Uma) dimulai!";
                      })
                    }
                  >
                    {busy === "start" ? (
                      <Spinner data-icon="inline-start" />
                    ) : (
                      <PlayIcon data-icon="inline-start" aria-hidden="true" />
                    )}
                    Mulai Sesi Draft Tim
                  </Button>
                </div>
              </div>
            ) : (
              <Empty>
                <EmptyHeader>
                  <EmptyMedia variant="icon">
                    <SparklesIcon aria-hidden="true" />
                  </EmptyMedia>
                  <EmptyTitle>Sesi Draft belum dimulai</EmptyTitle>
                  <EmptyDescription>
                    Tunggu panitia memulai ruang Draft Tim. Anda akan menerima notifikasi begitu
                    sesi dibuka.
                  </EmptyDescription>
                </EmptyHeader>
              </Empty>
            )
          ) : (
            <>
              {/* Phase Stepper */}
              <div
                className={`grid gap-2 ${
                  draftSession.include_track_draft
                    ? "grid-cols-2 sm:grid-cols-4 lg:grid-cols-7"
                    : "grid-cols-2 sm:grid-cols-4"
                }`}
              >
                {(draftSession.include_track_draft ? TEAM_TRACK_PHASE_STEPS : PHASE_STEPS).map(
                  (step) => {
                    const isCurrent =
                      (draftSession.status === "completed" && step.key === "completed") ||
                      (draftSession.status !== "completed" &&
                        draftSession.current_phase === step.key);
                    return (
                      <div
                        key={step.key}
                        className={`rounded-lg border px-3 py-2 text-xs font-medium transition-colors ${
                          isCurrent
                            ? "border-emerald-500/60 bg-emerald-500/15 text-emerald-300"
                            : "border-border/70 bg-muted/30 text-muted-foreground"
                        }`}
                      >
                        {step.label}
                      </div>
                    );
                  },
                )}
              </div>

              {/* Pinned Track & Race Condition Summary Banner */}
              {draftSession.include_track_draft ? (
                <div className="flex flex-col gap-2 rounded-xl border border-cyan-500/30 bg-cyan-950/15 p-3.5 text-xs">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <span className="flex items-center gap-1.5 font-semibold text-cyan-200">
                      <FlagIcon className="size-3.5" aria-hidden="true" />
                      Track &amp; Kondisi Terpilih
                    </span>
                    {draftSession.selected_track ? (
                      <div className="flex flex-wrap items-center gap-1.5">
                        <Badge className="bg-emerald-500/20 text-emerald-200">
                          {draftSession.selected_track.track_name}{" "}
                          {draftSession.selected_track.distance_meters}m (
                          {draftSession.selected_track.surface.toUpperCase()} ·{" "}
                          {draftSession.selected_track.direction})
                        </Badge>
                        {draftSession.selected_track.season ? (
                          <Badge variant="outline" className="capitalize">
                            {draftSession.selected_track.season} ·{" "}
                            {draftSession.selected_track.weather} ·{" "}
                            {draftSession.selected_track.ground_condition}
                          </Badge>
                        ) : null}
                      </div>
                    ) : (
                      <span className="text-muted-foreground">
                        {pickedTrackLabel || "Menunggu fase Pick Track & Kondisi..."}
                      </span>
                    )}
                  </div>
                  {bannedTrackLabels.size > 0 ? (
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="text-[11px] font-medium text-rose-300">Track Banned:</span>
                      {Array.from(bannedTrackLabels).map((lbl) => (
                        <Badge
                          key={lbl}
                          variant="outline"
                          className="border-rose-500/30 bg-rose-500/10 text-[11px] line-through text-rose-200"
                        >
                          {lbl}
                        </Badge>
                      ))}
                    </div>
                  ) : null}
                </div>
              ) : null}

              {/* Active Turn Banner + Synchronized Turn Countdown Clock */}
              {draftSession.status === "completed" || currentTurn?.completed ? (
                <div className="flex items-center justify-between rounded-xl border border-emerald-500/40 bg-emerald-500/10 px-4 py-3 text-sm">
                  <span className="font-medium text-emerald-300">
                    Draft completed! All rosters and bans are officially locked.
                  </span>
                  <Badge>Completed</Badge>
                </div>
              ) : activeParticipant && currentTurn ? (
                <div
                  className={`flex flex-col gap-3 rounded-xl border px-4 py-3.5 ${
                    draftSession.status === "paused"
                      ? "border-amber-500/50 bg-amber-500/10"
                      : isMyTurn
                        ? "border-emerald-400 bg-emerald-500/15"
                        : currentTurn.action_type === "pick"
                          ? "border-cyan-500/40 bg-cyan-500/10"
                          : "border-rose-500/40 bg-rose-500/10"
                  }`}
                >
                  <div className="flex flex-wrap items-center justify-between gap-3">
                    <div className="flex flex-col gap-0.5">
                      <div className="flex flex-wrap items-center gap-2 text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                        <span>
                          Turn {currentTurn.turn_index} / {currentTurn.total_turns} ·
                          Round {currentTurn.round_number}
                        </span>
                        {draftSession.status === "paused" ? (
                          <Badge variant="outline" className="border-amber-400 text-amber-300">
                            PAUSED
                          </Badge>
                        ) : null}
                        {isMyTurn ? (
                          <Badge className="bg-emerald-500 text-slate-950">
                            YOUR TURN!
                          </Badge>
                        ) : null}
                      </div>
                      <div className="text-base font-semibold">
                        {activeParticipant.display_name}{" "}
                        <span className="font-normal text-muted-foreground">
                          {currentTurn.action_type === "track_ban"
                            ? "sedang melakukan BAN TRACK"
                            : currentTurn.action_type === "track_pick"
                              ? "sedang memilih TRACK UTAMA"
                              : currentTurn.action_type === "condition_pick"
                                ? "sedang menentukan KONDISI RACE (Musim / Cuaca / Lintasan)"
                                : currentTurn.action_type === "pre_ban"
                                  ? "sedang memilih PRE-BAN Uma"
                                  : currentTurn.action_type === "post_ban"
                                    ? "sedang memilih POST-BAN Uma lawan"
                                    : "sedang memilih Uma Musume PICK"}
                        </span>
                      </div>
                    </div>

                    <div className="flex items-center gap-3">
                      {remainingSec !== null ? (
                        <div
                          className={`flex items-center gap-2 rounded-lg border px-3 py-1.5 font-mono text-lg font-bold tabular-nums ${
                            isTimerCritical
                              ? "animate-pulse border-rose-500 bg-rose-500/20 text-rose-300"
                              : draftSession.status === "paused"
                                ? "border-amber-500/50 bg-amber-500/15 text-amber-200"
                                : "border-border bg-slate-950/70 text-foreground"
                          }`}
                        >
                          <ClockIcon className="size-4" aria-hidden="true" />
                          <span>{formatClock(remainingSec)}</span>
                        </div>
                      ) : null}
                      <Badge
                        variant={
                          currentTurn.action_type === "pick"
                            ? "default"
                            : "destructive"
                        }
                        className="uppercase"
                      >
                        {currentTurn.action_type.replace(/_/g, " ")}
                      </Badge>
                    </div>
                  </div>

                  {/* Countdown Progress Bar */}
                  {remainingSec !== null ? (
                    <div className="h-1.5 w-full overflow-hidden rounded-full bg-slate-900">
                      <div
                        className={`h-full rounded-full transition-all duration-500 ${
                          isTimerCritical
                            ? "bg-rose-500"
                            : draftSession.status === "paused"
                              ? "bg-amber-400"
                              : "bg-gradient-to-r from-emerald-400 to-cyan-400"
                        }`}
                        style={{ width: `${timerPct}%` }}
                      />
                    </div>
                  ) : null}

                  {isTimerExpired ? (
                    <p className="text-xs font-medium text-rose-300">
                      Turn time expired!{" "}
                      {isOrganizer
                        ? 'Click "Auto-Pick" above or pick on behalf of the player.'
                        : "Waiting for Organizer Auto-Pick or immediate selection."}
                    </p>
                  ) : null}
                </div>
              ) : null}
            </>
          )}
        </CardContent>
      </Card>

      {/* Participant Roster Split Board */}
      {draftSession && draftSession.turn_order.length > 0 ? (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
          {draftSession.turn_order.map((entry, idx) => {
            const bucket = pickedByParticipant.get(entry.participant_id) ?? {
              preBans: [],
              picks: [],
              postBansMade: [],
            };
            const isActive =
              draftSession.status === "in_progress" &&
              entry.participant_id === activeParticipantId;

            return (
              <Card
                key={entry.participant_id}
                className={
                  isActive
                    ? "border-emerald-400/80 ring-1 ring-emerald-400/40"
                    : undefined
                }
              >
                <CardHeader className="pb-3">
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex items-center gap-2 min-w-0">
                      <Badge variant="outline" className="font-mono text-[11px]">
                        #{idx + 1}
                      </Badge>
                      <CardTitle className="truncate text-base">
                        {entry.display_name}
                      </CardTitle>
                    </div>
                    {isActive ? <Badge>Acting</Badge> : null}
                  </div>
                  {entry.uma_id ? (
                    <CardDescription className="font-mono text-xs">
                      ID Uma: {entry.uma_id}
                    </CardDescription>
                  ) : null}
                </CardHeader>
                <CardContent className="flex flex-col gap-3">
                  {draftSession.pre_bans_per_player > 0 ? (
                    <div className="flex flex-col gap-1.5">
                      <span className="text-[11px] font-semibold uppercase tracking-wider text-rose-400">
                        Pre-Bans ({bucket.preBans.length}/
                        {draftSession.pre_bans_per_player})
                      </span>
                      <div className="flex flex-wrap gap-1.5">
                        {bucket.preBans.length === 0 ? (
                          <span className="text-xs text-muted-foreground">
                            None yet
                          </span>
                        ) : (
                          bucket.preBans.map((b) => (
                            <div
                              key={b.id}
                              className="inline-flex items-center gap-1.5 rounded-md border border-rose-500/30 bg-rose-500/10 px-2 py-1 text-xs"
                            >
                              <CharacterAvatar
                                src={b.uma_thumb_img}
                                name={b.uma_name_en || b.picked_item}
                                sizeClass="size-5"
                                grayscale
                              />
                              <span className="line-through opacity-80">
                                {b.uma_name_en || b.picked_item}
                              </span>
                            </div>
                          ))
                        )}
                      </div>
                    </div>
                  ) : null}

                  <div className="flex flex-col gap-1.5">
                    <span className="text-[11px] font-semibold uppercase tracking-wider text-emerald-400">
                      Drafted Roster ({bucket.picks.length}/
                      {draftSession.picks_per_player})
                    </span>
                    <div className="flex flex-col gap-1.5">
                      {bucket.picks.length === 0 ? (
                        <div className="rounded-lg border border-dashed px-3 py-2 text-xs text-muted-foreground">
                          Waiting for Snake Draft picks...
                        </div>
                      ) : (
                        bucket.picks.map((p) => {
                          const key = (p.uma_name_en || p.picked_item).toLowerCase();
                          const isPostBanned = postBannedNames.has(key);
                          return (
                            <div
                              key={p.id}
                              className={`flex items-center justify-between gap-2 rounded-lg border px-2.5 py-2 ${
                                isPostBanned
                                  ? "border-rose-500/40 bg-rose-500/10 opacity-75"
                                  : "bg-card"
                              }`}
                              style={
                                !isPostBanned && p.uma_color_main
                                  ? {
                                      borderLeftWidth: "3px",
                                      borderLeftColor: p.uma_color_main,
                                    }
                                  : undefined
                              }
                            >
                              <div className="flex items-center gap-2.5 min-w-0">
                                <CharacterAvatar
                                  src={p.uma_thumb_img}
                                  name={p.uma_name_en || p.picked_item}
                                  sizeClass="size-9"
                                  grayscale={isPostBanned}
                                />
                                <div className="flex flex-col min-w-0">
                                  <span
                                    className={`truncate text-sm font-medium ${
                                      isPostBanned ? "line-through" : ""
                                    }`}
                                  >
                                    {p.uma_name_en || p.picked_item}
                                  </span>
                                  {p.uma_name_jp ? (
                                    <span className="truncate text-[11px] text-muted-foreground">
                                      {p.uma_name_jp}
                                    </span>
                                  ) : null}
                                </div>
                              </div>
                              {isPostBanned ? (
                                <Badge variant="destructive">POST-BANNED</Badge>
                              ) : (
                                <Badge
                                  variant="secondary"
                                  className="font-mono text-[10px]"
                                >
                                  #{p.pick_number}
                                </Badge>
                              )}
                            </div>
                          );
                        })
                      )}
                    </div>
                  </div>
                </CardContent>
              </Card>
            );
          })}
        </div>
      ) : null}

      {/* Interactive Track Ban/Pick, Condition Picker, or Umapyoi Character Grid */}
      {canActNow && currentTurn ? (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">
              {currentTurn.action_type === "track_ban"
                ? "Pilih Track Uma Musume untuk di-BAN"
                : currentTurn.action_type === "track_pick"
                  ? "Pilih Track Resmi Pertandingan"
                  : currentTurn.action_type === "condition_pick"
                    ? "Tentukan Kondisi Race (Musim · Cuaca · Lintasan)"
                    : currentTurn.action_type === "post_ban"
                      ? "Select Opponent Drafted Umamusume to Post-Ban"
                      : currentTurn.action_type === "pre_ban"
                        ? "Select Umamusume to Pre-Ban (Umapyoi Catalog)"
                        : "Draft an Umamusume (Umapyoi Catalog)"}
            </CardTitle>
            <CardDescription>
              Acting for:{" "}
              <span className="font-semibold text-foreground">
                {activeParticipant?.display_name}
              </span>
              {isOrganizer && draftSession?.draft_mode === "player_draft"
                ? " (Organizer override enabled)"
                : ""}
            </CardDescription>
          </CardHeader>
          <CardContent className="flex flex-col gap-4">
            {currentTurn.action_type === "track_ban" || currentTurn.action_type === "track_pick" ? (
              <div className="flex flex-col gap-3">
                <div className="flex flex-wrap items-center gap-1.5">
                  {(["all", "turf", "dirt"] as const).map((sf) => (
                    <Button
                      key={sf}
                      type="button"
                      size="xs"
                      variant={trackSurfaceFilter === sf ? "default" : "outline"}
                      onClick={() => setTrackSurfaceFilter(sf)}
                    >
                      {sf === "all" ? "Semua Track" : sf.toUpperCase()}
                    </Button>
                  ))}
                </div>
                <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-3">
                  {effectiveTrackPool.map((tr) => {
                    const isBanned = bannedTrackLabels.has(tr.label.toLowerCase());
                    const isPicked = pickedTrackLabel.toLowerCase() === tr.label.toLowerCase();
                    const disabled = busy !== null || isBanned || isPicked;
                    return (
                      <button
                        key={tr.id}
                        type="button"
                        disabled={disabled}
                        onClick={() => void handleSubmitTrackAction(tr)}
                        className={`flex items-center justify-between gap-3 rounded-xl border p-3 text-left transition-all ${
                          isBanned
                            ? "border-rose-500/30 bg-rose-950/20 opacity-50"
                            : isPicked
                              ? "border-emerald-400 bg-emerald-500/15"
                              : currentTurn.action_type === "track_ban"
                                ? "border-border/80 bg-card hover:border-rose-400 hover:bg-rose-500/10"
                                : "border-border/80 bg-card hover:border-emerald-400 hover:bg-emerald-500/10"
                        }`}
                      >
                        <div className="min-w-0">
                          <div className={`truncate text-sm font-semibold ${isBanned ? "line-through" : ""}`}>
                            {tr.track_name} · {tr.distance_meters}m
                          </div>
                          <div className="text-xs capitalize text-muted-foreground">
                            {tr.surface} · {tr.distance_type} · {tr.direction}
                          </div>
                        </div>
                        {isBanned ? (
                          <Badge variant="destructive">BANNED</Badge>
                        ) : isPicked ? (
                          <Badge>LOCKED</Badge>
                        ) : (
                          <Badge variant={currentTurn.action_type === "track_ban" ? "destructive" : "default"}>
                            {currentTurn.action_type === "track_ban" ? "Ban" : "Pick"}
                          </Badge>
                        )}
                      </button>
                    );
                  })}
                </div>
              </div>
            ) : currentTurn.action_type === "condition_pick" ? (
              <div className="flex flex-col gap-4">
                <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
                  <div className="flex flex-col gap-2">
                    <span className="flex items-center gap-1.5 text-xs font-semibold uppercase text-muted-foreground">
                      <SparklesIcon className="size-3.5" /> Musim (Season)
                    </span>
                    <div className="grid grid-cols-2 gap-2">
                      {["spring", "summer", "autumn", "winter"].map((s) => (
                        <Button
                          key={s}
                          type="button"
                          size="sm"
                          variant={condSeason === s ? "default" : "outline"}
                          className="capitalize"
                          onClick={() => setCondSeason(s)}
                        >
                          {s}
                        </Button>
                      ))}
                    </div>
                  </div>
                  <div className="flex flex-col gap-2">
                    <span className="flex items-center gap-1.5 text-xs font-semibold uppercase text-muted-foreground">
                      <CloudSunIcon className="size-3.5" /> Cuaca (Weather)
                    </span>
                    <div className="grid grid-cols-2 gap-2">
                      {["sunny", "cloudy", "rainy", "snowy"].map((w) => (
                        <Button
                          key={w}
                          type="button"
                          size="sm"
                          variant={condWeather === w ? "default" : "outline"}
                          className="capitalize"
                          onClick={() => setCondWeather(w)}
                        >
                          {w}
                        </Button>
                      ))}
                    </div>
                  </div>
                  <div className="flex flex-col gap-2">
                    <span className="flex items-center gap-1.5 text-xs font-semibold uppercase text-muted-foreground">
                      <FlagIcon className="size-3.5" /> Kondisi Lintasan
                    </span>
                    <div className="grid grid-cols-2 gap-2">
                      {["firm", "good", "soft", "heavy"].map((g) => (
                        <Button
                          key={g}
                          type="button"
                          size="sm"
                          variant={condGround === g ? "default" : "outline"}
                          className="capitalize"
                          onClick={() => setCondGround(g)}
                        >
                          {g}
                        </Button>
                      ))}
                    </div>
                  </div>
                </div>
                <div>
                  <Button
                    type="button"
                    disabled={busy !== null}
                    onClick={() => void handleSubmitConditionAction()}
                  >
                    <CheckCircle2Icon data-icon="inline-start" aria-hidden="true" />
                    Kunci Kondisi: {condSeason.toUpperCase()} · {condWeather.toUpperCase()} ·{" "}
                    {condGround.toUpperCase()}
                  </Button>
                </div>
              </div>
            ) : currentTurn.action_type === "post_ban" ? (
              postBanCandidates.length === 0 ? (
                <p className="text-sm text-muted-foreground">
                  No eligible opponent drafted characters available for post-ban.
                </p>
              ) : (
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
                  {postBanCandidates.map((cand) => (
                    <button
                      key={cand.id}
                      type="button"
                      disabled={busy !== null}
                      onClick={() => void handleSubmitAction(null, cand)}
                      className="flex items-center justify-between gap-3 rounded-xl border border-rose-500/30 bg-card p-3 text-left transition-colors hover:border-rose-400 hover:bg-rose-500/10"
                    >
                      <div className="flex items-center gap-3 min-w-0">
                        <CharacterAvatar
                          src={cand.uma_thumb_img}
                          name={cand.uma_name_en || cand.picked_item}
                          sizeClass="size-10"
                        />
                        <div className="flex flex-col min-w-0">
                          <span className="truncate text-sm font-semibold">
                            {cand.uma_name_en || cand.picked_item}
                          </span>
                          <span className="truncate text-xs text-muted-foreground">
                            Owned by {cand.participant_name}
                          </span>
                        </div>
                      </div>
                      <Badge variant="destructive">
                        <BanIcon className="mr-1 size-3" />
                        Ban
                      </Badge>
                    </button>
                  ))}
                </div>
              )
            ) : (
              <>
                <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
                  <div className="relative">
                    <SearchIcon
                      className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
                      aria-hidden="true"
                    />
                    <Input
                      value={search}
                      onChange={(e) => setSearch(e.target.value)}
                      placeholder="Search Umamusume (e.g. Oguri Cap, キタサン, 1006)..."
                      className="pl-9"
                    />
                  </div>
                  <Input
                    value={notes}
                    onChange={(e) => setNotes(e.target.value)}
                    placeholder="Optional note (e.g. outfit variant / running style)"
                  />
                </div>

                {catalogLoading ? (
                  <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5">
                    {Array.from({ length: 10 }).map((_, i) => (
                      <Skeleton key={i} className="h-24 w-full rounded-xl" />
                    ))}
                  </div>
                ) : filteredCharacters.length === 0 ? (
                  <p className="py-6 text-center text-sm text-muted-foreground">
                    No Umamusume matched &ldquo;{search}&rdquo;.
                  </p>
                ) : (
                  <div className="grid max-h-[460px] grid-cols-2 gap-2.5 overflow-y-auto pr-1 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5">
                    {filteredCharacters.map((ch) => {
                      const key = ch.name_en.toLowerCase();
                      const isBanned = preBannedNames.has(key);
                      const isPicked = pickedNames.has(key);
                      const unavailable = isBanned || isPicked;
                      const isSelected = selectedChar?.id === ch.id;

                      return (
                        <button
                          key={ch.id}
                          type="button"
                          disabled={unavailable || busy !== null}
                          onClick={() => setSelectedChar(ch)}
                          className={`group relative flex flex-col items-center gap-1.5 rounded-xl border p-2.5 text-center transition-all ${
                            unavailable
                              ? "cursor-not-allowed border-border/40 bg-muted/20 opacity-45"
                              : isSelected
                                ? "border-emerald-400 bg-emerald-500/15 ring-2 ring-emerald-400"
                                : "border-border bg-card hover:border-emerald-500/50 hover:bg-accent/50"
                          }`}
                          style={
                            !unavailable && ch.color_main
                              ? {
                                  borderTopWidth: "3px",
                                  borderTopColor: ch.color_main,
                                }
                              : undefined
                          }
                        >
                          <CharacterAvatar
                            src={ch.thumb_img}
                            name={ch.name_en}
                            sizeClass="size-12"
                            grayscale={unavailable}
                          />
                          <span className="line-clamp-1 text-xs font-semibold">
                            {ch.name_en}
                          </span>
                          <span className="line-clamp-1 text-[10px] text-muted-foreground">
                            {ch.name_jp}
                          </span>
                          {isBanned ? (
                            <Badge
                              variant="destructive"
                              className="absolute top-1.5 right-1.5 px-1.5 py-0 text-[9px]"
                            >
                              BANNED
                            </Badge>
                          ) : isPicked ? (
                            <Badge
                              variant="secondary"
                              className="absolute top-1.5 right-1.5 px-1.5 py-0 text-[9px]"
                            >
                              PICKED
                            </Badge>
                          ) : null}
                        </button>
                      );
                    })}
                  </div>
                )}
              </>
            )}
          </CardContent>
        </Card>
      ) : draftSession && draftSession.status === "in_progress" ? (
        <Alert>
          <UsersIcon aria-hidden="true" />
          <AlertTitle>Spectating live draft</AlertTitle>
          <AlertDescription>
            {draftSession.draft_mode === "organizer_draft"
              ? "This tournament uses Organizer Draft. Updates appear automatically in real time."
              : `Waiting for ${activeParticipant?.display_name ?? "the active player"} to lock in their action.`}
          </AlertDescription>
        </Alert>
      ) : null}

      {/* Sticky Floating Confirmation Bar (ALWAYS visible regardless of scroll depth!) */}
      {canActNow && selectedChar && currentTurn ? (
        <div className="fixed inset-x-0 bottom-4 z-40 mx-auto max-w-2xl px-4">
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-emerald-400/70 bg-slate-950/95 px-4 py-3 shadow-2xl backdrop-blur-md">
            <div className="flex items-center gap-3 min-w-0">
              <CharacterAvatar
                src={selectedChar.thumb_img}
                name={selectedChar.name_en}
                sizeClass="size-10"
              />
              <div className="flex flex-col min-w-0">
                <span className="truncate text-sm font-semibold">
                  {selectedChar.name_en}{" "}
                  <span className="font-normal text-muted-foreground">
                    ({selectedChar.name_jp})
                  </span>
                </span>
                <span className="text-xs text-muted-foreground">
                  {currentTurn.action_type === "pre_ban" ? "Pre-Ban" : "Pick"} for{" "}
                  <strong className="text-foreground">
                    {activeParticipant?.display_name}
                  </strong>
                  {remainingSec !== null ? ` · ${formatClock(remainingSec)}` : ""}
                </span>
              </div>
            </div>
            <div className="flex items-center gap-2">
              <Button
                variant="ghost"
                size="sm"
                onClick={() => setSelectedChar(null)}
              >
                Cancel
              </Button>
              <Button
                size="sm"
                variant={
                  currentTurn.action_type === "pick" ? "default" : "destructive"
                }
                disabled={busy !== null}
                onClick={() => void handleSubmitAction(selectedChar)}
              >
                {busy === "action" ? (
                  <Spinner data-icon="inline-start" />
                ) : (
                  <CheckCircle2Icon data-icon="inline-start" aria-hidden="true" />
                )}
                {currentTurn.action_type === "pre_ban"
                  ? "Confirm Pre-Ban"
                  : "Lock In Pick"}
              </Button>
            </div>
          </div>
        </div>
      ) : null}

      <ConfirmActionDialog
        open={confirmOp !== null}
        title={
          confirmOp === "reset"
            ? "Reset Entire UmaDrafter Session?"
            : confirmOp === "complete"
              ? "Lock & Complete Draft Session?"
              : "Trigger Auto-Pick for Current Turn?"
        }
        description={
          confirmOp === "reset"
            ? "This will erase ALL recorded pre-bans, snake picks, and post-bans so you can reconfigure the draft from scratch."
            : confirmOp === "complete"
              ? "Locking the draft prevents any further picks or bans and finalizes drafted rosters for race matches."
              : `This will automatically choose an available Umamusume for ${activeParticipant?.display_name ?? "the active player"}'s current turn.`
        }
        confirmLabel={
          confirmOp === "reset"
            ? "Reset All Picks"
            : confirmOp === "complete"
              ? "Lock Draft Now"
              : "Run Auto-Pick"
        }
        variant={confirmOp === "reset" ? "destructive" : "warning"}
        busy={busy !== null}
        onClose={() => setConfirmOp(null)}
        onConfirm={async () => {
          if (!orgId) return;
          const op = confirmOp;
          setConfirmOp(null);
          if (op === "reset") {
            await runDraftOp("reset", async () => {
              await resetDraftSession(orgId, tournamentId);
              return "Draft session reset.";
            });
          } else if (op === "complete") {
            await runDraftOp("complete", async () => {
              await completeDraftSession(orgId, tournamentId);
              return "Draft completed and locked.";
            });
          } else if (op === "autopick") {
            await runDraftOp("autopick", async () => {
              const p = await autoPickDraftTurn(orgId, tournamentId);
              return `Auto-selected ${p.uma_name_en || p.picked_item} for timed-out turn.`;
            });
          }
        }}
      />
    </div>
  );
}
