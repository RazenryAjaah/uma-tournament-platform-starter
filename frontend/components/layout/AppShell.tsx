"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import {
  Building2Icon,
  CompassIcon,
  ExternalLinkIcon,
  LogInIcon,
  LogOutIcon,
  MenuIcon,
  TicketIcon,
  TrophyIcon,
  XIcon,
} from "lucide-react";

import { DiscordIcon } from "@/components/common/DiscordIcon";
import { UserAvatar } from "@/components/common/UserAvatar";
import { NotificationBell } from "@/components/layout/NotificationBell";
import { useAuth } from "@/components/providers/AuthProvider";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Separator } from "@/components/ui/separator";
import { getPublicDiscordBotStatus } from "@/lib/api/discord";
import { cn } from "@/lib/utils";

export interface BreadcrumbItem {
  label: string;
  href?: string;
}

export interface AppShellProps {
  breadcrumbs?: BreadcrumbItem[];
  title?: string;
  subtitle?: string;
  headerActions?: ReactNode;
  children: ReactNode;
}

const STAFF_ROLES = new Set([
  "platform_admin",
  "org_owner",
  "org_admin",
  "tournament_admin",
  "organizer",
  "finance",
  "race_operator",
  "result_verifier",
]);

let cachedDiscordCommunity: { url: string; name: string } | null = null;

export function resetDiscordCommunityCache() {
  cachedDiscordCommunity = null;
}

