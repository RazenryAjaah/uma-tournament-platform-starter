"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { FormEvent } from "react";
import {
  AlertCircleIcon,
  AwardIcon,
  CalendarIcon,
  CheckCircle2Icon,
  CheckSquareIcon,
  CreditCardIcon,
  DownloadIcon,
  Edit3Icon,
  ExternalLinkIcon,
  LockIcon,
  MegaphoneIcon,
  PlusIcon,
  RadioIcon,
  RefreshCwIcon,
  RotateCcwIcon,
  SaveIcon,
  ScaleIcon,
  SettingsIcon,
  ShieldAlertIcon,
  SparklesIcon,
  SwordsIcon,
  Trash2Icon,
  TrophyIcon,
  UnlockIcon,
  UserPlusIcon,
  UsersIcon,
} from "lucide-react";

import { SymmetricBracket } from "@/components/competition/SymmetricBracket";
import { UmaDrafterBoard } from "@/components/draft/UmaDrafterBoard";
import { AppShell } from "@/components/layout/AppShell";
import { useAuth } from "@/components/providers/AuthProvider";
import { useToast } from "@/components/providers/ToastProvider";
import { DiscordAnnouncerPanel } from "@/components/tournament/DiscordAnnouncerPanel";
import { PlayerRecordsManager } from "@/components/tournament/PlayerRecordsManager";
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
import { ConfirmActionDialog } from "@/components/ui/confirm-dialog";
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui/empty";
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { RichTextContent } from "@/components/ui/rich-text-content";
import { RichTextEditor } from "@/components/ui/rich-text-editor";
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
  addRaceToMatch,
  correctRaceResult,
  deleteRace,
  generatePointsLeague,
  generateRoundRobin,
  generateSingleElimination,
  getOrgCompetition,
  resolveStandingsTie,
  scheduleMatch,
  submitRaceResult,
  updateRace,
  upsertScoringConfig,
  verifyRaceResult,
  type CompetitionSnapshot,
  type Race,
  type RaceResult,
  type RaceResultEntry,
} from "@/lib/api/competition";
import {
  createTournamentAnnouncement,
  deleteTournamentAnnouncement,
  listOrgAnnouncements,
  type TournamentAnnouncement,
} from "@/lib/api/notifications";
import {
  isMidtransOnlineRefundable,
  refundTournamentPayment,
  syncMidtransPayment,
} from "@/lib/api/payments";
import {
  deleteOrgTournament,
  getExportPaymentsCSVUrl,
  getExportPaymentsXLSXUrl,
  getOrgTournamentDetail,
  grantTournamentStaffRole,
  listTournamentPayments,
  listTournamentRegistrations,
  listTournamentStaffRoles,
  listTournamentTeams,
  revokeTournamentStaffRole,
  transitionTournamentStatus,
  updateOrgTournament,
  updateTournamentSchedule,
  updateTournamentTeam,
  verifyTournamentPayment,
  type PaymentRecord,
  type RegistrationRecord,
  type TeamRecord,
  type Tournament,
  type TournamentStaffRole,
  type TournamentStatus,
} from "@/lib/api/tournaments";
import type { RoleCode } from "@/lib/api/types";

const TOURNAMENT_STAFF_ROLES: { value: RoleCode; label: string }[] = [
  { value: "tournament_admin", label: "Tournament Admin" },
  { value: "organizer", label: "Organizer" },
  { value: "finance", label: "Finance (Payment Verification)" },
  { value: "race_operator", label: "Race Operator (Submit Results)" },
  { value: "result_verifier", label: "Result Verifier (Verify Results)" },
];

const SURFACE_LABELS: Record<string, string> = {
  turf: "Turf",
  dirt: "Dirt",
};

const WEATHER_LABELS: Record<string, string> = {
  sunny: "Sunny",
  cloudy: "Cloudy",
  rainy: "Rainy",
  snowy: "Snowy",
};

const SEASON_LABELS: Record<string, string> = {
  spring: "Spring",
  summer: "Summer",
  autumn: "Autumn",
  winter: "Winter",
};

const TEAM_AGG_LABELS: Record<"all_members" | "top_n", string> = {
  all_members: "Sum of All Members (Default)",
  top_n: "Top N Members",
};

const STAGE_FORMAT_LABELS: Record<
  "single_elimination" | "round_robin" | "points_league",
  string
> = {
  single_elimination: "Single Elimination Bracket",
  round_robin: "Round Robin (All-Play-All)",
  points_league: "Points / League (Multi-Race Lobbies)",
};

const ANN_SEVERITY_LABELS: Record<"info" | "schedule" | "urgent" | "result", string> = {
  info: "Info",
  schedule: "Schedule Update",
  urgent: "Urgent Notice",
  result: "Official Result",
};

function toLocalDateTimeInput(iso?: string): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function fromLocalDateTimeInput(val: string): string | null {
  if (!val.trim()) return null;
  const d = new Date(val);
  return Number.isNaN(d.getTime()) ? null : d.toISOString();
}

