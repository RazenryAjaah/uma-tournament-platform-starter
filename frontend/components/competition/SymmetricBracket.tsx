"use client";

import Link from "next/link";
import { useMemo, useState } from "react";
import {
  CalendarIcon,
  CheckCircle2Icon,
  CrownIcon,
  FlagIcon,
  SparklesIcon,
  TrophyIcon,
  ZoomInIcon,
  ZoomOutIcon,
} from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type { Match } from "@/lib/api/competition";

export interface SymmetricBracketProps {
  matches: Match[];
  tournamentSlug?: string;
  competitionMode?: "individual" | "team" | string;
  draftMode?: string;
  draftScope?: string;
  /** Compact mode for OBS overlay / embedded views */
  compact?: boolean;
  onSelectMatch?: (match: Match) => void;
}

type SideFilter = "all" | "left" | "right" | "finals";

interface RenderSlot {
  seed?: number;
  label: string;
  isWinner: boolean;
  isBye: boolean;
  isTBD: boolean;
}

function resolveMatchSlots(match: Match): [RenderSlot, RenderSlot] {
  const p1 = match.participants.find((p) => p.slot_number === 1) ?? match.participants[0];
  const p2 = match.participants.find((p) => p.slot_number === 2) ?? match.participants[1];
  const isCompletedBye =
    match.status === "completed" &&
    Boolean(match.winner_participant_id) &&
    match.participants.length === 1;

  const toSlot = (
    p: Match["participants"][number] | undefined,
    byeFallback: boolean,
  ): RenderSlot => {
    if (!p) {
      return {
        label: byeFallback ? "BYE" : "TBD",
        isWinner: false,
        isBye: byeFallback,
        isTBD: !byeFallback,
      };
    }
    return {
      seed: p.seed_number,
      label: p.team_name || p.display_name,
      isWinner: Boolean(match.winner_participant_id && match.winner_participant_id === p.participant_id),
      isBye: false,
      isTBD: false,
    };
  };

  return [toSlot(p1, false), toSlot(p2, isCompletedBye)];
}

function BracketMatchBox({
  match,
  mirrorSeed = false,
  selected = false,
  onClick,
}: {
  match: Match;
  mirrorSeed?: boolean;
  selected?: boolean;
  onClick?: () => void;
}) {
  const [slotA, slotB] = resolveMatchSlots(match);
  const isLive = match.status === "in_progress";
  const isDone = match.status === "completed";

  const renderRow = (slot: RenderSlot, isTop: boolean) => {
    const seedBadge = (
      <span
        className={`flex w-7 shrink-0 items-center justify-center font-mono text-[11px] font-bold tabular-nums ${
          slot.isWinner
            ? "bg-emerald-500/25 text-emerald-300"
            : "bg-slate-800/90 text-slate-400"
        } ${mirrorSeed ? "border-l border-slate-700/80" : "border-r border-slate-700/80"}`}
      >
        {slot.seed ?? (slot.isBye ? "—" : "·")}
      </span>
    );

    const nameCell = (
      <span
        className={`flex min-w-0 flex-1 items-center justify-between gap-1.5 px-2.5 py-1.5 text-xs ${
          mirrorSeed ? "flex-row-reverse text-right" : "text-left"
        } ${
          slot.isWinner
            ? "font-semibold text-emerald-200"
            : slot.isBye
              ? "italic text-slate-500"
              : slot.isTBD
                ? "text-slate-500"
                : "font-medium text-slate-100"
        }`}
      >
        <span className="truncate">{slot.label}</span>
        {slot.isWinner ? (
          <CheckCircle2Icon className="size-3 shrink-0 text-emerald-400" aria-hidden="true" />
        ) : null}
      </span>
    );

    return (
      <div
        className={`flex min-h-[28px] items-stretch transition-colors ${
          isTop ? "border-b border-slate-700/70" : ""
        } ${
          slot.isWinner
            ? "bg-emerald-950/55"
            : "bg-slate-900/90"
        }`}
      >
        {mirrorSeed ? (
          <>
            {nameCell}
            {seedBadge}
          </>
        ) : (
          <>
            {seedBadge}
            {nameCell}
          </>
        )}
      </div>
    );
  };

  return (
    <button
      type="button"
      onClick={onClick}
      className={`group relative flex w-44 flex-col overflow-hidden rounded-md border text-left shadow-md transition-all focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-emerald-400 ${
        selected
          ? "border-emerald-400 ring-1 ring-emerald-400/50"
          : isLive
            ? "border-cyan-400/80 shadow-cyan-500/15"
            : isDone
              ? "border-slate-600/90 hover:border-emerald-500/60"
              : "border-slate-700/80 hover:border-slate-500"
      }`}
    >
      {renderRow(slotA, true)}
      {renderRow(slotB, false)}
    </button>
  );
}

