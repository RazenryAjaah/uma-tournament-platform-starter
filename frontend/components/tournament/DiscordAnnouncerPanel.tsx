"use client";

import { useCallback, useEffect, useState } from "react";
import type { FormEvent } from "react";
import {
  BotIcon,
  RadioIcon,
  SaveIcon,
  SendIcon,
  TerminalIcon,
} from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Field, FieldDescription, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import {
  getPublicDiscordBotStatus,
  listTournamentDiscordLogs,
  sendTournamentDiscordTest,
  type DiscordBotStatus,
  type DiscordDispatchLog,
} from "@/lib/api/discord";
import {
  updateTournamentDiscordConfig,
  type Tournament,
} from "@/lib/api/tournaments";

export interface DiscordAnnouncerPanelProps {
  orgId: string;
  tournament: Tournament;
  busyKey: string | null;
  runAction: (key: string, fn: () => Promise<string>) => Promise<void>;
}

export function DiscordAnnouncerPanel({
  orgId,
  tournament,
  busyKey,
  runAction,
}: DiscordAnnouncerPanelProps) {
  const [botStatus, setBotStatus] = useState<DiscordBotStatus | null>(null);
  const [logs, setLogs] = useState<DiscordDispatchLog[]>([]);

  const [guildId, setGuildId] = useState(tournament.discord_guild_id ?? "");
  const [channelId, setChannelId] = useState(
    tournament.discord_channel_id ?? "",
  );
  const [roleId, setRoleId] = useState(tournament.discord_role_id ?? "");
  const [enabled, setEnabled] = useState(
    Boolean(tournament.discord_announce_enabled),
  );

  useEffect(() => {
    setGuildId(tournament.discord_guild_id ?? "");
    setChannelId(tournament.discord_channel_id ?? "");
    setRoleId(tournament.discord_role_id ?? "");
    setEnabled(Boolean(tournament.discord_announce_enabled));
  }, [
    tournament.discord_guild_id,
    tournament.discord_channel_id,
    tournament.discord_role_id,
    tournament.discord_announce_enabled,
  ]);

  const loadDiscordState = useCallback(async () => {
    const [st, logList] = await Promise.all([
      getPublicDiscordBotStatus().catch(() => null),
      listTournamentDiscordLogs(orgId, tournament.id).catch(
        () => [] as DiscordDispatchLog[],
      ),
    ]);
    setBotStatus(st);
    setLogs(logList);
  }, [orgId, tournament.id]);

  useEffect(() => {
    void loadDiscordState();
  }, [loadDiscordState]);

  return (
    <Card className="mt-4 border-indigo-500/30">
      <CardHeader>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-col gap-1">
            <CardTitle className="flex items-center gap-2 text-base">
              <BotIcon className="size-4 text-indigo-400" aria-hidden="true" />
              OWI Discord Announcer Bot (disgoorg/disgo)
            </CardTitle>
            <CardDescription>
              Automatically broadcasts official announcements, schedule updates,
              and registration/check-in alerts to a dedicated Discord channel
              without slowing down the API.
            </CardDescription>
          </div>
          <Badge
            variant={botStatus?.bot_online ? "default" : "secondary"}
            className="gap-1.5"
          >
            <RadioIcon className="size-3" aria-hidden="true" />
            {botStatus?.bot_online
              ? `Online (@${botStatus.bot_username})`
              : botStatus?.bot_enabled
                ? "Connecting..."
                : "Standby (Set DISCORD_BOT_ENABLED=true)"}
          </Badge>
        </div>
      </CardHeader>

      <CardContent className="flex flex-col gap-5">
        <form
          onSubmit={(e: FormEvent<HTMLFormElement>) => {
            e.preventDefault();
            void runAction("save-discord-cfg", async () => {
              await updateTournamentDiscordConfig(orgId, tournament.id, {
                discord_guild_id: guildId,
                discord_channel_id: channelId,
                discord_role_id: roleId,
                discord_announce_enabled: enabled,
              });
              await loadDiscordState();
              return "Discord announcement channel settings saved.";
            });
          }}
          className="flex flex-col gap-4"
        >
          <FieldGroup className="grid grid-cols-1 gap-4 sm:grid-cols-3">
            <Field>
              <FieldLabel htmlFor="dc-ch">Announcement Channel ID</FieldLabel>
              <Input
                id="dc-ch"
                value={channelId}
                onChange={(e) => setChannelId(e.target.value)}
                placeholder="1234567890123456789"
                className="font-mono"
              />
              <FieldDescription>
                Or run <code>/owi-bind slug:{tournament.slug}</code> inside the
                target Discord channel!
              </FieldDescription>
            </Field>
            <Field>
              <FieldLabel htmlFor="dc-role">
                Role Mention ID (optional)
              </FieldLabel>
              <Input
                id="dc-role"
                value={roleId}
                onChange={(e) => setRoleId(e.target.value)}
                placeholder="9876543210987654321"
                className="font-mono"
              />
              <FieldDescription>
                Mentioned on urgent announcements &amp; check-in calls.
              </FieldDescription>
            </Field>
            <Field>
              <FieldLabel htmlFor="dc-guild">
                Discord Server / Guild ID (optional)
              </FieldLabel>
              <Input
                id="dc-guild"
                value={guildId}
                onChange={(e) => setGuildId(e.target.value)}
                placeholder="112233445566778899"
                className="font-mono"
              />
            </Field>
          </FieldGroup>

          <label className="flex items-center gap-2 text-xs text-muted-foreground">
            <input
              type="checkbox"
              checked={enabled}
              onChange={(e) => setEnabled(e.target.checked)}
            />
            Enable automatic Discord announcements for this tournament
          </label>

          <div className="flex flex-wrap items-center gap-2">
            <Button type="submit" size="sm" disabled={busyKey !== null}>
              <SaveIcon data-icon="inline-start" aria-hidden="true" />
              Save Discord Channel
            </Button>
            <Button
              type="button"
              size="sm"
              variant="outline"
              disabled={busyKey !== null || !botStatus?.bot_enabled}
              onClick={() =>
                void runAction("test-discord", async () => {
                  const res = await sendTournamentDiscordTest(
                    orgId,
                    tournament.id,
                  );
                  await loadDiscordState();
                  return `Test announcement delivered to Discord (message ID: ${res.message_id}).`;
                })
              }
            >
              <SendIcon data-icon="inline-start" aria-hidden="true" />
              Send Test Announcement
            </Button>
          </div>
        </form>

        {/* Slash Commands Cheatsheet */}
        <div className="flex flex-col gap-2 rounded-lg border border-border/70 bg-muted/20 p-3 text-xs">
          <span className="flex items-center gap-1.5 font-semibold text-foreground">
            <TerminalIcon className="size-3.5 text-indigo-400" aria-hidden="true" />
            Available OWI Bot Slash Commands
          </span>
          <div className="flex flex-wrap gap-1.5">
            {(
              botStatus?.slash_commands ?? [
                "/owi-tournaments",
                "/owi-info",
                "/owi-status",
                "/owi-announcements",
                "/owi-bind",
              ]
            ).map((cmd) => (
              <Badge key={cmd} variant="outline" className="font-mono">
                {cmd}
              </Badge>
            ))}
          </div>
        </div>

        {/* Recent Delivery Logs */}
        {logs.length > 0 ? (
          <div className="flex flex-col gap-2">
            <span className="text-xs font-semibold text-muted-foreground uppercase">
              Recent Discord Delivery Log
            </span>
            <div className="overflow-x-auto">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Time</TableHead>
                    <TableHead>Event</TableHead>
                    <TableHead>Title</TableHead>
                    <TableHead>Status</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {logs.slice(0, 8).map((l) => (
                    <TableRow key={l.id}>
                      <TableCell className="font-mono text-xs whitespace-nowrap">
                        {new Date(l.created_at).toLocaleString()}
                      </TableCell>
                      <TableCell className="font-mono text-xs">
                        {l.event_type}
                      </TableCell>
                      <TableCell className="text-xs">
                        {l.title || "—"}
                        {l.error_message ? (
                          <span className="block text-[11px] text-rose-400">
                            {l.error_message}
                          </span>
                        ) : null}
                      </TableCell>
                      <TableCell>
                        <Badge
                          variant={
                            l.status === "sent"
                              ? "default"
                              : l.status === "failed"
                                ? "destructive"
                                : "secondary"
                          }
                        >
                          {l.status}
                        </Badge>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          </div>
        ) : null}
      </CardContent>
    </Card>
  );
}