export function AppShell({
  breadcrumbs,
  title,
  subtitle,
  headerActions,
  children,
}: AppShellProps) {
  const pathname = usePathname();
  const router = useRouter();
  const { principal, loading, signOut } = useAuth();
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false);
  const [discordCommunity, setDiscordCommunity] = useState<{
    url: string;
    name: string;
  } | null>(cachedDiscordCommunity);

  useEffect(() => {
    let active = true;
    if (cachedDiscordCommunity) {
      setDiscordCommunity(cachedDiscordCommunity);
      return;
    }
    getPublicDiscordBotStatus()
      .then((st) => {
        if (!active) return;
        const url = (st.server_invite_url ?? "").trim();
        const name = (st.server_name ?? "Discord").trim() || "Discord";
        const val = { url, name };
        cachedDiscordCommunity = val;
        setDiscordCommunity(val);
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, [pathname]);

  useEffect(() => {
    setMobileMenuOpen(false);
  }, [pathname]);

  async function handleLogout() {
    await signOut();
    router.push("/auth/login");
    router.refresh();
  }

  const distinctRoles = Array.from(
    new Set(principal?.roles.map((r) => r.role_code) ?? []),
  );
  const isStaff = distinctRoles.some((r) => STAFF_ROLES.has(r));

  const navItems = [
    { label: "Turnamen", href: "/", icon: CompassIcon },
    { label: "Portal Peserta", href: "/app", icon: TicketIcon },
    ...(isStaff
      ? [{ label: "Staff Console", href: "/organizations", icon: Building2Icon }]
      : []),
  ];

  const hasDiscordInvite = Boolean(discordCommunity?.url);

  return (
    <div className="flex min-h-dvh flex-col bg-background text-foreground">
      <a
        href="#main-content"
        className="sr-only focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus:z-50 focus:rounded-md focus:bg-primary focus:px-3 focus:py-2 focus:text-sm focus:font-medium focus:text-primary-foreground"
      >
        Skip to main content
      </a>

      <header className="sticky top-0 z-30 border-b border-border/70 bg-background/80 backdrop-blur-xl">
        <div className="mx-auto flex h-16 w-full max-w-7xl items-center justify-between gap-3 px-4 lg:px-6">
          {/* Left: Brand + Desktop Navigation */}
          <div className="flex items-center gap-5 lg:gap-7">
            <Link href="/" className="group flex items-center gap-2.5">
              <div className="flex size-8 items-center justify-center rounded-lg bg-gradient-to-br from-emerald-400 via-teal-400 to-cyan-500 text-slate-950 shadow-sm shadow-emerald-500/20 transition-transform group-hover:scale-105">
                <TrophyIcon className="size-4" aria-hidden="true" />
              </div>
              <div className="flex flex-col">
                <span className="text-base font-bold tracking-tight leading-none text-foreground">
                  OWI
                </span>
                <span className="text-[11px] text-muted-foreground leading-tight">
                  Uma Musume Tournaments
                </span>
              </div>
            </Link>

            <nav
              aria-label="Primary navigation"
              className="hidden items-center gap-1 md:flex"
            >
              {navItems.map((item) => {
                const Icon = item.icon;
                const isCurrent =
                  item.href === "/"
                    ? pathname === "/" || pathname.startsWith("/t/")
                    : pathname.startsWith(item.href);
                return (
                  <Link
                    key={item.href}
                    href={item.href}
                    aria-current={isCurrent ? "page" : undefined}
                    className={cn(
                      "flex items-center gap-2 rounded-lg px-3 py-1.5 text-sm font-medium transition-colors",
                      isCurrent
                        ? "bg-emerald-500/15 text-emerald-200 ring-1 ring-emerald-500/30"
                        : "text-muted-foreground hover:bg-accent/60 hover:text-foreground",
                    )}
                  >
                    <Icon className="size-4 shrink-0" aria-hidden="true" />
                    <span>{item.label}</span>
                  </Link>
                );
              })}
            </nav>
          </div>

          {/* Right: Dynamic Discord Server Link + Notifications + Profile Avatar + Mobile Toggle */}
          <div className="flex items-center gap-2">
            {hasDiscordInvite ? (
              <a
                href={discordCommunity!.url}
                target="_blank"
                rel="noopener noreferrer"
                title={`Gabung ${discordCommunity!.name}`}
                aria-label={`Gabung ${discordCommunity!.name}`}
                className="inline-flex h-8 items-center gap-2 rounded-lg border border-[#5865F2]/40 bg-[#5865F2]/15 px-2.5 text-xs font-medium text-indigo-200 transition-all hover:border-[#5865F2]/70 hover:bg-[#5865F2]/25 hover:text-white"
              >
                <DiscordIcon className="size-4 shrink-0 text-[#7984F5]" />
                <span className="hidden max-w-28 truncate sm:inline">
                  {discordCommunity!.name}
                </span>
              </a>
            ) : null}

            {!loading && principal ? (
              <>
                <NotificationBell />
                <Link
                  href="/app"
                  title="Buka Portal Peserta & Profil"
                  className="flex items-center gap-2 rounded-full border border-border/80 bg-card/80 py-1 pr-2.5 pl-1 transition-colors hover:border-emerald-500/40 hover:bg-card"
                >
                  <UserAvatar
                    name={principal.user.display_name}
                    avatarUrl={principal.user.discord_avatar}
                    discordConnected={Boolean(principal.user.discord_id)}
                    size="sm"
                  />
                  <span className="hidden max-w-28 truncate text-xs font-medium sm:inline">
                    {principal.user.display_name}
                  </span>
                  {isStaff && distinctRoles[0] ? (
                    <Badge
                      variant="secondary"
                      className="hidden text-[10px] lg:inline-flex"
                    >
                      {distinctRoles[0].replace(/_/g, " ")}
                    </Badge>
                  ) : null}
                </Link>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  onClick={handleLogout}
                  title="Keluar"
                  aria-label="Sign out"
                  className="hidden text-muted-foreground hover:text-foreground md:inline-flex"
                >
                  <LogOutIcon className="size-4" aria-hidden="true" />
                </Button>
              </>
            ) : !loading ? (
              <Button size="sm" render={<Link href="/auth/login" />}>
                <LogInIcon data-icon="inline-start" aria-hidden="true" />
                <span>Masuk</span>
              </Button>
            ) : null}

            {/* Mobile Hamburger Button */}
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              className="md:hidden"
              onClick={() => setMobileMenuOpen((prev) => !prev)}
              aria-expanded={mobileMenuOpen}
              aria-label="Toggle navigation menu"
            >
              {mobileMenuOpen ? (
                <XIcon className="size-5" aria-hidden="true" />
              ) : (
                <MenuIcon className="size-5" aria-hidden="true" />
              )}
            </Button>
          </div>
        </div>

        {/* Clean Responsive Mobile Drawer */}
        {mobileMenuOpen ? (
          <div className="border-t border-border/70 bg-background/95 px-4 py-3 backdrop-blur-xl md:hidden">
            <nav
              aria-label="Mobile navigation"
              className="flex flex-col gap-1.5"
            >
              {navItems.map((item) => {
                const Icon = item.icon;
                const isCurrent =
                  item.href === "/"
                    ? pathname === "/" || pathname.startsWith("/t/")
                    : pathname.startsWith(item.href);
                return (
                  <Link
                    key={item.href}
                    href={item.href}
                    aria-current={isCurrent ? "page" : undefined}
                    className={cn(
                      "flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-medium transition-colors",
                      isCurrent
                        ? "bg-emerald-500/15 text-emerald-200 ring-1 ring-emerald-500/30"
                        : "text-muted-foreground hover:bg-accent/60 hover:text-foreground",
                    )}
                  >
                    <Icon className="size-4 shrink-0" aria-hidden="true" />
                    <span>{item.label}</span>
                  </Link>
                );
              })}

              {hasDiscordInvite ? (
                <a
                  href={discordCommunity!.url}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="flex items-center justify-between rounded-lg border border-[#5865F2]/35 bg-[#5865F2]/10 px-3 py-2 text-sm font-medium text-indigo-200"
                >
                  <span className="flex items-center gap-2.5">
                    <DiscordIcon className="size-4 text-[#7984F5]" />
                    {discordCommunity!.name}
                  </span>
                  <ExternalLinkIcon className="size-3.5 opacity-70" />
                </a>
              ) : null}

              {principal ? (
                <div className="mt-2 flex items-center justify-between border-t border-border/60 pt-2.5">
                  <div className="flex items-center gap-2.5 min-w-0">
                    <UserAvatar
                      name={principal.user.display_name}
                      avatarUrl={principal.user.discord_avatar}
                      discordConnected={Boolean(principal.user.discord_id)}
                      size="sm"
                    />
                    <div className="flex flex-col min-w-0">
                      <span className="truncate text-xs font-semibold">
                        {principal.user.display_name}
                      </span>
                      {principal.user.discord_username ? (
                        <span className="truncate text-[11px] text-indigo-300">
                          @{principal.user.discord_username}
                        </span>
                      ) : null}
                    </div>
                  </div>
                  <Button
                    variant="outline"
                    size="xs"
                    onClick={handleLogout}
                  >
                    <LogOutIcon data-icon="inline-start" aria-hidden="true" />
                    Keluar
                  </Button>
                </div>
              ) : null}
            </nav>
          </div>
        ) : null}
      </header>

      <main
        id="main-content"
        className="mx-auto flex w-full max-w-7xl flex-1 flex-col gap-6 px-4 py-6 lg:px-6 lg:py-8"
      >
        {breadcrumbs && breadcrumbs.length > 0 ? (
          <nav aria-label="Breadcrumb">
            <ol className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
              {breadcrumbs.map((crumb, idx) => {
                const isLast = idx === breadcrumbs.length - 1;
                return (
                  <li key={crumb.label} className="flex items-center gap-2">
                    {idx > 0 ? <span aria-hidden="true">/</span> : null}
                    {crumb.href && !isLast ? (
                      <Link
                        href={crumb.href}
                        className="transition-colors hover:text-foreground"
                      >
                        {crumb.label}
                      </Link>
                    ) : (
                      <span
                        className={
                          isLast ? "font-medium text-foreground" : undefined
                        }
                        aria-current={isLast ? "page" : undefined}
                      >
                        {crumb.label}
                      </span>
                    )}
                  </li>
                );
              })}
            </ol>
          </nav>
        ) : null}

        {title ? (
          <div className="flex flex-wrap items-start justify-between gap-4">
            <div className="flex flex-col gap-1">
              <h1 className="text-2xl font-semibold tracking-tight text-balance lg:text-3xl">
                {title}
              </h1>
              {subtitle ? (
                <p className="max-w-2xl text-sm text-muted-foreground">
                  {subtitle}
                </p>
              ) : null}
            </div>
            {headerActions ? (
              <div className="flex flex-wrap items-center gap-2">
                {headerActions}
              </div>
            ) : null}
          </div>
        ) : null}

        {title ? <Separator /> : null}

        {children}
      </main>

      <footer className="mt-10 border-t border-border/60 bg-card/30">
        <div className="mx-auto flex w-full max-w-7xl flex-col items-center justify-between gap-4 px-4 py-6 text-xs text-muted-foreground sm:flex-row lg:px-6">
          <div className="flex items-center gap-2">
            <TrophyIcon className="size-3.5 text-emerald-400" aria-hidden="true" />
            <span className="font-semibold text-foreground">OWI</span>
            <span>· Portal Resmi Pendaftaran Turnamen Uma Musume</span>
          </div>
          <div className="flex flex-wrap items-center gap-4">
            <Link href="/" className="transition-colors hover:text-foreground">
              Daftar Turnamen
            </Link>
            <Link href="/app" className="transition-colors hover:text-foreground">
              Portal Peserta
            </Link>
            {hasDiscordInvite ? (
              <a
                href={discordCommunity!.url}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-1.5 text-indigo-300 transition-colors hover:text-indigo-200"
              >
                <DiscordIcon className="size-3.5" />
                {discordCommunity!.name}
              </a>
            ) : null}
          </div>
        </div>
      </footer>
    </div>
  );
}
