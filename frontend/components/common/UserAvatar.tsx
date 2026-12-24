"use client";

import { useState } from "react";
import { cn } from "@/lib/utils";

export interface UserAvatarProps {
  name: string;
  avatarUrl?: string;
  discordConnected?: boolean;
  size?: "sm" | "md" | "lg";
  className?: string;
}

function getInitials(name: string): string {
  const parts = name
    .trim()
    .split(/\s+/)
    .filter(Boolean);
  if (parts.length === 0) return "U";
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return (parts[0][0] + parts[1][0]).toUpperCase();
}

const SIZE_CLASSES = {
  sm: "size-7 text-[11px]",
  md: "size-9 text-xs",
  lg: "size-14 text-base",
};

/**
 * Displays the user's Discord profile picture when connected, with an automatic
 * clean initials fallback if no Discord avatar is set or image loading fails.
 */
export function UserAvatar({
  name,
  avatarUrl,
  discordConnected = false,
  size = "sm",
  className,
}: UserAvatarProps) {
  const [imgError, setImgError] = useState(false);
  const showImage = Boolean(avatarUrl && avatarUrl.trim() && !imgError);

  return (
    <div
      className={cn(
        "relative inline-flex shrink-0 items-center justify-center overflow-hidden rounded-full bg-gradient-to-br from-emerald-500/25 to-cyan-500/25 font-semibold text-emerald-200 ring-1 ring-border",
        discordConnected && "ring-indigo-400/60",
        SIZE_CLASSES[size],
        className,
      )}
    >
      {showImage ? (
        <img
          src={avatarUrl}
          alt={name}
          referrerPolicy="no-referrer"
          onError={() => setImgError(true)}
          className="size-full object-cover"
        />
      ) : (
        <span aria-hidden="true">{getInitials(name)}</span>
      )}
    </div>
  );
}
