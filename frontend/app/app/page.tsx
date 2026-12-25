"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import type { FormEvent } from "react";
import {
  AlertCircleIcon,
  CheckCircle2Icon,
  CreditCardIcon,
  ExternalLinkIcon,
  LogInIcon,
  ReceiptIcon,
  RefreshCwIcon,
  SaveIcon,
  SparklesIcon,
  TicketIcon,
  XCircleIcon,
} from "lucide-react";

import { DiscordIcon } from "@/components/common/DiscordIcon";
import { UserAvatar } from "@/components/common/UserAvatar";
import { AppShell } from "@/components/layout/AppShell";
import { useAuth } from "@/components/providers/AuthProvider";
import { useToast } from "@/components/providers/ToastProvider";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { ConfirmActionDialog } from "@/components/ui/confirm-dialog";
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui/empty";
import {
  Field,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { Spinner } from "@/components/ui/spinner";
import { updateMyProfile } from "@/lib/api/auth";
import {
  getDiscordOAuthConfig,
  getDiscordOAuthLoginUrl,
} from "@/lib/api/discord";
import {
  createMidtransCheckout,
  getPublicPaymentConfig,
  syncMidtransPayment,
  type PublicPaymentConfig,
} from "@/lib/api/payments";
import {
  checkInParticipant,
  listMyRegistrations,
  listMyTeamInvitations,
  respondTeamInvitation,
  submitPaymentProof,
  withdrawMyRegistration,
  type RegistrationRecord,
  type TeamInvitation,
} from "@/lib/api/tournaments";

declare global {
  interface Window {
    snap?: {
      pay: (
        token: string,
        callbacks?: {
          onSuccess?: (result: unknown) => void;
          onPending?: (result: unknown) => void;
          onError?: (result: unknown) => void;
          onClose?: () => void;
        },
      ) => void;
    };
  }
}

export default function PlayerPortalPage() {
  const { principal, loading: authLoading, refreshSession } = useAuth();
  const { pushToast } = useToast();
  const [registrations, setRegistrations] = useState<RegistrationRecord[]>([]);
  const [teamInvites, setTeamInvites] = useState<TeamInvitation[]>([]);
  const [payConfig, setPayConfig] = useState<PublicPaymentConfig | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [feedback, setFeedback] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [proofRefs, setProofRefs] = useState<Record<string, string>>({});
  const [proofNotes, setProofNotes] = useState<Record<string, string>>({});
  const [withdrawTarget, setWithdrawTarget] =
    useState<RegistrationRecord | null>(null);

  // Trainer profile form state (ID Player + ID Uma)
  const [profileName, setProfileName] = useState("");
  const [profileUmaId, setProfileUmaId] = useState("");
  const [savingProfile, setSavingProfile] = useState(false);
  const [discordOAuthEnabled, setDiscordOAuthEnabled] = useState(false);

  useEffect(() => {
    getDiscordOAuthConfig()
      .then((c) => setDiscordOAuthEnabled(Boolean(c.enabled)))
      .catch(() => {});
  }, []);

  useEffect(() => {
    if (principal) {
      setProfileName(principal.user.display_name);
      setProfileUmaId(principal.user.uma_id ?? "");
    }
  }, [principal]);

  // Load Midtrans public config and dynamically inject Snap.js when enabled.
  useEffect(() => {
    let active = true;
    getPublicPaymentConfig()
      .then((cfg) => {
        if (!active) return;
        setPayConfig(cfg);
        if (cfg.midtrans_enabled && cfg.snap_js_url && cfg.client_key) {
          const existing = document.getElementById("midtrans-snap-script");
          if (!existing) {
            const script = document.createElement("script");
            script.id = "midtrans-snap-script";
            script.src = cfg.snap_js_url;
            script.setAttribute("data-client-key", cfg.client_key);
            script.async = true;
            document.head.appendChild(script);
          }
        }
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, []);

  async function handleSaveProfile(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSavingProfile(true);
    setFeedback(null);
    setActionError(null);
    try {
      await updateMyProfile({
        display_name: profileName,
        uma_id: profileUmaId,
      });
      await refreshSession();
      setFeedback("Trainer profile & ID Uma saved.");
      pushToast({
        title: "Profile Saved",
        description: "Trainer display name and ID Uma updated.",
        variant: "success",
      });
    } catch (err) {
      setActionError(
        err instanceof Error ? err.message : "Failed to save profile.",
      );
    } finally {
      setSavingProfile(false);
    }
  }

  const loadRegistrations = useCallback(async () => {
    if (!principal) {
      setLoading(false);
      return;
    }
    setLoading(true);
    setError(null);
    try {
      const [list, invites] = await Promise.all([
        listMyRegistrations(),
        listMyTeamInvitations().catch(() => [] as TeamInvitation[]),
      ]);
      setRegistrations(list);
      setTeamInvites(invites);
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Failed to load registrations.",
      );
    } finally {
      setLoading(false);
    }
  }, [principal]);

  useEffect(() => {
    if (!authLoading) {
      void loadRegistrations();
    }
  }, [authLoading, loadRegistrations]);

  async function handleMidtransCheckout(reg: RegistrationRecord) {
    setBusyId(reg.id);
    setFeedback(null);
    setActionError(null);
    try {
      const co = await createMidtransCheckout(reg.id);
      if (typeof window !== "undefined" && window.snap) {
        window.snap.pay(co.snap_token, {
          onSuccess: async () => {
            try {
              await syncMidtransPayment(reg.id);
              setFeedback(
                "Midtrans payment completed! Verifying settlement status with server.",
              );
              pushToast({
                title: "Payment Received",
                description: "Midtrans status synced with OWI server.",
                variant: "success",
              });
              await loadRegistrations();
            } catch {
              await loadRegistrations();
            }
          },
          onPending: async () => {
            await syncMidtransPayment(reg.id).catch(() => {});
            setFeedback(
              "Payment instruction generated. Complete payment before expiry and click Sync Status.",
            );
            await loadRegistrations();
          },
          onError: () => {
            setActionError("Midtrans payment failed or was declined.");
            void loadRegistrations();
          },
          onClose: () => {
            void syncMidtransPayment(reg.id)
              .catch(() => {})
              .finally(() => void loadRegistrations());
          },
        });
      } else if (co.snap_redirect_url) {
        window.open(co.snap_redirect_url, "_blank", "noopener,noreferrer");
        setFeedback(
          `Midtrans checkout opened in a new tab (Order ${co.provider_order_id}). Click "Sync Status" after paying.`,
        );
        await loadRegistrations();
      }
    } catch (err) {
      setActionError(
        err instanceof Error
          ? err.message
          : "Failed to initiate Midtrans checkout.",
      );
    } finally {
      setBusyId(null);
    }
  }

  async function handleSyncPayment(regId: string) {
    setBusyId(regId);
    setFeedback(null);
    setActionError(null);
    try {
      const res = await syncMidtransPayment(regId);
      setFeedback(
        `Server payment sync: ${res.status} (provider: ${res.provider_status}).`,
      );
      await loadRegistrations();
    } catch (err) {
      setActionError(
        err instanceof Error ? err.message : "Failed to sync Midtrans status.",
      );
    } finally {
      setBusyId(null);
    }
  }

  async function handleSubmitProof(
    event: FormEvent<HTMLFormElement>,
    regId: string,
  ) {
    event.preventDefault();
    setBusyId(regId);
    setFeedback(null);
    setActionError(null);
    try {
      await submitPaymentProof(regId, {
        proof_reference: proofRefs[regId] ?? "",
        proof_note: proofNotes[regId] ?? "",
      });
      setFeedback("Payment proof submitted for Finance review.");
      await loadRegistrations();
    } catch (err) {
      setActionError(
        err instanceof Error ? err.message : "Failed to submit payment proof.",
      );
    } finally {
      setBusyId(null);
    }
  }

  async function handleCheckIn(reg: RegistrationRecord) {
    if (!reg.participant) return;
    setBusyId(reg.id);
    setFeedback(null);
    setActionError(null);
    try {
      await checkInParticipant(
        reg.organization_id,
        reg.tournament_id,
        reg.participant.id,
      );
      setFeedback(`Checked in for ${reg.tournament_title}!`);
      await loadRegistrations();
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Check-in failed.");
    } finally {
      setBusyId(null);
    }
  }

  async function confirmWithdraw(reason: string) {
    if (!withdrawTarget) return;
    setBusyId(withdrawTarget.id);
    setFeedback(null);
    setActionError(null);
    try {
      await withdrawMyRegistration(withdrawTarget.id, reason);
      setFeedback(
        `Withdrawn from ${withdrawTarget.tournament_title ?? "tournament"}.`,
      );
      setWithdrawTarget(null);
      await loadRegistrations();
    } catch (err) {
      setActionError(
        err instanceof Error ? err.message : "Failed to withdraw registration.",
      );
    } finally {
      setBusyId(null);
    }
  }

  return (
    <AppShell
      breadcrumbs={[
        { label: "Turnamen", href: "/" },
        { label: "Portal Peserta" },
      ]}
      title="Portal Peserta"
      subtitle="Kelola profil Trainer & ID Uma kamu, selesaikan pembayaran turnamen, dan lakukan check-in."
    >
      {authLoading || loading ? (
        <Card>
          <CardHeader>
            <Skeleton className="h-5 w-40" />
            <Skeleton className="h-4 w-72" />
          </CardHeader>
          <CardContent className="flex flex-col gap-3">
            <Skeleton className="h-16 w-full" />
          </CardContent>
        </Card>
      ) : !principal ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <LogInIcon aria-hidden="true" />
            </EmptyMedia>
            <EmptyTitle>Sign in to view your registrations</EmptyTitle>
            <EmptyDescription>
              Access your personal registrations, Midtrans online checkout,
              payment verification statuses, and check-in actions.
            </EmptyDescription>
          </EmptyHeader>
          <EmptyContent>
            <Button render={<Link href="/auth/login" />}>
              <LogInIcon data-icon="inline-start" aria-hidden="true" />
              Sign in
            </Button>
          </EmptyContent>
        </Empty>
      ) : error ? (
        <Alert variant="destructive">
          <AlertCircleIcon aria-hidden="true" />
          <AlertTitle>Unable to load registrations</AlertTitle>
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      ) : (
        <div className="flex flex-col gap-6">
          {feedback ? (
            <Alert>
              <CheckCircle2Icon aria-hidden="true" />
              <AlertTitle>Success</AlertTitle>
              <AlertDescription>{feedback}</AlertDescription>
            </Alert>
          ) : null}
          {actionError ? (
            <Alert variant="destructive">
              <AlertCircleIcon aria-hidden="true" />
              <AlertTitle>Action failed</AlertTitle>
              <AlertDescription>{actionError}</AlertDescription>
            </Alert>
          ) : null}

          {/* Trainer Profile Card with Discord Avatar & ID Uma */}
          <Card className="border-border/80 bg-card/70">
            <CardHeader>
              <div className="flex flex-wrap items-center justify-between gap-4">
                <div className="flex items-center gap-3.5 min-w-0">
                  <UserAvatar
                    name={principal.user.display_name}
                    avatarUrl={principal.user.discord_avatar}
                    discordConnected={Boolean(principal.user.discord_id)}
                    size="lg"
                  />
                  <div className="flex flex-col gap-0.5 min-w-0">
                    <CardTitle className="truncate text-lg">
                      {principal.user.display_name}
                    </CardTitle>
                    <CardDescription className="flex flex-wrap items-center gap-2 text-xs">
                      <span>@{principal.user.username}</span>
                      {principal.user.discord_id ? (
                        <Badge
                          variant="outline"
                          className="gap-1 border-[#5865F2]/40 bg-[#5865F2]/15 font-mono text-[11px] text-indigo-200"
                        >
                          <DiscordIcon className="size-3 text-[#7984F5]" />
                          @{principal.user.discord_username || "connected"}
                        </Badge>
                      ) : null}
                    </CardDescription>
                  </div>
                </div>

                {discordOAuthEnabled ? (
                  <Button
                    size="sm"
                    variant="outline"
                    className="border-[#5865F2]/40 bg-[#5865F2]/10 text-indigo-200 hover:bg-[#5865F2]/20 hover:text-white"
                    render={<a href={getDiscordOAuthLoginUrl()} />}
                  >
                    <DiscordIcon className="size-4 text-[#7984F5]" />
                    {principal.user.discord_id
                      ? "Sinkronkan Ulang Discord"
                      : "Hubungkan Akun Discord"}
                  </Button>
                ) : null}
              </div>
            </CardHeader>
            <CardContent>
              <form
                onSubmit={handleSaveProfile}
                className="grid grid-cols-1 gap-4 sm:grid-cols-2 sm:items-end"
              >
                <Field>
                  <FieldLabel htmlFor="p-name">Nama Trainer</FieldLabel>
                  <Input
                    id="p-name"
                    required
                    value={profileName}
                    onChange={(e) => setProfileName(e.target.value)}
                  />
                  <FieldDescription>
                    Ditampilkan di daftar peserta, bracket, dan klasemen.
                  </FieldDescription>
                </Field>
                <Field>
                  <FieldLabel htmlFor="p-uma">ID Uma (Trainer ID)</FieldLabel>
                  <div className="flex gap-2">
                    <Input
                      id="p-uma"
                      value={profileUmaId}
                      onChange={(e) => setProfileUmaId(e.target.value)}
                      placeholder="123456789"
                      className="font-mono"
                    />
                    <Button type="submit" disabled={savingProfile}>
                      {savingProfile ? (
                        <Spinner data-icon="inline-start" />
                      ) : (
                        <SaveIcon
                          data-icon="inline-start"
                          aria-hidden="true"
                        />
                      )}
                      Simpan
                    </Button>
                  </div>
                  <FieldDescription>
                    ID Trainer in-game Uma Musume kamu.
                  </FieldDescription>
                </Field>
              </form>
            </CardContent>
          </Card>

          {/* Incoming Direct Team Invitations from Team Captains */}
          {teamInvites.length > 0 ? (
            <Card className="border-emerald-500/40 bg-emerald-950/15">
              <CardHeader className="pb-3">
                <CardTitle className="text-base">
                  Undangan Tim Masuk ({teamInvites.length})
                </CardTitle>
                <CardDescription>
                  Kapten tim mengundang kamu bergabung ke roster. Terima untuk langsung masuk ke tim
                  (tanpa biaya tambahan).
                </CardDescription>
              </CardHeader>
              <CardContent className="flex flex-col gap-3">
                {teamInvites.map((inv) => (
                  <div
                    key={inv.id}
                    className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-border/70 bg-background/70 p-3.5"
                  >
                    <div className="flex flex-col gap-0.5 text-sm">
                      <span className="font-semibold text-foreground">
                        Tim {inv.team_name} — {inv.tournament_title}
                      </span>
                      <span className="text-xs text-muted-foreground">
                        Diundang oleh Kapten {inv.invited_by_name}
                      </span>
                    </div>
                    <div className="flex items-center gap-2">
                      <Button
                        size="sm"
                        disabled={busyId === inv.id}
                        onClick={async () => {
                          setBusyId(inv.id);
                          setActionError(null);
                          try {
                            await respondTeamInvitation(inv.id, {
                              decision: "accept",
                              entry_display_name: profileName || principal.user.display_name,
                              uma_id: profileUmaId || principal.user.uma_id || undefined,
                            });
                            setFeedback(`Berhasil bergabung ke tim ${inv.team_name}!`);
                            await loadRegistrations();
                          } catch (err) {
                            setActionError(
                              err instanceof Error ? err.message : "Gagal menerima undangan.",
                            );
                          } finally {
                            setBusyId(null);
                          }
                        }}
                      >
                        <CheckCircle2Icon data-icon="inline-start" aria-hidden="true" />
                        Terima &amp; Gabung
                      </Button>
                      <Button
                        size="sm"
                        variant="outline"
                        disabled={busyId === inv.id}
                        onClick={async () => {
                          setBusyId(inv.id);
                          try {
                            await respondTeamInvitation(inv.id, { decision: "decline" });
                            await loadRegistrations();
                          } finally {
                            setBusyId(null);
                          }
                        }}
                      >
                        <XCircleIcon data-icon="inline-start" aria-hidden="true" />
                        Tolak
                      </Button>
                    </div>
                  </div>
                ))}
              </CardContent>
            </Card>
          ) : null}

          {registrations.length === 0 ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyMedia variant="icon">
                  <TicketIcon aria-hidden="true" />
                </EmptyMedia>
                <EmptyTitle>No tournament registrations yet</EmptyTitle>
                <EmptyDescription>
                  Browse published OWI tournaments on the discovery page to
                  join.
                </EmptyDescription>
              </EmptyHeader>
              <EmptyContent>
                <Button render={<Link href="/" />}>Browse tournaments</Button>
              </EmptyContent>
            </Empty>
          ) : (
            registrations.map((reg) => {
              const canPay =
                reg.payment &&
                reg.status !== "withdrawn" &&
                reg.status !== "rejected" &&
                reg.status !== "cancelled" &&
                (reg.payment.status === "unpaid" ||
                  reg.payment.status === "rejected" ||
                  reg.payment.status === "under_review");
              const canSubmitManualProof =
                reg.payment &&
                reg.status !== "withdrawn" &&
                reg.status !== "rejected" &&
                (reg.payment.status === "unpaid" ||
                  reg.payment.status === "rejected");
              const canCheckIn =
                reg.tournament_status === "check_in" &&
                reg.participant?.status === "confirmed";
              const canWithdraw =
                reg.status !== "withdrawn" &&
                reg.status !== "rejected" &&
                reg.status !== "cancelled" &&
                reg.tournament_status !== "in_progress" &&
                reg.tournament_status !== "completed" &&
                reg.tournament_status !== "archived";

              return (
                <Card key={reg.id}>
                  <CardHeader>
                    <CardTitle>
                      {reg.tournament_slug ? (
                        <Link
                          href={`/t/${reg.tournament_slug}`}
                          className="hover:underline"
                        >
                          {reg.tournament_title}
                        </Link>
                      ) : (
                        reg.tournament_title
                      )}
                    </CardTitle>
                    <CardDescription>
                      Entry: {reg.entry_display_name} · Tournament state:{" "}
                      <span className="font-mono">{reg.tournament_status}</span>
                    </CardDescription>
                    <CardAction>
                      <Badge>{reg.status}</Badge>
                    </CardAction>
                  </CardHeader>
                  <CardContent className="flex flex-col gap-4 text-sm">
                    <div className="flex flex-wrap items-center gap-2">
                      {reg.uma_id ? (
                        <Badge variant="outline" className="font-mono">
                          ID Uma: {reg.uma_id}
                        </Badge>
                      ) : null}
                      {reg.payment ? (
                        <Badge variant="outline">
                          Payment: {reg.payment.status} ({reg.payment.currency}{" "}
                          {reg.payment.amount.toLocaleString()})
                        </Badge>
                      ) : (
                        <Badge variant="secondary">Free entry</Badge>
                      )}
                      {reg.payment?.provider === "midtrans_snap" ? (
                        <Badge variant="secondary" className="font-mono text-xs">
                          Midtrans{" "}
                          {reg.payment.provider_payment_type ||
                            reg.payment.provider_status ||
                            "Snap"}
                        </Badge>
                      ) : null}
                      {reg.payment?.refunded_amount &&
                      reg.payment.refunded_amount > 0 ? (
                        <Badge variant="outline" className="text-amber-300">
                          Refunded: {reg.payment.currency}{" "}
                          {reg.payment.refunded_amount.toLocaleString()}
                        </Badge>
                      ) : null}
                      {reg.participant ? (
                        <Badge variant="secondary">
                          Participant: {reg.participant.status}
                          {reg.participant.seed_number
                            ? ` · Seed #${reg.participant.seed_number}`
                            : ""}
                        </Badge>
                      ) : null}
                      {reg.tournament_slug &&
                      (reg.tournament_status === "draft_phase" ||
                        reg.tournament_status === "ready" ||
                        reg.tournament_status === "in_progress") ? (
                        <Button
                          variant="outline"
                          size="xs"
                          render={
                            <Link href={`/t/${reg.tournament_slug}/draft`} />
                          }
                        >
                          <SparklesIcon
                            data-icon="inline-start"
                            aria-hidden="true"
                          />
                          Draft Room
                        </Button>
                      ) : null}
                    </div>

                    {reg.payment?.verification_reason ? (
                      <p className="text-xs text-muted-foreground">
                        Finance note: {reg.payment.verification_reason}
                      </p>
                    ) : null}
                    {reg.rejection_reason ? (
                      <p className="text-xs text-rose-400">
                        Note: {reg.rejection_reason}
                      </p>
                    ) : null}

                    {/* Midtrans Online Payment Gateway Panel */}
                    {canPay ? (
                      <div className="flex flex-col gap-3 rounded-lg border border-emerald-500/30 bg-emerald-500/5 p-4">
                        <div className="flex flex-wrap items-center justify-between gap-2">
                          <div className="flex items-center gap-2 font-medium text-emerald-300">
                            <CreditCardIcon
                              className="size-4"
                              aria-hidden="true"
                            />
                            Online Payment (Midtrans Snap)
                          </div>
                          {payConfig?.midtrans_enabled ? (
                            <Badge variant="secondary" className="uppercase">
                              {payConfig.midtrans_env}
                            </Badge>
                          ) : (
                            <Badge variant="outline">
                              Gateway inactive — use manual transfer below
                            </Badge>
                          )}
                        </div>
                        <p className="text-xs text-muted-foreground">
                          Pay securely via QRIS, GoPay, Virtual Account,
                          ShopeePay, or Card. Settlement is verified
                          server-side by Midtrans webhook.
                        </p>
                        <div className="flex flex-wrap items-center gap-2">
                          <Button
                            size="sm"
                            disabled={
                              busyId === reg.id || !payConfig?.midtrans_enabled
                            }
                            onClick={() => void handleMidtransCheckout(reg)}
                          >
                            {busyId === reg.id ? (
                              <Spinner data-icon="inline-start" />
                            ) : (
                              <CreditCardIcon
                                data-icon="inline-start"
                                aria-hidden="true"
                              />
                            )}
                            Pay Now ({reg.payment?.currency}{" "}
                            {reg.payment?.amount.toLocaleString()})
                          </Button>
                          {reg.payment?.provider_order_id ? (
                            <Button
                              size="sm"
                              variant="outline"
                              disabled={busyId === reg.id}
                              onClick={() => void handleSyncPayment(reg.id)}
                            >
                              <RefreshCwIcon
                                data-icon="inline-start"
                                aria-hidden="true"
                              />
                              Sync Payment Status
                            </Button>
                          ) : null}
                          {reg.payment?.snap_redirect_url ? (
                            <Button
                              size="sm"
                              variant="ghost"
                              render={
                                <a
                                  href={reg.payment.snap_redirect_url}
                                  target="_blank"
                                  rel="noopener noreferrer"
                                />
                              }
                            >
                              Open Checkout Page
                              <ExternalLinkIcon
                                data-icon="inline-end"
                                aria-hidden="true"
                              />
                            </Button>
                          ) : null}
                        </div>
                      </div>
                    ) : null}

                    {/* Manual Transfer Evidence Fallback */}
                    {canSubmitManualProof ? (
                      <form
                        onSubmit={(e) => handleSubmitProof(e, reg.id)}
                        className="flex flex-col gap-3 rounded-lg border p-4"
                      >
                        <div className="flex items-center gap-2 font-medium">
                          <ReceiptIcon className="size-4" aria-hidden="true" />
                          Manual Transfer Proof (Alternative)
                        </div>
                        <FieldGroup>
                          <Field>
                            <FieldLabel htmlFor={`proof-ref-${reg.id}`}>
                              Transfer reference or receipt URL
                            </FieldLabel>
                            <Input
                              id={`proof-ref-${reg.id}`}
                              required
                              value={proofRefs[reg.id] ?? ""}
                              onChange={(e) =>
                                setProofRefs((prev) => ({
                                  ...prev,
                                  [reg.id]: e.target.value,
                                }))
                              }
                              placeholder="TRX-BCA-20261222-001"
                            />
                          </Field>
                          <Field>
                            <FieldLabel htmlFor={`proof-note-${reg.id}`}>
                              Sender note (optional)
                            </FieldLabel>
                            <Input
                              id={`proof-note-${reg.id}`}
                              value={proofNotes[reg.id] ?? ""}
                              onChange={(e) =>
                                setProofNotes((prev) => ({
                                  ...prev,
                                  [reg.id]: e.target.value,
                                }))
                              }
                              placeholder="Bank transfer from Trainer A"
                            />
                          </Field>
                        </FieldGroup>
                        <div>
                          <Button
                            type="submit"
                            size="sm"
                            variant="outline"
                            disabled={busyId === reg.id}
                          >
                            {busyId === reg.id ? (
                              <Spinner data-icon="inline-start" />
                            ) : null}
                            Submit proof for Finance verification
                          </Button>
                        </div>
                      </form>
                    ) : null}

                    <div className="flex flex-wrap items-center gap-2">
                      {canCheckIn ? (
                        <Button
                          size="sm"
                          disabled={busyId === reg.id}
                          onClick={() => handleCheckIn(reg)}
                        >
                          {busyId === reg.id ? (
                            <Spinner data-icon="inline-start" />
                          ) : (
                            <CheckCircle2Icon
                              data-icon="inline-start"
                              aria-hidden="true"
                            />
                          )}
                          Check in now
                        </Button>
                      ) : null}
                      {canWithdraw ? (
                        <Button
                          size="sm"
                          variant="ghost"
                          className="text-rose-400 hover:text-rose-300"
                          disabled={busyId === reg.id}
                          onClick={() => setWithdrawTarget(reg)}
                        >
                          <XCircleIcon
                            data-icon="inline-start"
                            aria-hidden="true"
                          />
                          Withdraw Registration
                        </Button>
                      ) : null}
                    </div>
                  </CardContent>
                </Card>
              );
            })
          )}
        </div>
      )}

      <ConfirmActionDialog
        open={Boolean(withdrawTarget)}
        title="Withdraw Tournament Registration?"
        description={`You are about to withdraw from "${withdrawTarget?.tournament_title ?? "this tournament"}". Your slot will be released immediately and recorded in the audit log.`}
        confirmLabel="Confirm Withdrawal"
        variant="destructive"
        requireReason
        reasonLabel="Withdrawal reason"
        reasonPlaceholder="Schedule conflict, unable to attend..."
        busy={Boolean(withdrawTarget && busyId === withdrawTarget.id)}
        onConfirm={confirmWithdraw}
        onClose={() => setWithdrawTarget(null)}
      />
    </AppShell>
  );
}
