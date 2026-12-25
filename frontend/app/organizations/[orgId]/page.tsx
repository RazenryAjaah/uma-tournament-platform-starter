"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import type { FormEvent } from "react";
import {
  AlertCircleIcon,
  ArrowRightIcon,
  CheckCircle2Icon,
  PlusIcon,
  SaveIcon,
  SettingsIcon,
  ShieldAlertIcon,
  Trash2Icon,
  TrophyIcon,
  UserPlusIcon,
} from "lucide-react";

import { AppShell } from "@/components/layout/AppShell";
import { useAuth } from "@/components/providers/AuthProvider";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardFooter,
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
import {
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { Spinner } from "@/components/ui/spinner";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { ApiClientError } from "@/lib/api/client";
import {
  addOrganizationMember,
  deleteOrganization,
  getOrganization,
  listOrganizationAuditLogs,
  listOrganizationMembers,
  removeOrganizationMember,
  updateOrganization,
  updateOrganizationMemberRole,
} from "@/lib/api/organizations";
import {
  createOrgTournament,
  deleteOrgTournament,
  listOrgTournaments,
  type Tournament,
} from "@/lib/api/tournaments";
import type {
  AuditLogRecord,
  Organization,
  OrganizationMember,
  RoleCode,
} from "@/lib/api/types";

const ORG_ROLE_OPTIONS: { value: RoleCode; label: string }[] = [
  { value: "organizer", label: "Organizer" },
  { value: "tournament_admin", label: "Tournament Admin" },
  { value: "race_operator", label: "Race Operator" },
  { value: "result_verifier", label: "Result Verifier" },
  { value: "finance", label: "Finance" },
  { value: "org_admin", label: "Organization Admin" },
  { value: "org_owner", label: "Organization Owner" },
  { value: "player", label: "Player" },
  { value: "spectator", label: "Spectator" },
];

function slugify(value: string): string {
  return value
    .toLowerCase()
    .trim()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 60);
}

const COMP_MODE_LABELS: Record<"individual" | "team", string> = {
  individual: "Individual (Max 64 Pemain · Tanpa Draft)",
  team: "Team (Max 6 Tim / 18 Pemain · Draft Track → Uma)",
};

const DRAFT_SCOPE_LABELS: Record<"per_match" | "global", string> = {
  per_match: "Per Match (2 Tim Head-to-Head)",
  global: "Global (Seluruh Tim Sekaligus)",
};

const DRAFT_MODE_LABELS: Record<"none" | "organizer_draft" | "player_draft", string> = {
  none: "No Draft",
  organizer_draft: "Organizer Draft (UmaDrafter)",
  player_draft: "Player Draft (UmaDrafter)",
};

const REG_TYPE_LABELS: Record<"free" | "paid", string> = {
  free: "Free",
  paid: "Paid (Midtrans Snap + Manual Finance)",
};

const ORG_STATUS_LABELS: Record<"active" | "suspended" | "archived", string> = {
  active: "Active",
  suspended: "Suspended",
  archived: "Archived",
};

