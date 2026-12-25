"use client";

import Link from "next/link";
import { useParams, useSearchParams } from "next/navigation";
import { Suspense, useCallback, useEffect, useState } from "react";
import { AlertCircleIcon, ArrowLeftIcon, RadioIcon } from "lucide-react";

import { UmaDrafterBoard } from "@/components/draft/UmaDrafterBoard";
import { AppShell } from "@/components/layout/AppShell";
import { useAuth } from "@/components/providers/AuthProvider";
import { useToast } from "@/components/providers/ToastProvider";
import { RaceConditionBanner } from "@/components/tournament/RaceConditionBanner";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import {
  getPublicCompetition,
  subscribeTournamentWS,
  type CompetitionSnapshot,
} from "@/lib/api/competition";
import {
  getPublicTournamentBySlug,
  resolveMyTournamentAccess,
  type PublicParticipant,
  type PublicTournament,
  type TournamentAccess,
} from "@/lib/api/tournaments";

function LiveDraftRoomContent() {
  const params = useParams<{ slug: string }>();
  const searchParams = useSearchParams();
  const slug = params?.slug ?? "";
  const initialMatchId = searchParams.get("match") ?? "";
  const { principal } = useAuth();
  const { pushToast } = useToast();

  const [tournament, setTournament] = useState<PublicTournament | null>(null);
  const [participants, setParticipants] = useState<PublicParticipant[]>([]);
  const [comp, setComp] = useState<CompetitionSnapshot | null>(null);
  const [access, setAccess] = useState<TournamentAccess | null>(null);
  const [wsLive, setWsLive] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const loadData = useCallback(async () => {
    if (!slug) return;
    setError(null);
    try {
      const [pub, snap] = await Promise.all([
        getPublicTournamentBySlug(slug),
        getPublicCompetition(slug).catch(() => null),
      ]);
      setTournament(pub.tournament);
      setParticipants(pub.participants);
      setComp(snap);

      if (principal && pub.tournament.id) {
        const acc = await resolveMyTournamentAccess(pub.tournament.id).catch(
          () => null,
        );
        setAccess(acc);
      } else {
        setAccess(null);
      }
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Failed to load live draft room.",
      );
    } finally {
      setLoading(false);
    }
  }, [slug, principal]);

  useEffect(() => {
    setLoading(true);
    void loadData();
  }, [loadData]);

  useEffect(() => {
    if (!slug) return;
    return subscribeTournamentWS(
      slug,
      (evtType) => {
        if (evtType === "announcement.created") {
          pushToast({
            title: "Official Tournament Announcement",
            description: "New organizer announcement posted.",
            variant: "info",
          });
        }
        void loadData();
      },
      setWsLive,
    );
  }, [slug, loadData, pushToast]);

  const myParticipantId =
    access?.my_participant_id ||
    (principal
      ? participants.find((p) => p.user_id === principal.user.id)?.id
      : undefined);

  return (
    <AppShell
      breadcrumbs={[
        { label: "Tournaments", href: "/" },
        { label: tournament?.title ?? slug, href: `/t/${slug}` },
        { label: "Team Draft Room" },
      ]}
      title={tournament ? `${tournament.title} — Draft Room` : "Live Draft Room"}
      subtitle="Team Draft Pick resmi: Track & Kondisi Race → Pre-Ban Uma → Snake Pick Uma dengan timer sinkron."
      headerActions={
        tournament ? (
          <>
            <Badge variant={wsLive ? "default" : "secondary"}>
              {wsLive ? "Live Sync" : "REST Sync"}
            </Badge>
            <Button
              variant="outline"
              size="sm"
              render={<Link href={`/t/${tournament.slug}`} />}
            >
              <ArrowLeftIcon data-icon="inline-start" aria-hidden="true" />
              Halaman Turnamen
            </Button>
            <Button
              variant="outline"
              size="sm"
              render={<Link href={`/overlay/${tournament.slug}?view=draft`} />}
            >
              <RadioIcon data-icon="inline-start" aria-hidden="true" />
              OBS Draft Overlay
            </Button>
          </>
        ) : null
      }
    >
      {loading ? (
        <Card>
          <CardHeader>
            <Skeleton className="h-6 w-56" />
          </CardHeader>
          <CardContent className="flex flex-col gap-3">
            <Skeleton className="h-32 w-full" />
          </CardContent>
        </Card>
      ) : error || !tournament ? (
        <Alert variant="destructive">
          <AlertCircleIcon aria-hidden="true" />
          <AlertTitle>Draft Room Unavailable</AlertTitle>
          <AlertDescription>{error || "Tournament not found."}</AlertDescription>
        </Alert>
      ) : tournament.competition_mode === "individual" ? (
        <div className="flex flex-col gap-4">
          <Alert>
            <AlertCircleIcon aria-hidden="true" />
            <AlertTitle>Turnamen Individual Tidak Menggunakan Draft Pick</AlertTitle>
            <AlertDescription>
              Pada mode Individual, detail Track dan Kondisi Race sudah ditetapkan langsung oleh
              panitia di bawah ini.
            </AlertDescription>
          </Alert>
          <RaceConditionBanner raceConditions={tournament.race_conditions} />
        </div>
      ) : (
        <UmaDrafterBoard
          tournamentId={tournament.id}
          tournamentSlug={tournament.slug}
          orgId={access?.organization_id}
          draftMode={tournament.draft_mode}
          draftScope={tournament.draft_scope}
          draftSession={comp?.draft_session}
          draftSessions={comp?.draft_sessions ?? []}
          matches={comp?.matches ?? []}
          initialMatchId={initialMatchId}
          draftPicks={comp?.draft_picks ?? []}
          myParticipantId={myParticipantId}
          myUserId={principal?.user.id}
          isOrganizer={Boolean(access?.is_organizer)}
          onMutated={loadData}
        />
      )}
    </AppShell>
  );
}

export default function LiveDraftRoomPage() {
  return (
    <Suspense fallback={<div className="min-h-dvh bg-background" />}>
      <LiveDraftRoomContent />
    </Suspense>
  );
}