/**
 * Symmetric split-tree Single Elimination Bracket (Left & Right wings converging into center Grand Final),
 * matching the dark esports tournament bracket aesthetic and scaling from 4/8 slots (6 teams) up to 64 slots (Individual).
 */
export function SymmetricBracket({
  matches,
  tournamentSlug,
  competitionMode = "individual",
  draftMode = "none",
  draftScope = "per_match",
  compact = false,
  onSelectMatch,
}: SymmetricBracketProps) {
  const [zoom, setZoom] = useState(1);
  const [sideFilter, setSideFilter] = useState<SideFilter>("all");
  const [activeMatchId, setActiveMatchId] = useState<string | null>(null);

  const grouped = useMemo(() => {
    const byRound = new Map<number, Match[]>();
    for (const m of matches) {
      const list = byRound.get(m.round_number) ?? [];
      list.push(m);
      byRound.set(m.round_number, list);
    }
    const roundNumbers = Array.from(byRound.keys()).sort((a, b) => a - b);
    for (const r of roundNumbers) {
      byRound.get(r)?.sort((a, b) => a.match_number - b.match_number);
    }
    return { byRound, roundNumbers };
  }, [matches]);

  const activeMatch = useMemo(
    () => matches.find((m) => m.id === activeMatchId) ?? null,
    [matches, activeMatchId],
  );

  if (matches.length === 0) {
    return null;
  }

  const maxRound = grouped.roundNumbers[grouped.roundNumbers.length - 1] ?? 1;
  const finalMatches = grouped.byRound.get(maxRound) ?? [];
  const grandFinal = finalMatches[0];
  const outerRounds = grouped.roundNumbers.filter((r) => r < maxRound);
  const canSplitSymmetric =
    outerRounds.length >= 1 &&
    (grouped.byRound.get(outerRounds[0])?.length ?? 0) >= 2 &&
    finalMatches.length === 1;

  const championSlot = grandFinal
    ? resolveMatchSlots(grandFinal).find((s) => s.isWinner)
    : undefined;

  const roundLabel = (round: number, total: number) => {
    if (round === total) return "Grand Final";
    if (round === total - 1 && total >= 2) return "Semifinal";
    if (round === total - 2 && total >= 3) return "Quarterfinal";
    if (round === total - 3 && total >= 4) return "Round of 16";
    if (round === total - 4 && total >= 5) return "Round of 32";
    if (round === total - 5 && total >= 6) return "Round of 64";
    return `Round ${round}`;
  };

  const handleClickMatch = (m: Match) => {
    setActiveMatchId((prev) => (prev === m.id ? null : m.id));
    onSelectMatch?.(m);
  };

  // Render one wing column of matches with clean vertical spacing + orthogonal connector arms.
  const renderWingColumn = (
    round: number,
    wingMatches: Match[],
    wing: "left" | "right",
    isOutermost: boolean,
  ) => {
    return (
      <div
        key={`${wing}-r${round}`}
        className="flex flex-col"
      >
        <div className="mb-3 text-center">
          <span className="inline-block rounded bg-slate-800/90 px-2 py-0.5 text-[10px] font-semibold tracking-wider text-slate-300 uppercase">
            {roundLabel(round, maxRound)}
          </span>
        </div>
        <div className="flex flex-1 flex-col justify-around gap-3">
          {wingMatches.map((m, idx) => {
            const pairTop = idx % 2 === 0;
            return (
              <div
                key={m.id}
                className="relative flex flex-1 items-center"
              >
                {/* Incoming stem on inner rounds */}
                {!isOutermost ? (
                  <div
                    aria-hidden="true"
                    className={`h-px w-4 shrink-0 bg-slate-600/80 ${
                      wing === "right" ? "order-3" : "order-1"
                    }`}
                  />
                ) : null}

                <div className="order-2">
                  <BracketMatchBox
                    match={m}
                    mirrorSeed={wing === "right"}
                    selected={activeMatchId === m.id}
                    onClick={() => handleClickMatch(m)}
                  />
                </div>

                {/* Outgoing stem towards center */}
                <div
                  aria-hidden="true"
                  className={`relative flex w-5 shrink-0 self-stretch ${
                    wing === "right" ? "order-1" : "order-3"
                  }`}
                >
                  {/* Horizontal connector out from match center */}
                  <span className="absolute top-1/2 left-0 right-0 h-px bg-slate-600/80" />
                  {/* Vertical bracket bar connecting top/bottom pair (when more than 1 match in this wing column) */}
                  {wingMatches.length > 1 ? (
                    <span
                      className={`absolute w-px bg-slate-600/80 ${
                        wing === "left" ? "right-0" : "left-0"
                      } ${pairTop ? "top-1/2 bottom-0" : "top-0 bottom-1/2"}`}
                    />
                  ) : null}
                </div>
              </div>
            );
          })}
        </div>
      </div>
    );
  };

  const leftRoundsToRender =
    sideFilter === "right" || sideFilter === "finals"
      ? []
      : outerRounds;
  const rightRoundsToRender =
    sideFilter === "left" || sideFilter === "finals"
      ? []
      : [...outerRounds].reverse();

  return (
    <div className="flex flex-col gap-3">
      {/* Toolbar: Side Filters + Zoom Controls */}
      {!compact ? (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-border/70 bg-card/60 px-3 py-2">
          <div className="flex flex-wrap items-center gap-1.5">
            <Badge variant="secondary" className="font-mono text-[11px]">
              {competitionMode === "team" ? "Team Bracket" : "Individual Bracket"}
            </Badge>
            <Badge variant="outline" className="font-mono text-[11px]">
              {matches.length} Match · {maxRound} Babak
            </Badge>
          </div>

          <div className="flex flex-wrap items-center gap-1.5">
            {canSplitSymmetric ? (
              <div className="flex items-center rounded-lg border border-border/70 bg-background/70 p-0.5 text-xs">
                {(
                  [
                    ["all", "Semua"],
                    ["left", "Sisi Kiri"],
                    ["right", "Sisi Kanan"],
                    ["finals", "Final"],
                  ] as [SideFilter, string][]
                ).map(([key, label]) => (
                  <button
                    key={key}
                    type="button"
                    onClick={() => setSideFilter(key)}
                    className={`rounded-md px-2.5 py-1 text-xs font-medium transition-colors ${
                      sideFilter === key
                        ? "bg-emerald-500/20 text-emerald-300"
                        : "text-muted-foreground hover:text-foreground"
                    }`}
                  >
                    {label}
                  </button>
                ))}
              </div>
            ) : null}

            <div className="flex items-center gap-1 rounded-lg border border-border/70 bg-background/70 px-1 py-0.5">
              <Button
                type="button"
                size="icon-xs"
                variant="ghost"
                aria-label="Zoom out"
                onClick={() => setZoom((z) => Math.max(0.55, Number((z - 0.15).toFixed(2))))}
              >
                <ZoomOutIcon className="size-3.5" />
              </Button>
              <button
                type="button"
                onClick={() => setZoom(1)}
                className="min-w-10 text-center font-mono text-[11px] text-muted-foreground hover:text-foreground"
              >
                {Math.round(zoom * 100)}%
              </button>
              <Button
                type="button"
                size="icon-xs"
                variant="ghost"
                aria-label="Zoom in"
                onClick={() => setZoom((z) => Math.min(1.3, Number((z + 0.15).toFixed(2))))}
              >
                <ZoomInIcon className="size-3.5" />
              </Button>
            </div>
          </div>
        </div>
      ) : null}

      {/* Esports Diagonal-Striped Symmetric Bracket Canvas */}
      <div
        className="relative overflow-x-auto rounded-2xl border border-slate-800 p-5 shadow-inner sm:p-7"
        style={{
          backgroundColor: "#0a0d14",
          backgroundImage:
            "repeating-linear-gradient(-45deg, rgba(255,255,255,0.025) 0px, rgba(255,255,255,0.025) 4px, transparent 4px, transparent 10px)",
        }}
      >
        <div
          className="inline-flex min-w-full items-stretch justify-center gap-0 transition-transform origin-top-left"
          style={{ transform: `scale(${zoom})`, transformOrigin: "top left" }}
        >
          {canSplitSymmetric ? (
            <>
              {/* LEFT WING: Left -> Right toward Center */}
              {leftRoundsToRender.map((round, idx) => {
                const roundList = grouped.byRound.get(round) ?? [];
                const half = Math.ceil(roundList.length / 2);
                const leftHalf = roundList.slice(0, half);
                return renderWingColumn(round, leftHalf, "left", idx === 0);
              })}

              {/* CENTER: GRAND FINAL + CHAMPION */}
              {grandFinal ? (
                <div className="mx-2 flex flex-col items-center justify-center gap-4 px-2">
                  {/* Champion Trophy Banner */}
                  <div className="flex flex-col items-center gap-1.5 rounded-xl border border-amber-500/35 bg-gradient-to-b from-amber-500/15 to-slate-900/90 px-4 py-2.5 text-center shadow-lg">
                    <div className="flex items-center gap-1.5 text-[10px] font-bold tracking-widest text-amber-300 uppercase">
                      <CrownIcon className="size-3.5" aria-hidden="true" />
                      Champion
                    </div>
                    <div className="max-w-44 truncate text-sm font-bold text-white">
                      {championSlot ? championSlot.label : "Menunggu Pemenang"}
                    </div>
                  </div>

                  {/* Grand Final Card */}
                  <div className="flex flex-col items-center gap-2">
                    <span className="inline-flex items-center gap-1 rounded bg-emerald-500/20 px-2.5 py-0.5 text-[10px] font-bold tracking-wider text-emerald-300 uppercase">
                      <TrophyIcon className="size-3" aria-hidden="true" />
                      Grand Final
                    </span>
                    <BracketMatchBox
                      match={grandFinal}
                      selected={activeMatchId === grandFinal.id}
                      onClick={() => handleClickMatch(grandFinal)}
                    />
                  </div>
                </div>
              ) : null}

              {/* RIGHT WING: Right -> Left toward Center (Seed badges mirrored on outer edge!) */}
              {rightRoundsToRender.map((round, idx) => {
                const roundList = grouped.byRound.get(round) ?? [];
                const half = Math.ceil(roundList.length / 2);
                const rightHalf = roundList.slice(half);
                const isOutermost = idx === rightRoundsToRender.length - 1;
                return renderWingColumn(round, rightHalf, "right", isOutermost);
              })}
            </>
          ) : (
            /* Fallback for 2-team single final or non-binary formats (Round Robin / League) */
            <div className="flex items-start gap-6">
              {grouped.roundNumbers.map((round) => (
                <div key={round} className="flex flex-col gap-3">
                  <div className="text-center">
                    <span className="inline-block rounded bg-slate-800 px-2.5 py-0.5 text-[10px] font-semibold tracking-wider text-slate-300 uppercase">
                      {roundLabel(round, maxRound)}
                    </span>
                  </div>
                  {(grouped.byRound.get(round) ?? []).map((m) => (
                    <BracketMatchBox
                      key={m.id}
                      match={m}
                      selected={activeMatchId === m.id}
                      onClick={() => handleClickMatch(m)}
                    />
                  ))}
                </div>
              ))}
            </div>
          )}
        </div>
      </div>

      {/* Interactive Selected Match Detail Drawer */}
      {activeMatch && !compact ? (
        <div className="flex flex-col gap-3 rounded-xl border border-emerald-500/35 bg-card/80 p-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap items-center gap-2">
              <Badge variant="default">{activeMatch.title}</Badge>
              <Badge variant="outline" className="capitalize">
                {activeMatch.status.replace(/_/g, " ")}
              </Badge>
              {activeMatch.scheduled_at ? (
                <span className="inline-flex items-center gap-1 text-xs text-muted-foreground">
                  <CalendarIcon className="size-3.5" />
                  {new Date(activeMatch.scheduled_at).toLocaleString("id-ID")}
                </span>
              ) : null}
            </div>
            {competitionMode === "team" &&
            draftMode !== "none" &&
            tournamentSlug ? (
              <Button
                size="sm"
                variant="outline"
                render={
                  <Link
                    href={
                      draftScope === "per_match"
                        ? `/t/${tournamentSlug}/draft?match=${activeMatch.id}`
                        : `/t/${tournamentSlug}/draft`
                    }
                  />
                }
              >
                <SparklesIcon data-icon="inline-start" aria-hidden="true" />
                {draftScope === "per_match" ? "Buka Draft Match Ini" : "Buka Ruang Draft"}
              </Button>
            ) : null}
          </div>

          <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
            {activeMatch.races.map((rc) => (
              <div
                key={rc.id}
                className="flex flex-col gap-1 rounded-lg border border-border/70 bg-background/60 px-3 py-2 text-xs"
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="font-semibold text-foreground">{rc.title}</span>
                  <Badge variant="outline" className="text-[10px]">
                    {rc.status}
                  </Badge>
                </div>
                <div className="flex flex-wrap items-center gap-1.5 text-muted-foreground">
                  <FlagIcon className="size-3 text-emerald-400" />
                  <span className="font-medium text-foreground">
                    {rc.track_name} {rc.distance_meters}m
                  </span>
                  <span>· {rc.surface.toUpperCase()}</span>
                  {rc.direction ? <span className="capitalize">· {rc.direction}</span> : null}
                  {rc.ground_condition ? (
                    <span className="capitalize">· {rc.ground_condition}</span>
                  ) : null}
                  <span className="capitalize">· {rc.weather}</span>
                  <span className="capitalize">· {rc.season}</span>
                </div>
              </div>
            ))}
          </div>
        </div>
      ) : null}
    </div>
  );
}
