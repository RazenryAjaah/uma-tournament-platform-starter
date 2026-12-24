"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import type { FormEvent } from "react";
import {
  AlertCircleIcon,
  AwardIcon,
  CalendarIcon,
  CheckCircle2Icon,
  LogInIcon,
  MegaphoneIcon,
  RadioIcon,
  SparklesIcon,
  TicketIcon,
  TrophyIcon,
  UsersIcon,
} from "lucide-react";

import { CountdownBadge } from "@/components/common/CountdownBadge";
import { UmaDrafterBoard } from "@/components/draft/UmaDrafterBoard";
import { AppShell } from "@/components/layout/AppShell";
import { useAuth } from "@/components/providers/AuthProvider";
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
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { RichTextContent } from "@/components/ui/rich-text-content";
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
import {
  getPublicCompetition,
  subscribeTournamentWS,
  type CompetitionSnapshot,
} from "@/lib/api/competition";
import {
  listPublicAnnouncements,
  type TournamentAnnouncement,
} from "@/lib/api/notifications";
import {
  getPublicTournamentBySlug,
  registerForTournament,
  resolveMyTournamentAccess,
  type PublicParticipant,
  type PublicTournament,
  type TournamentAccess,
} from "@/lib/api/tournaments";

export default function PublicTournamentPage() {
  const params = useParams<{ slug: string }>();
  const slug = params?.slug ?? "";
  const { principal } = useAuth();
  const { pushToast } = useToast();

  const [tournament, setTournament] = useState<PublicTournament | null>(null);
  const [participants, setParticipants] = useState<PublicParticipant[]>([]);
  const [comp, setComp] = useState<CompetitionSnapshot | null>(null);
  const [announcements, setAnnouncements] = useState<TournamentAnnouncement[]>([]);
  const [access, setAccess] = useState<TournamentAccess | null>(null);
  const [wsLive, setWsLive] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const [entryName, setEntryName] = useState("");
  const [umaId, setUmaId] = useState("");
  const [teamName, setTeamName] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [regError, setRegError] = useState<string | null>(null);
  const [regSuccess, setRegSuccess] = useState<string | null>(null);

  useEffect(() => {
    if (principal?.user.uma_id && !umaId) {
      setUmaId(principal.user.uma_id);
    }
  }, [principal, umaId]);

  const loadTournament = useCallback(async () => {
    if (!slug) return;
    setError(null);
    try {
      const [pubData, compData, annData] = await Promise.all([
        getPublicTournamentBySlug(slug),
        getPublicCompetition(slug).catch(() => null),
        listPublicAnnouncements(slug).catch(() => [] as TournamentAnnouncement[]),
      ]);
      setTournament(pubData.tournament);
      setParticipants(pubData.participants);
      setComp(compData);
      setAnnouncements(annData);
      if (principal && pubData.tournament.id) {
        const acc = await resolveMyTournamentAccess(pubData.tournament.id).catch(() => null);
        setAccess(acc);
      } else {
        setAccess(null);
      }
    } catch (err) {
      setError(
        err instanceof Error
          ? err.message
          : "Tournament not found or not published.",
      );
    } finally {
      setLoading(false);
    }
  }, [slug, principal]);

  useEffect(() => {
    setLoading(true);
    void loadTournament();
  }, [loadTournament]);

  useEffect(() => {
    if (!slug) return;
    return subscribeTournamentWS(
      slug,
      (evtType) => {
        if (evtType === "announcement.created") {
          pushToast({
            title: "Official Announcement",
            description: "The tournament organizer posted a new announcement.",
            variant: "info",
          });
        } else if (evtType === "result.verified") {
          pushToast({
            title: "Official Result Verified",
            description: "Standings and bracket have been updated.",
            variant: "success",
          });
        }
        void loadTournament();
      },
      setWsLive,
    );
  }, [slug, loadTournament, pushToast]);

  async function handleRegister(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!tournament) return;
    setSubmitting(true);
    setRegError(null);
    setRegSuccess(null);

    try {
      const reg = await registerForTournament(tournament.id, {
        entry_display_name: entryName || principal?.user.display_name || "",
        uma_id: umaId.trim() || principal?.user.uma_id || "",
        team_name: tournament.competition_mode === "team" ? teamName : undefined,
      });
      setRegSuccess(
        reg.status === "confirmed"
          ? "Registration confirmed! You are listed as an active participant."
          : "Registration submitted (awaiting payment). Open My Portal to submit your manual payment proof.",
      );
      await loadTournament();
    } catch (err) {
      setRegError(err instanceof Error ? err.message : "Registration failed.");
    } finally {
      setSubmitting(false);
    }
  }

  const rounds = Array.from(
    new Set((comp?.matches ?? []).map((m) => m.round_number)),
  ).sort((a, b) => a - b);

  return (
    <AppShell
      breadcrumbs={[
        { label: "Tournaments", href: "/" },
        { label: tournament?.title ?? slug },
      ]}
      title={tournament?.title ?? "Tournament Detail"}
      subtitle={
        tournament
          ? `${tournament.organization_name} · ${tournament.competition_mode} · ${tournament.format_type.replace(/_/g, " ")}`
          : "Loading tournament details..."
      }
      headerActions={
        tournament ? (
          <>
            {wsLive ? (
              <Badge
                variant="outline"
                className="gap-1.5 border-emerald-500/40 bg-emerald-500/10 text-emerald-300"
              >
                <span className="size-1.5 rounded-full bg-emerald-400 animate-pulse" />
                Live
              </Badge>
            ) : null}
            {tournament.draft_mode !== "none" ? (
              <Button
                variant="outline"
                size="sm"
                render={<Link href={`/t/${tournament.slug}/draft`} />}
              >
                <SparklesIcon data-icon="inline-start" aria-hidden="true" />
                Draft Room
              </Button>
            ) : null}
            {access?.is_organizer ? (
              <Button
                variant="outline"
                size="sm"
                render={<Link href={`/overlay/${tournament.slug}`} />}
              >
                <RadioIcon data-icon="inline-start" aria-hidden="true" />
                OBS Overlay
              </Button>
            ) : null}
          </>
        ) : null
      }
    >
      {loading ? (
        <Card>
          <CardHeader>
            <Skeleton className="h-6 w-56" />
            <Skeleton className="h-4 w-80" />
          </CardHeader>
          <CardContent className="flex flex-col gap-3">
            <Skeleton className="h-20 w-full" />
          </CardContent>
        </Card>
      ) : error || !tournament ? (
        <Alert variant="destructive">
          <AlertCircleIcon aria-hidden="true" />
          <AlertTitle>Tournament unavailable</AlertTitle>
          <AlertDescription>{error || "Tournament not found."}</AlertDescription>
        </Alert>
      ) : (
        <div className="flex flex-col gap-5">
          {/* Official Tournament Schedule & Prize Strip */}
          {tournament.starts_at ||
          tournament.registration_closes_at ||
          tournament.draft_starts_at ||
          tournament.prize_pool ? (
            <div className="flex flex-wrap items-center gap-2 rounded-xl border border-emerald-500/20 bg-emerald-500/5 px-4 py-3">
              {tournament.prize_pool ? (
                <Badge className="gap-1.5 border border-amber-500/40 bg-amber-500/20 text-amber-200">
                  <AwardIcon className="size-3.5" aria-hidden="true" />
                  Prize Pool: {tournament.prize_pool}
                </Badge>
              ) : null}
              <CountdownBadge
                targetIso={tournament.registration_closes_at}
                label="Reg Closes"
                expiredLabel="Closed"
              />
              <CountdownBadge
                targetIso={tournament.check_in_starts_at}
                label="Check-In"
                expiredLabel="Open / Passed"
              />
              <CountdownBadge
                targetIso={tournament.draft_starts_at}
                label="Draft Starts"
                expiredLabel="Live / Passed"
              />
              <CountdownBadge
                targetIso={tournament.starts_at}
                label="Race Day"
                expiredLabel="LIVE"
              />
            </div>
          ) : null}

          {/* Pinned Official Announcements */}
          {announcements.filter((a) => a.is_pinned).length > 0 ? (
            <div className="flex flex-col gap-2">
              {announcements
                .filter((a) => a.is_pinned)
                .slice(0, 2)
                .map((ann) => (
                  <Alert
                    key={ann.id}
                    variant={ann.severity === "urgent" ? "destructive" : "default"}
                  >
                    <MegaphoneIcon aria-hidden="true" />
                    <AlertTitle className="flex items-center gap-2">
                      <span>{ann.title}</span>
                      <Badge variant="outline" className="text-[10px] uppercase">
                        {ann.severity}
                      </Badge>
                    </AlertTitle>
                    <AlertDescription>
                      <RichTextContent content={ann.body} className="mt-1" />
                    </AlertDescription>
                  </Alert>
                ))}
            </div>
          ) : null}

          <Tabs defaultValue="overview">
          <TabsList className="flex h-auto flex-wrap justify-start gap-1">
            <TabsTrigger value="overview">Overview &amp; Register</TabsTrigger>
            <TabsTrigger value="bracket">
              Bracket &amp; Schedule ({comp?.matches.length ?? 0})
            </TabsTrigger>
            <TabsTrigger value="standings">
              Live Standings ({comp?.individual_standings.length ?? 0})
            </TabsTrigger>
            {tournament.draft_mode !== "none" ? (
              <TabsTrigger value="draft">
                UmaDrafter ({comp?.draft_picks.length ?? 0})
              </TabsTrigger>
            ) : null}
            <TabsTrigger value="announcements">
              Announcements ({announcements.length})
            </TabsTrigger>
          </TabsList>

          <TabsContent value="overview" className="mt-4">
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-[1fr_360px]">
              <div className="flex flex-col gap-6">
                <Card>
                  <CardHeader>
                    <CardTitle>Competition Overview</CardTitle>
                    <CardDescription>
                      Public rules and confirmed slot capacity
                    </CardDescription>
                  </CardHeader>
                  <CardContent className="flex flex-col gap-4 text-sm">
                    <p className="text-muted-foreground">
                      {tournament.description || "No description provided."}
                    </p>
                    {tournament.rules_summary ? (
                      <div className="rounded-lg border bg-muted/20 p-3.5 text-xs leading-relaxed">
                        <div className="mb-1 font-semibold text-foreground">
                          Official Tournament Rules
                        </div>
                        <p className="whitespace-pre-line text-muted-foreground">
                          {tournament.rules_summary}
                        </p>
                      </div>
                    ) : null}
                    <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                      <div className="flex flex-col gap-1 rounded-lg border p-3">
                        <span className="text-xs text-muted-foreground">Status</span>
                        <Badge>{tournament.status.replace(/_/g, " ")}</Badge>
                      </div>
                      <div className="flex flex-col gap-1 rounded-lg border p-3">
                        <span className="text-xs text-muted-foreground">Mode</span>
                        <span className="font-medium capitalize">
                          {tournament.competition_mode}
                        </span>
                      </div>
                      <div className="flex flex-col gap-1 rounded-lg border p-3">
                        <span className="text-xs text-muted-foreground">Draft</span>
                        <span className="font-medium capitalize">
                          {tournament.draft_mode.replace(/_/g, " ")}
                        </span>
                      </div>
                      <div className="flex flex-col gap-1 rounded-lg border p-3">
                        <span className="text-xs text-muted-foreground">Entry Fee</span>
                        <span className="font-mono font-medium tabular-nums">
                          {tournament.registration_type === "paid"
                            ? `${tournament.entry_fee_currency} ${tournament.entry_fee_amount.toLocaleString()}`
                            : "Free"}
                        </span>
                      </div>
                    </div>
                  </CardContent>
                </Card>

                <Card>
                  <CardHeader>
                    <CardTitle>
                      Confirmed Participants ({participants.length}/
                      {tournament.max_participants})
                    </CardTitle>
                    <CardDescription>
                      Official confirmed racers competing in this tournament.
                    </CardDescription>
                  </CardHeader>
                  <CardContent>
                    {participants.length === 0 ? (
                      <Empty>
                        <EmptyHeader>
                          <EmptyMedia variant="icon">
                            <UsersIcon aria-hidden="true" />
                          </EmptyMedia>
                          <EmptyTitle>No confirmed participants yet</EmptyTitle>
                          <EmptyDescription>
                            Confirmed entrants will appear here automatically.
                          </EmptyDescription>
                        </EmptyHeader>
                      </Empty>
                    ) : (
                      <Table>
                        <TableHeader>
                          <TableRow>
                            <TableHead>Seed</TableHead>
                            <TableHead>Participant</TableHead>
                            {tournament.competition_mode === "team" ? (
                              <TableHead>Team</TableHead>
                            ) : null}
                            <TableHead className="text-right">Status</TableHead>
                          </TableRow>
                        </TableHeader>
                        <TableBody>
                          {participants.map((p) => (
                            <TableRow key={p.id}>
                              <TableCell className="font-mono text-xs tabular-nums">
                                {p.seed_number ? `#${p.seed_number}` : "—"}
                              </TableCell>
                              <TableCell className="font-medium">
                                {p.display_name}
                              </TableCell>
                              {tournament.competition_mode === "team" ? (
                                <TableCell>{p.team_name || "—"}</TableCell>
                              ) : null}
                              <TableCell className="text-right">
                                <Badge variant="outline">{p.status}</Badge>
                              </TableCell>
                            </TableRow>
                          ))}
                        </TableBody>
                      </Table>
                    )}
                  </CardContent>
                </Card>
              </div>

              <Card className="h-fit">
                <CardHeader>
                  <CardTitle>Player Registration</CardTitle>
                  <CardDescription>
                    {tournament.registration_type === "paid"
                      ? "Paid entry requires manual proof submission and Finance verification."
                      : "Free entry confirms immediately while slots remain."}
                  </CardDescription>
                </CardHeader>
                <CardContent className="flex flex-col gap-4">
                  {tournament.status !== "registration_open" ? (
                    <Alert>
                      <AlertCircleIcon aria-hidden="true" />
                      <AlertTitle>Registration is not open</AlertTitle>
                      <AlertDescription>
                        Current status:{" "}
                        <span className="font-mono">{tournament.status}</span>.
                      </AlertDescription>
                    </Alert>
                  ) : !principal ? (
                    <div className="flex flex-col gap-3">
                      <p className="text-sm text-muted-foreground">
                        Sign in to register for this tournament.
                      </p>
                      <Button render={<Link href="/auth/login" />}>
                        <LogInIcon data-icon="inline-start" aria-hidden="true" />
                        Sign in to register
                      </Button>
                    </div>
                  ) : (
                    <form onSubmit={handleRegister} className="flex flex-col gap-4">
                      {regError ? (
                        <Alert variant="destructive">
                          <AlertCircleIcon aria-hidden="true" />
                          <AlertTitle>Registration failed</AlertTitle>
                          <AlertDescription>{regError}</AlertDescription>
                        </Alert>
                      ) : null}
                      {regSuccess ? (
                        <Alert>
                          <CheckCircle2Icon aria-hidden="true" />
                          <AlertTitle>Registered</AlertTitle>
                          <AlertDescription>{regSuccess}</AlertDescription>
                        </Alert>
                      ) : null}

                      <FieldGroup>
                        <Field>
                          <FieldLabel htmlFor="entry-name">
                            Trainer / Display name
                          </FieldLabel>
                          <Input
                            id="entry-name"
                            value={entryName}
                            onChange={(e) => setEntryName(e.target.value)}
                            placeholder={principal.user.display_name}
                          />
                          <FieldDescription>
                            Leave blank to use your account display name.
                          </FieldDescription>
                        </Field>

                        <Field>
                          <FieldLabel htmlFor="uma-id">
                            ID Uma (Trainer ID)
                          </FieldLabel>
                          <Input
                            id="uma-id"
                            required
                            value={umaId}
                            onChange={(e) => setUmaId(e.target.value)}
                            placeholder="123456789"
                            className="font-mono"
                          />
                          <FieldDescription>
                            Your in-game Uma Musume Trainer ID (used for lobby
                            invites &amp; player export).
                          </FieldDescription>
                        </Field>

                        {tournament.competition_mode === "team" ? (
                          <Field>
                            <FieldLabel htmlFor="team-name">Team name</FieldLabel>
                            <Input
                              id="team-name"
                              required
                              value={teamName}
                              onChange={(e) => setTeamName(e.target.value)}
                              placeholder="Team Spica"
                            />
                          </Field>
                        ) : null}
                      </FieldGroup>

                      <Button type="submit" disabled={submitting} className="w-full">
                        {submitting ? (
                          <Spinner data-icon="inline-start" />
                        ) : (
                          <TicketIcon data-icon="inline-start" aria-hidden="true" />
                        )}
                        {submitting ? "Submitting..." : "Register now"}
                      </Button>

                      <Button
                        variant="outline"
                        size="sm"
                        render={<Link href="/app" />}
                      >
                        Go to My Portal
                      </Button>
                    </form>
                  )}
                </CardContent>
              </Card>
            </div>
          </TabsContent>

          <TabsContent value="bracket" className="mt-4">
            {rounds.length === 0 ? (
              <Empty className="border">
                <EmptyHeader>
                  <EmptyMedia variant="icon">
                    <TrophyIcon aria-hidden="true" />
                  </EmptyMedia>
                  <EmptyTitle>Bracket not generated yet</EmptyTitle>
                  <EmptyDescription>
                    Matches and races will appear here once the organizer
                    generates the competition stage.
                  </EmptyDescription>
                </EmptyHeader>
              </Empty>
            ) : (
              <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
                {rounds.map((round) => (
                  <div key={round} className="flex flex-col gap-3">
                    <h3 className="text-xs font-semibold tracking-wider text-muted-foreground uppercase">
                      Round {round}
                    </h3>
                    {(comp?.matches ?? [])
                      .filter((m) => m.round_number === round)
                      .map((m) => (
                        <Card key={m.id}>
                          <CardHeader>
                            <CardTitle className="text-sm">{m.title}</CardTitle>
                            <CardDescription className="flex flex-wrap items-center gap-2">
                              <span>
                                {m.races.length} race{m.races.length > 1 ? "s" : ""} ·{" "}
                                {m.status}
                              </span>
                              {m.scheduled_at ? (
                                <span className="inline-flex items-center gap-1 font-mono text-[11px] text-cyan-300">
                                  <CalendarIcon className="size-3" aria-hidden="true" />
                                  {new Date(m.scheduled_at).toLocaleString()}
                                </span>
                              ) : null}
                            </CardDescription>
                          </CardHeader>
                          <CardContent className="flex flex-col gap-3 text-sm">
                            <div className="flex flex-col gap-1.5">
                              {m.participants.length === 0 ? (
                                <span className="text-xs text-muted-foreground">
                                  TBD
                                </span>
                              ) : (
                                m.participants.map((mp) => (
                                  <div
                                    key={mp.participant_id}
                                    className="flex items-center justify-between rounded-md border px-2.5 py-1.5"
                                  >
                                    <span className="font-medium">
                                      {mp.display_name}
                                    </span>
                                    {m.winner_participant_id === mp.participant_id ? (
                                      <Badge>Winner</Badge>
                                    ) : null}
                                  </div>
                                ))
                              )}
                            </div>

                            {m.races.length > 0 ? (
                              <div className="flex flex-col gap-1 border-t pt-2 text-xs text-muted-foreground">
                                {m.races.map((r) => (
                                  <div
                                    key={r.id}
                                    className="flex items-center justify-between gap-2"
                                  >
                                    <span className="truncate">
                                      R{r.race_number}: {r.track_name}{" "}
                                      {r.distance_meters}m ({r.surface})
                                    </span>
                                    <Badge variant="outline">{r.status}</Badge>
                                  </div>
                                ))}
                              </div>
                            ) : null}
                          </CardContent>
                        </Card>
                      ))}
                  </div>
                ))}
              </div>
            )}
          </TabsContent>

          <TabsContent value="standings" className="mt-4">
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
              <Card>
                <CardHeader>
                  <CardTitle>Individual Standings (Verified)</CardTitle>
                  <CardDescription>
                    Only verified official race results contribute to standings.
                  </CardDescription>
                </CardHeader>
                <CardContent>
                  {(comp?.individual_standings.length ?? 0) === 0 ? (
                    <Empty>
                      <EmptyHeader>
                        <EmptyTitle>No verified results yet</EmptyTitle>
                        <EmptyDescription>
                          Rankings update automatically once Result Verifiers
                          approve race results.
                        </EmptyDescription>
                      </EmptyHeader>
                    </Empty>
                  ) : (
                    <Table>
                      <TableHeader>
                        <TableRow>
                          <TableHead>Rank</TableHead>
                          <TableHead>Racer</TableHead>
                          <TableHead className="text-right">1st</TableHead>
                          <TableHead className="text-right">Races</TableHead>
                          <TableHead className="text-right">Points</TableHead>
                        </TableRow>
                      </TableHeader>
                      <TableBody>
                        {comp?.individual_standings.map((row) => (
                          <TableRow key={row.participant_id ?? row.display_name}>
                            <TableCell className="font-mono font-semibold tabular-nums">
                              #{row.rank}
                              {row.is_unresolved_tie ? " (Tie)" : ""}
                            </TableCell>
                            <TableCell className="font-medium">
                              {row.display_name}
                            </TableCell>
                            <TableCell className="text-right font-mono tabular-nums">
                              {row.first_places}
                            </TableCell>
                            <TableCell className="text-right font-mono tabular-nums">
                              {row.races_counted}
                            </TableCell>
                            <TableCell className="text-right font-mono font-semibold text-emerald-400 tabular-nums">
                              {row.total_points.toFixed(2)}
                            </TableCell>
                          </TableRow>
                        ))}
                      </TableBody>
                    </Table>
                  )}
                </CardContent>
              </Card>

              {tournament.competition_mode === "team" ||
              (comp?.team_standings.length ?? 0) > 0 ? (
                <Card>
                  <CardHeader>
                    <CardTitle>Team Standings (Verified)</CardTitle>
                    <CardDescription>
                      Aggregated from verified team member scores (All Members /
                      Top N policy).
                    </CardDescription>
                  </CardHeader>
                  <CardContent>
                    {(comp?.team_standings.length ?? 0) === 0 ? (
                      <Empty>
                        <EmptyHeader>
                          <EmptyTitle>No team scores yet</EmptyTitle>
                        </EmptyHeader>
                      </Empty>
                    ) : (
                      <Table>
                        <TableHeader>
                          <TableRow>
                            <TableHead>Rank</TableHead>
                            <TableHead>Team</TableHead>
                            <TableHead className="text-right">1st</TableHead>
                            <TableHead className="text-right">Points</TableHead>
                          </TableRow>
                        </TableHeader>
                        <TableBody>
                          {comp?.team_standings.map((row) => (
                            <TableRow key={row.team_id ?? row.display_name}>
                              <TableCell className="font-mono font-semibold tabular-nums">
                                #{row.rank}
                              </TableCell>
                              <TableCell className="font-medium">
                                {row.display_name}
                              </TableCell>
                              <TableCell className="text-right font-mono tabular-nums">
                                {row.first_places}
                              </TableCell>
                              <TableCell className="text-right font-mono font-semibold text-emerald-400 tabular-nums">
                                {row.total_points.toFixed(2)}
                              </TableCell>
                            </TableRow>
                          ))}
                        </TableBody>
                      </Table>
                    )}
                  </CardContent>
                </Card>
              ) : null}
            </div>
          </TabsContent>

          {tournament.draft_mode !== "none" ? (
            <TabsContent value="draft" className="mt-4">
              <UmaDrafterBoard
                tournamentId={tournament.id}
                tournamentSlug={tournament.slug}
                orgId={access?.organization_id}
                draftMode={tournament.draft_mode}
                draftSession={comp?.draft_session}
                draftPicks={comp?.draft_picks ?? []}
                myParticipantId={
                  access?.my_participant_id ||
                  (principal
                    ? participants.find((p) => p.user_id === principal.user.id)
                        ?.id
                    : undefined)
                }
                myUserId={principal?.user.id}
                isOrganizer={Boolean(access?.is_organizer)}
                onMutated={loadTournament}
              />
            </TabsContent>
          ) : null}

          <TabsContent value="announcements" className="mt-4">
            <Card>
              <CardHeader>
                <CardTitle>Official Tournament Announcements</CardTitle>
                <CardDescription>
                  Live official notices, schedule updates, and match calls from
                  tournament organizers.
                </CardDescription>
              </CardHeader>
              <CardContent className="flex flex-col gap-3">
                {announcements.length === 0 ? (
                  <Empty>
                    <EmptyHeader>
                      <EmptyMedia variant="icon">
                        <MegaphoneIcon aria-hidden="true" />
                      </EmptyMedia>
                      <EmptyTitle>No announcements yet</EmptyTitle>
                      <EmptyDescription>
                        Official notices from the organizer will appear here in
                        real time.
                      </EmptyDescription>
                    </EmptyHeader>
                  </Empty>
                ) : (
                  announcements.map((a) => (
                    <div
                      key={a.id}
                      className="flex flex-col gap-1.5 rounded-xl border p-4"
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="flex items-center gap-2">
                          <span className="font-semibold">{a.title}</span>
                          <Badge variant="outline" className="text-[10px] uppercase">
                            {a.severity}
                          </Badge>
                          {a.is_pinned ? <Badge>Pinned</Badge> : null}
                        </div>
                        <span className="font-mono text-xs text-muted-foreground">
                          {new Date(a.created_at).toLocaleString()}
                        </span>
                      </div>
                      <RichTextContent content={a.body} className="mt-1" />
                      {a.created_by_name ? (
                        <span className="text-xs text-muted-foreground">
                          Posted by {a.created_by_name}
                        </span>
                      ) : null}
                    </div>
                  ))
                )}
              </CardContent>
            </Card>
          </TabsContent>
        </Tabs>
        </div>
      )}
    </AppShell>
  );
}
