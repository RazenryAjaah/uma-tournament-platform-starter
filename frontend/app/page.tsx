import Link from "next/link";
import {
  ArrowRightIcon,
  AwardIcon,
  CalendarIcon,
  CheckCircle2Icon,
  ClipboardCheckIcon,
  HelpCircleIcon,
  SparklesIcon,
  TicketIcon,
  TrophyIcon,
  UserCheckIcon,
} from "lucide-react";

import { DiscordIcon } from "@/components/common/DiscordIcon";
import { AppShell } from "@/components/layout/AppShell";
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
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui/empty";
import { getPublicDiscordBotStatus } from "@/lib/api/discord";
import {
  listPublicTournaments,
  type PublicTournament,
} from "@/lib/api/tournaments";

export const dynamic = "force-dynamic";

const STATUS_LABELS: Record<string, string> = {
  published: "Segera Dibuka",
  registration_open: "Pendaftaran Dibuka",
  registration_closed: "Pendaftaran Ditutup",
  check_in: "Check-In Dibuka",
  draft_phase: "Fase Draft",
  in_progress: "Sedang Berlangsung",
  completed: "Selesai",
};

function formatMode(mode: string): string {
  return mode === "team" ? "Tim" : "Individu";
}

function formatStageType(value: string): string {
  return value.replace(/_/g, " ");
}