export default function OrganizationDetailPage() {
  const router = useRouter();
  const params = useParams<{ orgId: string }>();
  const orgId = params?.orgId ?? "";
  const { loading: authLoading, canInOrg } = useAuth();

  const canManageOrg = canInOrg(orgId, "org.manage");
  const canReadAudit = canInOrg(orgId, "org.audit.read");
  const canConfigTournament = canInOrg(orgId, "tournament.config");

  const [org, setOrg] = useState<Organization | null>(null);
  const [tournaments, setTournaments] = useState<Tournament[]>([]);
  const [members, setMembers] = useState<OrganizationMember[]>([]);
  const [auditLogs, setAuditLogs] = useState<AuditLogRecord[]>([]);

  const [loading, setLoading] = useState(true);
  const [forbidden, setForbidden] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Add member form state
  const [identifier, setIdentifier] = useState("");
  const [roleCode, setRoleCode] = useState<RoleCode>("organizer");
  const [reason, setReason] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [mutationError, setMutationError] = useState<string | null>(null);
  const [mutationSuccess, setMutationSuccess] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});

  // Create tournament form state
  const [tSlug, setTSlug] = useState("");
  const [tSlugTouched, setTSlugTouched] = useState(false);
  const [tTitle, setTTitle] = useState("");
  const [tDesc, setTDesc] = useState("");
  const [tMode, setTMode] = useState<"individual" | "team">("individual");
  const [tDraft, setTDraft] = useState<"none" | "organizer_draft" | "player_draft">("player_draft");
  const [tDraftScope, setTDraftScope] = useState<"per_match" | "global">("per_match");
  const [tRegType, setTRegType] = useState<"free" | "paid">("free");
  const [tFee, setTFee] = useState("0");
  const [tMax, setTMax] = useState("64");
  const [tMaxTeams, setTMaxTeams] = useState("6");
  const [tTeamSize, setTTeamSize] = useState("3");
  const [tPayInstr, setTPayInstr] = useState("");
  // Individual organizer-preset Track & Condition state
  const [rcTrack, setRcTrack] = useState("Tokyo");
  const [rcDistance, setRcDistance] = useState("2400");
  const [rcSurface, setRcSurface] = useState<"turf" | "dirt">("turf");
  const [rcDirection, setRcDirection] = useState<"right" | "left" | "straight">("left");
  const [rcGround, setRcGround] = useState<"firm" | "good" | "soft" | "heavy">("firm");
  const [rcWeather, setRcWeather] = useState<"sunny" | "cloudy" | "rainy" | "snowy">("sunny");
  const [rcSeason, setRcSeason] = useState<"spring" | "summer" | "autumn" | "winter">("spring");
  const [rcNotes, setRcNotes] = useState("");
  const [creatingTourn, setCreatingTourn] = useState(false);
  const [tournError, setTournError] = useState<string | null>(null);
  const [tournSuccess, setTournSuccess] = useState<string | null>(null);

  // Organization Settings edit state
  const [editOrgName, setEditOrgName] = useState("");
  const [editOrgDesc, setEditOrgDesc] = useState("");
  const [editOrgStatus, setEditOrgStatus] = useState<"active" | "suspended" | "archived">("active");
  const [savingOrg, setSavingOrg] = useState(false);

  // Anti-misclick confirm dialog state
  const [confirmState, setConfirmState] = useState<{
    title: string;
    description: string;
    confirmLabel: string;
    variant: "default" | "destructive" | "warning";
    requireReason?: boolean;
    reasonPlaceholder?: string;
    action: (reason: string) => Promise<void>;
  } | null>(null);
  const [confirmBusy, setConfirmBusy] = useState(false);

  const loadWorkspace = useCallback(async () => {
    if (!orgId) return;
    setLoading(true);
    setError(null);
    setForbidden(false);

    try {
      const [orgData, membersData, tournRes] = await Promise.all([
        getOrganization(orgId),
        listOrganizationMembers(orgId),
        listOrgTournaments(orgId, 1, 50),
      ]);
      setOrg(orgData);
      setEditOrgName(orgData.name);
      setEditOrgDesc(orgData.description ?? "");
      setEditOrgStatus(
        (orgData.status as "active" | "suspended" | "archived") || "active",
      );
      setMembers(membersData);
      setTournaments(tournRes.data);

      // Only request audit logs when actor holds org.audit.read (eliminates noisy 403s).
      if (canReadAudit) {
        const auditRes = await listOrganizationAuditLogs(orgId, 1, 25);
        setAuditLogs(auditRes.data);
      } else {
        setAuditLogs([]);
      }
    } catch (err) {
      if (
        err instanceof ApiClientError &&
        (err.status === 403 || err.status === 401)
      ) {
        setForbidden(true);
      } else {
        setError(
          err instanceof Error ? err.message : "Failed to load organization.",
        );
      }
    } finally {
      setLoading(false);
    }
  }, [orgId, canReadAudit]);

  useEffect(() => {
    if (!authLoading) {
      void loadWorkspace();
    }
  }, [authLoading, loadWorkspace]);

  async function handleAddMember(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSubmitting(true);
    setMutationError(null);
    setMutationSuccess(null);
    setFieldErrors({});

    try {
      const added = await addOrganizationMember(orgId, {
        identifier,
        role_code: roleCode,
        reason,
      });
      setIdentifier("");
      setReason("");
      setMutationSuccess(
        `Added @${added.username} with role ${roleCode} and recorded audit entry.`,
      );
      await loadWorkspace();
    } catch (err) {
      if (err instanceof ApiClientError) {
        if (err.details?.length) {
          const mapped: Record<string, string> = {};
          for (const d of err.details) {
            mapped[d.field] = d.message;
          }
          setFieldErrors(mapped);
        }
        setMutationError(err.message);
      } else {
        setMutationError("Failed to add member.");
      }
    } finally {
      setSubmitting(false);
    }
  }

  function requestRevokeRole(member: OrganizationMember, role: RoleCode) {
    setConfirmState({
      title: `Revoke "${role}" Role?`,
      description: `Revoking ${role} from ${member.display_name} (@${member.username}) immediately removes those permissions and logs an audit entry.`,
      confirmLabel: "Revoke Role",
      variant: "destructive",
      requireReason: true,
      reasonPlaceholder: "Role rotation or staff reassignment...",
      action: async (auditReason) => {
        setMutationError(null);
        setMutationSuccess(null);
        try {
          await updateOrganizationMemberRole(orgId, member.user_id, {
            action: "revoke",
            role_code: role,
            reason: auditReason,
          });
          setMutationSuccess(`Revoked role ${role} from @${member.username}.`);
          await loadWorkspace();
        } catch (err) {
          setMutationError(
            err instanceof Error ? err.message : "Failed to revoke role.",
          );
        }
      },
    });
  }

  function requestRemoveMember(member: OrganizationMember) {
    setConfirmState({
      title: `Remove @${member.username} from Organization?`,
      description: `This removes ${member.display_name} from the organization and revokes all of their active org-scoped roles. Last Org Owner is protected by backend rules.`,
      confirmLabel: "Remove Member",
      variant: "destructive",
      requireReason: true,
      reasonPlaceholder: "No longer active staff...",
      action: async (auditReason) => {
        setMutationError(null);
        setMutationSuccess(null);
        try {
          await removeOrganizationMember(orgId, member.user_id, auditReason);
          setMutationSuccess(`Removed @${member.username} from organization.`);
          await loadWorkspace();
        } catch (err) {
          setMutationError(
            err instanceof Error ? err.message : "Failed to remove member.",
          );
        }
      },
    });
  }

  async function handleUpdateOrg(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSavingOrg(true);
    setMutationError(null);
    setMutationSuccess(null);
    try {
      await updateOrganization(orgId, {
        name: editOrgName,
        description: editOrgDesc,
        status: editOrgStatus,
      });
      setMutationSuccess("Organization settings updated.");
      await loadWorkspace();
    } catch (err) {
      setMutationError(
        err instanceof Error ? err.message : "Failed to update organization.",
      );
    } finally {
      setSavingOrg(false);
    }
  }

  async function handleCreateTournament(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setCreatingTourn(true);
    setTournError(null);
    setTournSuccess(null);

    try {
      const feeNum = tRegType === "paid" ? Number(tFee) || 0 : 0;
      const isTeam = tMode === "team";
      const teamSz = isTeam ? Math.min(6, Math.max(2, Number(tTeamSize) || 3)) : 1;
      const maxTms = isTeam ? Math.min(6, Math.max(2, Number(tMaxTeams) || 6)) : 6;
      const maxNum = isTeam
        ? Math.min(18, maxTms * teamSz)
        : Math.min(64, Math.max(2, Number(tMax) || 64));
      const created = await createOrgTournament(orgId, {
        slug: tSlug,
        title: tTitle,
        description: tDesc,
        competition_mode: tMode,
        draft_mode: isTeam ? tDraft : "none",
        draft_scope: isTeam ? tDraftScope : "global",
        format_type: "single_elimination",
        registration_type: tRegType,
        entry_fee_amount: feeNum,
        entry_fee_currency: "IDR",
        payment_instructions: tPayInstr,
        max_participants: maxNum,
        max_teams: maxTms,
        team_size: teamSz,
        race_conditions: !isTeam
          ? {
              default: {
                track_name: rcTrack.trim() || "Tokyo",
                distance_meters: Number(rcDistance) || 2400,
                surface: rcSurface,
                direction: rcDirection,
                ground_condition: rcGround,
                weather: rcWeather,
                season: rcSeason,
                notes: rcNotes.trim() || undefined,
              },
            }
          : undefined,
      });
      setTSlug("");
      setTSlugTouched(false);
      setTTitle("");
      setTDesc("");
      setTPayInstr("");
      setTournSuccess(`Tournament "${created.title}" created in draft state.`);
      await loadWorkspace();
    } catch (err) {
      setTournError(
        err instanceof Error ? err.message : "Failed to create tournament.",
      );
    } finally {
      setCreatingTourn(false);
    }
  }

  return (
    <AppShell
      breadcrumbs={[
        { label: "Platform", href: "/" },
        { label: "Organizations", href: "/organizations" },
        { label: org?.name ?? "Workspace" },
      ]}
      title={org?.name ?? "Organization Workspace"}
      subtitle={
        org
          ? `Slug /${org.slug} · Scoped tournaments, role governance, and audit logs.`
          : "Loading organization workspace..."
      }
    >
      {authLoading || loading ? (
        <Card>
          <CardHeader>
            <Skeleton className="h-5 w-48" />
            <Skeleton className="h-4 w-72" />
          </CardHeader>
          <CardContent className="flex flex-col gap-3">
            <Skeleton className="h-10 w-full" />
            <Skeleton className="h-10 w-full" />
          </CardContent>
        </Card>
      ) : forbidden ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <ShieldAlertIcon aria-hidden="true" />
            </EmptyMedia>
            <EmptyTitle>Permission denied</EmptyTitle>
            <EmptyDescription>
              You do not have an active membership or platform_admin scope for
              this organization. Cross-tenant access is blocked by the backend.
            </EmptyDescription>
          </EmptyHeader>
          <div>
            <Button variant="outline" render={<Link href="/organizations" />}>
              Back to my organizations
            </Button>
          </div>
        </Empty>
      ) : error || !org ? (
        <Alert variant="destructive">
          <AlertCircleIcon aria-hidden="true" />
          <AlertTitle>Unable to load workspace</AlertTitle>
          <AlertDescription>{error || "Organization not found."}</AlertDescription>
        </Alert>
      ) : (
        <Tabs defaultValue="tournaments">
          <TabsList>
            <TabsTrigger value="tournaments">
              Tournaments ({tournaments.length})
            </TabsTrigger>
            <TabsTrigger value="members">
              Members &amp; Roles ({members.length})
            </TabsTrigger>
            {canReadAudit ? (
              <TabsTrigger value="audit">Audit Log</TabsTrigger>
            ) : null}
            {canManageOrg ? (
              <TabsTrigger value="settings">Settings</TabsTrigger>
            ) : null}
          </TabsList>

          <TabsContent value="tournaments" className="mt-4">
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-[1fr_360px]">
              <div className="flex flex-col gap-4">
                {tournaments.length === 0 ? (
                  <Empty className="border">
                    <EmptyHeader>
                      <EmptyMedia variant="icon">
                        <TrophyIcon aria-hidden="true" />
                      </EmptyMedia>
                      <EmptyTitle>No tournaments yet</EmptyTitle>
                      <EmptyDescription>
                        {canConfigTournament
                          ? "Create a tournament on the right to begin setup."
                          : "Only Org Owner, Org Admin, or Tournament Admin may create tournaments."}
                      </EmptyDescription>
                    </EmptyHeader>
                  </Empty>
                ) : (
                  <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                    {tournaments.map((t) => (
                      <Card key={t.id}>
                        <CardHeader>
                          <CardTitle className="truncate">{t.title}</CardTitle>
                          <CardDescription className="font-mono text-xs">
                            /t/{t.slug}
                          </CardDescription>
                          <CardAction>
                            <Badge variant="secondary">{t.status}</Badge>
                          </CardAction>
                        </CardHeader>
                        <CardContent className="flex flex-wrap gap-1.5 text-xs">
                          <Badge variant="outline">{t.competition_mode}</Badge>
                          <Badge variant="outline">{t.registration_type}</Badge>
                          <Badge variant="outline">
                            {t.confirmed_count}/{t.max_participants} slots
                          </Badge>
                        </CardContent>
                        <CardFooter className="flex items-center gap-2">
                          <Button
                            variant="outline"
                            size="sm"
                            className="flex-1"
                            render={
                              <Link
                                href={`/organizations/${orgId}/tournaments/${t.id}`}
                              />
                            }
                          >
                            Open Operations Console
                            <ArrowRightIcon
                              data-icon="inline-end"
                              aria-hidden="true"
                            />
                          </Button>
                          {(canManageOrg || (canConfigTournament && t.status === "draft")) ? (
                            <Button
                              variant="ghost"
                              size="sm"
                              className="text-destructive hover:bg-destructive/10 hover:text-destructive"
                              aria-label={`Delete tournament ${t.title}`}
                              onClick={() => {
                                const needsForce = t.status !== "draft" || t.confirmed_count > 0;
                                setConfirmState({
                                  title: `Delete Tournament "${t.title}"?`,
                                  description: needsForce
                                    ? `Permanently deletes "${t.title}" along with ALL its registrations, payments, teams, draft picks, matches, races, standings, and announcements. Audit logs remain preserved.`
                                    : `Permanently deletes draft tournament "${t.title}".`,
                                  confirmLabel: "Delete Tournament & Clean Data",
                                  variant: "destructive",
                                  requireReason: true,
                                  reasonPlaceholder: "Test tournament cleanup / cancelled event...",
                                  action: async (auditReason) => {
                                    setTournError(null);
                                    setTournSuccess(null);
                                    try {
                                      await deleteOrgTournament(orgId, t.id, {
                                        force: needsForce,
                                        reason: auditReason,
                                      });
                                      setTournSuccess(
                                        `Tournament "${t.title}" and all its data were permanently cleaned.`,
                                      );
                                      await loadWorkspace();
                                    } catch (err) {
                                      setTournError(
                                        err instanceof Error
                                          ? err.message
                                          : "Failed to delete tournament.",
                                      );
                                    }
                                  },
                                });
                              }}
                            >
                              <Trash2Icon className="size-4" aria-hidden="true" />
                            </Button>
                          ) : null}
                        </CardFooter>
                      </Card>
                    ))}
                  </div>
                )}
              </div>

              {canConfigTournament ? (
                <Card className="h-fit">
                  <CardHeader>
                    <CardTitle>Create Tournament</CardTitle>
                    <CardDescription>
                      Starts in draft state per 12-stage lifecycle state machine.
                    </CardDescription>
                  </CardHeader>
                  <CardContent>
                    <form
                      onSubmit={handleCreateTournament}
                      className="flex flex-col gap-4"
                    >
                      {tournError ? (
                        <Alert variant="destructive">
                          <AlertCircleIcon aria-hidden="true" />
                          <AlertTitle>Failed</AlertTitle>
                          <AlertDescription>{tournError}</AlertDescription>
                        </Alert>
                      ) : null}
                      {tournSuccess ? (
                        <Alert>
                          <CheckCircle2Icon aria-hidden="true" />
                          <AlertTitle>Created</AlertTitle>
                          <AlertDescription>{tournSuccess}</AlertDescription>
                        </Alert>
                      ) : null}

                      <FieldGroup>
                        <Field>
                          <FieldLabel htmlFor="t-title">Title</FieldLabel>
                          <Input
                            id="t-title"
                            required
                            value={tTitle}
                            onChange={(e) => {
                              const v = e.target.value;
                              setTTitle(v);
                              if (!tSlugTouched) setTSlug(slugify(v));
                            }}
                            placeholder="Autumn Champions Cup"
                          />
                        </Field>
                        <Field>
                          <FieldLabel htmlFor="t-slug">URL slug</FieldLabel>
                          <Input
                            id="t-slug"
                            required
                            value={tSlug}
                            onChange={(e) => {
                              setTSlugTouched(true);
                              setTSlug(e.target.value);
                            }}
                            placeholder="autumn-champions-cup"
                          />
                        </Field>
                        <Field>
                          <FieldLabel htmlFor="t-desc">Description</FieldLabel>
                          <Input
                            id="t-desc"
                            value={tDesc}
                            onChange={(e) => setTDesc(e.target.value)}
                            placeholder="Uma Musume competitive series"
                          />
                        </Field>
                        <Field>
                          <FieldLabel>Competition mode</FieldLabel>
                          <Select
                            value={tMode}
                            onValueChange={(v) => {
                              if (v) setTMode(v as "individual" | "team");
                            }}
                          >
                            <SelectTrigger className="w-full">
                              <SelectValue>{COMP_MODE_LABELS[tMode]}</SelectValue>
                            </SelectTrigger>
                            <SelectContent>
                              <SelectGroup>
                                <SelectItem value="individual">
                                  Individual (Max 64 Pemain · Tanpa Draft)
                                </SelectItem>
                                <SelectItem value="team">
                                  Team (Max 6 Tim / 18 Pemain · Draft Track → Uma)
                                </SelectItem>
                              </SelectGroup>
                            </SelectContent>
                          </Select>
                        </Field>
                        {tMode === "team" ? (
                          <>
                            <div className="grid grid-cols-2 gap-3">
                              <Field>
                                <FieldLabel htmlFor="t-max-teams">
                                  Max Tim (2–6)
                                </FieldLabel>
                                <Input
                                  id="t-max-teams"
                                  type="number"
                                  min={2}
                                  max={6}
                                  value={tMaxTeams}
                                  onChange={(e) => setTMaxTeams(e.target.value)}
                                />
                              </Field>
                              <Field>
                                <FieldLabel htmlFor="t-team-size">
                                  Pemain / Tim
                                </FieldLabel>
                                <Input
                                  id="t-team-size"
                                  type="number"
                                  min={2}
                                  max={6}
                                  value={tTeamSize}
                                  onChange={(e) => setTTeamSize(e.target.value)}
                                />
                              </Field>
                            </div>
                            <Field>
                              <FieldLabel>Cakupan Draft Tim</FieldLabel>
                              <Select
                                value={tDraftScope}
                                onValueChange={(v) => {
                                  if (v) setTDraftScope(v as "per_match" | "global");
                                }}
                              >
                                <SelectTrigger className="w-full">
                                  <SelectValue>{DRAFT_SCOPE_LABELS[tDraftScope]}</SelectValue>
                                </SelectTrigger>
                                <SelectContent>
                                  <SelectGroup>
                                    <SelectItem value="per_match">
                                      Per Match (2 Tim Head-to-Head)
                                    </SelectItem>
                                    <SelectItem value="global">
                                      Global (Seluruh Tim Sekaligus)
                                    </SelectItem>
                                  </SelectGroup>
                                </SelectContent>
                              </Select>
                            </Field>
                            <Field>
                              <FieldLabel>Draft mode</FieldLabel>
                              <Select
                                value={tDraft}
                                onValueChange={(v) => {
                                  if (v)
                                    setTDraft(
                                      v as "none" | "organizer_draft" | "player_draft",
                                    );
                                }}
                              >
                                <SelectTrigger className="w-full">
                                  <SelectValue>{DRAFT_MODE_LABELS[tDraft]}</SelectValue>
                                </SelectTrigger>
                                <SelectContent>
                                  <SelectGroup>
                                    <SelectItem value="player_draft">
                                      Player Draft (Kapten Tim)
                                    </SelectItem>
                                    <SelectItem value="organizer_draft">
                                      Organizer Draft (Panitia)
                                    </SelectItem>
                                    <SelectItem value="none">No Draft</SelectItem>
                                  </SelectGroup>
                                </SelectContent>
                              </Select>
                            </Field>
                          </>
                        ) : (
                          <div className="flex flex-col gap-3 rounded-xl border border-emerald-500/30 bg-emerald-950/15 p-3">
                            <div className="text-xs font-semibold text-emerald-300">
                              Preset Track &amp; Kondisi Race (Individual · Tanpa Draft)
                            </div>
                            <div className="grid grid-cols-2 gap-2">
                              <Field>
                                <FieldLabel htmlFor="rc-track">Racecourse</FieldLabel>
                                <Input
                                  id="rc-track"
                                  value={rcTrack}
                                  onChange={(e) => setRcTrack(e.target.value)}
                                  placeholder="Tokyo / Nakayama / Kyoto"
                                />
                              </Field>
                              <Field>
                                <FieldLabel htmlFor="rc-dist">Jarak (meter)</FieldLabel>
                                <Input
                                  id="rc-dist"
                                  type="number"
                                  min={1000}
                                  max={3600}
                                  value={rcDistance}
                                  onChange={(e) => setRcDistance(e.target.value)}
                                />
                              </Field>
                            </div>
                            <div className="grid grid-cols-2 gap-2">
                              <Field>
                                <FieldLabel>Surface</FieldLabel>
                                <Select
                                  value={rcSurface}
                                  onValueChange={(v) => v && setRcSurface(v as "turf" | "dirt")}
                                >
                                  <SelectTrigger className="w-full">
                                    <SelectValue>{rcSurface.toUpperCase()}</SelectValue>
                                  </SelectTrigger>
                                  <SelectContent>
                                    <SelectGroup>
                                      <SelectItem value="turf">TURF</SelectItem>
                                      <SelectItem value="dirt">DIRT</SelectItem>
                                    </SelectGroup>
                                  </SelectContent>
                                </Select>
                              </Field>
                              <Field>
                                <FieldLabel>Arah</FieldLabel>
                                <Select
                                  value={rcDirection}
                                  onValueChange={(v) =>
                                    v && setRcDirection(v as "right" | "left" | "straight")
                                  }
                                >
                                  <SelectTrigger className="w-full">
                                    <SelectValue>{rcDirection}</SelectValue>
                                  </SelectTrigger>
                                  <SelectContent>
                                    <SelectGroup>
                                      <SelectItem value="left">Left</SelectItem>
                                      <SelectItem value="right">Right</SelectItem>
                                      <SelectItem value="straight">Straight</SelectItem>
                                    </SelectGroup>
                                  </SelectContent>
                                </Select>
                              </Field>
                            </div>
                            <div className="grid grid-cols-3 gap-2">
                              <Field>
                                <FieldLabel>Kondisi</FieldLabel>
                                <Select
                                  value={rcGround}
                                  onValueChange={(v) =>
                                    v && setRcGround(v as "firm" | "good" | "soft" | "heavy")
                                  }
                                >
                                  <SelectTrigger className="w-full">
                                    <SelectValue>{rcGround}</SelectValue>
                                  </SelectTrigger>
                                  <SelectContent>
                                    <SelectGroup>
                                      <SelectItem value="firm">Firm</SelectItem>
                                      <SelectItem value="good">Good</SelectItem>
                                      <SelectItem value="soft">Soft</SelectItem>
                                      <SelectItem value="heavy">Heavy</SelectItem>
                                    </SelectGroup>
                                  </SelectContent>
                                </Select>
                              </Field>
                              <Field>
                                <FieldLabel>Cuaca</FieldLabel>
                                <Select
                                  value={rcWeather}
                                  onValueChange={(v) =>
                                    v && setRcWeather(v as "sunny" | "cloudy" | "rainy" | "snowy")
                                  }
                                >
                                  <SelectTrigger className="w-full">
                                    <SelectValue>{rcWeather}</SelectValue>
                                  </SelectTrigger>
                                  <SelectContent>
                                    <SelectGroup>
                                      <SelectItem value="sunny">Sunny</SelectItem>
                                      <SelectItem value="cloudy">Cloudy</SelectItem>
                                      <SelectItem value="rainy">Rainy</SelectItem>
                                      <SelectItem value="snowy">Snowy</SelectItem>
                                    </SelectGroup>
                                  </SelectContent>
                                </Select>
                              </Field>
                              <Field>
                                <FieldLabel>Musim</FieldLabel>
                                <Select
                                  value={rcSeason}
                                  onValueChange={(v) =>
                                    v && setRcSeason(v as "spring" | "summer" | "autumn" | "winter")
                                  }
                                >
                                  <SelectTrigger className="w-full">
                                    <SelectValue>{rcSeason}</SelectValue>
                                  </SelectTrigger>
                                  <SelectContent>
                                    <SelectGroup>
                                      <SelectItem value="spring">Spring</SelectItem>
                                      <SelectItem value="summer">Summer</SelectItem>
                                      <SelectItem value="autumn">Autumn</SelectItem>
                                      <SelectItem value="winter">Winter</SelectItem>
                                    </SelectGroup>
                                  </SelectContent>
                                </Select>
                              </Field>
                            </div>
                            <Field>
                              <FieldLabel htmlFor="rc-notes">Catatan Kondisi (opsional)</FieldLabel>
                              <Input
                                id="rc-notes"
                                value={rcNotes}
                                onChange={(e) => setRcNotes(e.target.value)}
                                placeholder="misal: Mood Great, tanpa batas support card"
                              />
                            </Field>
                          </div>
                        )}
                        <Field>
                          <FieldLabel>Registration type</FieldLabel>
                          <Select
                            value={tRegType}
                            onValueChange={(v) => {
                              if (v) setTRegType(v as "free" | "paid");
                            }}
                          >
                            <SelectTrigger className="w-full">
                              <SelectValue>{REG_TYPE_LABELS[tRegType]}</SelectValue>
                            </SelectTrigger>
                            <SelectContent>
                              <SelectGroup>
                                <SelectItem value="free">Free</SelectItem>
                                <SelectItem value="paid">
                                  Paid (Midtrans Snap + Manual Finance)
                                </SelectItem>
                              </SelectGroup>
                            </SelectContent>
                          </Select>
                        </Field>
                        {tRegType === "paid" ? (
                          <>
                            <Field>
                              <FieldLabel htmlFor="t-fee">
                                {tMode === "team" ? "Biaya per Tim (IDR)" : "Biaya per Pemain (IDR)"}
                              </FieldLabel>
                              <Input
                                id="t-fee"
                                type="number"
                                min={1}
                                required
                                value={tFee}
                                onChange={(e) => setTFee(e.target.value)}
                              />
                            </Field>
                            <Field>
                              <FieldLabel htmlFor="t-pay">
                                Payment instructions
                              </FieldLabel>
                              <Input
                                id="t-pay"
                                value={tPayInstr}
                                onChange={(e) => setTPayInstr(e.target.value)}
                                placeholder="Bank transfer details (private to registrants)"
                              />
                            </Field>
                          </>
                        ) : null}
                        {tMode === "individual" ? (
                          <Field>
                            <FieldLabel htmlFor="t-max">
                              Max Pemain Individual (2–64)
                            </FieldLabel>
                            <Input
                              id="t-max"
                              type="number"
                              min={2}
                              max={64}
                              value={tMax}
                              onChange={(e) => setTMax(e.target.value)}
                            />
                          </Field>
                        ) : (
                          <p className="text-xs text-muted-foreground">
                            Kapasitas otomatis:{" "}
                            <span className="font-mono font-semibold text-foreground">
                              {Math.min(6, Number(tMaxTeams) || 6)} Tim ·{" "}
                              {Math.min(
                                18,
                                (Math.min(6, Number(tMaxTeams) || 6)) *
                                  (Number(tTeamSize) || 3),
                              )}{" "}
                              Pemain Maksimal
                            </span>
                          </p>
                        )}
                      </FieldGroup>

                      <Button
                        type="submit"
                        disabled={creatingTourn}
                        className="w-full"
                      >
                        {creatingTourn ? (
                          <Spinner data-icon="inline-start" />
                        ) : (
                          <PlusIcon data-icon="inline-start" aria-hidden="true" />
                        )}
                        {creatingTourn ? "Creating..." : "Create tournament"}
                      </Button>
                    </form>
                  </CardContent>
                </Card>
              ) : (
                <Card className="h-fit">
                  <CardHeader>
                    <CardTitle>Role Scope Notice</CardTitle>
                    <CardDescription>
                      Tournament creation requires Org Owner, Org Admin, or
                      Tournament Admin permissions.
                    </CardDescription>
                  </CardHeader>
                </Card>
              )}
            </div>
          </TabsContent>

          <TabsContent value="members" className="mt-4">
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-[1fr_340px]">
              <Card>
                <CardHeader>
                  <CardTitle>Active Organization Members</CardTitle>
                  <CardDescription>
                    Every role holds distinct server-enforced permissions per
                    RBAC_MATRIX.md.
                  </CardDescription>
                </CardHeader>
                <CardContent>
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>Member</TableHead>
                        <TableHead>Roles</TableHead>
                        <TableHead className="text-right">Status</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {members.map((member) => (
                        <TableRow key={member.user_id}>
                          <TableCell>
                            <div className="flex flex-col">
                              <span className="font-medium">
                                {member.display_name}
                              </span>
                              <span className="text-xs text-muted-foreground">
                                @{member.username} · {member.email}
                              </span>
                            </div>
                          </TableCell>
                          <TableCell>
                            <div className="flex flex-wrap gap-1.5">
                              {member.roles.length === 0 ? (
                                <Badge variant="outline">member</Badge>
                              ) : (
                                member.roles.map((r) => (
                                  <div
                                    key={r}
                                    className="inline-flex items-center gap-1"
                                  >
                                    <Badge variant="secondary">{r}</Badge>
                                    {canManageOrg && r !== "org_owner" ? (
                                      <Button
                                        variant="ghost"
                                        size="xs"
                                        onClick={() =>
                                          requestRevokeRole(member, r)
                                        }
                                        aria-label={`Revoke ${r} from ${member.username}`}
                                      >
                                        ×
                                      </Button>
                                    ) : null}
                                  </div>
                                ))
                              )}
                            </div>
                          </TableCell>
                          <TableCell className="text-right">
                            <div className="flex items-center justify-end gap-2">
                              <Badge variant="outline">{member.status}</Badge>
                              {canManageOrg ? (
                                <Button
                                  variant="ghost"
                                  size="xs"
                                  className="text-rose-400 hover:text-rose-300"
                                  onClick={() => requestRemoveMember(member)}
                                  aria-label={`Remove ${member.username}`}
                                >
                                  <Trash2Icon className="size-3.5" aria-hidden="true" />
                                </Button>
                              ) : null}
                            </div>
                          </TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                </CardContent>
              </Card>

              {canManageOrg ? (
                <Card className="h-fit">
                  <CardHeader>
                    <CardTitle>Add Member &amp; Role</CardTitle>
                    <CardDescription>
                      Requires org_owner or org_admin permission and an audit
                      reason.
                    </CardDescription>
                  </CardHeader>
                  <CardContent>
                    <form
                      onSubmit={handleAddMember}
                      className="flex flex-col gap-4"
                      noValidate
                    >
                      {mutationError ? (
                        <Alert variant="destructive">
                          <AlertCircleIcon aria-hidden="true" />
                          <AlertTitle>Action rejected</AlertTitle>
                          <AlertDescription>{mutationError}</AlertDescription>
                        </Alert>
                      ) : null}

                      {mutationSuccess ? (
                        <Alert>
                          <CheckCircle2Icon aria-hidden="true" />
                          <AlertTitle>Updated</AlertTitle>
                          <AlertDescription>{mutationSuccess}</AlertDescription>
                        </Alert>
                      ) : null}

                      <FieldGroup>
                        <Field data-invalid={Boolean(fieldErrors.identifier)}>
                          <FieldLabel htmlFor="member-identifier">
                            Email or username
                          </FieldLabel>
                          <Input
                            id="member-identifier"
                            required
                            value={identifier}
                            onChange={(e) => setIdentifier(e.target.value)}
                            aria-invalid={Boolean(fieldErrors.identifier)}
                            placeholder="finance@tracen.example"
                          />
                          {fieldErrors.identifier ? (
                            <FieldError>{fieldErrors.identifier}</FieldError>
                          ) : null}
                        </Field>

                        <Field data-invalid={Boolean(fieldErrors.role_code)}>
                          <FieldLabel>Organization role</FieldLabel>
                          <Select
                            value={roleCode}
                            onValueChange={(value) => {
                              if (value) setRoleCode(value as RoleCode);
                            }}
                          >
                            <SelectTrigger className="w-full">
                              <SelectValue>
                                {ORG_ROLE_OPTIONS.find((o) => o.value === roleCode)
                                  ?.label ?? "Select a role"}
                              </SelectValue>
                            </SelectTrigger>
                            <SelectContent>
                              <SelectGroup>
                                {ORG_ROLE_OPTIONS.map((opt) => (
                                  <SelectItem key={opt.value} value={opt.value}>
                                    {opt.label}
                                  </SelectItem>
                                ))}
                              </SelectGroup>
                            </SelectContent>
                          </Select>
                          <FieldDescription>
                            Finance verifies payments; Race Operator submits;
                            Result Verifier approves.
                          </FieldDescription>
                          {fieldErrors.role_code ? (
                            <FieldError>{fieldErrors.role_code}</FieldError>
                          ) : null}
                        </Field>

                        <Field data-invalid={Boolean(fieldErrors.reason)}>
                          <FieldLabel htmlFor="member-reason">
                            Audit reason
                          </FieldLabel>
                          <Input
                            id="member-reason"
                            required
                            value={reason}
                            onChange={(e) => setReason(e.target.value)}
                            aria-invalid={Boolean(fieldErrors.reason)}
                            placeholder="Assigned as finance verifier"
                          />
                          {fieldErrors.reason ? (
                            <FieldError>{fieldErrors.reason}</FieldError>
                          ) : null}
                        </Field>
                      </FieldGroup>

                      <Button
                        type="submit"
                        disabled={submitting}
                        className="w-full"
                      >
                        {submitting ? (
                          <Spinner data-icon="inline-start" />
                        ) : (
                          <UserPlusIcon
                            data-icon="inline-start"
                            aria-hidden="true"
                          />
                        )}
                        {submitting ? "Saving..." : "Add member"}
                      </Button>
                    </form>
                  </CardContent>
                </Card>
              ) : (
                <Card className="h-fit">
                  <CardHeader>
                    <CardTitle>Read-Only Membership View</CardTitle>
                    <CardDescription>
                      Only Org Owner or Org Admin may add members or modify
                      organization roles.
                    </CardDescription>
                  </CardHeader>
                </Card>
              )}
            </div>
          </TabsContent>

          {canReadAudit ? (
            <TabsContent value="audit" className="mt-4">
              <Card>
                <CardHeader>
                  <CardTitle>Append-Only Audit Trail</CardTitle>
                  <CardDescription>
                    Sensitive organization, membership, RBAC, and tournament
                    events recorded transactionally in PostgreSQL.
                  </CardDescription>
                </CardHeader>
                <CardContent>
                  {auditLogs.length === 0 ? (
                    <Empty>
                      <EmptyHeader>
                        <EmptyTitle>No audit events recorded</EmptyTitle>
                        <EmptyDescription>
                          Sensitive mutations will appear here.
                        </EmptyDescription>
                      </EmptyHeader>
                    </Empty>
                  ) : (
                    <Table>
                      <TableHeader>
                        <TableRow>
                          <TableHead>Timestamp (UTC)</TableHead>
                          <TableHead>Action</TableHead>
                          <TableHead>Resource</TableHead>
                          <TableHead>Reason</TableHead>
                        </TableRow>
                      </TableHeader>
                      <TableBody>
                        {auditLogs.map((entry) => (
                          <TableRow key={entry.id}>
                            <TableCell className="font-mono text-xs whitespace-nowrap">
                              {new Date(entry.created_at).toISOString()}
                            </TableCell>
                            <TableCell>
                              <Badge variant="outline">{entry.action}</Badge>
                            </TableCell>
                            <TableCell className="font-mono text-xs">
                              {entry.resource_type}
                            </TableCell>
                            <TableCell className="text-sm text-muted-foreground">
                              {entry.reason || "—"}
                            </TableCell>
                          </TableRow>
                        ))}
                      </TableBody>
                    </Table>
                  )}
                </CardContent>
              </Card>
            </TabsContent>
          ) : null}
          {canManageOrg ? (
            <TabsContent value="settings" className="mt-4">
              <Card className="max-w-xl">
                <CardHeader>
                  <CardTitle className="flex items-center gap-2 text-base">
                    <SettingsIcon className="size-4 text-emerald-400" aria-hidden="true" />
                    Organization Settings
                  </CardTitle>
                  <CardDescription>
                    Update organization display name, description, or operational
                    status (requires Org Owner or Platform Admin).
                  </CardDescription>
                </CardHeader>
                <CardContent>
                  <form onSubmit={handleUpdateOrg} className="flex flex-col gap-4">
                    {mutationError ? (
                      <Alert variant="destructive">
                        <AlertCircleIcon aria-hidden="true" />
                        <AlertTitle>Update rejected</AlertTitle>
                        <AlertDescription>{mutationError}</AlertDescription>
                      </Alert>
                    ) : null}
                    {mutationSuccess ? (
                      <Alert>
                        <CheckCircle2Icon aria-hidden="true" />
                        <AlertTitle>Saved</AlertTitle>
                        <AlertDescription>{mutationSuccess}</AlertDescription>
                      </Alert>
                    ) : null}
                    <FieldGroup>
                      <Field>
                        <FieldLabel htmlFor="org-edit-name">Organization Name</FieldLabel>
                        <Input
                          id="org-edit-name"
                          required
                          value={editOrgName}
                          onChange={(e) => setEditOrgName(e.target.value)}
                        />
                      </Field>
                      <Field>
                        <FieldLabel htmlFor="org-edit-desc">Description</FieldLabel>
                        <Input
                          id="org-edit-desc"
                          value={editOrgDesc}
                          onChange={(e) => setEditOrgDesc(e.target.value)}
                        />
                      </Field>
                      <Field>
                        <FieldLabel>Status</FieldLabel>
                        <Select
                          value={editOrgStatus}
                          onValueChange={(v) => {
                            if (v)
                              setEditOrgStatus(
                                v as "active" | "suspended" | "archived",
                              );
                          }}
                        >
                          <SelectTrigger className="w-full">
                            <SelectValue>{ORG_STATUS_LABELS[editOrgStatus]}</SelectValue>
                          </SelectTrigger>
                          <SelectContent>
                            <SelectGroup>
                              <SelectItem value="active">Active</SelectItem>
                              <SelectItem value="suspended">Suspended</SelectItem>
                              <SelectItem value="archived">Archived</SelectItem>
                            </SelectGroup>
                          </SelectContent>
                        </Select>
                      </Field>
                    </FieldGroup>
                    <div>
                      <Button type="submit" disabled={savingOrg}>
                        {savingOrg ? (
                          <Spinner data-icon="inline-start" />
                        ) : (
                          <SaveIcon data-icon="inline-start" aria-hidden="true" />
                        )}
                        Save Organization Settings
                      </Button>
                    </div>
                  </form>
                </CardContent>
              </Card>

              <Card className="mt-4 max-w-xl border-destructive/40 bg-destructive/5">
                <CardHeader>
                  <CardTitle className="text-base text-destructive">
                    Danger Zone — Delete Organization
                  </CardTitle>
                  <CardDescription>
                    Permanently deletes this organization (only allowed when the
                    organization has 0 tournaments; audit logs are preserved).
                    Requires Org Owner or Platform Admin.
                  </CardDescription>
                </CardHeader>
                <CardContent>
                  <Button
                    variant="destructive"
                    size="sm"
                    disabled={tournaments.length > 0}
                    onClick={() =>
                      setConfirmState({
                        title: `Delete Organization "${org.name}"?`,
                        description:
                          "This action permanently deletes the organization and revokes all memberships. Audit history remains preserved at platform scope.",
                        confirmLabel: "Delete Organization Permanently",
                        variant: "destructive",
                        requireReason: true,
                        reasonPlaceholder: "Test organization / no longer needed...",
                        action: async (auditReason) => {
                          setMutationError(null);
                          try {
                            await deleteOrganization(orgId, auditReason);
                            router.push("/organizations");
                            router.refresh();
                          } catch (err) {
                            setMutationError(
                              err instanceof Error
                                ? err.message
                                : "Failed to delete organization.",
                            );
                          }
                        },
                      })
                    }
                  >
                    <Trash2Icon data-icon="inline-start" aria-hidden="true" />
                    Delete Organization
                  </Button>
                  {tournaments.length > 0 ? (
                    <p className="mt-2 text-xs text-muted-foreground">
                      This organization still has {tournaments.length}{" "}
                      tournament(s). Delete draft tournaments or change
                      organization status to Archived above instead.
                    </p>
                  ) : null}
                </CardContent>
              </Card>
            </TabsContent>
          ) : null}
        </Tabs>
      )}

      <ConfirmActionDialog
        open={confirmState !== null}
        title={confirmState?.title ?? ""}
        description={confirmState?.description ?? ""}
        confirmLabel={confirmState?.confirmLabel ?? "Confirm"}
        variant={confirmState?.variant ?? "default"}
        requireReason={confirmState?.requireReason}
        reasonPlaceholder={confirmState?.reasonPlaceholder}
        busy={confirmBusy}
        onClose={() => setConfirmState(null)}
        onConfirm={async (auditReason) => {
          if (!confirmState) return;
          setConfirmBusy(true);
          try {
            await confirmState.action(auditReason);
            setConfirmState(null);
          } finally {
            setConfirmBusy(false);
          }
        }}
      />
    </AppShell>
  );
}
