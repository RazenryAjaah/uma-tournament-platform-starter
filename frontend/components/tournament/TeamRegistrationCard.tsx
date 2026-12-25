"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import type { FormEvent } from "react";
import {
  CheckCircle2Icon,
  CopyIcon,
  CrownIcon,
  KeyRoundIcon,
  LogInIcon,
  SendIcon,
  Trash2Icon,
  UserPlusIcon,
  UsersIcon,
} from "lucide-react";

import { useToast } from "@/components/providers/ToastProvider";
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
import { Field, FieldDescription, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Spinner } from "@/components/ui/spinner";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import {
  createCaptainTeam,
  inviteUserToTeam,
  joinTeamByInviteCode,
  removeTeamMember,
  type PublicTournament,
  type TeamDetail,
} from "@/lib/api/tournaments";
import type { Principal } from "@/lib/api/types";

export interface TeamRegistrationCardProps {
  tournament: PublicTournament;
  teams: TeamDetail[];
  principal: Principal | null;
  initialInviteCode?: string;
  onUpdated: () => Promise<void>;
}

export function TeamRegistrationCard({
  tournament,
  teams,
  principal,
  initialInviteCode = "",
  onUpdated,
}: TeamRegistrationCardProps) {
  const { pushToast } = useToast();
  const [tab, setTab] = useState<"create" | "join">(initialInviteCode ? "join" : "create");

  // Create Team (Captain) state
  const [teamName, setTeamName] = useState("");
  const [teamTag, setTeamTag] = useState("");
  const [captainDisplayName, setCaptainDisplayName] = useState(
    principal?.user.display_name ?? "",
  );
  const [captainUmaId, setCaptainUmaId] = useState(principal?.user.uma_id ?? "");

  // Join Team (Invite Code) state
  const [inviteCode, setInviteCode] = useState(initialInviteCode);
  const [memberDisplayName, setMemberDisplayName] = useState(
    principal?.user.display_name ?? "",
  );
  const [memberUmaId, setMemberUmaId] = useState(principal?.user.uma_id ?? "");

  // Direct Invite state (for Captain)
  const [inviteIdent, setInviteIdent] = useState("");
  const [busy, setBusy] = useState(false);
  const [errMsg, setErrMsg] = useState<string | null>(null);
  const [okMsg, setOkMsg] = useState<string | null>(null);

  useEffect(() => {
    if (initialInviteCode) {
      setInviteCode(initialInviteCode);
      setTab("join");
    }
  }, [initialInviteCode]);

  useEffect(() => {
    if (principal) {
      if (!captainDisplayName) setCaptainDisplayName(principal.user.display_name);
      if (!memberDisplayName) setMemberDisplayName(principal.user.display_name);
      if (!captainUmaId && principal.user.uma_id) setCaptainUmaId(principal.user.uma_id);
      if (!memberUmaId && principal.user.uma_id) setMemberUmaId(principal.user.uma_id);
    }
  }, [principal, captainDisplayName, memberDisplayName, captainUmaId, memberUmaId]);

  const myTeam = principal
    ? teams.find(
        (tm) =>
          tm.captain_user_id === principal.user.id ||
          tm.members.some((m) => m.user_id === principal.user.id),
      ) ?? null
    : null;
  const isMyTeamCaptain = Boolean(principal && myTeam && myTeam.captain_user_id === principal.user.id);
  const maxTeams = tournament.max_teams ?? 6;

  async function handleCreateTeam(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setErrMsg(null);
    setOkMsg(null);
    try {
      const res = await createCaptainTeam(tournament.id, {
        team_name: teamName.trim(),
        team_tag: teamTag.trim() || undefined,
        entry_display_name: captainDisplayName.trim() || principal?.user.display_name || "",
        uma_id: captainUmaId.trim() || undefined,
      });
      setOkMsg(
        tournament.registration_type === "paid"
          ? `Tim "${res.team.name}" berhasil dibuat! Bagikan kode invite ${res.team.invite_code} ke temanmu, lalu selesaikan 1x pembayaran tim di Portal Peserta.`
          : `Tim "${res.team.name}" berhasil terdaftar! Bagikan kode invite ${res.team.invite_code} ke anggota timmu.`,
      );
      await onUpdated();
    } catch (err) {
      setErrMsg(err instanceof Error ? err.message : "Gagal membuat tim.");
    } finally {
      setBusy(false);
    }
  }

  async function handleJoinTeam(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setErrMsg(null);
    setOkMsg(null);
    try {
      const res = await joinTeamByInviteCode(tournament.id, {
        invite_code: inviteCode.trim(),
        entry_display_name: memberDisplayName.trim() || principal?.user.display_name || "",
        uma_id: memberUmaId.trim() || undefined,
      });
      setOkMsg(`Berhasil bergabung ke tim "${res.team.name}"!`);
      await onUpdated();
    } catch (err) {
      setErrMsg(err instanceof Error ? err.message : "Kode invite tidak valid atau tim sudah penuh.");
    } finally {
      setBusy(false);
    }
  }

  async function handleDirectInvite(e: FormEvent) {
    e.preventDefault();
    if (!myTeam || !inviteIdent.trim()) return;
    setBusy(true);
    setErrMsg(null);
    try {
      const inv = await inviteUserToTeam(tournament.id, myTeam.id, inviteIdent.trim());
      setInviteIdent("");
      pushToast({
        title: "Undangan Tim Terkirim",
        description: `Undangan dikirim ke ${inv.invited_display_name} (@${inv.invited_username}).`,
        variant: "success",
      });
    } catch (err) {
      setErrMsg(err instanceof Error ? err.message : "Gagal mengirim undangan.");
    } finally {
      setBusy(false);
    }
  }

  async function handleKickOrLeave(memberUserId: string) {
    if (!myTeam) return;
    setBusy(true);
    setErrMsg(null);
    try {
      await removeTeamMember(tournament.id, myTeam.id, memberUserId);
      pushToast({
        title: "Roster Diperbarui",
        description: "Anggota telah dikeluarkan dari roster tim.",
        variant: "info",
      });
      await onUpdated();
    } catch (err) {
      setErrMsg(err instanceof Error ? err.message : "Gagal mengeluarkan anggota.");
    } finally {
      setBusy(false);
    }
  }

  function copyInviteLink(code: string) {
    if (typeof window === "undefined") return;
    const url = `${window.location.origin}/t/${tournament.slug}?invite=${encodeURIComponent(code)}`;
    void navigator.clipboard.writeText(url);
    pushToast({
      title: "Link Invite Disalin!",
      description: `Kirim link ini ke teman satu timmu (Kode: ${code}).`,
      variant: "success",
    });
  }

  return (
    <Card className="border-emerald-500/30 bg-card/80">
      <CardHeader>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <CardTitle className="flex items-center gap-2 text-base">
            <UsersIcon className="size-4 text-emerald-400" aria-hidden="true" />
            Pendaftaran Tim (Kapten + Invite)
          </CardTitle>
          <div className="flex items-center gap-1.5">
            <Badge variant="secondary" className="font-mono">
              {teams.length} / {maxTeams} Tim
            </Badge>
            <Badge variant="outline" className="font-mono">
              {tournament.team_size} Pemain/Tim · Max {tournament.max_participants} Pemain
            </Badge>
          </div>
        </div>
        <CardDescription>
          Cukup <strong>Kapten Tim</strong> yang mendaftarkan tim
          {tournament.registration_type === "paid"
            ? ` (bayar 1× ${tournament.entry_fee_currency} ${tournament.entry_fee_amount.toLocaleString()} untuk seluruh anggota tim)`
            : " (Gratis)"}
          , lalu undang rekan satu tim menggunakan <strong>Kode Invite</strong> atau{" "}
          <strong>Username / Discord</strong>.
        </CardDescription>
      </CardHeader>

      <CardContent className="flex flex-col gap-4">
        {errMsg ? (
          <Alert variant="destructive">
            <AlertTitle>Gagal</AlertTitle>
            <AlertDescription>{errMsg}</AlertDescription>
          </Alert>
        ) : null}
        {okMsg ? (
          <Alert>
            <CheckCircle2Icon className="size-4 text-emerald-400" />
            <AlertTitle>Berhasil</AlertTitle>
            <AlertDescription>{okMsg}</AlertDescription>
          </Alert>
        ) : null}

        {!principal ? (
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-border/70 bg-background/50 p-4">
            <p className="text-sm text-muted-foreground">
              Login terlebih dahulu untuk membuat tim sebagai Kapten atau bergabung menggunakan kode
              invite dari Kapten timmu.
            </p>
            <Button render={<Link href="/auth/login" />}>
              <LogInIcon data-icon="inline-start" aria-hidden="true" />
              Masuk / Daftar Akun
            </Button>
          </div>
        ) : myTeam ? (
          /* Signed-in user is already part of a Team -> Manage Roster & Invite! */
          <div className="flex flex-col gap-4 rounded-xl border border-emerald-500/35 bg-emerald-950/15 p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <CrownIcon className="size-4 text-amber-300" aria-hidden="true" />
                <span className="text-base font-bold">{myTeam.name}</span>
                {myTeam.tag ? (
                  <Badge variant="outline" className="font-mono text-xs">
                    [{myTeam.tag}]
                  </Badge>
                ) : null}
                <Badge variant="secondary" className="capitalize">
                  {myTeam.member_count} / {myTeam.max_size} Pemain
                </Badge>
              </div>
              {tournament.registration_type === "paid" && isMyTeamCaptain ? (
                <Button size="sm" variant="outline" render={<Link href="/app" />}>
                  Kelola Pembayaran Tim di Portal
                </Button>
              ) : null}
            </div>

            {myTeam.invite_code ? (
              <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-border/70 bg-background/70 px-3 py-2.5">
                <div className="flex items-center gap-2 text-xs">
                  <KeyRoundIcon className="size-4 text-emerald-400" />
                  <span className="text-muted-foreground">Kode Invite Tim:</span>
                  <code className="rounded bg-emerald-500/15 px-2 py-0.5 font-mono text-sm font-bold text-emerald-300">
                    {myTeam.invite_code}
                  </code>
                </div>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  onClick={() => copyInviteLink(myTeam.invite_code!)}
                >
                  <CopyIcon data-icon="inline-start" aria-hidden="true" />
                  Salin Link Invite
                </Button>
              </div>
            ) : null}

            {/* Roster Member List */}
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
              {myTeam.members.map((m) => (
                <div
                  key={m.user_id}
                  className="flex items-center justify-between gap-2 rounded-lg border border-border/70 bg-background/70 px-3 py-2 text-xs"
                >
                  <div className="min-w-0">
                    <div className="flex items-center gap-1.5 font-semibold text-foreground">
                      <span className="truncate">{m.display_name}</span>
                      {m.member_role === "captain" ? (
                        <Badge variant="secondary" className="px-1.5 py-0 text-[10px]">
                          Kapten
                        </Badge>
                      ) : null}
                    </div>
                    <div className="truncate font-mono text-[11px] text-muted-foreground">
                      ID Uma: {m.uma_id || "-"}
                    </div>
                  </div>
                  {isMyTeamCaptain && m.member_role !== "captain" && myTeam.status !== "locked" ? (
                    <Button
                      type="button"
                      size="icon-xs"
                      variant="ghost"
                      disabled={busy}
                      aria-label={`Keluarkan ${m.display_name}`}
                      onClick={() => void handleKickOrLeave(m.user_id)}
                    >
                      <Trash2Icon className="size-3.5 text-destructive" />
                    </Button>
                  ) : null}
                </div>
              ))}
            </div>

            {/* Direct User Invite form for Captain */}
            {isMyTeamCaptain && myTeam.member_count < myTeam.max_size ? (
              <form
                onSubmit={handleDirectInvite}
                className="flex flex-col gap-2 border-t border-border/60 pt-3 sm:flex-row sm:items-end"
              >
                <Field className="flex-1">
                  <FieldLabel htmlFor="captain-direct-invite">
                    Undang Teman Langsung (Username / Discord / Email)
                  </FieldLabel>
                  <Input
                    id="captain-direct-invite"
                    value={inviteIdent}
                    onChange={(e) => setInviteIdent(e.target.value)}
                    placeholder="contoh: trainer_abc atau @discordname"
                  />
                </Field>
                <Button type="submit" disabled={busy || !inviteIdent.trim()}>
                  {busy ? <Spinner data-icon="inline-start" /> : <SendIcon data-icon="inline-start" />}
                  Kirim Undangan
                </Button>
              </form>
            ) : null}
          </div>
        ) : tournament.status !== "registration_open" ? (
          <Alert>
            <AlertTitle>Pendaftaran Tim Ditutup</AlertTitle>
            <AlertDescription>
              Pendaftaran tim baru sedang tidak dibuka ({tournament.status.replace(/_/g, " ")}).
            </AlertDescription>
          </Alert>
        ) : (
          /* User has no team yet -> Create Team (Captain) OR Join via Invite Code */
          <Tabs value={tab} onValueChange={(v) => setTab(v as "create" | "join")}>
            <TabsList className="grid w-full grid-cols-2">
              <TabsTrigger value="create">
                <CrownIcon className="mr-1.5 size-3.5" />
                Buat Tim (Kapten)
              </TabsTrigger>
              <TabsTrigger value="join">
                <KeyRoundIcon className="mr-1.5 size-3.5" />
                Gabung via Kode Invite
              </TabsTrigger>
            </TabsList>

            <TabsContent value="create" className="mt-4">
              <form onSubmit={handleCreateTeam} className="flex flex-col gap-3">
                <FieldGroup className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <Field>
                    <FieldLabel htmlFor="cap-team-name">Nama Tim *</FieldLabel>
                    <Input
                      id="cap-team-name"
                      required
                      value={teamName}
                      onChange={(e) => setTeamName(e.target.value)}
                      placeholder="contoh: Team Spica"
                    />
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="cap-team-tag">Tag Tim (opsional)</FieldLabel>
                    <Input
                      id="cap-team-tag"
                      maxLength={10}
                      value={teamTag}
                      onChange={(e) => setTeamTag(e.target.value.toUpperCase())}
                      placeholder="SPC"
                      className="font-mono uppercase"
                    />
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="cap-display-name">Nama Trainer Kapten</FieldLabel>
                    <Input
                      id="cap-display-name"
                      value={captainDisplayName}
                      onChange={(e) => setCaptainDisplayName(e.target.value)}
                    />
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="cap-uma-id">ID Uma Kapten</FieldLabel>
                    <Input
                      id="cap-uma-id"
                      value={captainUmaId}
                      onChange={(e) => setCaptainUmaId(e.target.value)}
                      placeholder="123456789"
                      className="font-mono"
                    />
                  </Field>
                </FieldGroup>
                <Button type="submit" disabled={busy || teams.length >= maxTeams}>
                  {busy ? <Spinner data-icon="inline-start" /> : <UserPlusIcon data-icon="inline-start" />}
                  {teams.length >= maxTeams
                    ? "Kuota 6 Tim Penuh"
                    : "Daftarkan Tim & Dapatkan Kode Invite"}
                </Button>
              </form>
            </TabsContent>

            <TabsContent value="join" className="mt-4">
              <form onSubmit={handleJoinTeam} className="flex flex-col gap-3">
                <FieldGroup className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                  <Field>
                    <FieldLabel htmlFor="join-invite-code">Kode Invite Tim *</FieldLabel>
                    <Input
                      id="join-invite-code"
                      required
                      value={inviteCode}
                      onChange={(e) => setInviteCode(e.target.value.toUpperCase())}
                      placeholder="OWI-XXXXXX"
                      className="font-mono uppercase"
                    />
                    <FieldDescription>Minta kode invite dari Kapten timmu.</FieldDescription>
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="join-display-name">Nama Trainer Kamu</FieldLabel>
                    <Input
                      id="join-display-name"
                      value={memberDisplayName}
                      onChange={(e) => setMemberDisplayName(e.target.value)}
                    />
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="join-uma-id">ID Uma Kamu</FieldLabel>
                    <Input
                      id="join-uma-id"
                      value={memberUmaId}
                      onChange={(e) => setMemberUmaId(e.target.value)}
                      placeholder="123456789"
                      className="font-mono"
                    />
                  </Field>
                </FieldGroup>
                <Button type="submit" disabled={busy || !inviteCode.trim()}>
                  {busy ? <Spinner data-icon="inline-start" /> : <KeyRoundIcon data-icon="inline-start" />}
                  Gabung ke Tim
                </Button>
              </form>
            </TabsContent>
          </Tabs>
        )}
      </CardContent>
    </Card>
  );
}
