"use client";

import { CloudSunIcon, CompassIcon, FlagIcon, LayersIcon, SparklesIcon } from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import type { RaceConditionPreset, TournamentRaceConditions } from "@/lib/api/tournaments";

function formatPresetSummary(rc: RaceConditionPreset) {
  return {
    track: `${rc.track_name} ${rc.distance_meters}m`,
    surface: rc.surface?.toUpperCase() || "TURF",
    direction: rc.direction || "right",
    ground: rc.ground_condition || "firm",
    weather: rc.weather || "sunny",
    season: rc.season || "spring",
  };
}

export function RaceConditionBanner({
  raceConditions,
}: {
  raceConditions?: TournamentRaceConditions;
}) {
  const def = raceConditions?.default;
  const roundEntries = Object.entries(raceConditions?.rounds ?? {}).sort(
    ([a], [b]) => Number(a) - Number(b),
  );

  if (!def && roundEntries.length === 0) {
    return (
      <Card className="border-emerald-500/25 bg-card/60">
        <CardHeader className="pb-3">
          <div className="flex items-center justify-between gap-2">
            <CardTitle className="flex items-center gap-2 text-base">
              <FlagIcon className="size-4 text-emerald-400" aria-hidden="true" />
              Detail Track &amp; Kondisi Race (Ditentukan Panitia)
            </CardTitle>
            <Badge variant="outline">Mode Individual · Tanpa Draft Pick</Badge>
          </div>
          <CardDescription>
            Turnamen Individual tidak menggunakan sistem Draft Pick. Detail track &amp; kondisi
            akan diumumkan panitia sebelum pertandingan dimulai.
          </CardDescription>
        </CardHeader>
      </Card>
    );
  }

  const main = def ? formatPresetSummary(def) : null;

  return (
    <Card className="border-emerald-500/35 bg-gradient-to-br from-emerald-950/20 via-card/80 to-card/80">
      <CardHeader className="pb-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <CardTitle className="flex items-center gap-2 text-base">
            <FlagIcon className="size-4 text-emerald-400" aria-hidden="true" />
            Track &amp; Kondisi Resmi (Pilihan Panitia)
          </CardTitle>
          <Badge variant="secondary" className="border-emerald-500/30 bg-emerald-500/15 text-emerald-300">
            Individual · Tanpa Draft Pick
          </Badge>
        </div>
        <CardDescription>
          Seluruh peserta Individual bertanding menggunakan preset track &amp; kondisi yang sudah
          ditetapkan panitia berikut ini.
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-3">
        {main ? (
          <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-3 lg:grid-cols-6">
            <div className="rounded-lg border border-border/70 bg-background/60 px-3 py-2">
              <span className="text-[10px] font-medium tracking-wider text-muted-foreground uppercase">
                Track &amp; Jarak
              </span>
              <p className="mt-0.5 text-sm font-bold text-foreground">{main.track}</p>
            </div>
            <div className="rounded-lg border border-border/70 bg-background/60 px-3 py-2">
              <span className="flex items-center gap-1 text-[10px] font-medium tracking-wider text-muted-foreground uppercase">
                <LayersIcon className="size-3" /> Surface
              </span>
              <p className="mt-0.5 text-sm font-semibold text-emerald-300">{main.surface}</p>
            </div>
            <div className="rounded-lg border border-border/70 bg-background/60 px-3 py-2">
              <span className="flex items-center gap-1 text-[10px] font-medium tracking-wider text-muted-foreground uppercase">
                <CompassIcon className="size-3" /> Arah
              </span>
              <p className="mt-0.5 text-sm font-semibold capitalize text-foreground">{main.direction}</p>
            </div>
            <div className="rounded-lg border border-border/70 bg-background/60 px-3 py-2">
              <span className="text-[10px] font-medium tracking-wider text-muted-foreground uppercase">
                Kondisi Lintasan
              </span>
              <p className="mt-0.5 text-sm font-semibold capitalize text-foreground">{main.ground}</p>
            </div>
            <div className="rounded-lg border border-border/70 bg-background/60 px-3 py-2">
              <span className="flex items-center gap-1 text-[10px] font-medium tracking-wider text-muted-foreground uppercase">
                <CloudSunIcon className="size-3" /> Cuaca
              </span>
              <p className="mt-0.5 text-sm font-semibold capitalize text-foreground">{main.weather}</p>
            </div>
            <div className="rounded-lg border border-border/70 bg-background/60 px-3 py-2">
              <span className="flex items-center gap-1 text-[10px] font-medium tracking-wider text-muted-foreground uppercase">
                <SparklesIcon className="size-3" /> Musim
              </span>
              <p className="mt-0.5 text-sm font-semibold capitalize text-foreground">{main.season}</p>
            </div>
          </div>
        ) : null}

        {def?.notes ? (
          <p className="text-xs text-muted-foreground">Catatan panitia: {def.notes}</p>
        ) : null}

        {roundEntries.length > 0 ? (
          <div className="flex flex-col gap-1.5 pt-1">
            <span className="text-xs font-semibold text-foreground">
              Kondisi Khusus per Babak:
            </span>
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3">
              {roundEntries.map(([roundNum, preset]) => {
                const s = formatPresetSummary(preset);
                return (
                  <div
                    key={roundNum}
                    className="flex flex-col gap-0.5 rounded-lg border border-border/70 bg-background/50 px-3 py-2 text-xs"
                  >
                    <span className="font-semibold text-emerald-300">Babak {roundNum}</span>
                    <span className="font-medium text-foreground">
                      {s.track} ({s.surface} · {s.direction})
                    </span>
                    <span className="capitalize text-muted-foreground">
                      {s.ground} · {s.weather} · {s.season}
                    </span>
                  </div>
                );
              })}
            </div>
          </div>
        ) : null}
      </CardContent>
    </Card>
  );
}