export default function TournamentOperationsPage() {
  const router = useRouter();
  const params = useParams<{ orgId: string; tournamentId: string }>();
  const orgId = params?.orgId ?? "";
  const tournamentId = params?.tournamentId ?? "";
  const { principal, canInOrg } = useAuth();
  const { pushToast } = useToast();
  const canForceDeleteTournament = canInOrg(orgId, "org.manage");

  const [tournament, setTournament] = useState<Tournament | null>(null);
  const [nextStatuses, setNextStatuses] = useState<TournamentStatus[]>([]);
  const [actorPerms, setActorPerms] = useState<string[]>([]);
  const [registrations, setRegistrations] = useState<RegistrationRecord[]>([]);
  const [teams, setTeams] = useState<TeamRecord[]>([]);
  const [payments, setPayments] = useState<PaymentRecord[]>([]);
  const [staffRoles, setStaffRoles] = useState<TournamentStaffRole[]>([]);
  const [announcements, setAnnouncements] = useState<TournamentAnnouncement[]>([]);
  const [comp, setComp] = useState<CompetitionSnapshot | null>(null);

  // Anti-misclick Confirmation Dialog state (protects all risky/destructive staff actions)
  const [confirmModal, setConfirmModal] = useState<{
    key: string;
    title: string;
    description: string;
    confirmLabel: string;
    variant: "default" | "destructive" | "warning";
    requireReason?: boolean;
    reasonLabel?: string;
    reasonPlaceholder?: string;
    initialReason?: string;
    action: (reason: string) => Promise<string>;
  } | null>(null);

  // Edit Tournament Config state (available in draft / configured status)
  const [editTitle, setEditTitle] = useState("");
  const [editDesc, setEditDesc] = useState("");
  const [editMaxPart, setEditMaxPart] = useState("32");
  const [editEntryFee, setEditEntryFee] = useState("0");
  const [editPayInstr, setEditPayInstr] = useState("");

  // Tie-break inputs
  const [tieRankInputs, setTieRankInputs] = useState<Record<string, string>>({});

  // Inline Race Edit panel state
  const [editingRace, setEditingRace] = useState<Race | null>(null);
  const [editRaceTitle, setEditRaceTitle] = useState("");
  const [editRaceTrack, setEditRaceTrack] = useState("Tokyo");
  const [editRaceDist, setEditRaceDist] = useState("2400");
  const [editRaceSurface, setEditRaceSurface] = useState("turf");
  const [editRaceWeather, setEditRaceWeather] = useState("sunny");
  const [editRaceSeason, setEditRaceSeason] = useState("spring");

  // Official Schedule, Prize & Rules state
  const [schedStartsAt, setSchedStartsAt] = useState("");
  const [schedRegCloses, setSchedRegCloses] = useState("");
  const [schedCheckInStart, setSchedCheckInStart] = useState("");
  const [schedCheckInEnd, setSchedCheckInEnd] = useState("");
  const [schedDraftStart, setSchedDraftStart] = useState("");
  const [schedPrizePool, setSchedPrizePool] = useState("");
  const [schedRules, setSchedRules] = useState("");

  // Announcements form state
  const [annTitle, setAnnTitle] = useState("");
  const [annBody, setAnnBody] = useState("");
  const [annSeverity, setAnnSeverity] = useState<"info" | "schedule" | "urgent" | "result">("info");
  const [annPinned, setAnnPinned] = useState(true);

  // Stage format & match schedules
  const [stageFormat, setStageFormat] = useState<
    "single_elimination" | "round_robin" | "points_league"
  >("single_elimination");
  const [leagueRounds, setLeagueRounds] = useState("3");
  const [matchScheduleInputs, setMatchScheduleInputs] = useState<Record<string, string>>({});

  const [initialLoading, setInitialLoading] = useState(true);
  const [forbidden, setForbidden] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [feedback, setFeedback] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [activeTab, setActiveTab] = useState("registrations");

  const loadedOnceRef = useRef(false);

  // Finance & Staff forms
  const [verifyReasons, setVerifyReasons] = useState<Record<string, string>>({});
  const [staffIdent, setStaffIdent] = useState("");
  const [staffRole, setStaffRole] = useState<RoleCode>("organizer");
  const [staffReason, setStaffReason] = useState("");

  // Bracket & Multi-Race forms
  const [racesPerMatch, setRacesPerMatch] = useState("1");
  const [addRaceTrack, setAddRaceTrack] = useState("Tokyo");
  const [addRaceDist, setAddRaceDist] = useState("2400");
  const [addRaceSurface, setAddRaceSurface] = useState("turf");
  const [addRaceWeather, setAddRaceWeather] = useState("sunny");
  const [addRaceSeason, setAddRaceSeason] = useState("spring");

  // Dynamic Operator result submission form (supports 2..N racers!)
  const [selectedRaceId, setSelectedRaceId] = useState("");
  const [evidenceUrl, setEvidenceUrl] = useState("");
  const [resultRows, setResultRows] = useState<
    Array<{
      participant_id: string;
      display_name: string;
      placement: string;
      bonus_points: string;
      penalty_points: string;
    }>
  >([]);

  // Verifier notes & inline correction modal/panel state
  const [resVerifyReasons, setResVerifyReasons] = useState<Record<string, string>>({});
  const [correctingResult, setCorrectingResult] = useState<RaceResult | null>(null);
  const [correctionReason, setCorrectionReason] = useState("");
  const [correctionEvidence, setCorrectionEvidence] = useState("");
  const [correctionRows, setCorrectionRows] = useState<
    Array<{
      participant_id: string;
      display_name: string;
      placement: string;
      bonus_points: string;
      penalty_points: string;
    }>
  >([]);

  // Scoring config form
  const [teamAgg, setTeamAgg] = useState<"all_members" | "top_n">("all_members");
  const [teamTopN, setTeamTopN] = useState("3");
  const [pts1, setPts1] = useState("10");
  const [pts2, setPts2] = useState("6");
  const [pts3, setPts3] = useState("4");
  const [pts4, setPts4] = useState("2");
  const [pts5, setPts5] = useState("1");
  const [participationPt, setParticipationPt] = useState("0");
  const [scoringReason, setScoringReason] = useState("initial placement scoring");

  const hasPerm = (p: string) => actorPerms.includes(p);

  const loadConsole = useCallback(async () => {
    if (!orgId || !tournamentId) return;
    if (!loadedOnceRef.current) {
      setInitialLoading(true);
    }
    setError(null);
    setForbidden(false);

    try {
      const detail = await getOrgTournamentDetail(orgId, tournamentId);
      setTournament(detail.tournament);
      setNextStatuses(detail.allowed_next_statuses);
      setActorPerms(detail.actor_permissions);
      if (!loadedOnceRef.current) {
        setEditTitle(detail.tournament.title);
        setEditDesc(detail.tournament.description ?? "");
        setEditMaxPart(String(detail.tournament.max_participants));
        setEditEntryFee(String(detail.tournament.entry_fee_amount));
        setEditPayInstr(detail.tournament.payment_instructions ?? "");
        setSchedStartsAt(toLocalDateTimeInput(detail.tournament.starts_at));
        setSchedRegCloses(toLocalDateTimeInput(detail.tournament.registration_closes_at));
        setSchedCheckInStart(toLocalDateTimeInput(detail.tournament.check_in_starts_at));
        setSchedCheckInEnd(toLocalDateTimeInput(detail.tournament.check_in_ends_at));
        setSchedDraftStart(toLocalDateTimeInput(detail.tournament.draft_starts_at));
        setSchedPrizePool(detail.tournament.prize_pool ?? "");
        setSchedRules(detail.tournament.rules_summary ?? "");
      }

      const perms = new Set(detail.actor_permissions);
      const tasks: Promise<void>[] = [
        listOrgAnnouncements(orgId, tournamentId)
          .then(setAnnouncements)
          .catch(() => {}),
      ];

      if (perms.has("tournament.ops") || perms.has("finance.verify_payment")) {
        tasks.push(
          listTournamentRegistrations(orgId, tournamentId).then(setRegistrations),
        );
      }
      if (perms.has("tournament.ops") || perms.has("tournament.config")) {
        tasks.push(
          listTournamentTeams(orgId, tournamentId)
            .then(setTeams)
            .catch(() => {}),
        );
      }
      if (perms.has("finance.verify_payment")) {
        tasks.push(
          listTournamentPayments(orgId, tournamentId).then(setPayments),
        );
      }
      if (perms.has("tournament.config") || perms.has("tournament.ops")) {
        tasks.push(
          listTournamentStaffRoles(orgId, tournamentId).then(setStaffRoles),
        );
      }
      if (
        perms.has("tournament.config") ||
        perms.has("tournament.ops") ||
        perms.has("race.manage") ||
        perms.has("race.submit_result") ||
        perms.has("race.verify_result")
      ) {
        tasks.push(
          getOrgCompetition(orgId, tournamentId).then((snap) => {
            setComp(snap);
            if (snap.scoring_config) {
              setTeamAgg(snap.scoring_config.team_aggregation);
              if (snap.scoring_config.team_top_n) {
                setTeamTopN(String(snap.scoring_config.team_top_n));
              }
              setPts1(String(snap.scoring_config.placement_points["1"] ?? 10));
              setPts2(String(snap.scoring_config.placement_points["2"] ?? 6));
              setPts3(String(snap.scoring_config.placement_points["3"] ?? 4));
              setPts4(String(snap.scoring_config.placement_points["4"] ?? 2));
              setPts5(String(snap.scoring_config.placement_points["5"] ?? 1));
              setParticipationPt(String(snap.scoring_config.participation_point ?? 0));
            }
          }),
        );
      }
      await Promise.all(tasks);
      loadedOnceRef.current = true;
    } catch (err) {
      if (
        err instanceof ApiClientError &&
        (err.status === 403 || err.status === 401)
      ) {
        setForbidden(true);
      } else {
        setError(
          err instanceof Error
            ? err.message
            : "Failed to load tournament console.",
        );
      }
    } finally {
      setInitialLoading(false);
    }
  }, [orgId, tournamentId]);

  useEffect(() => {
    void loadConsole();
  }, [loadConsole]);

  const allRaces = useMemo(
    () =>
      (comp?.matches ?? []).flatMap((m) =>
        m.races.map((r) => ({
          ...r,
          matchTitle: m.title,
          matchParticipants: m.participants,
        })),
      ),
    [comp],
  );

  // Auto-select first unverified race with participants so operator never submits an empty race ID.
  useEffect(() => {
    if (allRaces.length === 0) return;
    const exists = allRaces.some((r) => r.id === selectedRaceId);
    if (!exists) {
      const preferred =
        allRaces.find(
          (r) => r.status !== "verified" && r.matchParticipants.length > 0,
        ) ?? allRaces[0];
      if (preferred) {
        setSelectedRaceId(preferred.id);
      }
    }
  }, [allRaces, selectedRaceId]);

  const activeRaceObj = allRaces.find((r) => r.id === selectedRaceId);

  // Sync dynamic placement rows whenever the selected race changes.
  useEffect(() => {
    if (!activeRaceObj) {
      setResultRows([]);
      return;
    }
    setResultRows(
      activeRaceObj.matchParticipants.map((mp, idx) => ({
        participant_id: mp.participant_id,
        display_name: mp.display_name,
        placement: String(idx + 1),
        bonus_points: "0",
        penalty_points: "0",
      })),
    );
  }, [activeRaceObj?.id, activeRaceObj?.matchParticipants.length]);

  async function runAction(key: string, fn: () => Promise<string>) {
    setBusyKey(key);
    setFeedback(null);
    setActionError(null);
    try {
      const msg = await fn();
      setFeedback(msg);
      pushToast({ title: "Tournament Updated", description: msg, variant: "success" });
      await loadConsole();
    } catch (err) {
      const message = err instanceof Error ? err.message : "Operation failed.";
      setActionError(message);
      pushToast({ title: "Action Blocked", description: message, variant: "error" });
    } finally {
      setBusyKey(null);
    }
  }

  function startCorrection(res: RaceResult) {
    setCorrectingResult(res);
    setCorrectionReason("");
    setCorrectionEvidence(res.evidence_url ?? "");
    setCorrectionRows(
      res.entries.map((e) => ({
        participant_id: e.participant_id,
        display_name: e.display_name ?? e.participant_id,
        placement: String(e.placement),
        bonus_points: String(e.bonus_points ?? 0),
        penalty_points: String(e.penalty_points ?? 0),
      })),
    );
  }

  const isPubliclyVisible =
    tournament &&
    !["draft", "configured", "archived"].includes(tournament.status);

  const selectedStaffRoleLabel =
    TOURNAMENT_STAFF_ROLES.find((r) => r.value === staffRole)?.label ??
    staffRole;

  return (
    <AppShell
      breadcrumbs={[
        { label: "Staff Console", href: "/organizations" },
        { label: "Organization", href: `/organizations/${orgId}` },
        { label: tournament?.title ?? "Tournament Console" },
      ]}
      title={tournament?.title ?? "Tournament Operations"}
      subtitle={
        tournament
          ? `Status: ${tournament.status.replace(/_/g, " ")} · ${tournament.competition_mode} · ${tournament.format_type.replace(/_/g, " ")}`
          : "Loading tournament operations..."
      }
      headerActions={
        isPubliclyVisible && tournament ? (
          <>
            <Button
              variant="outline"
              size="sm"
              render={<Link href={`/t/${tournament.slug}`} />}
            >
              Public Page
              <ExternalLinkIcon data-icon="inline-end" aria-hidden="true" />
            </Button>
            <Button
              variant="outline"
              size="sm"
              render={<Link href={`/overlay/${tournament.slug}`} />}
            >
              <RadioIcon data-icon="inline-start" aria-hidden="true" />
              OBS Overlay
            </Button>
          </>
        ) : null
      }
    >
      {initialLoading ? (
        <Card>
          <CardHeader>
            <Skeleton className="h-6 w-52" />
          </CardHeader>
          <CardContent className="flex flex-col gap-3">
            <Skeleton className="h-14 w-full" />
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
              You do not have permission to access this tournament console.
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : error || !tournament ? (
        <Alert variant="destructive">
          <AlertCircleIcon aria-hidden="true" />
          <AlertTitle>Unable to load tournament</AlertTitle>
          <AlertDescription>{error || "Tournament not found."}</AlertDescription>
        </Alert>
      ) : (
        <div className="flex flex-col gap-4">
          {feedback ? (
            <Alert>
              <CheckCircle2Icon aria-hidden="true" />
              <AlertTitle>Updated</AlertTitle>
              <AlertDescription>{feedback}</AlertDescription>
            </Alert>
          ) : null}
          {actionError ? (
            <Alert variant="destructive">
              <AlertCircleIcon aria-hidden="true" />
              <AlertTitle>Action blocked</AlertTitle>
              <AlertDescription>{actionError}</AlertDescription>
            </Alert>
          ) : null}

          {/* Compact Operations KPI Strip */}
          <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-3 lg:grid-cols-6">
            <div className="flex flex-col gap-1 rounded-xl border border-border/70 bg-card/70 px-3.5 py-2.5">
              <span className="text-[11px] font-medium text-muted-foreground uppercase tracking-wide">
                Status
              </span>
              <div className="flex items-center gap-1.5">
                <Badge className="font-mono text-[11px] capitalize">
                  {tournament.status.replace(/_/g, " ")}
                </Badge>
              </div>
            </div>
            <div className="flex flex-col gap-0.5 rounded-xl border border-border/70 bg-card/70 px-3.5 py-2.5">
              <span className="text-[11px] font-medium text-muted-foreground uppercase tracking-wide">
                Slots Confirmed
              </span>
              <span className="font-mono text-base font-semibold tabular-nums text-foreground">
                {tournament.confirmed_count}
                <span className="text-xs font-normal text-muted-foreground">
                  {" "}
                  / {tournament.max_participants}
                </span>
              </span>
            </div>
            <div className="flex flex-col gap-0.5 rounded-xl border border-border/70 bg-card/70 px-3.5 py-2.5">
              <span className="text-[11px] font-medium text-muted-foreground uppercase tracking-wide">
                Checked-In
              </span>
              <span className="font-mono text-base font-semibold tabular-nums text-emerald-400">
                {
                  registrations.filter(
                    (r) =>
                      r.participant?.status === "checked_in" ||
                      r.participant?.status === "active",
                  ).length
                }
              </span>
            </div>
            <div className="flex flex-col gap-0.5 rounded-xl border border-border/70 bg-card/70 px-3.5 py-2.5">
              <span className="text-[11px] font-medium text-muted-foreground uppercase tracking-wide">
                Entry Fee
              </span>
              <span className="truncate font-mono text-sm font-semibold text-foreground">
                {tournament.registration_type === "paid"
                  ? `${tournament.entry_fee_currency} ${tournament.entry_fee_amount.toLocaleString()}`
                  : "Free"}
              </span>
            </div>
            <div className="flex flex-col gap-0.5 rounded-xl border border-border/70 bg-card/70 px-3.5 py-2.5">
              <span className="text-[11px] font-medium text-muted-foreground uppercase tracking-wide">
                Matches / Races
              </span>
              <span className="font-mono text-base font-semibold tabular-nums text-foreground">
                {comp?.matches.length ?? 0}
                <span className="text-xs font-normal text-muted-foreground">
                  {" "}
                  ({allRaces.length} races)
                </span>
              </span>
            </div>
            <div className="flex flex-col gap-0.5 rounded-xl border border-border/70 bg-card/70 px-3.5 py-2.5">
              <span className="text-[11px] font-medium text-muted-foreground uppercase tracking-wide">
                Pending Verify
              </span>
              <span
                className={
                  (comp?.results ?? []).filter(
                    (r) => r.verification_status === "pending",
                  ).length > 0
                    ? "font-mono text-base font-semibold tabular-nums text-amber-400"
                    : "font-mono text-base font-semibold tabular-nums text-muted-foreground"
                }
              >
                {
                  (comp?.results ?? []).filter(
                    (r) => r.verification_status === "pending",
                  ).length
                }
              </span>
            </div>
          </div>

          <Tabs value={activeTab} onValueChange={setActiveTab}>
            <TabsList className="flex w-full flex-wrap justify-start gap-1.5 p-1.5">
              {hasPerm("tournament.ops") || hasPerm("finance.verify_payment") ? (
                <TabsTrigger value="registrations">
                  <UsersIcon aria-hidden="true" />
                  Players ({registrations.length})
                </TabsTrigger>
              ) : null}
              {hasPerm("finance.verify_payment") ? (
                <TabsTrigger value="finance">
                  <CreditCardIcon aria-hidden="true" />
                  Finance ({payments.length})
                </TabsTrigger>
              ) : null}
              {hasPerm("tournament.config") || hasPerm("tournament.ops") ? (
                <TabsTrigger value="announcements">
                  <MegaphoneIcon aria-hidden="true" />
                  Announcements ({announcements.length})
                </TabsTrigger>
              ) : null}
              <TabsTrigger value="lifecycle">
                <CalendarIcon aria-hidden="true" />
                Lifecycle &amp; Schedule
              </TabsTrigger>
              {hasPerm("tournament.config") || hasPerm("tournament.ops") ? (
                <TabsTrigger value="staff">
                  <UserPlusIcon aria-hidden="true" />
                  Staff ({staffRoles.length})
                </TabsTrigger>
              ) : null}
              {hasPerm("tournament.ops") &&
              tournament.competition_mode === "team" &&
              tournament.draft_mode !== "none" ? (
                <TabsTrigger value="draft">
                  <SparklesIcon aria-hidden="true" />
                  Team Draft ({comp?.draft_picks.length ?? 0})
                </TabsTrigger>
              ) : null}
              {hasPerm("tournament.ops") ||
              hasPerm("race.manage") ||
              hasPerm("race.submit_result") ? (
                <TabsTrigger value="competition">
                  <SwordsIcon aria-hidden="true" />
                  Matches ({comp?.matches.length ?? 0})
                </TabsTrigger>
              ) : null}
              {hasPerm("race.verify_result") || hasPerm("race.correct_result") ? (
                <TabsTrigger value="verification">
                  <CheckSquareIcon aria-hidden="true" />
                  Verification (
                  {(comp?.results ?? []).filter(
                    (r) => r.verification_status === "pending",
                  ).length}
                  )
                </TabsTrigger>
              ) : null}
              <TabsTrigger value="scoring">
                <TrophyIcon aria-hidden="true" />
                Scoring &amp; Standings
              </TabsTrigger>
            </TabsList>

            {/* 1. LIFECYCLE & OFFICIAL SCHEDULE */}
            <TabsContent value="lifecycle" className="mt-4">
              <div className="flex flex-col gap-6">
              <Card>
                <CardHeader>
                  <CardTitle>Tournament Lifecycle State Machine</CardTitle>
                  <CardDescription>
                    Server-enforced transitions. Advance smoothly from Draft to
                    Registration, Check-In, UmaDrafter, Bracket, and Completion.
                  </CardDescription>
                </CardHeader>
                <CardContent className="flex flex-col gap-5">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-sm text-muted-foreground">
                      Current status:
                    </span>
                    <Badge className="font-mono text-xs">
                      {tournament.status}
                    </Badge>
                    <Badge variant="outline">
                      {tournament.confirmed_count}/{tournament.max_participants}{" "}
                      confirmed
                    </Badge>
                    <Badge variant="outline">{tournament.draft_mode}</Badge>
                    <Badge variant="outline">
                      {tournament.registration_type === "paid"
                        ? `${tournament.entry_fee_currency} ${tournament.entry_fee_amount.toLocaleString()}`
                        : "Free"}
                    </Badge>
                  </div>

                  {hasPerm("tournament.config") ? (
                    <div className="flex flex-wrap items-center gap-2">
                      {nextStatuses.length === 0 ? (
                        <span className="text-sm text-muted-foreground">
                          Terminal state reached.
                        </span>
                      ) : (
                        nextStatuses.map((target) => (
                          <Button
                            key={target}
                            variant={target === "archived" ? "outline" : "default"}
                            disabled={busyKey !== null}
                            onClick={() =>
                              setConfirmModal({
                                key: `status-${target}`,
                                title: `Advance Tournament to "${target.replace(/_/g, " ")}"?`,
                                description: `Transitioning from "${tournament.status.replace(/_/g, " ")}" to "${target.replace(/_/g, " ")}" updates live visibility and participant actions immediately.`,
                                confirmLabel: `Advance to ${target.replace(/_/g, " ")}`,
                                variant:
                                  target === "archived" || target === "completed"
                                    ? "warning"
                                    : "default",
                                action: async () => {
                                  await transitionTournamentStatus(
                                    orgId,
                                    tournamentId,
                                    {
                                      status: target,
                                      reason: `advanced to ${target} via OWI Staff Console`,
                                    },
                                  );
                                  return `Tournament transitioned to "${target}".`;
                                },
                              })
                            }
                          >
                            {busyKey === `status-${target}` ? (
                              <Spinner data-icon="inline-start" />
                            ) : null}
                            Advance to {target.replace(/_/g, " ")}
                          </Button>
                        ))
                      )}
                      {tournament.status === "draft" ? (
                        <Button
                          variant="destructive"
                          size="sm"
                          disabled={busyKey !== null}
                          onClick={() =>
                            setConfirmModal({
                              key: "delete-draft",
                              title: `Delete Draft Tournament "${tournament.title}"?`,
                              description:
                                "This permanently deletes this draft tournament (allowed only while in draft status with zero registrations).",
                              confirmLabel: "Delete Draft Permanently",
                              variant: "destructive",
                              action: async () => {
                                await deleteOrgTournament(orgId, tournamentId);
                                router.push(`/organizations/${orgId}`);
                                return "Draft tournament deleted.";
                              },
                            })
                          }
                        >
                          <Trash2Icon data-icon="inline-start" aria-hidden="true" />
                          Delete Draft
                        </Button>
                      ) : null}
                    </div>
                  ) : (
                    <p className="text-sm text-muted-foreground">
                      Only Org Owner, Org Admin, or Tournament Admin may advance
                      tournament lifecycle states.
                    </p>
                  )}
                </CardContent>
              </Card>

              {hasPerm("tournament.config") &&
              (tournament.status === "draft" || tournament.status === "configured") ? (
                <Card>
                  <CardHeader>
                    <CardTitle className="flex items-center gap-2 text-base">
                      <SettingsIcon className="size-4 text-emerald-400" aria-hidden="true" />
                      Edit Tournament Configuration
                    </CardTitle>
                    <CardDescription>
                      Editable while in draft or configured status before public publication.
                    </CardDescription>
                  </CardHeader>
                  <CardContent>
                    <form
                      onSubmit={(e: FormEvent<HTMLFormElement>) => {
                        e.preventDefault();
                        void runAction("edit-tournament", async () => {
                          await updateOrgTournament(orgId, tournamentId, {
                            title: editTitle,
                            description: editDesc,
                            competition_mode: tournament.competition_mode,
                            draft_mode: tournament.draft_mode,
                            format_type: tournament.format_type,
                            registration_type: tournament.registration_type,
                            entry_fee_amount:
                              tournament.registration_type === "paid"
                                ? Math.max(1, Number(editEntryFee) || 1)
                                : 0,
                            entry_fee_currency: tournament.entry_fee_currency || "IDR",
                            payment_instructions: editPayInstr,
                            max_participants: Math.max(2, Number(editMaxPart) || 32),
                            team_size: tournament.team_size,
                          });
                          return "Tournament configuration updated.";
                        });
                      }}
                      className="grid grid-cols-1 gap-4 sm:grid-cols-2"
                    >
                      <Field>
                        <FieldLabel htmlFor="et-title">Tournament Title</FieldLabel>
                        <Input
                          id="et-title"
                          required
                          value={editTitle}
                          onChange={(e) => setEditTitle(e.target.value)}
                        />
                      </Field>
                      <Field>
                        <FieldLabel htmlFor="et-max">Max Participants</FieldLabel>
                        <Input
                          id="et-max"
                          type="number"
                          min={2}
                          max={2048}
                          value={editMaxPart}
                          onChange={(e) => setEditMaxPart(e.target.value)}
                        />
                      </Field>
                      <Field className="sm:col-span-2">
                        <FieldLabel htmlFor="et-desc">Description</FieldLabel>
                        <Input
                          id="et-desc"
                          value={editDesc}
                          onChange={(e) => setEditDesc(e.target.value)}
                        />
                      </Field>
                      {tournament.registration_type === "paid" ? (
                        <>
                          <Field>
                            <FieldLabel htmlFor="et-fee">Entry Fee ({tournament.entry_fee_currency})</FieldLabel>
                            <Input
                              id="et-fee"
                              type="number"
                              min={1}
                              value={editEntryFee}
                              onChange={(e) => setEditEntryFee(e.target.value)}
                            />
                          </Field>
                          <Field>
                            <FieldLabel htmlFor="et-pay">Payment Instructions</FieldLabel>
                            <Input
                              id="et-pay"
                              value={editPayInstr}
                              onChange={(e) => setEditPayInstr(e.target.value)}
                            />
                          </Field>
                        </>
                      ) : null}
                      <div className="sm:col-span-2">
                        <Button type="submit" disabled={busyKey !== null}>
                          <SaveIcon data-icon="inline-start" aria-hidden="true" />
                          Save Tournament Config
                        </Button>
                      </div>
                    </form>
                  </CardContent>
                </Card>
              ) : null}

              {hasPerm("tournament.config") || hasPerm("tournament.ops") ? (
                <Card>
                  <CardHeader>
                    <CardTitle className="flex items-center gap-2 text-base">
                      <CalendarIcon className="size-4 text-cyan-400" aria-hidden="true" />
                      Official Tournament Schedule, Prize Pool &amp; Rules
                    </CardTitle>
                    <CardDescription>
                      Displayed as live countdown clocks on the public tournament
                      page and OBS broadcast overlay.
                    </CardDescription>
                  </CardHeader>
                  <CardContent>
                    <form
                      onSubmit={(e: FormEvent<HTMLFormElement>) => {
                        e.preventDefault();
                        void runAction("save-schedule", async () => {
                          await updateTournamentSchedule(orgId, tournamentId, {
                            starts_at: fromLocalDateTimeInput(schedStartsAt),
                            registration_closes_at: fromLocalDateTimeInput(schedRegCloses),
                            check_in_starts_at: fromLocalDateTimeInput(schedCheckInStart),
                            check_in_ends_at: fromLocalDateTimeInput(schedCheckInEnd),
                            draft_starts_at: fromLocalDateTimeInput(schedDraftStart),
                            prize_pool: schedPrizePool,
                            rules_summary: schedRules,
                          });
                          return "Official tournament schedule and rules saved.";
                        });
                      }}
                      className="flex flex-col gap-4"
                    >
                      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
                        <Field>
                          <FieldLabel htmlFor="sc-reg">Registration Closes</FieldLabel>
                          <Input
                            id="sc-reg"
                            type="datetime-local"
                            value={schedRegCloses}
                            onChange={(e) => setSchedRegCloses(e.target.value)}
                          />
                        </Field>
                        <Field>
                          <FieldLabel htmlFor="sc-ci-s">Check-In Opens</FieldLabel>
                          <Input
                            id="sc-ci-s"
                            type="datetime-local"
                            value={schedCheckInStart}
                            onChange={(e) => setSchedCheckInStart(e.target.value)}
                          />
                        </Field>
                        <Field>
                          <FieldLabel htmlFor="sc-ci-e">Check-In Closes</FieldLabel>
                          <Input
                            id="sc-ci-e"
                            type="datetime-local"
                            value={schedCheckInEnd}
                            onChange={(e) => setSchedCheckInEnd(e.target.value)}
                          />
                        </Field>
                        <Field>
                          <FieldLabel htmlFor="sc-dr">UmaDrafter Starts</FieldLabel>
                          <Input
                            id="sc-dr"
                            type="datetime-local"
                            value={schedDraftStart}
                            onChange={(e) => setSchedDraftStart(e.target.value)}
                          />
                        </Field>
                        <Field>
                          <FieldLabel htmlFor="sc-start">Official Race Day</FieldLabel>
                          <Input
                            id="sc-start"
                            type="datetime-local"
                            value={schedStartsAt}
                            onChange={(e) => setSchedStartsAt(e.target.value)}
                          />
                        </Field>
                        <Field>
                          <FieldLabel htmlFor="sc-prize">Prize Pool</FieldLabel>
                          <Input
                            id="sc-prize"
                            value={schedPrizePool}
                            onChange={(e) => setSchedPrizePool(e.target.value)}
                            placeholder="IDR 5.000.000 + Official Trophy"
                          />
                        </Field>
                      </div>
                      <Field>
                        <FieldLabel htmlFor="sc-rules">Official Rules Summary</FieldLabel>
                        <textarea
                          id="sc-rules"
                          rows={3}
                          value={schedRules}
                          onChange={(e) => setSchedRules(e.target.value)}
                          placeholder="Track conditions, ban/pick limits, lobby check-in rules, tie-breaker policy..."
                          className="w-full rounded-md border border-input bg-background px-3 py-2 text-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                        />
                      </Field>
                      <div>
                        <Button type="submit" disabled={busyKey !== null}>
                          <SaveIcon data-icon="inline-start" aria-hidden="true" />
                          Save Official Schedule &amp; Rules
                        </Button>
                      </div>
                    </form>
                  </CardContent>
                </Card>
              ) : null}

              {canForceDeleteTournament ||
              (hasPerm("tournament.config") && tournament.status === "draft") ? (
                <Card className="border-destructive/40 bg-destructive/5">
                  <CardHeader>
                    <CardTitle className="flex items-center gap-2 text-base text-destructive">
                      <Trash2Icon className="size-4" aria-hidden="true" />
                      Danger Zone — Delete Tournament &amp; Clean All Data
                    </CardTitle>
                    <CardDescription>
                      Permanently removes this tournament along with all
                      registrations, payments, teams, UmaDrafter picks, matches,
                      races, verified results, standings, and announcements.
                      Immutable audit logs remain preserved at organization
                      scope.
                    </CardDescription>
                  </CardHeader>
                  <CardContent className="flex flex-wrap items-center justify-between gap-3">
                    <div className="text-xs text-muted-foreground">
                      Current records to clean:{" "}
                      <strong className="text-foreground">
                        {registrations.length} registrations
                      </strong>{" "}
                      ·{" "}
                      <strong className="text-foreground">
                        {comp?.matches.length ?? 0} matches
                      </strong>{" "}
                      ·{" "}
                      <strong className="text-foreground">
                        {announcements.length} announcements
                      </strong>
                    </div>
                    <Button
                      variant="destructive"
                      size="sm"
                      disabled={busyKey !== null}
                      onClick={() => {
                        const needsForce =
                          tournament.status !== "draft" ||
                          registrations.length > 0;
                        setConfirmModal({
                          key: "delete-tournament-full",
                          title: `Permanently Delete "${tournament.title}"?`,
                          description: needsForce
                            ? "This cleans ALL data inside this tournament (registrations, payments, matches, races, standings, and announcements) and cannot be undone. Audit history stays preserved."
                            : "This permanently deletes this empty draft tournament.",
                          confirmLabel: "Delete Tournament & Clean Data",
                          variant: "destructive",
                          requireReason: true,
                          reasonPlaceholder:
                            "Cleanup test tournament / event cancelled...",
                          action: async (auditReason) => {
                            await deleteOrgTournament(orgId, tournamentId, {
                              force: needsForce,
                              reason: auditReason,
                            });
                            router.push(`/organizations/${orgId}`);
                            router.refresh();
                            return `Tournament "${tournament.title}" and all its data were deleted.`;
                          },
                        });
                      }}
                    >
                      <Trash2Icon data-icon="inline-start" aria-hidden="true" />
                      Delete Tournament Permanently
                    </Button>
                  </CardContent>
                </Card>
              ) : null}
              </div>
            </TabsContent>

            {/* 2. REGISTRATIONS + FULL PLAYER RECORD CRUD + IMPORT/EXPORT CSV */}
            {hasPerm("tournament.ops") || hasPerm("finance.verify_payment") ? (
              <TabsContent value="registrations" className="mt-4">
                <PlayerRecordsManager
                  orgId={orgId}
                  tournament={tournament}
                  registrations={registrations}
                  canOperate={hasPerm("tournament.ops")}
                  busyKey={busyKey}
                  runAction={runAction}
                />

                {/* Team Rosters Management (for Team mode or when teams exist) */}
                {(tournament.competition_mode === "team" || teams.length > 0) ? (
                  <Card className="mt-4">
                    <CardHeader>
                      <CardTitle className="flex items-center gap-2 text-base">
                        <UsersIcon className="size-4 text-cyan-400" aria-hidden="true" />
                        Teams &amp; Rosters ({teams.length})
                      </CardTitle>
                      <CardDescription>
                        Lock or manage team statuses before bracket lock.
                      </CardDescription>
                    </CardHeader>
                    <CardContent>
                      {teams.length === 0 ? (
                        <p className="text-sm text-muted-foreground">
                          No teams formed yet. Teams are created automatically as players confirm registrations.
                        </p>
                      ) : (
                        <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
                          {teams.map((tm) => (
                            <div key={tm.id} className="flex flex-col gap-2 rounded-xl border p-3.5">
                              <div className="flex items-center justify-between gap-2">
                                <span className="font-semibold">{tm.name}</span>
                                <div className="flex items-center gap-1.5">
                                  <Badge variant="outline">{tm.status}</Badge>
                                  {hasPerm("tournament.ops") && tm.status !== "locked" ? (
                                    <Button
                                      size="xs"
                                      variant="secondary"
                                      disabled={busyKey !== null}
                                      onClick={() =>
                                        setConfirmModal({
                                          key: `lock-team-${tm.id}`,
                                          title: `Lock Team "${tm.name}" Roster?`,
                                          description:
                                            "Locking prevents additional players from joining this team.",
                                          confirmLabel: "Lock Team",
                                          variant: "warning",
                                          action: async () => {
                                            await updateTournamentTeam(orgId, tournamentId, tm.id, {
                                              status: "locked",
                                            });
                                            return `Locked roster for team ${tm.name}.`;
                                          },
                                        })
                                      }
                                    >
                                      Lock
                                    </Button>
                                  ) : null}
                                </div>
                              </div>
                              <div className="flex flex-wrap gap-1.5 text-xs">
                                {tm.members.map((mem) => (
                                  <Badge key={mem.user_id} variant="secondary">
                                    {mem.display_name}
                                    {mem.member_role === "captain" ? " (C)" : ""}
                                    {mem.uma_id ? ` · ${mem.uma_id}` : ""}
                                  </Badge>
                                ))}
                              </div>
                            </div>
                          ))}
                        </div>
                      )}
                    </CardContent>
                  </Card>
                ) : null}
              </TabsContent>
            ) : null}

            {/* 3. FINANCE */}
            {hasPerm("finance.verify_payment") ? (
              <TabsContent value="finance" className="mt-4">
                <Card>
                  <CardHeader>
                    <div className="flex flex-wrap items-center justify-between gap-3">
                      <div className="flex flex-col gap-1">
                        <CardTitle>Finance Payment Verification Queue</CardTitle>
                        <CardDescription>
                          Strictly scoped to Finance, Org Owner, and Platform Admin.
                        </CardDescription>
                      </div>
                      <div className="flex flex-wrap items-center gap-2">
                        <Button
                          size="sm"
                          render={
                            <a
                              href={getExportPaymentsXLSXUrl(orgId, tournamentId)}
                              target="_blank"
                              rel="noopener noreferrer"
                            />
                          }
                        >
                          <DownloadIcon data-icon="inline-start" aria-hidden="true" />
                          Export Excel (.xlsx)
                        </Button>
                        <Button
                          variant="outline"
                          size="sm"
                          render={
                            <a
                              href={getExportPaymentsCSVUrl(orgId, tournamentId)}
                              target="_blank"
                              rel="noopener noreferrer"
                            />
                          }
                        >
                          <DownloadIcon data-icon="inline-start" aria-hidden="true" />
                          Export CSV
                        </Button>
                      </div>
                    </div>
                  </CardHeader>
                  <CardContent>
                    {payments.length === 0 ? (
                      <Empty>
                        <EmptyHeader>
                          <EmptyTitle>No payment records</EmptyTitle>
                          <EmptyDescription>
                            Paid registration proofs will appear here for
                            Finance verification.
                          </EmptyDescription>
                        </EmptyHeader>
                      </Empty>
                    ) : (
                      <div className="flex flex-col gap-4">
                        {payments.map((pay) => (
                          <div
                            key={pay.id}
                            className="flex flex-col gap-3 rounded-xl border p-4"
                          >
                            <div className="flex flex-wrap items-center justify-between gap-2">
                              <div className="flex flex-col gap-0.5">
                                <span className="font-medium">
                                  {pay.entry_display_name} (@{pay.username})
                                </span>
                                <span className="font-mono text-xs text-muted-foreground">
                                  {pay.currency} {pay.amount.toLocaleString()}
                                  {pay.provider ? ` · ${pay.provider}` : ""}
                                  {pay.provider_payment_type ? ` (${pay.provider_payment_type})` : ""}
                                  {pay.provider_order_id ? ` · Order: ${pay.provider_order_id}` : ""}
                                  {pay.proof_reference ? ` · Ref: ${pay.proof_reference}` : ""}
                                </span>
                                {pay.refunded_amount && pay.refunded_amount > 0 ? (
                                  <span className="font-mono text-xs text-amber-400">
                                    Refunded: {pay.currency} {pay.refunded_amount.toLocaleString()}
                                  </span>
                                ) : null}
                              </div>
                              <div className="flex items-center gap-2">
                                <Badge>{pay.status}</Badge>
                                {pay.provider === "midtrans_snap" && pay.provider_order_id ? (
                                  <Button
                                    size="xs"
                                    variant="outline"
                                    disabled={busyKey !== null}
                                    onClick={() =>
                                      void runAction(`sync-pay-${pay.id}`, async () => {
                                        const res = await syncMidtransPayment(pay.registration_id);
                                        return `Midtrans sync: ${res.status} (${res.provider_status}).`;
                                      })
                                    }
                                  >
                                    <RefreshCwIcon data-icon="inline-start" aria-hidden="true" />
                                    Sync Midtrans
                                  </Button>
                                ) : null}
                                {pay.status === "approved" &&
                                (pay.refunded_amount ?? 0) < pay.amount ? (
                                  <Button
                                    size="xs"
                                    variant="destructive"
                                    disabled={busyKey !== null}
                                    onClick={() => {
                                      const isMidtrans = pay.provider === "midtrans_snap";
                                      const onlineRefundable = isMidtransOnlineRefundable(
                                        pay.provider_payment_type,
                                      );
                                      const warnText =
                                        isMidtrans && !onlineRefundable
                                          ? ` WARNING: Payment method "${pay.provider_payment_type || "unknown"}" (VA/OTC) does NOT support online Midtrans refund API — transfer manually before marking refunded.`
                                          : isMidtrans
                                            ? ` Calls Midtrans Core API /v2/refund with idempotent refund_key for ${pay.currency} ${(pay.amount - (pay.refunded_amount ?? 0)).toLocaleString()}.`
                                            : ` Records a manual refund for ${pay.currency} ${(pay.amount - (pay.refunded_amount ?? 0)).toLocaleString()}.`;
                                      setConfirmModal({
                                        key: `refund-${pay.id}`,
                                        title: `Refund ${pay.entry_display_name}?`,
                                        description: `Remaining refundable balance: ${pay.currency} ${(pay.amount - (pay.refunded_amount ?? 0)).toLocaleString()}.${warnText}`,
                                        confirmLabel: "Process Refund",
                                        variant: "destructive",
                                        requireReason: true,
                                        reasonPlaceholder: "Tournament slot cancelled / player withdrawal...",
                                        action: async (reason) => {
                                          await refundTournamentPayment(
                                            orgId,
                                            tournamentId,
                                            pay.id,
                                            {
                                              amount: pay.amount - (pay.refunded_amount ?? 0),
                                              reason,
                                            },
                                          );
                                          return `Refund processed for ${pay.entry_display_name}.`;
                                        },
                                      });
                                    }}
                                  >
                                    <RotateCcwIcon data-icon="inline-start" aria-hidden="true" />
                                    Refund
                                  </Button>
                                ) : null}
                              </div>
                            </div>
                            {pay.status === "proof_submitted" ||
                            pay.status === "under_review" ? (
                              <div className="flex flex-wrap items-center gap-2">
                                <Input
                                  className="max-w-sm"
                                  value={verifyReasons[pay.id] ?? ""}
                                  onChange={(e) =>
                                    setVerifyReasons((prev) => ({
                                      ...prev,
                                      [pay.id]: e.target.value,
                                    }))
                                  }
                                  placeholder="Verification note (min 3 chars)"
                                />
                                <Button
                                  size="sm"
                                  disabled={busyKey !== null}
                                  onClick={() =>
                                    setConfirmModal({
                                      key: `pay-ok-${pay.id}`,
                                      title: `Approve Payment (${pay.currency} ${pay.amount.toLocaleString()})?`,
                                      description: `Confirming payment for ${pay.entry_display_name} (@${pay.username}). Ref: ${pay.proof_reference || "—"}.`,
                                      confirmLabel: "Approve Payment",
                                      variant: "default",
                                      requireReason: true,
                                      initialReason:
                                        verifyReasons[pay.id] ||
                                        "Verified bank transfer proof",
                                      action: async (reason) => {
                                        await verifyTournamentPayment(
                                          orgId,
                                          tournamentId,
                                          pay.id,
                                          { decision: "approved", reason },
                                        );
                                        return "Payment approved by Finance.";
                                      },
                                    })
                                  }
                                >
                                  Approve
                                </Button>
                                <Button
                                  size="sm"
                                  variant="destructive"
                                  disabled={busyKey !== null}
                                  onClick={() =>
                                    setConfirmModal({
                                      key: `pay-rej-${pay.id}`,
                                      title: `Reject Payment Proof for ${pay.entry_display_name}?`,
                                      description:
                                        "Player will be notified and asked to resubmit payment evidence.",
                                      confirmLabel: "Reject Payment",
                                      variant: "destructive",
                                      requireReason: true,
                                      initialReason: verifyReasons[pay.id] || "",
                                      reasonPlaceholder: "Amount mismatch or unreadable receipt...",
                                      action: async (reason) => {
                                        await verifyTournamentPayment(
                                          orgId,
                                          tournamentId,
                                          pay.id,
                                          { decision: "rejected", reason },
                                        );
                                        return "Payment rejected; player may resubmit proof.";
                                      },
                                    })
                                  }
                                >
                                  Reject
                                </Button>
                              </div>
                            ) : null}
                          </div>
                        ))}
                      </div>
                    )}
                  </CardContent>
                </Card>
              </TabsContent>
            ) : null}

            {/* 4. TEAM DRAFT BOARD (TRACK -> CONDITION -> UMA) */}
            {hasPerm("tournament.ops") &&
            tournament.competition_mode === "team" &&
            tournament.draft_mode !== "none" ? (
              <TabsContent value="draft" className="mt-4">
                <UmaDrafterBoard
                  tournamentId={tournamentId}
                  tournamentSlug={tournament.slug}
                  orgId={orgId}
                  draftMode={tournament.draft_mode}
                  draftScope={tournament.draft_scope}
                  draftSession={comp?.draft_session}
                  draftSessions={comp?.draft_sessions ?? []}
                  matches={comp?.matches ?? []}
                  draftPicks={comp?.draft_picks ?? []}
                  isOrganizer={hasPerm("tournament.ops")}
                  onMutated={loadConsole}
                />
              </TabsContent>
            ) : null}

            {/* 5. MATCHES, MULTI-RACE & OPERATOR RESULT SUBMISSION */}
            {hasPerm("tournament.ops") ||
            hasPerm("race.manage") ||
            hasPerm("race.submit_result") ? (
              <TabsContent value="competition" className="mt-4">
                {(comp?.matches.length ?? 0) > 0 ? (
                  <div className="mb-6">
                    <SymmetricBracket
                      matches={comp?.matches ?? []}
                      tournamentSlug={tournament.slug}
                      competitionMode={tournament.competition_mode}
                      draftMode={tournament.draft_mode}
                      draftScope={tournament.draft_scope}
                    />
                  </div>
                ) : null}
                <div className="grid grid-cols-1 gap-6 lg:grid-cols-[1fr_400px]">
                  <div className="flex flex-col gap-4">
                    {(comp?.stages.length ?? 0) === 0 ? (
                      <Card>
                        <CardHeader>
                          <CardTitle>Generate Competition Stage</CardTitle>
                          <CardDescription>
                            Choose Single Elimination, Round Robin, or Points /
                            League (shared Uma Musume multi-race lobbies).
                          </CardDescription>
                        </CardHeader>
                        <CardContent className="flex flex-col gap-4">
                          <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                            <Field>
                              <FieldLabel>Competition Format</FieldLabel>
                              <Select
                                value={stageFormat}
                                onValueChange={(v) => {
                                  if (v)
                                    setStageFormat(
                                      v as
                                        | "single_elimination"
                                        | "round_robin"
                                        | "points_league",
                                    );
                                }}
                              >
                                <SelectTrigger className="w-full">
                                  <SelectValue>
                                    {STAGE_FORMAT_LABELS[stageFormat]}
                                  </SelectValue>
                                </SelectTrigger>
                                <SelectContent>
                                  <SelectGroup>
                                    <SelectItem value="single_elimination">
                                      Single Elimination Bracket
                                    </SelectItem>
                                    <SelectItem value="round_robin">
                                      Round Robin (All-Play-All)
                                    </SelectItem>
                                    <SelectItem value="points_league">
                                      Points / League (Multi-Race Lobbies)
                                    </SelectItem>
                                  </SelectGroup>
                                </SelectContent>
                              </Select>
                            </Field>
                            {stageFormat === "points_league" ? (
                              <Field>
                                <FieldLabel htmlFor="lg-rounds">
                                  League Matchdays
                                </FieldLabel>
                                <Input
                                  id="lg-rounds"
                                  type="number"
                                  min={1}
                                  max={20}
                                  value={leagueRounds}
                                  onChange={(e) =>
                                    setLeagueRounds(e.target.value)
                                  }
                                />
                              </Field>
                            ) : null}
                            <Field>
                              <FieldLabel htmlFor="races-per">
                                Races per match / day
                              </FieldLabel>
                              <Input
                                id="races-per"
                                type="number"
                                min={1}
                                max={12}
                                value={racesPerMatch}
                                onChange={(e) =>
                                  setRacesPerMatch(e.target.value)
                                }
                              />
                            </Field>
                          </div>
                          <div>
                            <Button
                              disabled={
                                busyKey !== null || !hasPerm("tournament.ops")
                              }
                              onClick={() =>
                                setConfirmModal({
                                  key: "gen-stage",
                                  title: `Generate ${STAGE_FORMAT_LABELS[stageFormat]}?`,
                                  description: `This will create official matches using all currently confirmed participants (${racesPerMatch} race(s) per match). Make sure seeds and confirmed entries are finalized.`,
                                  confirmLabel: "Generate Stage Now",
                                  variant: "warning",
                                  action: async () => {
                                    if (stageFormat === "round_robin") {
                                      await generateRoundRobin(
                                        orgId,
                                        tournamentId,
                                        {
                                          stage_name: "Round Robin Stage",
                                          races_per_match:
                                            Number(racesPerMatch) || 1,
                                        },
                                      );
                                      return "Round Robin schedule generated.";
                                    }
                                    if (stageFormat === "points_league") {
                                      await generatePointsLeague(
                                        orgId,
                                        tournamentId,
                                        {
                                          stage_name: "Points League Stage",
                                          rounds_count:
                                            Number(leagueRounds) || 3,
                                          races_per_round:
                                            Number(racesPerMatch) || 2,
                                        },
                                      );
                                      return "Points League matchdays generated.";
                                    }
                                    await generateSingleElimination(
                                      orgId,
                                      tournamentId,
                                      {
                                        stage_name: "Main Bracket",
                                        races_per_match:
                                          Number(racesPerMatch) || 1,
                                      },
                                    );
                                    return "Single Elimination bracket generated.";
                                  },
                                })
                              }
                            >
                              <TrophyIcon
                                data-icon="inline-start"
                                aria-hidden="true"
                              />
                              Generate {STAGE_FORMAT_LABELS[stageFormat]}
                            </Button>
                          </div>
                        </CardContent>
                      </Card>
                    ) : (
                      <div className="flex flex-col gap-4">
                        {(comp?.matches ?? []).map((m) => (
                          <Card key={m.id}>
                            <CardHeader>
                              <div className="flex flex-wrap items-center justify-between gap-2">
                                <div>
                                  <CardTitle className="text-base">
                                    {m.title}
                                  </CardTitle>
                                  <CardDescription>
                                    Round {m.round_number} · {m.races.length}/
                                    {m.required_races} races
                                    {m.scheduled_at
                                      ? ` · Scheduled: ${new Date(m.scheduled_at).toLocaleString()}`
                                      : ""}
                                  </CardDescription>
                                </div>
                                <Badge>{m.status}</Badge>
                              </div>
                            </CardHeader>
                            <CardContent className="flex flex-col gap-3 text-sm">
                              <div className="flex flex-wrap gap-2">
                                {m.participants.length === 0 ? (
                                  <span className="text-xs text-muted-foreground">
                                    Waiting for previous round winner
                                  </span>
                                ) : (
                                  m.participants.map((mp) => (
                                    <Badge
                                      key={mp.participant_id}
                                      variant={
                                        m.winner_participant_id ===
                                        mp.participant_id
                                          ? "default"
                                          : "outline"
                                      }
                                    >
                                      {mp.display_name}
                                      {m.winner_participant_id ===
                                      mp.participant_id
                                        ? " ★"
                                        : ""}
                                    </Badge>
                                  ))
                                )}
                              </div>

                              <div className="flex flex-col gap-1.5 border-t pt-2">
                                {m.races.map((r) => (
                                  <div
                                    key={r.id}
                                    className="flex flex-wrap items-center justify-between gap-2 rounded-lg border px-3 py-2 text-xs"
                                  >
                                    <span>
                                      <strong>Race {r.race_number}</strong> ·{" "}
                                      {r.track_name} {r.distance_meters}m (
                                      {r.surface}, {r.weather}, {r.season})
                                    </span>
                                    <div className="flex items-center gap-1.5">
                                      <Badge variant="outline">{r.status}</Badge>
                                      {hasPerm("race.manage") ? (
                                        <>
                                          <Button
                                            size="xs"
                                            variant="ghost"
                                            onClick={() => {
                                              setEditingRace(r);
                                              setEditRaceTitle(r.title);
                                              setEditRaceTrack(r.track_name);
                                              setEditRaceDist(String(r.distance_meters));
                                              setEditRaceSurface(r.surface);
                                              setEditRaceWeather(r.weather);
                                              setEditRaceSeason(r.season);
                                            }}
                                            aria-label={`Edit Race ${r.race_number}`}
                                          >
                                            <Edit3Icon className="size-3.5" aria-hidden="true" />
                                          </Button>
                                          {m.races.length > 1 && r.status !== "verified" ? (
                                            <Button
                                              size="xs"
                                              variant="ghost"
                                              className="text-rose-400 hover:text-rose-300"
                                              onClick={() =>
                                                setConfirmModal({
                                                  key: `del-race-${r.id}`,
                                                  title: `Delete Race ${r.race_number} (${r.track_name})?`,
                                                  description:
                                                    "Removes this unverified race from the match and decrements required_races.",
                                                  confirmLabel: "Delete Race",
                                                  variant: "destructive",
                                                  action: async () => {
                                                    await deleteRace(orgId, tournamentId, r.id);
                                                    return `Deleted Race ${r.race_number}.`;
                                                  },
                                                })
                                              }
                                              aria-label={`Delete Race ${r.race_number}`}
                                            >
                                              <Trash2Icon className="size-3.5" aria-hidden="true" />
                                            </Button>
                                          ) : null}
                                        </>
                                      ) : null}
                                      {hasPerm("race.submit_result") &&
                                      m.participants.length > 0 ? (
                                        <Button
                                          size="xs"
                                          variant={
                                            selectedRaceId === r.id
                                              ? "default"
                                              : "ghost"
                                          }
                                          onClick={() => setSelectedRaceId(r.id)}
                                        >
                                          Select
                                        </Button>
                                      ) : null}
                                    </div>
                                  </div>
                                ))}
                              </div>

                              {hasPerm("race.manage") ? (
                                <div className="flex flex-wrap items-center gap-2 border-t pt-2">
                                  <Input
                                    className="h-8 w-28 text-xs"
                                    value={addRaceTrack}
                                    onChange={(e) =>
                                      setAddRaceTrack(e.target.value)
                                    }
                                    placeholder="Track"
                                  />
                                  <Input
                                    className="h-8 w-20 text-xs"
                                    type="number"
                                    value={addRaceDist}
                                    onChange={(e) =>
                                      setAddRaceDist(e.target.value)
                                    }
                                    placeholder="2400"
                                  />
                                  <Select
                                    value={addRaceSurface}
                                    onValueChange={(v) => {
                                      if (v) setAddRaceSurface(v);
                                    }}
                                  >
                                    <SelectTrigger className="h-8 w-24 text-xs">
                                      <SelectValue>
                                        {SURFACE_LABELS[addRaceSurface] ??
                                          addRaceSurface}
                                      </SelectValue>
                                    </SelectTrigger>
                                    <SelectContent>
                                      <SelectGroup>
                                        <SelectItem value="turf">Turf</SelectItem>
                                        <SelectItem value="dirt">Dirt</SelectItem>
                                      </SelectGroup>
                                    </SelectContent>
                                  </Select>
                                  <Select
                                    value={addRaceWeather}
                                    onValueChange={(v) => {
                                      if (v) setAddRaceWeather(v);
                                    }}
                                  >
                                    <SelectTrigger className="h-8 w-24 text-xs">
                                      <SelectValue>
                                        {WEATHER_LABELS[addRaceWeather] ??
                                          addRaceWeather}
                                      </SelectValue>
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
                                  <Select
                                    value={addRaceSeason}
                                    onValueChange={(v) => {
                                      if (v) setAddRaceSeason(v);
                                    }}
                                  >
                                    <SelectTrigger className="h-8 w-24 text-xs">
                                      <SelectValue>
                                        {SEASON_LABELS[addRaceSeason] ??
                                          addRaceSeason}
                                      </SelectValue>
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
                                  <Button
                                    size="xs"
                                    variant="outline"
                                    disabled={busyKey !== null}
                                    onClick={() =>
                                      void runAction(
                                        `add-race-${m.id}`,
                                        async () => {
                                          await addRaceToMatch(
                                            orgId,
                                            tournamentId,
                                            m.id,
                                            {
                                              track_name: addRaceTrack,
                                              distance_meters:
                                                Number(addRaceDist) || 2400,
                                              surface: addRaceSurface,
                                              weather: addRaceWeather,
                                              season: addRaceSeason,
                                            },
                                          );
                                          return `Added extra race to ${m.title}.`;
                                        },
                                      )
                                    }
                                  >
                                    <PlusIcon
                                      data-icon="inline-start"
                                      aria-hidden="true"
                                    />
                                    Add Race
                                  </Button>
                                  <Input
                                    type="datetime-local"
                                    className="h-8 w-44 text-xs"
                                    value={
                                      matchScheduleInputs[m.id] ??
                                      toLocalDateTimeInput(m.scheduled_at)
                                    }
                                    onChange={(e) =>
                                      setMatchScheduleInputs((prev) => ({
                                        ...prev,
                                        [m.id]: e.target.value,
                                      }))
                                    }
                                  />
                                  <Button
                                    size="xs"
                                    variant="secondary"
                                    disabled={busyKey !== null}
                                    onClick={() =>
                                      void runAction(
                                        `sched-match-${m.id}`,
                                        async () => {
                                          const iso = fromLocalDateTimeInput(
                                            matchScheduleInputs[m.id] ??
                                              toLocalDateTimeInput(m.scheduled_at),
                                          );
                                          await scheduleMatch(
                                            orgId,
                                            tournamentId,
                                            m.id,
                                            iso,
                                          );
                                          return `Updated schedule for ${m.title}.`;
                                        },
                                      )
                                    }
                                  >
                                    <CalendarIcon
                                      data-icon="inline-start"
                                      aria-hidden="true"
                                    />
                                    Set Time
                                  </Button>
                                </div>
                              ) : null}
                            </CardContent>
                          </Card>
                        ))}
                        {editingRace ? (
                          <Card className="border-cyan-500/40 bg-cyan-500/5">
                            <CardHeader>
                              <CardTitle className="text-sm">
                                Edit Race {editingRace.race_number} Conditions
                              </CardTitle>
                            </CardHeader>
                            <CardContent>
                              <form
                                onSubmit={(e: FormEvent<HTMLFormElement>) => {
                                  e.preventDefault();
                                  void runAction(`edit-race-${editingRace.id}`, async () => {
                                    await updateRace(orgId, tournamentId, editingRace.id, {
                                      title: editRaceTitle,
                                      track_name: editRaceTrack,
                                      distance_meters: Number(editRaceDist) || 2400,
                                      surface: editRaceSurface,
                                      weather: editRaceWeather,
                                      season: editRaceSeason,
                                    });
                                    setEditingRace(null);
                                    return `Updated Race ${editingRace.race_number} conditions.`;
                                  });
                                }}
                                className="flex flex-wrap items-end gap-2"
                              >
                                <Input
                                  className="h-8 w-36 text-xs"
                                  value={editRaceTitle}
                                  onChange={(e) => setEditRaceTitle(e.target.value)}
                                  placeholder="Race Title"
                                />
                                <Input
                                  className="h-8 w-28 text-xs"
                                  value={editRaceTrack}
                                  onChange={(e) => setEditRaceTrack(e.target.value)}
                                  placeholder="Track"
                                />
                                <Input
                                  className="h-8 w-20 text-xs"
                                  type="number"
                                  value={editRaceDist}
                                  onChange={(e) => setEditRaceDist(e.target.value)}
                                />
                                <Select value={editRaceSurface} onValueChange={(v) => { if (v) setEditRaceSurface(v); }}>
                                  <SelectTrigger className="h-8 w-24 text-xs">
                                    <SelectValue>{SURFACE_LABELS[editRaceSurface] ?? editRaceSurface}</SelectValue>
                                  </SelectTrigger>
                                  <SelectContent>
                                    <SelectGroup>
                                      <SelectItem value="turf">Turf</SelectItem>
                                      <SelectItem value="dirt">Dirt</SelectItem>
                                    </SelectGroup>
                                  </SelectContent>
                                </Select>
                                <Select value={editRaceWeather} onValueChange={(v) => { if (v) setEditRaceWeather(v); }}>
                                  <SelectTrigger className="h-8 w-24 text-xs">
                                    <SelectValue>{WEATHER_LABELS[editRaceWeather] ?? editRaceWeather}</SelectValue>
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
                                <Select value={editRaceSeason} onValueChange={(v) => { if (v) setEditRaceSeason(v); }}>
                                  <SelectTrigger className="h-8 w-24 text-xs">
                                    <SelectValue>{SEASON_LABELS[editRaceSeason] ?? editRaceSeason}</SelectValue>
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
                                <Button type="submit" size="xs" disabled={busyKey !== null}>
                                  Save Race
                                </Button>
                                <Button type="button" size="xs" variant="ghost" onClick={() => setEditingRace(null)}>
                                  Cancel
                                </Button>
                              </form>
                            </CardContent>
                          </Card>
                        ) : null}
                      </div>
                    )}
                  </div>

                  {/* Dynamic Race Operator Result Entry Panel */}
                  {hasPerm("race.submit_result") ? (
                    <Card className="h-fit">
                      <CardHeader>
                        <CardTitle>Submit Race Result (Operator)</CardTitle>
                        <CardDescription>
                          Submitted results enter Verification Queue before
                          affecting standings.
                        </CardDescription>
                      </CardHeader>
                      <CardContent>
                        {allRaces.length === 0 ? (
                          <p className="text-sm text-muted-foreground">
                            Generate the bracket first to submit race results.
                          </p>
                        ) : (
                          <form
                            onSubmit={(e: FormEvent<HTMLFormElement>) => {
                              e.preventDefault();
                              if (!selectedRaceId || resultRows.length === 0) {
                                setActionError(
                                  "Select a race with assigned participants first.",
                                );
                                return;
                              }
                              const entries: RaceResultEntry[] = resultRows.map(
                                (r) => ({
                                  participant_id: r.participant_id,
                                  placement: Math.max(1, Number(r.placement) || 1),
                                  bonus_points: Number(r.bonus_points) || 0,
                                  penalty_points: Math.max(
                                    0,
                                    Number(r.penalty_points) || 0,
                                  ),
                                  participation_points: 0,
                                }),
                              );
                              // Guard against accidental duplicate placements before calling backend.
                              const seen = new Set<number>();
                              for (const entry of entries) {
                                if (seen.has(entry.placement)) {
                                  setActionError(
                                    `Duplicate placement #${entry.placement} detected. Check finish positions before submitting.`,
                                  );
                                  return;
                                }
                                seen.add(entry.placement);
                              }
                              const summary = resultRows
                                .map((r) => `#${r.placement} ${r.display_name}`)
                                .join(" · ");
                              setConfirmModal({
                                key: "submit-result",
                                title: `Submit Result for ${activeRaceObj?.matchTitle ?? "Match"} (Race ${activeRaceObj?.race_number ?? ""})?`,
                                description: `Verify placements before sending to Result Verifier: ${summary}`,
                                confirmLabel: "Confirm & Submit Result",
                                variant: "default",
                                action: async () => {
                                  await submitRaceResult(
                                    orgId,
                                    tournamentId,
                                    selectedRaceId,
                                    { evidence_url: evidenceUrl, entries },
                                  );
                                  setEvidenceUrl("");
                                  return "Race result submitted for Result Verifier review.";
                                },
                              });
                            }}
                            className="flex flex-col gap-4"
                          >
                            <FieldGroup>
                              <Field>
                                <FieldLabel>Race</FieldLabel>
                                <Select
                                  value={selectedRaceId}
                                  onValueChange={(v) => {
                                    if (v) setSelectedRaceId(v);
                                  }}
                                >
                                  <SelectTrigger className="w-full">
                                    <SelectValue>
                                      {activeRaceObj
                                        ? `${activeRaceObj.matchTitle} — R${activeRaceObj.race_number} (${activeRaceObj.status})`
                                        : "Select race"}
                                    </SelectValue>
                                  </SelectTrigger>
                                  <SelectContent>
                                    <SelectGroup>
                                      {allRaces.map((r) => (
                                        <SelectItem key={r.id} value={r.id}>
                                          {r.matchTitle} — R{r.race_number} (
                                          {r.status})
                                        </SelectItem>
                                      ))}
                                    </SelectGroup>
                                  </SelectContent>
                                </Select>
                              </Field>

                              <Field>
                                <FieldLabel htmlFor="ev-url">
                                  Evidence URL / Screenshot Reference
                                </FieldLabel>
                                <Input
                                  id="ev-url"
                                  value={evidenceUrl}
                                  onChange={(e) =>
                                    setEvidenceUrl(e.target.value)
                                  }
                                  placeholder="https://cdn.example/race-finish.png"
                                />
                              </Field>

                              {resultRows.length === 0 ? (
                                <p className="text-xs text-muted-foreground">
                                  This match has no assigned participants yet.
                                </p>
                              ) : (
                                <div className="flex flex-col gap-2">
                                  <span className="text-xs font-semibold text-muted-foreground uppercase">
                                    Placements, Bonus &amp; Penalty
                                  </span>
                                  {resultRows.map((row, idx) => (
                                    <div
                                      key={row.participant_id}
                                      className="grid grid-cols-[1fr_64px_64px_64px] items-center gap-1.5 rounded-lg border p-2"
                                    >
                                      <span className="truncate text-xs font-medium">
                                        {row.display_name}
                                      </span>
                                      <Input
                                        type="number"
                                        min={1}
                                        aria-label={`Placement for ${row.display_name}`}
                                        className="h-8 text-xs font-mono"
                                        value={row.placement}
                                        onChange={(e) =>
                                          setResultRows((prev) =>
                                            prev.map((it, i) =>
                                              i === idx
                                                ? {
                                                    ...it,
                                                    placement: e.target.value,
                                                  }
                                                : it,
                                            ),
                                          )
                                        }
                                        placeholder="Pos"
                                      />
                                      <Input
                                        type="number"
                                        aria-label={`Bonus for ${row.display_name}`}
                                        className="h-8 text-xs font-mono"
                                        value={row.bonus_points}
                                        onChange={(e) =>
                                          setResultRows((prev) =>
                                            prev.map((it, i) =>
                                              i === idx
                                                ? {
                                                    ...it,
                                                    bonus_points: e.target.value,
                                                  }
                                                : it,
                                            ),
                                          )
                                        }
                                        placeholder="+Bon"
                                      />
                                      <Input
                                        type="number"
                                        min={0}
                                        aria-label={`Penalty for ${row.display_name}`}
                                        className="h-8 text-xs font-mono"
                                        value={row.penalty_points}
                                        onChange={(e) =>
                                          setResultRows((prev) =>
                                            prev.map((it, i) =>
                                              i === idx
                                                ? {
                                                    ...it,
                                                    penalty_points:
                                                      e.target.value,
                                                  }
                                                : it,
                                            ),
                                          )
                                        }
                                        placeholder="-Pen"
                                      />
                                    </div>
                                  ))}
                                  <span className="text-[11px] text-muted-foreground">
                                    Columns: Position · Bonus · Penalty
                                  </span>
                                </div>
                              )}
                            </FieldGroup>

                            <Button
                              type="submit"
                              disabled={
                                busyKey !== null ||
                                !selectedRaceId ||
                                resultRows.length === 0
                              }
                            >
                              Submit for Verification
                            </Button>
                          </form>
                        )}
                      </CardContent>
                    </Card>
                  ) : null}
                </div>
              </TabsContent>
            ) : null}

            {/* 6. VERIFICATION QUEUE + VERSIONED RESULT CORRECTION */}
            {hasPerm("race.verify_result") || hasPerm("race.correct_result") ? (
              <TabsContent value="verification" className="mt-4">
                <div className="flex flex-col gap-4">
                  {correctingResult ? (
                    <Card className="border-amber-500/50 bg-amber-500/5">
                      <CardHeader>
                        <CardTitle className="text-base">
                          Correct Verified Result — {correctingResult.race_title}{" "}
                          (creates v{correctingResult.version + 1})
                        </CardTitle>
                        <CardDescription>
                          Previous version v{correctingResult.version} will be
                          marked superseded (never deleted), standings
                          recalculated, and downstream advancement checked.
                        </CardDescription>
                      </CardHeader>
                      <CardContent>
                        <form
                          onSubmit={(e: FormEvent<HTMLFormElement>) => {
                            e.preventDefault();
                            const entries: RaceResultEntry[] =
                              correctionRows.map((r) => ({
                                participant_id: r.participant_id,
                                placement: Math.max(1, Number(r.placement) || 1),
                                bonus_points: Number(r.bonus_points) || 0,
                                penalty_points: Math.max(
                                  0,
                                  Number(r.penalty_points) || 0,
                                ),
                                participation_points: 0,
                              }));
                            void runAction("correct-result", async () => {
                              const out = await correctRaceResult(
                                orgId,
                                tournamentId,
                                correctingResult.id,
                                {
                                  correction_reason: correctionReason,
                                  evidence_url: correctionEvidence,
                                  entries,
                                },
                              );
                              setCorrectingResult(null);
                              return out.advancement_impact_warning
                                ? `Corrected to v${out.result.version}. WARNING: Downstream match already advanced—review bracket slots!`
                                : `Corrected to v${out.result.version} and recalculated standings.`;
                            });
                          }}
                          className="flex flex-col gap-4"
                        >
                          <FieldGroup>
                            <Field>
                              <FieldLabel htmlFor="corr-reason">
                                Mandatory Correction Reason (min 5 chars)
                              </FieldLabel>
                              <Input
                                id="corr-reason"
                                required
                                value={correctionReason}
                                onChange={(e) =>
                                  setCorrectionReason(e.target.value)
                                }
                                placeholder="Photo finish review swapped 1st and 2nd place"
                              />
                            </Field>
                            <Field>
                              <FieldLabel htmlFor="corr-ev">
                                Updated Evidence URL
                              </FieldLabel>
                              <Input
                                id="corr-ev"
                                value={correctionEvidence}
                                onChange={(e) =>
                                  setCorrectionEvidence(e.target.value)
                                }
                              />
                            </Field>
                            {correctionRows.map((row, idx) => (
                              <div
                                key={row.participant_id}
                                className="grid grid-cols-[1fr_80px_80px_80px] items-center gap-2 rounded-lg border p-2"
                              >
                                <span className="truncate text-xs font-medium">
                                  {row.display_name}
                                </span>
                                <Input
                                  type="number"
                                  min={1}
                                  className="h-8 text-xs font-mono"
                                  value={row.placement}
                                  onChange={(e) =>
                                    setCorrectionRows((prev) =>
                                      prev.map((it, i) =>
                                        i === idx
                                          ? { ...it, placement: e.target.value }
                                          : it,
                                      ),
                                    )
                                  }
                                />
                                <Input
                                  type="number"
                                  className="h-8 text-xs font-mono"
                                  value={row.bonus_points}
                                  onChange={(e) =>
                                    setCorrectionRows((prev) =>
                                      prev.map((it, i) =>
                                        i === idx
                                          ? {
                                              ...it,
                                              bonus_points: e.target.value,
                                            }
                                          : it,
                                      ),
                                    )
                                  }
                                />
                                <Input
                                  type="number"
                                  min={0}
                                  className="h-8 text-xs font-mono"
                                  value={row.penalty_points}
                                  onChange={(e) =>
                                    setCorrectionRows((prev) =>
                                      prev.map((it, i) =>
                                        i === idx
                                          ? {
                                              ...it,
                                              penalty_points: e.target.value,
                                            }
                                          : it,
                                      ),
                                    )
                                  }
                                />
                              </div>
                            ))}
                          </FieldGroup>
                          <div className="flex gap-2">
                            <Button type="submit" disabled={busyKey !== null}>
                              Save Correction &amp; Recalculate
                            </Button>
                            <Button
                              type="button"
                              variant="outline"
                              onClick={() => setCorrectingResult(null)}
                            >
                              Cancel
                            </Button>
                          </div>
                        </form>
                      </CardContent>
                    </Card>
                  ) : null}

                  <Card>
                    <CardHeader>
                      <CardTitle>
                        Result Verification Queue (Separation of Duties)
                      </CardTitle>
                      <CardDescription>
                        Users cannot verify their own race submissions. Approved
                        results immediately calculate deterministic scores and
                        push WebSocket updates.
                      </CardDescription>
                    </CardHeader>
                    <CardContent>
                      {(comp?.results?.length ?? 0) === 0 ? (
                        <Empty>
                          <EmptyHeader>
                            <EmptyTitle>No race results submitted yet</EmptyTitle>
                          </EmptyHeader>
                        </Empty>
                      ) : (
                        <div className="flex flex-col gap-4">
                          {(comp?.results ?? []).map((res) => {
                            const isSelf =
                              principal?.user.id === res.submitted_by;
                            return (
                              <div
                                key={res.id}
                                className="flex flex-col gap-3 rounded-xl border p-4"
                              >
                                <div className="flex flex-wrap items-center justify-between gap-2">
                                  <div className="flex flex-col">
                                    <span className="font-medium">
                                      {res.race_title} · v{res.version} (
                                      {res.result_status})
                                    </span>
                                    <span className="text-xs text-muted-foreground">
                                      Submitted by {res.submitted_by_name}
                                      {res.evidence_url
                                        ? ` · Evidence: ${res.evidence_url}`
                                        : ""}
                                    </span>
                                  </div>
                                  <div className="flex items-center gap-2">
                                    <Badge
                                      variant={
                                        res.verification_status === "approved"
                                          ? "default"
                                          : "secondary"
                                      }
                                    >
                                      {res.verification_status}
                                    </Badge>
                                    {hasPerm("race.correct_result") &&
                                    res.verification_status === "approved" &&
                                    res.result_status !== "superseded" ? (
                                      <Button
                                        size="xs"
                                        variant="outline"
                                        onClick={() => startCorrection(res)}
                                      >
                                        <Edit3Icon
                                          data-icon="inline-start"
                                          aria-hidden="true"
                                        />
                                        Correct
                                      </Button>
                                    ) : null}
                                  </div>
                                </div>

                                <div className="flex flex-wrap gap-2 text-xs">
                                  {res.entries.map((e) => (
                                    <Badge
                                      key={e.participant_id}
                                      variant="outline"
                                    >
                                      #{e.placement} {e.display_name}
                                      {e.bonus_points
                                        ? ` (+${e.bonus_points})`
                                        : ""}
                                      {e.penalty_points
                                        ? ` (-${e.penalty_points})`
                                        : ""}
                                    </Badge>
                                  ))}
                                </div>

                                {res.correction_reason ? (
                                  <p className="text-xs text-amber-400">
                                    Correction reason: {res.correction_reason}
                                  </p>
                                ) : null}

                                {res.verification_status === "pending" &&
                                hasPerm("race.verify_result") ? (
                                  isSelf ? (
                                    <Alert variant="destructive">
                                      <AlertCircleIcon aria-hidden="true" />
                                      <AlertTitle>
                                        Self-verification blocked (Separation of
                                        Duties)
                                      </AlertTitle>
                                      <AlertDescription>
                                        Another Result Verifier must approve or
                                        reject your submission.
                                      </AlertDescription>
                                    </Alert>
                                  ) : (
                                    <div className="flex flex-wrap items-center gap-2">
                                      <Input
                                        className="max-w-sm"
                                        value={resVerifyReasons[res.id] ?? ""}
                                        onChange={(e) =>
                                          setResVerifyReasons((prev) => ({
                                            ...prev,
                                            [res.id]: e.target.value,
                                          }))
                                        }
                                        placeholder="Verification note"
                                      />
                                      <Button
                                        size="sm"
                                        disabled={busyKey !== null}
                                        onClick={() => {
                                          const summary = res.entries
                                            .map((e) => `#${e.placement} ${e.display_name}`)
                                            .join(" · ");
                                          setConfirmModal({
                                            key: `ver-ok-${res.id}`,
                                            title: `Approve & Score ${res.race_title}?`,
                                            description: `Official standings & bracket advancement will recalculate immediately using: ${summary}`,
                                            confirmLabel: "Approve & Lock Official Score",
                                            variant: "default",
                                            requireReason: true,
                                            initialReason:
                                              resVerifyReasons[res.id] ||
                                              "Screenshot verified",
                                            action: async (reason) => {
                                              await verifyRaceResult(
                                                orgId,
                                                tournamentId,
                                                res.id,
                                                { decision: "approved", reason },
                                              );
                                              return "Result approved! Standings and bracket recalculated.";
                                            },
                                          });
                                        }}
                                      >
                                        Approve &amp; Score
                                      </Button>
                                      <Button
                                        size="sm"
                                        variant="destructive"
                                        disabled={busyKey !== null}
                                        onClick={() =>
                                          setConfirmModal({
                                            key: `ver-rej-${res.id}`,
                                            title: `Reject Submission for ${res.race_title}?`,
                                            description:
                                              "This submission will not affect standings. Race Operator will need to resubmit.",
                                            confirmLabel: "Reject Result",
                                            variant: "destructive",
                                            requireReason: true,
                                            initialReason: resVerifyReasons[res.id] || "",
                                            reasonPlaceholder: "Screenshot blurred or wrong placement...",
                                            action: async (reason) => {
                                              await verifyRaceResult(
                                                orgId,
                                                tournamentId,
                                                res.id,
                                                { decision: "rejected", reason },
                                              );
                                              return "Result rejected.";
                                            },
                                          })
                                        }
                                      >
                                        Reject
                                      </Button>
                                    </div>
                                  )
                                ) : null}
                              </div>
                            );
                          })}
                        </div>
                      )}
                    </CardContent>
                  </Card>
                </div>
              </TabsContent>
            ) : null}

            {/* 7. SCORING CONFIG & LIVE STANDINGS */}
            <TabsContent value="scoring" className="mt-4">
              <div className="flex flex-col gap-5">
                {/* Active Scoring Policy Summary Banner */}
                <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-emerald-500/25 bg-emerald-500/5 px-4 py-3">
                  <div className="flex flex-wrap items-center gap-2">
                    <Badge
                      variant={
                        comp?.scoring_config?.is_locked ? "secondary" : "default"
                      }
                      className="gap-1"
                    >
                      {comp?.scoring_config?.is_locked ? (
                        <LockIcon className="size-3" aria-hidden="true" />
                      ) : (
                        <UnlockIcon className="size-3" aria-hidden="true" />
                      )}
                      {comp?.scoring_config
                        ? `Rule v${comp.scoring_config.active_version} · ${comp.scoring_config.is_locked ? "Locked" : "Editable"}`
                        : "Default Rule v1"}
                    </Badge>
                    <Badge variant="outline">
                      Team:{" "}
                      {comp?.scoring_config?.team_aggregation === "top_n"
                        ? `Top ${comp.scoring_config.team_top_n ?? 3} Members`
                        : "Sum of All Members"}
                    </Badge>
                    <Badge variant="outline" className="font-mono text-[11px]">
                      1st: {comp?.scoring_config?.placement_points["1"] ?? 10} ·
                      2nd: {comp?.scoring_config?.placement_points["2"] ?? 6} ·
                      3rd: {comp?.scoring_config?.placement_points["3"] ?? 4} ·
                      4th: {comp?.scoring_config?.placement_points["4"] ?? 2} ·
                      5th: {comp?.scoring_config?.placement_points["5"] ?? 1}
                    </Badge>
                    {(comp?.scoring_config?.participation_point ?? 0) > 0 ? (
                      <Badge variant="outline" className="font-mono text-[11px]">
                        +{comp?.scoring_config?.participation_point} / race
                      </Badge>
                    ) : null}
                  </div>
                  <span className="text-xs text-muted-foreground">
                    Tie-break: Total Points → 1st Places → Verified Races →
                    Manual Resolution
                  </span>
                </div>

                <div className="grid grid-cols-1 gap-6 xl:grid-cols-[1fr_380px]">
                  <div className="flex flex-col gap-5">
                    <Card>
                      <CardHeader>
                        <div className="flex flex-wrap items-center justify-between gap-2">
                          <div>
                            <CardTitle className="flex items-center gap-2">
                              <TrophyIcon
                                className="size-4 text-amber-400"
                                aria-hidden="true"
                              />
                              Individual Standings (Verified Results Only)
                            </CardTitle>
                            <CardDescription>
                              Deterministic points computed strictly from
                              verified race results.
                            </CardDescription>
                          </div>
                          <Badge variant="secondary" className="font-mono">
                            {comp?.individual_standings.length ?? 0} ranked
                          </Badge>
                        </div>
                      </CardHeader>
                      <CardContent className="flex flex-col gap-4">
                        {(comp?.individual_standings.length ?? 0) === 0 ? (
                          <Empty className="border">
                            <EmptyHeader>
                              <EmptyMedia variant="icon">
                                <TrophyIcon aria-hidden="true" />
                              </EmptyMedia>
                              <EmptyTitle>No verified standings yet</EmptyTitle>
                              <EmptyDescription>
                                Submit race placements in Matches &amp; Races
                                and approve them in Verification to populate
                                official standings.
                              </EmptyDescription>
                            </EmptyHeader>
                            <div className="flex flex-wrap items-center justify-center gap-2">
                              <Button
                                size="sm"
                                variant="outline"
                                onClick={() => setActiveTab("competition")}
                              >
                                <SwordsIcon
                                  data-icon="inline-start"
                                  aria-hidden="true"
                                />
                                Open Matches &amp; Races
                              </Button>
                              <Button
                                size="sm"
                                onClick={() => setActiveTab("verification")}
                              >
                                <CheckSquareIcon
                                  data-icon="inline-start"
                                  aria-hidden="true"
                                />
                                Open Verification Queue
                              </Button>
                            </div>
                          </Empty>
                        ) : (
                          <div className="overflow-x-auto rounded-lg border">
                            <Table>
                              <TableHeader>
                                <TableRow>
                                  <TableHead className="w-28">Rank</TableHead>
                                  <TableHead>Participant</TableHead>
                                  <TableHead className="text-right">
                                    1st Wins
                                  </TableHead>
                                  <TableHead className="text-right">
                                    Verified Races
                                  </TableHead>
                                  <TableHead className="text-right">
                                    Total Points
                                  </TableHead>
                                </TableRow>
                              </TableHeader>
                              <TableBody>
                                {comp?.individual_standings.map((s) => {
                                  const podiumBadge =
                                    s.rank === 1
                                      ? "border-amber-400/50 bg-amber-400/15 text-amber-300"
                                      : s.rank === 2
                                        ? "border-slate-300/40 bg-slate-300/10 text-slate-200"
                                        : s.rank === 3
                                          ? "border-orange-500/40 bg-orange-500/15 text-orange-300"
                                          : "";
                                  return (
                                    <TableRow
                                      key={s.participant_id ?? s.display_name}
                                    >
                                      <TableCell className="font-mono font-semibold">
                                        <div className="flex flex-wrap items-center gap-1.5">
                                          <Badge
                                            variant="outline"
                                            className={`font-mono text-xs ${podiumBadge}`}
                                          >
                                            #{s.rank}
                                          </Badge>
                                          {s.is_unresolved_tie ? (
                                            <Badge
                                              variant="outline"
                                              className="border-amber-500/40 bg-amber-500/10 text-[10px] text-amber-300"
                                            >
                                              TIE
                                            </Badge>
                                          ) : null}
                                        </div>
                                      </TableCell>
                                      <TableCell>
                                        <div className="flex flex-col gap-1">
                                          <span className="font-medium text-foreground">
                                            {s.display_name}
                                          </span>
                                          {s.is_unresolved_tie &&
                                          s.participant_id &&
                                          hasPerm("tournament.ops") ? (
                                            <div className="flex flex-wrap items-center gap-1.5 pt-0.5">
                                              <span className="text-[11px] text-amber-300">
                                                Set rank:
                                              </span>
                                              <Input
                                                type="number"
                                                min={1}
                                                className="h-6 w-14 font-mono text-xs"
                                                value={
                                                  tieRankInputs[
                                                    s.participant_id
                                                  ] ?? String(s.rank)
                                                }
                                                onChange={(e) =>
                                                  setTieRankInputs((prev) => ({
                                                    ...prev,
                                                    [s.participant_id!]:
                                                      e.target.value,
                                                  }))
                                                }
                                              />
                                              <Button
                                                size="xs"
                                                variant="outline"
                                                disabled={busyKey !== null}
                                                onClick={() => {
                                                  const targetRank = Math.max(
                                                    1,
                                                    Number(
                                                      tieRankInputs[
                                                        s.participant_id!
                                                      ] ?? s.rank,
                                                    ) || s.rank,
                                                  );
                                                  setConfirmModal({
                                                    key: `tie-${s.participant_id}`,
                                                    title: `Resolve Tie for ${s.display_name} -> #${targetRank}?`,
                                                    description:
                                                      "Manual tie-break resolution updates official rank and is permanently logged in the audit trail.",
                                                    confirmLabel: "Resolve Tie",
                                                    variant: "warning",
                                                    requireReason: true,
                                                    reasonPlaceholder:
                                                      "Head-to-head result or tiebreaker race...",
                                                    action: async (reason) => {
                                                      await resolveStandingsTie(
                                                        orgId,
                                                        tournamentId,
                                                        {
                                                          participant_id:
                                                            s.participant_id!,
                                                          resolved_rank:
                                                            targetRank,
                                                          reason,
                                                        },
                                                      );
                                                      return `Resolved tie for ${s.display_name} to rank #${targetRank}.`;
                                                    },
                                                  });
                                                }}
                                              >
                                                <ScaleIcon
                                                  className="size-3"
                                                  aria-hidden="true"
                                                />
                                                Resolve
                                              </Button>
                                            </div>
                                          ) : null}
                                        </div>
                                      </TableCell>
                                      <TableCell className="text-right font-mono tabular-nums">
                                        {s.first_places}
                                      </TableCell>
                                      <TableCell className="text-right font-mono tabular-nums text-muted-foreground">
                                        {s.races_counted}
                                      </TableCell>
                                      <TableCell className="text-right font-mono text-base font-bold tabular-nums text-emerald-400">
                                        {s.total_points.toFixed(2)}
                                      </TableCell>
                                    </TableRow>
                                  );
                                })}
                              </TableBody>
                            </Table>
                          </div>
                        )}
                      </CardContent>
                    </Card>

                    {(comp?.team_standings.length ?? 0) > 0 ||
                    tournament.competition_mode === "team" ? (
                      <Card>
                        <CardHeader>
                          <CardTitle className="flex items-center gap-2 text-base">
                            <AwardIcon
                              className="size-4 text-cyan-400"
                              aria-hidden="true"
                            />
                            Team Standings
                          </CardTitle>
                          <CardDescription>
                            Aggregated using{" "}
                            {comp?.scoring_config?.team_aggregation === "top_n"
                              ? `Top ${comp.scoring_config.team_top_n ?? 3} members per team`
                              : "sum of all team members"}
                            .
                          </CardDescription>
                        </CardHeader>
                        <CardContent>
                          {(comp?.team_standings.length ?? 0) === 0 ? (
                            <p className="text-sm text-muted-foreground">
                              Team rankings will appear automatically once team
                              members complete verified races.
                            </p>
                          ) : (
                            <div className="overflow-x-auto rounded-lg border">
                              <Table>
                                <TableHeader>
                                  <TableRow>
                                    <TableHead className="w-24">Rank</TableHead>
                                    <TableHead>Team</TableHead>
                                    <TableHead className="text-right">
                                      1st Wins
                                    </TableHead>
                                    <TableHead className="text-right">
                                      Team Points
                                    </TableHead>
                                  </TableRow>
                                </TableHeader>
                                <TableBody>
                                  {comp?.team_standings.map((s) => (
                                    <TableRow
                                      key={s.team_id ?? s.display_name}
                                    >
                                      <TableCell className="font-mono font-semibold">
                                        <Badge
                                          variant="outline"
                                          className="font-mono"
                                        >
                                          #{s.rank}
                                        </Badge>
                                      </TableCell>
                                      <TableCell className="font-medium">
                                        {s.display_name}
                                      </TableCell>
                                      <TableCell className="text-right font-mono tabular-nums">
                                        {s.first_places}
                                      </TableCell>
                                      <TableCell className="text-right font-mono text-base font-bold tabular-nums text-emerald-400">
                                        {s.total_points.toFixed(2)}
                                      </TableCell>
                                    </TableRow>
                                  ))}
                                </TableBody>
                              </Table>
                            </div>
                          )}
                        </CardContent>
                      </Card>
                    ) : null}
                  </div>

                  {hasPerm("tournament.config") ? (
                    <Card className="h-fit">
                      <CardHeader>
                        <CardTitle className="flex items-center gap-2 text-base">
                          <SettingsIcon
                            className="size-4 text-emerald-400"
                            aria-hidden="true"
                          />
                          Scoring Rule Config
                        </CardTitle>
                        <CardDescription>
                          Versioned rules; every update logs an audit reason and
                          recomputes standings deterministically.
                        </CardDescription>
                      </CardHeader>
                      <CardContent className="flex flex-col gap-4">
                        <div className="flex flex-wrap items-center gap-1.5 text-xs">
                          <span className="text-muted-foreground">Presets:</span>
                          <Button
                            type="button"
                            size="xs"
                            variant="outline"
                            onClick={() => {
                              setPts1("10");
                              setPts2("6");
                              setPts3("4");
                              setPts4("2");
                              setPts5("1");
                              setParticipationPt("0");
                            }}
                          >
                            Uma Standard (10-6-4-2-1)
                          </Button>
                          <Button
                            type="button"
                            size="xs"
                            variant="outline"
                            onClick={() => {
                              setPts1("25");
                              setPts2("18");
                              setPts3("15");
                              setPts4("12");
                              setPts5("10");
                              setParticipationPt("1");
                            }}
                          >
                            Grand Prix (25-18-15)
                          </Button>
                        </div>

                        <form
                          onSubmit={(e: FormEvent<HTMLFormElement>) => {
                            e.preventDefault();
                            void runAction("save-scoring", async () => {
                              await upsertScoringConfig(orgId, tournamentId, {
                                team_aggregation: teamAgg,
                                team_top_n:
                                  teamAgg === "top_n"
                                    ? Number(teamTopN) || 3
                                    : undefined,
                                placement_points: {
                                  "1": Number(pts1) || 0,
                                  "2": Number(pts2) || 0,
                                  "3": Number(pts3) || 0,
                                  "4": Number(pts4) || 0,
                                  "5": Number(pts5) || 0,
                                },
                                participation_point:
                                  Number(participationPt) || 0,
                                reason: scoringReason,
                              });
                              return "Scoring rule version saved and standings recomputed.";
                            });
                          }}
                          className="flex flex-col gap-4"
                        >
                          <FieldGroup>
                            <Field>
                              <FieldLabel>Team Aggregation</FieldLabel>
                              <Select
                                value={teamAgg}
                                onValueChange={(v) => {
                                  if (v)
                                    setTeamAgg(v as "all_members" | "top_n");
                                }}
                              >
                                <SelectTrigger className="w-full">
                                  <SelectValue>
                                    {TEAM_AGG_LABELS[teamAgg]}
                                  </SelectValue>
                                </SelectTrigger>
                                <SelectContent>
                                  <SelectGroup>
                                    <SelectItem value="all_members">
                                      Sum of All Members (Default)
                                    </SelectItem>
                                    <SelectItem value="top_n">
                                      Top N Members
                                    </SelectItem>
                                  </SelectGroup>
                                </SelectContent>
                              </Select>
                            </Field>
                            {teamAgg === "top_n" ? (
                              <Field>
                                <FieldLabel htmlFor="top-n">Top N</FieldLabel>
                                <Input
                                  id="top-n"
                                  type="number"
                                  min={1}
                                  value={teamTopN}
                                  onChange={(e) => setTeamTopN(e.target.value)}
                                />
                              </Field>
                            ) : null}
                            <div className="grid grid-cols-3 gap-2">
                              <Field>
                                <FieldLabel htmlFor="p1">1st</FieldLabel>
                                <Input
                                  id="p1"
                                  type="number"
                                  value={pts1}
                                  onChange={(e) => setPts1(e.target.value)}
                                />
                              </Field>
                              <Field>
                                <FieldLabel htmlFor="p2">2nd</FieldLabel>
                                <Input
                                  id="p2"
                                  type="number"
                                  value={pts2}
                                  onChange={(e) => setPts2(e.target.value)}
                                />
                              </Field>
                              <Field>
                                <FieldLabel htmlFor="p3">3rd</FieldLabel>
                                <Input
                                  id="p3"
                                  type="number"
                                  value={pts3}
                                  onChange={(e) => setPts3(e.target.value)}
                                />
                              </Field>
                            </div>
                            <div className="grid grid-cols-3 gap-2">
                              <Field>
                                <FieldLabel htmlFor="p4">4th</FieldLabel>
                                <Input
                                  id="p4"
                                  type="number"
                                  value={pts4}
                                  onChange={(e) => setPts4(e.target.value)}
                                />
                              </Field>
                              <Field>
                                <FieldLabel htmlFor="p5">5th</FieldLabel>
                                <Input
                                  id="p5"
                                  type="number"
                                  value={pts5}
                                  onChange={(e) => setPts5(e.target.value)}
                                />
                              </Field>
                              <Field>
                                <FieldLabel htmlFor="p-part">
                                  Particip.
                                </FieldLabel>
                                <Input
                                  id="p-part"
                                  type="number"
                                  min={0}
                                  step="0.5"
                                  value={participationPt}
                                  onChange={(e) =>
                                    setParticipationPt(e.target.value)
                                  }
                                />
                              </Field>
                            </div>
                            <Field>
                              <FieldLabel htmlFor="sc-reason">
                                Change Reason (Audit)
                              </FieldLabel>
                              <Input
                                id="sc-reason"
                                required
                                value={scoringReason}
                                onChange={(e) =>
                                  setScoringReason(e.target.value)
                                }
                              />
                            </Field>
                          </FieldGroup>
                          <Button type="submit" disabled={busyKey !== null}>
                            <SaveIcon
                              data-icon="inline-start"
                              aria-hidden="true"
                            />
                            Save Scoring Version
                          </Button>
                        </form>
                      </CardContent>
                    </Card>
                  ) : null}
                </div>
              </div>
            </TabsContent>

            {/* 7b. OFFICIAL TOURNAMENT ANNOUNCEMENTS (WYSIWYG + DISCORD ANNOUNCER) */}
            {hasPerm("tournament.config") || hasPerm("tournament.ops") ? (
              <TabsContent value="announcements" className="mt-4">
                <div className="grid grid-cols-1 gap-6 xl:grid-cols-[1.15fr_0.85fr]">
                  <Card className="h-fit">
                    <CardHeader>
                      <CardTitle className="flex items-center gap-2">
                        <MegaphoneIcon
                          className="size-4 text-emerald-400"
                          aria-hidden="true"
                        />
                        Broadcast Official Notice (WYSIWYG)
                      </CardTitle>
                      <CardDescription>
                        Format pengumuman secara visual — otomatis terkirim rapi
                        ke halaman publik, bel notifikasi peserta, OBS ticker,
                        dan Discord Bot (Mejiro McQueen).
                      </CardDescription>
                    </CardHeader>
                    <CardContent>
                      <form
                        onSubmit={(e: FormEvent<HTMLFormElement>) => {
                          e.preventDefault();
                          if (annBody.replace(/<[^>]+>/g, "").trim().length < 2) {
                            setActionError(
                              "Isi pengumuman minimal 2 karakter sebelum dipublikasikan.",
                            );
                            return;
                          }
                          void runAction("post-announcement", async () => {
                            await createTournamentAnnouncement(
                              orgId,
                              tournamentId,
                              {
                                title: annTitle,
                                body: annBody,
                                severity: annSeverity,
                                is_pinned: annPinned,
                              },
                            );
                            setAnnTitle("");
                            setAnnBody("");
                            return "Official announcement published to web, player notifications, OBS ticker, and Discord bot.";
                          });
                        }}
                        className="flex flex-col gap-4"
                      >
                        <FieldGroup>
                          <div className="grid grid-cols-1 gap-3 sm:grid-cols-[1fr_180px]">
                            <Field>
                              <FieldLabel htmlFor="ann-title">Title</FieldLabel>
                              <Input
                                id="ann-title"
                                required
                                value={annTitle}
                                onChange={(e) => setAnnTitle(e.target.value)}
                                placeholder="Semifinal 1 Lobby Open — Room #4821"
                              />
                            </Field>
                            <Field>
                              <FieldLabel>Severity</FieldLabel>
                              <Select
                                value={annSeverity}
                                onValueChange={(v) => {
                                  if (v)
                                    setAnnSeverity(
                                      v as
                                        | "info"
                                        | "schedule"
                                        | "urgent"
                                        | "result",
                                    );
                                }}
                              >
                                <SelectTrigger className="w-full">
                                  <SelectValue>
                                    {ANN_SEVERITY_LABELS[annSeverity]}
                                  </SelectValue>
                                </SelectTrigger>
                                <SelectContent>
                                  <SelectGroup>
                                    <SelectItem value="info">Info</SelectItem>
                                    <SelectItem value="schedule">
                                      Schedule Update
                                    </SelectItem>
                                    <SelectItem value="urgent">
                                      Urgent Notice
                                    </SelectItem>
                                    <SelectItem value="result">
                                      Official Result
                                    </SelectItem>
                                  </SelectGroup>
                                </SelectContent>
                              </Select>
                            </Field>
                          </div>

                          <Field>
                            <FieldLabel htmlFor="ann-body">
                              Message (What You See Is What You Get)
                            </FieldLabel>
                            <RichTextEditor
                              id="ann-body"
                              value={annBody}
                              onChange={setAnnBody}
                              disabled={busyKey !== null}
                              previewTitle={annTitle}
                              previewSeverity={annSeverity}
                              placeholder="Tulis pengumuman resmi turnamen, jadwal room, atau info peserta di sini..."
                            />
                          </Field>

                          <label className="flex items-center gap-2 text-xs text-muted-foreground">
                            <input
                              type="checkbox"
                              checked={annPinned}
                              onChange={(e) => setAnnPinned(e.target.checked)}
                            />
                            Pin to top of Public Tournament Page
                          </label>
                        </FieldGroup>
                        <div>
                          <Button type="submit" disabled={busyKey !== null}>
                            <MegaphoneIcon
                              data-icon="inline-start"
                              aria-hidden="true"
                            />
                            Publish &amp; Broadcast to Players + Discord
                          </Button>
                        </div>
                      </form>
                    </CardContent>
                  </Card>

                  <Card>
                    <CardHeader>
                      <CardTitle>
                        Published Official Announcements ({announcements.length})
                      </CardTitle>
                      <CardDescription>
                        Live notices shown on the public tournament page and
                        sent via Discord Announcer.
                      </CardDescription>
                    </CardHeader>
                    <CardContent className="flex flex-col gap-3">
                      {announcements.length === 0 ? (
                        <Empty className="border">
                          <EmptyHeader>
                            <EmptyMedia variant="icon">
                              <MegaphoneIcon aria-hidden="true" />
                            </EmptyMedia>
                            <EmptyTitle>No announcements posted</EmptyTitle>
                            <EmptyDescription>
                              Compose a formatted official notice on the left
                              using the WYSIWYG editor or quick templates.
                            </EmptyDescription>
                          </EmptyHeader>
                        </Empty>
                      ) : (
                        announcements.map((a) => {
                          const borderAccent =
                            a.severity === "urgent"
                              ? "border-l-rose-500"
                              : a.severity === "schedule"
                                ? "border-l-sky-500"
                                : a.severity === "result"
                                  ? "border-l-amber-500"
                                  : "border-l-emerald-500";
                          return (
                            <div
                              key={a.id}
                              className={`flex flex-col gap-2 rounded-xl border border-l-4 ${borderAccent} bg-card/50 p-4`}
                            >
                              <div className="flex flex-wrap items-center justify-between gap-2">
                                <div className="flex flex-wrap items-center gap-2">
                                  <span className="font-semibold text-foreground">
                                    {a.title}
                                  </span>
                                  <Badge
                                    variant="outline"
                                    className="text-[10px] uppercase"
                                  >
                                    {a.severity}
                                  </Badge>
                                  {a.is_pinned ? <Badge>Pinned</Badge> : null}
                                </div>
                                <div className="flex items-center gap-2">
                                  <span className="font-mono text-xs text-muted-foreground">
                                    {new Date(a.created_at).toLocaleString()}
                                  </span>
                                  <Button
                                    size="xs"
                                    variant="ghost"
                                    className="text-rose-400 hover:text-rose-300"
                                    disabled={busyKey !== null}
                                    onClick={() =>
                                      setConfirmModal({
                                        key: `del-ann-${a.id}`,
                                        title: `Delete Announcement "${a.title}"?`,
                                        description:
                                          "Removes this announcement from the public tournament page and OBS broadcast ticker.",
                                        confirmLabel: "Delete Announcement",
                                        variant: "destructive",
                                        action: async () => {
                                          await deleteTournamentAnnouncement(
                                            orgId,
                                            tournamentId,
                                            a.id,
                                          );
                                          return "Announcement deleted.";
                                        },
                                      })
                                    }
                                    aria-label={`Delete announcement ${a.title}`}
                                  >
                                    <Trash2Icon
                                      className="size-3.5"
                                      aria-hidden="true"
                                    />
                                  </Button>
                                </div>
                              </div>
                              <RichTextContent content={a.body} />
                            </div>
                          );
                        })
                      )}
                    </CardContent>
                  </Card>
                </div>

                <DiscordAnnouncerPanel
                  orgId={orgId}
                  tournament={tournament}
                  busyKey={busyKey}
                  runAction={runAction}
                />
              </TabsContent>
            ) : null}

            {/* 8. STAFF RBAC */}
            {hasPerm("tournament.config") || hasPerm("tournament.ops") ? (
              <TabsContent value="staff" className="mt-4">
                <div className="grid grid-cols-1 gap-6 lg:grid-cols-[1fr_340px]">
                  <Card>
                    <CardHeader>
                      <CardTitle>Tournament-Scoped Staff Assignments</CardTitle>
                      <CardDescription>
                        Assign distinct Race Operators, Result Verifiers,
                        Organizers, and Finance staff.
                      </CardDescription>
                    </CardHeader>
                    <CardContent>
                      {staffRoles.length === 0 ? (
                        <Empty>
                          <EmptyHeader>
                            <EmptyTitle>No tournament-scoped staff yet</EmptyTitle>
                            <EmptyDescription>
                              Organization-level roles apply automatically; add
                              tournament-specific operators or verifiers on the
                              right.
                            </EmptyDescription>
                          </EmptyHeader>
                        </Empty>
                      ) : (
                        <Table>
                          <TableHeader>
                            <TableRow>
                              <TableHead>User</TableHead>
                              <TableHead>Role</TableHead>
                              <TableHead>Reason</TableHead>
                              {hasPerm("tournament.config") ? (
                                <TableHead className="text-right">Action</TableHead>
                              ) : null}
                            </TableRow>
                          </TableHeader>
                          <TableBody>
                            {staffRoles.map((s) => (
                              <TableRow key={s.id}>
                                <TableCell>
                                  <span className="font-medium">
                                    {s.display_name}
                                  </span>{" "}
                                  <span className="text-xs text-muted-foreground">
                                    @{s.username}
                                  </span>
                                </TableCell>
                                <TableCell>
                                  <Badge variant="secondary">{s.role_code}</Badge>
                                </TableCell>
                                <TableCell className="text-xs text-muted-foreground">
                                  {s.reason || "—"}
                                </TableCell>
                                {hasPerm("tournament.config") ? (
                                  <TableCell className="text-right">
                                    <Button
                                      size="xs"
                                      variant="ghost"
                                      className="text-rose-400 hover:text-rose-300"
                                      disabled={busyKey !== null}
                                      onClick={() =>
                                        setConfirmModal({
                                          key: `rev-staff-${s.id}`,
                                          title: `Revoke ${s.role_code} from @${s.username}?`,
                                          description:
                                            "Immediately revokes this tournament-scoped staff permission and records an audit entry.",
                                          confirmLabel: "Revoke Role",
                                          variant: "destructive",
                                          requireReason: true,
                                          reasonPlaceholder: "Shift completed / reassigned...",
                                          action: async (reason) => {
                                            await revokeTournamentStaffRole(
                                              orgId,
                                              tournamentId,
                                              s.id,
                                              reason,
                                            );
                                            return `Revoked ${s.role_code} from @${s.username}.`;
                                          },
                                        })
                                      }
                                    >
                                      <Trash2Icon className="size-3.5" aria-hidden="true" />
                                      Revoke
                                    </Button>
                                  </TableCell>
                                ) : null}
                              </TableRow>
                            ))}
                          </TableBody>
                        </Table>
                      )}
                    </CardContent>
                  </Card>

                  {hasPerm("tournament.config") ? (
                    <Card className="h-fit">
                      <CardHeader>
                        <CardTitle>Assign Tournament Staff</CardTitle>
                        <CardDescription>
                          Enforces backend RBAC with audit reason.
                        </CardDescription>
                      </CardHeader>
                      <CardContent>
                        <form
                          onSubmit={(e: FormEvent<HTMLFormElement>) => {
                            e.preventDefault();
                            void runAction("grant-staff", async () => {
                              await grantTournamentStaffRole(
                                orgId,
                                tournamentId,
                                {
                                  identifier: staffIdent,
                                  role_code: staffRole,
                                  reason: staffReason,
                                },
                              );
                              setStaffIdent("");
                              setStaffReason("");
                              return `Assigned ${staffRole} to ${staffIdent}.`;
                            });
                          }}
                          className="flex flex-col gap-4"
                        >
                          <FieldGroup>
                            <Field>
                              <FieldLabel htmlFor="st-id">
                                Email or username
                              </FieldLabel>
                              <Input
                                id="st-id"
                                required
                                value={staffIdent}
                                onChange={(e) => setStaffIdent(e.target.value)}
                                placeholder="operator@tracen.example"
                              />
                            </Field>
                            <Field>
                              <FieldLabel>Tournament role</FieldLabel>
                              <Select
                                value={staffRole}
                                onValueChange={(v) => {
                                  if (v) setStaffRole(v as RoleCode);
                                }}
                              >
                                <SelectTrigger className="w-full">
                                  <SelectValue>
                                    {selectedStaffRoleLabel}
                                  </SelectValue>
                                </SelectTrigger>
                                <SelectContent>
                                  <SelectGroup>
                                    {TOURNAMENT_STAFF_ROLES.map((opt) => (
                                      <SelectItem
                                        key={opt.value}
                                        value={opt.value}
                                      >
                                        {opt.label}
                                      </SelectItem>
                                    ))}
                                  </SelectGroup>
                                </SelectContent>
                              </Select>
                            </Field>
                            <Field>
                              <FieldLabel htmlFor="st-reason">
                                Audit reason
                              </FieldLabel>
                              <Input
                                id="st-reason"
                                required
                                value={staffReason}
                                onChange={(e) => setStaffReason(e.target.value)}
                                placeholder="Assigned as Race Operator"
                              />
                            </Field>
                          </FieldGroup>
                          <Button type="submit" disabled={busyKey !== null}>
                            <UserPlusIcon
                              data-icon="inline-start"
                              aria-hidden="true"
                            />
                            Assign Role
                          </Button>
                        </form>
                      </CardContent>
                    </Card>
                  ) : null}
                </div>
              </TabsContent>
            ) : null}
          </Tabs>
        </div>
      )}

      <ConfirmActionDialog
        open={confirmModal !== null}
        title={confirmModal?.title ?? ""}
        description={confirmModal?.description ?? ""}
        confirmLabel={confirmModal?.confirmLabel ?? "Confirm"}
        variant={confirmModal?.variant ?? "default"}
        requireReason={confirmModal?.requireReason}
        reasonLabel={confirmModal?.reasonLabel}
        reasonPlaceholder={confirmModal?.reasonPlaceholder}
        initialReason={confirmModal?.initialReason}
        busy={busyKey !== null}
        onClose={() => setConfirmModal(null)}
        onConfirm={async (reason) => {
          if (!confirmModal) return;
          const modal = confirmModal;
          setConfirmModal(null);
          await runAction(modal.key, () => modal.action(reason));
        }}
      />
    </AppShell>
  );
}
