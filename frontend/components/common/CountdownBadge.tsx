"use client";

import { useEffect, useState } from "react";
import { ClockIcon } from "lucide-react";

import { Badge } from "@/components/ui/badge";

interface CountdownBadgeProps {
  targetIso?: string;
  label: string;
  expiredLabel?: string;
}

function formatRemaining(ms: number): string {
  if (ms <= 0) return "00:00";
  const totalSec = Math.floor(ms / 1000);
  const days = Math.floor(totalSec / 86400);
  const hours = Math.floor((totalSec % 86400) / 3600);
  const mins = Math.floor((totalSec % 3600) / 60);
  const secs = totalSec % 60;
  const pad = (n: number) => String(n).padStart(2, "0");
  if (days > 0) return `${days}d ${pad(hours)}h ${pad(mins)}m`;
  if (hours > 0) return `${pad(hours)}h ${pad(mins)}m ${pad(secs)}s`;
  return `${pad(mins)}:${pad(secs)}`;
}

export function CountdownBadge({
  targetIso,
  label,
  expiredLabel = "Started",
}: CountdownBadgeProps) {
  const [now, setNow] = useState<number | null>(null);

  useEffect(() => {
    setNow(Date.now());
    const id = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(id);
  }, []);

  if (!targetIso) return null;
  const targetMs = new Date(targetIso).getTime();
  if (Number.isNaN(targetMs)) return null;

  const diff = now === null ? null : targetMs - now;
  const isUrgent = diff !== null && diff > 0 && diff < 3600_000;

  return (
    <Badge
      variant={isUrgent ? "destructive" : "outline"}
      className="gap-1.5 font-mono text-xs tabular-nums"
    >
      <ClockIcon className="size-3" aria-hidden="true" />
      <span>{label}:</span>
      <span>
        {diff === null
          ? "--:--"
          : diff <= 0
            ? expiredLabel
            : formatRemaining(diff)}
      </span>
    </Badge>
  );
}
