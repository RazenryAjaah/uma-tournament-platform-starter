"use client";

import { useParams, useSearchParams } from "next/navigation";
import { Suspense, useCallback, useEffect, useState } from "react";
import {
  ClockIcon,
  MegaphoneIcon,
  RadioIcon,
  SparklesIcon,
  TrophyIcon,
} from "lucide-react";

import {
  getPublicCompetition,
  subscribeTournamentWS,
  type CompetitionSnapshot,
} from "@/lib/api/competition";
import {
  listPublicAnnouncements,
  type TournamentAnnouncement,
} from "@/lib/api/notifications";
import {
  getPublicTournamentBySlug,
  type PublicTournament,
} from "@/lib/api/tournaments";

function formatClock(sec: number): string {
  const safe = Math.max(0, Math.floor(sec));
  const m = Math.floor(safe / 60);
  const s = safe % 60;
  return `${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
}

function ObsOverlayContent() {
  const params = useParams<{ slug: string }>();
  const searchParams = useSearchParams();
  const slug = params?.slug ?? "";
  const viewMode = searchParams.get("view") || "standings";

  const [tournament, setTournament] = useState<PublicTournament | null>(null);
  const [comp, setComp] = useState<CompetitionSnapshot | null>(null);
  const [announcements, setAnnouncements] = useState<TournamentAnnouncement[]>([]);
  const [connected, setConnected] = useState(false);
  const [draftRemaining, setDraftRemaining] = useState<number | null>(null);

  const syncData = useCallback(async () => {
    if (!slug) return;
    try {
      const [pub, compData, annData] = await Promise.all([
        getPublicTournamentBySlug(slug),
        getPublicCompetition(slug),
        listPublicAnnouncements(slug).catch(() => [] as TournamentAnnouncement[]),
      ]);
      setTournament(pub.tournament);
      setComp(compData);
      setAnnouncements(annData);
    } catch {
      // Keep last valid broadcast frame on transient network errors.
    }
  }, [slug]);

  useEffect(() => {
    void syncData();
    return subscribeTournamentWS(
      slug,
      () => {
        void syncData();
      },
      setConnected,
    );
  }, [slug, syncData]);

  // Synchronized turn clock for ?view=draft OBS Broadcast Overlay
  useEffect(() => {
    const ds = comp?.draft_session;
    if (!ds || ds.status === "completed") {
      setDraftRemaining(null);
      return;
    }
    if (ds.status === "paused") {
      setDraftRemaining(ds.paused_remaining_seconds ?? ds.turn_seconds ?? 60);
      return;
    }
    if (!ds.turn_deadline_at) {
      setDraftRemaining(null);
      return;
    }
    const serverNowMs = ds.server_now
      ? new Date(ds.server_now).getTime()
      : Date.now();
    const skewMs = Date.now() - serverNowMs;
    const deadlineMs = new Date(ds.turn_deadline_at).getTime() + skewMs;
    const tick = () => {
      setDraftRemaining(Math.max(0, Math.ceil((deadlineMs - Date.now()) / 1000)));
    };
    tick();
    const id = setInterval(tick, 500);
    return () => clearInterval(id);
  }, [comp?.draft_session]);

  const standings =
    tournament?.competition_mode === "team" &&
    (comp?.team_standings.length ?? 0) > 0
      ? (comp?.team_standings ?? [])
      : (comp?.individual_standings ?? []);

  const activeMatch =
    comp?.matches.find(
      (m) =>
        m.status === "in_progress" ||
        m.status === "awaiting_verification" ||
        m.status === "ready",
    ) ?? comp?.matches[0];

  const latestAnnouncement = announcements[0];
  const ds = comp?.draft_session;
  const currentTurn = ds?.current_turn;
  const activeDrafter = ds?.turn_order.find(
    (t) => t.participant_id === currentTurn?.active_participant_id,
  );
  const postBannedSet = new Set(
    (comp?.draft_picks ?? [])
      .filter((p) => p.action_type === "post_ban")
      .map((p) => (p.uma_name_en || p.picked_item).toLowerCase()),
  );

  return (
    <div className="flex min-h-dvh w-full flex-col justify-between bg-slate-950/95 p-6 text-slate-100">
      <div className="mx-auto flex w-full max-w-6xl flex-col gap-5">
        {/* Broadcast Header Bar */}
        <header className="flex items-center justify-between rounded-xl border border-emerald-400/30 bg-slate-900/90 px-6 py-4 shadow-lg">
          <div className="flex items-center gap-3">
            <div className="flex size-10 items-center justify-center rounded-lg bg-gradient-to-br from-emerald-400 to-cyan-500 text-slate-950">
              <TrophyIcon className="size-5" aria-hidden="true" />
            </div>
            <div>
              <p className="text-xs font-semibold tracking-widest text-emerald-400 uppercase">
                OWI · {tournament?.organization_name ?? "Official Broadcast"}
              </p>
              <h1 className="text-2xl font-bold tracking-tight">
                {tournament?.title ?? slug}
              </h1>
            </div>
          </div>

          <div className="flex items-center gap-3">
            {tournament?.prize_pool ? (
              <span className="rounded-lg border border-amber-400/30 bg-amber-500/10 px-3 py-1 text-xs font-semibold text-amber-200">
                PRIZE: {tournament.prize_pool}
              </span>
            ) : null}
            <div className="flex items-center gap-2 rounded-full border border-emerald-400/30 bg-emerald-500/10 px-3.5 py-1.5 text-xs font-semibold text-emerald-300">
              <RadioIcon className="size-3.5" aria-hidden="true" />
              {connected ? "LIVE FEED" : "SYNCING"}
            </div>
          </div>
        </header>

        {viewMode === "draft" ? (
          /* LIVE UMADRAFTER BROADCAST HUD */
          <section className="flex flex-col gap-4">
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-cyan-500/30 bg-slate-900/95 px-5 py-3.5 shadow-lg">
              <div className="flex items-center gap-3">
                <SparklesIcon className="size-5 text-emerald-400" />
                <div>
                  <p className="text-xs font-semibold uppercase tracking-widest text-cyan-300">
                    OFFICIAL UMADRAFTER ·{" "}
                    {(ds?.current_phase ?? "waiting").replace(/_/g, " ")}
                  </p>
                  <p className="text-lg font-bold">
                    {!ds
                      ? "Waiting for Draft to Start"
                      : ds.status === "completed" || currentTurn?.completed
                        ? "Draft Locked — Ready to Race!"
                        : `${activeDrafter?.display_name ?? "Player"} — ${(currentTurn?.action_type ?? "pick").replace(/_/g, " ").toUpperCase()}`}
                  </p>
                </div>
              </div>
              {draftRemaining !== null ? (
                <div
                  className={`flex items-center gap-2 rounded-xl border px-4 py-2 font-mono text-2xl font-bold tabular-nums ${
                    draftRemaining <= 10
                      ? "animate-pulse border-rose-500 bg-rose-500/20 text-rose-300"
                      : "border-emerald-500/40 bg-slate-950 text-emerald-300"
                  }`}
                >
                  <ClockIcon className="size-5" />
                  {formatClock(draftRemaining)}
                </div>
              ) : null}
            </div>

            {ds && ds.turn_order.length > 0 ? (
              <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
                {ds.turn_order.map((entry) => {
                  const picks = (comp?.draft_picks ?? []).filter(
                    (p) =>
                      p.participant_id === entry.participant_id &&
                      p.action_type === "pick",
                  );
                  const bans = (comp?.draft_picks ?? []).filter(
                    (p) =>
                      p.participant_id === entry.participant_id &&
                      p.action_type === "pre_ban",
                  );
                  const isActive =
                    ds.status === "in_progress" &&
                    entry.participant_id === currentTurn?.active_participant_id;
                  return (
                    <div
                      key={entry.participant_id}
                      className={`flex flex-col gap-3 rounded-xl border p-4 shadow-lg ${
                        isActive
                          ? "border-emerald-400 bg-emerald-950/30"
                          : "border-slate-800 bg-slate-900/90"
                      }`}
                    >
                      <div className="flex items-center justify-between">
                        <span className="text-base font-bold">
                          {entry.display_name}
                        </span>
                        {isActive ? (
                          <span className="rounded bg-emerald-500 px-2 py-0.5 text-[10px] font-bold text-slate-950 uppercase">
                            ACTING
                          </span>
                        ) : null}
                      </div>

                      {bans.length > 0 ? (
                        <div className="flex flex-wrap gap-1.5">
                          {bans.map((b) => (
                            <span
                              key={b.id}
                              className="rounded border border-rose-500/40 bg-rose-500/15 px-2 py-0.5 text-[11px] text-rose-200 line-through"
                            >
                              {b.uma_name_en || b.picked_item}
                            </span>
                          ))}
                        </div>
                      ) : null}

                      <div className="flex flex-col gap-1.5">
                        {picks.map((p) => {
                          const isPB = postBannedSet.has(
                            (p.uma_name_en || p.picked_item).toLowerCase(),
                          );
                          return (
                            <div
                              key={p.id}
                              className={`flex items-center justify-between rounded-lg border px-3 py-2 ${
                                isPB
                                  ? "border-rose-500/40 bg-rose-500/15 opacity-70"
                                  : "border-slate-800 bg-slate-950/90"
                              }`}
                            >
                              <div className="flex items-center gap-2.5 min-w-0">
                                {p.uma_thumb_img ? (
                                  <img
                                    src={p.uma_thumb_img}
                                    alt={p.uma_name_en || p.picked_item}
                                    className={`size-8 rounded-full object-cover ${
                                      isPB ? "grayscale" : ""
                                    }`}
                                  />
                                ) : null}
                                <span
                                  className={`truncate text-sm font-semibold ${
                                    isPB ? "line-through text-rose-200" : ""
                                  }`}
                                >
                                  {p.uma_name_en || p.picked_item}
                                </span>
                              </div>
                              {isPB ? (
                                <span className="text-[10px] font-bold text-rose-400">
                                  BANNED
                                </span>
                              ) : null}
                            </div>
                          );
                        })}
                      </div>
                    </div>
                  );
                })}
              </div>
            ) : null}
          </section>
        ) : (
          <div className="grid grid-cols-1 gap-5 lg:grid-cols-[1.3fr_0.9fr]">
            {/* Official Verified Leaderboard */}
            <section className="rounded-xl border border-slate-800 bg-slate-900/90 p-5 shadow-lg">
              <div className="mb-4 flex items-center justify-between">
                <h2 className="text-sm font-semibold tracking-wider text-slate-300 uppercase">
                  Official Verified Standings
                </h2>
                <span className="text-xs text-slate-400 uppercase">
                  {tournament?.competition_mode ?? "individual"}
                </span>
              </div>

              {standings.length === 0 ? (
                <p className="py-10 text-center text-sm text-slate-400">
                  Awaiting first verified official race result...
                </p>
              ) : (
                <div className="flex flex-col gap-2">
                  {standings.slice(0, 10).map((row) => (
                    <div
                      key={row.participant_id ?? row.team_id ?? row.display_name}
                      className="flex items-center justify-between rounded-lg border border-slate-800 bg-slate-950/80 px-4 py-2.5"
                    >
                      <div className="flex items-center gap-3">
                        <span className="w-8 font-mono text-base font-bold text-emerald-400 tabular-nums">
                          #{row.rank}
                        </span>
                        <span className="text-base font-semibold">
                          {row.display_name}
                        </span>
                      </div>
                      <div className="flex items-center gap-5 font-mono text-sm tabular-nums">
                        <span className="text-slate-400">
                          {row.first_places}W / {row.races_counted}R
                        </span>
                        <span className="min-w-16 text-right text-lg font-bold text-cyan-300">
                          {row.total_points.toFixed(1)} pts
                        </span>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </section>

            {/* Active Match & Race Panel */}
            <section className="rounded-xl border border-slate-800 bg-slate-900/90 p-5 shadow-lg">
              <h2 className="mb-4 text-sm font-semibold tracking-wider text-slate-300 uppercase">
                Featured Match &amp; Races
              </h2>
              {!activeMatch ? (
                <p className="py-10 text-center text-sm text-slate-400">
                  No scheduled matches yet.
                </p>
              ) : (
                <div className="flex flex-col gap-4">
                  <div className="rounded-lg border border-slate-800 bg-slate-950/80 p-4">
                    <div className="flex items-center justify-between">
                      <span className="text-base font-semibold">
                        {activeMatch.title}
                      </span>
                      <span className="rounded bg-slate-800 px-2 py-0.5 text-xs font-medium text-emerald-300 uppercase">
                        {activeMatch.status.replace(/_/g, " ")}
                      </span>
                    </div>
                    {activeMatch.scheduled_at ? (
                      <p className="mt-1 font-mono text-xs text-cyan-300">
                        Scheduled:{" "}
                        {new Date(activeMatch.scheduled_at).toLocaleString()}
                      </p>
                    ) : null}
                    <div className="mt-3 flex flex-col gap-1.5">
                      {activeMatch.participants.map((mp) => (
                        <div
                          key={mp.participant_id}
                          className="flex items-center justify-between rounded bg-slate-900 px-3 py-1.5 text-sm"
                        >
                          <span className="font-medium">{mp.display_name}</span>
                          {activeMatch.winner_participant_id ===
                          mp.participant_id ? (
                            <span className="text-xs font-bold text-emerald-400">
                              WINNER
                            </span>
                          ) : null}
                        </div>
                      ))}
                    </div>
                  </div>

                  <div className="flex flex-col gap-2">
                    {activeMatch.races.map((r) => (
                      <div
                        key={r.id}
                        className="flex items-center justify-between rounded-lg border border-slate-800 bg-slate-950/70 px-3.5 py-2 text-xs"
                      >
                        <div>
                          <p className="font-semibold text-slate-200">
                            Race {r.race_number} · {r.track_name}{" "}
                            {r.distance_meters}m
                          </p>
                          <p className="text-slate-400 capitalize">
                            {r.surface} · {r.weather} · {r.season}
                          </p>
                        </div>
                        <span className="font-mono uppercase text-cyan-300">
                          {r.status}
                        </span>
                      </div>
                    ))}
                  </div>
                </div>
              )}
            </section>
          </div>
        )}
      </div>

      {/* Official Broadcast Announcement Ticker */}
      {latestAnnouncement ? (
        <footer className="mx-auto mt-6 flex w-full max-w-6xl items-center gap-3 rounded-xl border border-cyan-500/30 bg-slate-900/95 px-5 py-3 shadow-lg">
          <span className="inline-flex shrink-0 items-center gap-1.5 rounded bg-cyan-500/20 px-2.5 py-1 text-xs font-bold text-cyan-300 uppercase">
            <MegaphoneIcon className="size-3.5" aria-hidden="true" />
            Official Notice
          </span>
          <span className="truncate text-sm font-medium text-slate-100">
            <strong>{latestAnnouncement.title}:</strong>{" "}
            {latestAnnouncement.body
              .replace(/<[^>]+>/g, " ")
              .replace(/&nbsp;/g, " ")
              .replace(/&amp;/g, "&")
              .replace(/\s+/g, " ")
              .trim()}
          </span>
        </footer>
      ) : null}
    </div>
  );
}

export default function ObsOverlayPage() {
  return (
    <Suspense
      fallback={
        <div className="flex min-h-dvh items-center justify-center bg-slate-950 text-sm text-slate-400">
          Loading broadcast overlay...
        </div>
      }
    >
      <ObsOverlayContent />
    </Suspense>
  );
}
