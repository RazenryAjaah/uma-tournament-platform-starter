"use client";

import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";
import { BellIcon, CheckCheckIcon, ExternalLinkIcon } from "lucide-react";

import { useAuth } from "@/components/providers/AuthProvider";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  listMyNotifications,
  markAllNotificationsRead,
  markNotificationRead,
  type UserNotification,
} from "@/lib/api/notifications";

function formatRelativeTime(iso: string): string {
  const diffSec = Math.max(0, Math.floor((Date.now() - new Date(iso).getTime()) / 1000));
  if (diffSec < 60) return "just now";
  if (diffSec < 3600) return `${Math.floor(diffSec / 60)}m ago`;
  if (diffSec < 86400) return `${Math.floor(diffSec / 3600)}h ago`;
  return `${Math.floor(diffSec / 86400)}d ago`;
}

export function NotificationBell() {
  const { principal } = useAuth();
  const [open, setOpen] = useState(false);
  const [unread, setUnread] = useState(0);
  const [items, setItems] = useState<UserNotification[]>([]);
  const panelRef = useRef<HTMLDivElement>(null);

  const loadInbox = useCallback(async () => {
    if (!principal) return;
    try {
      const data = await listMyNotifications();
      setUnread(data.unread_count);
      setItems(data.notifications);
    } catch {
      // Ignore transient network errors quietly.
    }
  }, [principal]);

  useEffect(() => {
    if (!principal) {
      setUnread(0);
      setItems([]);
      return;
    }
    void loadInbox();
    const id = setInterval(() => void loadInbox(), 25000);
    return () => clearInterval(id);
  }, [principal, loadInbox]);

  useEffect(() => {
    if (!open) return;
    function handleOutside(e: MouseEvent) {
      if (panelRef.current && !panelRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    }
    document.addEventListener("mousedown", handleOutside);
    return () => document.removeEventListener("mousedown", handleOutside);
  }, [open]);

  if (!principal) return null;

  async function handleReadAll() {
    await markAllNotificationsRead();
    setUnread(0);
    setItems((prev) =>
      prev.map((n) => ({ ...n, read_at: n.read_at ?? new Date().toISOString() })),
    );
  }

  async function handleOpenItem(n: UserNotification) {
    if (!n.read_at) {
      void markNotificationRead(n.id).catch(() => {});
      setUnread((c) => Math.max(0, c - 1));
      setItems((prev) =>
        prev.map((it) =>
          it.id === n.id ? { ...it, read_at: new Date().toISOString() } : it,
        ),
      );
    }
    setOpen(false);
  }

  return (
    <div ref={panelRef} className="relative">
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label={`Notifications (${unread} unread)`}
        onClick={() => {
          const next = !open;
          setOpen(next);
          if (next) void loadInbox();
        }}
        className="relative"
      >
        <BellIcon className="size-4" aria-hidden="true" />
        {unread > 0 ? (
          <span className="absolute -top-0.5 -right-0.5 flex min-w-4 items-center justify-center rounded-full bg-rose-500 px-1 text-[10px] font-bold text-white tabular-nums">
            {unread > 9 ? "9+" : unread}
          </span>
        ) : null}
      </Button>

      {open ? (
        <div className="absolute right-0 mt-2 w-80 sm:w-96 rounded-xl border border-border bg-card shadow-2xl z-50 overflow-hidden">
          <div className="flex items-center justify-between border-b px-4 py-3">
            <div className="flex items-center gap-2">
              <span className="text-sm font-semibold">Notifications</span>
              {unread > 0 ? (
                <Badge variant="destructive" className="text-[10px]">
                  {unread} new
                </Badge>
              ) : null}
            </div>
            {unread > 0 ? (
              <Button variant="ghost" size="xs" onClick={() => void handleReadAll()}>
                <CheckCheckIcon data-icon="inline-start" aria-hidden="true" />
                Mark all read
              </Button>
            ) : null}
          </div>

          <div className="max-h-96 overflow-y-auto divide-y divide-border/60">
            {items.length === 0 ? (
              <div className="px-4 py-8 text-center text-xs text-muted-foreground">
                No notifications yet. Official schedule, draft turn, payment, and
                announcement alerts appear here.
              </div>
            ) : (
              items.map((n) => (
                <div
                  key={n.id}
                  className={`flex flex-col gap-1 px-4 py-3 text-xs transition-colors ${
                    n.read_at ? "opacity-70" : "bg-emerald-500/5"
                  }`}
                >
                  <div className="flex items-center justify-between gap-2">
                    <Badge variant="outline" className="text-[10px] uppercase">
                      {n.category.replace(/_/g, " ")}
                    </Badge>
                    <span className="text-[11px] text-muted-foreground">
                      {formatRelativeTime(n.created_at)}
                    </span>
                  </div>
                  <span className="font-semibold text-foreground">{n.title}</span>
                  <p className="text-muted-foreground leading-relaxed">
                    {n.message}
                  </p>
                  {n.action_url ? (
                    <div className="pt-1">
                      <Link
                        href={n.action_url}
                        onClick={() => void handleOpenItem(n)}
                        className="inline-flex items-center gap-1 font-medium text-emerald-400 hover:underline"
                      >
                        Open
                        <ExternalLinkIcon className="size-3" aria-hidden="true" />
                      </Link>
                    </div>
                  ) : null}
                </div>
              ))
            )}
          </div>
        </div>
      ) : null}
    </div>
  );
}