function formatStartDate(iso?: string): string | null {
  if (!iso) return null;
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return null;
  return d.toLocaleDateString("id-ID", {
    day: "numeric",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export default async function HomePage() {
  const [publicTournamentsRes, discordStatus] = await Promise.all([
    listPublicTournaments(1, 24).catch(() => ({
      data: [] as PublicTournament[],
    })),
    getPublicDiscordBotStatus().catch(() => null),
  ]);

  const tournaments = publicTournamentsRes.data;
  const openCount = tournaments.filter(
    (t) => t.status === "registration_open",
  ).length;
  const activeCount = tournaments.filter((t) =>
    ["check_in", "draft_phase", "in_progress"].includes(t.status),
  ).length;
  const totalConfirmed = tournaments.reduce(
    (sum, t) => sum + t.confirmed_count,
    0,
  );
  const discordInviteUrl = (discordStatus?.server_invite_url ?? "").trim();
  const discordServerName =
    (discordStatus?.server_name ?? "Discord Server").trim() || "Discord Server";

  return (
    <AppShell>
      {/* Minimalist Esports Hero — Focused Strictly on Tournament Registration */}
      <section className="relative overflow-hidden rounded-2xl border border-border/80 bg-gradient-to-br from-slate-950 via-emerald-950/25 to-slate-950 px-5 py-8 sm:px-8 sm:py-11 lg:px-10">
        <div
          aria-hidden="true"
          className="pointer-events-none absolute -top-24 -right-24 size-72 rounded-full bg-emerald-500/10 blur-3xl"
        />
        <div
          aria-hidden="true"
          className="pointer-events-none absolute -bottom-28 -left-20 size-72 rounded-full bg-cyan-500/10 blur-3xl"
        />

        <div className="relative flex flex-col gap-8 lg:flex-row lg:items-end lg:justify-between">
          <div className="flex max-w-2xl flex-col gap-4">
            <div className="inline-flex w-fit items-center gap-2 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-3 py-1 text-xs font-medium text-emerald-300">
              <SparklesIcon className="size-3.5" aria-hidden="true" />
              Portal Resmi Pendaftaran Turnamen Uma Musume
            </div>

            <h1 className="text-3xl font-bold tracking-tight text-balance sm:text-4xl lg:text-5xl">
              Daftar &amp; Ikuti Turnamen{" "}
              <span className="bg-gradient-to-r from-emerald-300 via-teal-200 to-cyan-300 bg-clip-text text-transparent">
                OWI Uma Musume
              </span>
            </h1>

            <p className="text-sm leading-relaxed text-muted-foreground sm:text-base">
              Pilih turnamen gratis maupun berbayar yang sedang dibuka,
              daftarkan ID Uma kamu, pantau jadwal race resmi, dan berkompetisi
              bersama komunitas Trainer.
            </p>

            <div className="flex flex-wrap items-center gap-3 pt-1">
              <Button size="lg" render={<a href="#tournaments" />}>
                <TrophyIcon data-icon="inline-start" aria-hidden="true" />
                Lihat Turnamen
              </Button>
              <Button variant="outline" size="lg" render={<Link href="/app" />}>
                <TicketIcon data-icon="inline-start" aria-hidden="true" />
                Portal Peserta
              </Button>
              {discordInviteUrl ? (
                <a
                  href={discordInviteUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="inline-flex h-10 items-center gap-2 rounded-lg border border-[#5865F2]/45 bg-[#5865F2]/15 px-4 text-sm font-medium text-indigo-200 transition-colors hover:bg-[#5865F2]/25 hover:text-white"
                >
                  <DiscordIcon className="size-4 text-[#7984F5]" />
                  Gabung {discordServerName}
                </a>
              ) : null}
            </div>
          </div>

          {/* Clean Live Competition Counters */}
          <div className="grid grid-cols-3 gap-2.5 sm:gap-3.5 lg:min-w-80">
            <div className="flex flex-col gap-1 rounded-xl border border-border/70 bg-card/70 px-3.5 py-3 backdrop-blur-sm">
              <span className="text-[11px] font-medium text-muted-foreground">
                Buka Daftar
              </span>
              <span className="font-mono text-2xl font-bold text-emerald-400 tabular-nums">
                {openCount}
              </span>
            </div>
            <div className="flex flex-col gap-1 rounded-xl border border-border/70 bg-card/70 px-3.5 py-3 backdrop-blur-sm">
              <span className="text-[11px] font-medium text-muted-foreground">
                Berlangsung
              </span>
              <span className="font-mono text-2xl font-bold text-cyan-300 tabular-nums">
                {activeCount}
              </span>
            </div>
            <div className="flex flex-col gap-1 rounded-xl border border-border/70 bg-card/70 px-3.5 py-3 backdrop-blur-sm">
              <span className="text-[11px] font-medium text-muted-foreground">
                Peserta Aktif
              </span>
              <span className="font-mono text-2xl font-bold tabular-nums">
                {totalConfirmed}
              </span>
            </div>
          </div>
        </div>
      </section>

      {/* Primary Section: Open & Active Tournaments */}
      <section id="tournaments" className="flex flex-col gap-4">
        <div className="flex flex-wrap items-end justify-between gap-2">
          <div className="flex flex-col gap-0.5">
            <h2 className="text-xl font-semibold tracking-tight sm:text-2xl">
              Turnamen Tersedia
            </h2>
            <p className="text-sm text-muted-foreground">
              {openCount > 0
                ? `${openCount} turnamen sedang membuka pendaftaran peserta.`
                : "Pantau daftar turnamen resmi, jadwal check-in, dan klasemen terbaru."}
            </p>
          </div>
          <Badge variant="secondary" className="font-mono">
            {tournaments.length} Turnamen
          </Badge>
        </div>

        {tournaments.length === 0 ? (
          <Empty className="border bg-card/40">
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <TrophyIcon aria-hidden="true" />
              </EmptyMedia>
              <EmptyTitle>Belum ada turnamen yang dibuka saat ini</EmptyTitle>
              <EmptyDescription>
                Turnamen Uma Musume berikutnya akan muncul otomatis di sini saat
                panitia membuka pendaftaran. Kamu tetap bisa menyiapkan profil
                dan ID Uma terlebih dahulu di Portal Peserta.
              </EmptyDescription>
            </EmptyHeader>
            <EmptyContent>
              <div className="flex flex-wrap items-center justify-center gap-2">
                <Button render={<Link href="/app" />}>
                  <TicketIcon data-icon="inline-start" aria-hidden="true" />
                  Siapkan Profil Trainer
                </Button>
                {discordInviteUrl ? (
                  <a
                    href={discordInviteUrl}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="inline-flex h-9 items-center gap-2 rounded-lg border border-[#5865F2]/40 bg-[#5865F2]/15 px-3.5 text-sm font-medium text-indigo-200 hover:bg-[#5865F2]/25"
                  >
                    <DiscordIcon className="size-4 text-[#7984F5]" />
                    Info di Discord
                  </a>
                ) : null}
              </div>
            </EmptyContent>
          </Empty>
        ) : (
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
            {tournaments.map((t) => {
              const fillPct = Math.min(
                100,
                Math.round(
                  (t.confirmed_count / Math.max(1, t.max_participants)) * 100,
                ),
              );
              const isOpen = t.status === "registration_open";
              const isLive = ["check_in", "draft_phase", "in_progress"].includes(
                t.status,
              );
              const startText = formatStartDate(t.starts_at);

              return (
                <Card
                  key={t.id}
                  className="group justify-between border-border/80 bg-card/70 transition-all hover:border-emerald-500/40 hover:bg-card"
                >
                  <CardHeader>
                    <CardTitle className="truncate text-base">
                      {t.title}
                    </CardTitle>
                    <CardDescription className="truncate">
                      Diselenggarakan oleh {t.organization_name}
                    </CardDescription>
                    <CardAction>
                      <Badge
                        variant={isOpen || isLive ? "default" : "secondary"}
                        className={
                          isOpen
                            ? "border-emerald-500/40 bg-emerald-500/15 text-emerald-300"
                            : isLive
                              ? "border-cyan-500/40 bg-cyan-500/15 text-cyan-200"
                              : ""
                        }
                      >
                        {STATUS_LABELS[t.status] ?? formatStageType(t.status)}
                      </Badge>
                    </CardAction>
                  </CardHeader>

                  <CardContent className="flex flex-col gap-3.5 text-sm">
                    <p className="line-clamp-2 text-muted-foreground">
                      {t.description ||
                        "Kompetisi resmi Uma Musume. Daftar sekarang untuk mengamankan slot pertandingan."}
                    </p>

                    {t.prize_pool ? (
                      <div className="flex items-center gap-2 rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-1.5 text-xs font-medium text-amber-200">
                        <AwardIcon
                          className="size-3.5 shrink-0 text-amber-300"
                          aria-hidden="true"
                        />
                        <span className="truncate">
                          Hadiah: {t.prize_pool}
                        </span>
                      </div>
                    ) : null}

                    <div className="flex flex-wrap gap-1.5">
                      <Badge variant="outline">
                        {formatMode(t.competition_mode)}
                      </Badge>
                      <Badge variant="outline" className="capitalize">
                        {formatStageType(t.format_type)}
                      </Badge>
                      <Badge
                        variant="outline"
                        className={
                          t.registration_type === "free"
                            ? "border-emerald-500/30 text-emerald-300"
                            : ""
                        }
                      >
                        {t.registration_type === "paid"
                          ? `${t.entry_fee_currency} ${t.entry_fee_amount.toLocaleString()}`
                          : "Gratis"}
                      </Badge>
                    </div>

                    {startText ? (
                      <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
                        <CalendarIcon className="size-3.5 shrink-0" />
                        <span>Mulai: {startText}</span>
                      </div>
                    ) : null}

                    <div className="flex flex-col gap-1.5 pt-0.5">
                      <div className="flex items-center justify-between text-xs text-muted-foreground">
                        <span>Slot Peserta</span>
                        <span className="font-mono font-medium text-foreground tabular-nums">
                          {t.confirmed_count} / {t.max_participants}
                        </span>
                      </div>
                      <div className="h-1.5 w-full overflow-hidden rounded-full bg-muted">
                        <div
                          className="h-full rounded-full bg-gradient-to-r from-emerald-400 to-cyan-400 transition-all"
                          style={{ width: `${fillPct}%` }}
                        />
                      </div>
                    </div>
                  </CardContent>

                  <CardFooter>
                    <Button
                      size="sm"
                      variant={isOpen ? "default" : "outline"}
                      className="w-full"
                      render={<Link href={`/t/${t.slug}`} />}
                    >
                      {isOpen ? "Daftar Sekarang" : "Lihat Detail Turnamen"}
                      <ArrowRightIcon
                        data-icon="inline-end"
                        aria-hidden="true"
                      />
                    </Button>
                  </CardFooter>
                </Card>
              );
            })}
          </div>
        )}
      </section>

      {/* How To Join — 3 Simple Steps for Players */}
      <section className="flex flex-col gap-4 pt-2">
        <div className="flex flex-col gap-0.5">
          <h2 className="text-lg font-semibold tracking-tight sm:text-xl">
            Cara Mendaftar Turnamen
          </h2>
          <p className="text-sm text-muted-foreground">
            Tiga langkah cepat untuk mengamankan slot pertandingan kamu.
          </p>
        </div>

        <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
          <Card className="border-border/70 bg-card/50">
            <CardHeader>
              <div className="mb-1 flex items-center justify-between">
                <span className="flex size-8 items-center justify-center rounded-lg bg-emerald-500/15 text-emerald-300">
                  <UserCheckIcon className="size-4" aria-hidden="true" />
                </span>
                <span className="font-mono text-xs text-muted-foreground">
                  01
                </span>
              </div>
              <CardTitle className="text-sm">
                Masuk &amp; Lengkapi ID Uma
              </CardTitle>
              <CardDescription>
                Login dengan akun Discord atau email, lalu simpan Nama Trainer
                dan ID Uma in-game kamu agar pendaftaran lebih cepat.
              </CardDescription>
            </CardHeader>
          </Card>

          <Card className="border-border/70 bg-card/50">
            <CardHeader>
              <div className="mb-1 flex items-center justify-between">
                <span className="flex size-8 items-center justify-center rounded-lg bg-cyan-500/15 text-cyan-300">
                  <ClipboardCheckIcon className="size-4" aria-hidden="true" />
                </span>
                <span className="font-mono text-xs text-muted-foreground">
                  02
                </span>
              </div>
              <CardTitle className="text-sm">
                Pilih Turnamen &amp; Konfirmasi
              </CardTitle>
              <CardDescription>
                Turnamen gratis langsung terkonfirmasi otomatis. Untuk turnamen
                berbayar, selesaikan pembayaran dan tunggu verifikasi panitia.
              </CardDescription>
            </CardHeader>
          </Card>

          <Card className="border-border/70 bg-card/50">
            <CardHeader>
              <div className="mb-1 flex items-center justify-between">
                <span className="flex size-8 items-center justify-center rounded-lg bg-amber-500/15 text-amber-300">
                  <CheckCircle2Icon className="size-4" aria-hidden="true" />
                </span>
                <span className="font-mono text-xs text-muted-foreground">
                  03
                </span>
              </div>
              <CardTitle className="text-sm">
                Check-In &amp; Ikuti Race
              </CardTitle>
              <CardDescription>
                Lakukan Check-In di Portal Peserta saat jadwal dibuka, pantau
                kode room &amp; pengumuman resmi di halaman turnamen atau
                Discord.
              </CardDescription>
            </CardHeader>
          </Card>
        </div>
      </section>

      {/* Participant Guide / Tournament Info */}
      <section className="rounded-2xl border border-border/70 bg-card/40 p-5 sm:p-6">
        <div className="mb-4 flex items-center gap-2">
          <HelpCircleIcon
            className="size-4 text-emerald-400"
            aria-hidden="true"
          />
          <h2 className="text-base font-semibold tracking-tight">
            Informasi Penting untuk Peserta
          </h2>
        </div>
        <div className="grid grid-cols-1 gap-4 text-sm sm:grid-cols-3">
          <div className="flex flex-col gap-1">
            <span className="font-medium text-foreground">
              Siapkan ID Uma Valid
            </span>
            <p className="text-xs leading-relaxed text-muted-foreground">
              Pastikan ID Uma yang didaftarkan sesuai dengan akun game kamu agar
              panitia dapat memverifikasi peserta dan mencatat hasil race dengan
              akurat.
            </p>
          </div>
          <div className="flex flex-col gap-1">
            <span className="font-medium text-foreground">
              Jadwal &amp; Pengumuman Resmi
            </span>
            <p className="text-xs leading-relaxed text-muted-foreground">
              Semua perubahan jadwal, kode room, dan panggilan check-in diumumkan
              langsung melalui halaman turnamen serta bot Discord resmi kami.
            </p>
          </div>
          <div className="flex flex-col gap-1">
            <span className="font-medium text-foreground">
              Fair Play &amp; Verifikasi Hasil
            </span>
            <p className="text-xs leading-relaxed text-muted-foreground">
              Setiap hasil pertandingan diperiksa oleh panitia sebelum masuk ke
              klasemen resmi. Hubungi panitia di server Discord jika ada kendala
              saat hari tanding.
            </p>
          </div>
        </div>
      </section>
    </AppShell>
  );
}
