"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import type { FormEvent } from "react";
import {
  AlertCircleIcon,
  ArrowLeftIcon,
  CalendarIcon,
  CheckCircle2Icon,
  EyeIcon,
  EyeOffIcon,
  LogInIcon,
  SparklesIcon,
  TrophyIcon,
  UserPlusIcon,
} from "lucide-react";

import { DiscordIcon } from "@/components/common/DiscordIcon";
import { useAuth } from "@/components/providers/AuthProvider";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import {
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Spinner } from "@/components/ui/spinner";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { loginAccount, registerAccount } from "@/lib/api/auth";
import { ApiClientError } from "@/lib/api/client";
import {
  getDiscordOAuthConfig,
  getDiscordOAuthLoginUrl,
} from "@/lib/api/discord";

function AuthSinglePageContent() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const { refreshSession } = useAuth();
  const initialMode =
    searchParams.get("mode") === "register" ? "register" : "login";

  const [mode, setMode] = useState<"login" | "register">(initialMode);
  const [email, setEmail] = useState("");
  const [username, setUsername] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [umaId, setUmaId] = useState("");
  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [formError, setFormError] = useState<string | null>(
    searchParams.get("discord_error")
      ? `Gagal login dengan Discord (${searchParams.get("discord_error")}). Silakan coba lagi.`
      : null,
  );
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [discordOAuthEnabled, setDiscordOAuthEnabled] = useState(false);

  useEffect(() => {
    getDiscordOAuthConfig()
      .then((c) => setDiscordOAuthEnabled(Boolean(c.enabled)))
      .catch(() => {});
  }, []);

  async function handleLogin(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSubmitting(true);
    setFormError(null);
    setFieldErrors({});
    try {
      const res = await loginAccount({ email, password });
      await refreshSession();
      const hasStaffRole = res.roles.some(
        (r) => r.role_code !== "player" && r.role_code !== "spectator",
      );
      router.push(hasStaffRole ? "/organizations" : "/app");
      router.refresh();
    } catch (err) {
      mapApiError(err, "Email atau password tidak sesuai.");
    } finally {
      setSubmitting(false);
    }
  }

  async function handleRegister(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSubmitting(true);
    setFormError(null);
    setFieldErrors({});
    try {
      await registerAccount({
        email,
        username,
        display_name: displayName,
        uma_id: umaId.trim() || undefined,
        password,
      });
      await refreshSession();
      router.push("/app");
      router.refresh();
    } catch (err) {
      mapApiError(err, "Gagal membuat akun. Periksa kembali data kamu.");
    } finally {
      setSubmitting(false);
    }
  }

  function mapApiError(err: unknown, fallback: string) {
    if (err instanceof ApiClientError) {
      if (err.details?.length) {
        const mapped: Record<string, string> = {};
        for (const d of err.details) {
          mapped[d.field] = d.message;
        }
        setFieldErrors(mapped);
      }
      setFormError(err.message);
    } else {
      setFormError(fallback);
    }
  }

  return (
    <div className="grid min-h-dvh grid-cols-1 bg-background text-foreground lg:grid-cols-2">
      {/* Gamer-First Tournament Registration Showcase */}
      <div className="relative hidden flex-col justify-between overflow-hidden border-r border-border/80 bg-gradient-to-br from-slate-950 via-emerald-950/30 to-slate-950 p-10 lg:flex">
        <div
          aria-hidden="true"
          className="pointer-events-none absolute -top-24 -left-24 size-80 rounded-full bg-emerald-500/10 blur-3xl"
        />
        <div
          aria-hidden="true"
          className="pointer-events-none absolute -right-24 -bottom-24 size-80 rounded-full bg-cyan-500/10 blur-3xl"
        />

        <div className="relative flex items-center justify-between">
          <Link href="/" className="flex items-center gap-2.5">
            <div className="flex size-9 items-center justify-center rounded-xl bg-gradient-to-br from-emerald-400 to-cyan-500 text-slate-950 shadow-sm">
              <TrophyIcon className="size-5" aria-hidden="true" />
            </div>
            <div className="flex flex-col">
              <span className="text-base font-bold tracking-tight leading-none">
                OWI
              </span>
              <span className="text-[11px] text-muted-foreground">
                Uma Musume Tournaments
              </span>
            </div>
          </Link>
          <Button variant="ghost" size="sm" render={<Link href="/" />}>
            <ArrowLeftIcon data-icon="inline-start" aria-hidden="true" />
            Daftar Turnamen
          </Button>
        </div>

        <div className="relative flex max-w-lg flex-col gap-6">
          <div className="inline-flex w-fit items-center gap-2 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-3 py-1 text-xs font-medium text-emerald-300">
            <SparklesIcon className="size-3.5" aria-hidden="true" />
            Pendaftaran Resmi Peserta Turnamen
          </div>
          <h1 className="text-4xl font-bold tracking-tight text-balance leading-tight">
            Siap Berlomba di Turnamen Uma Musume?
          </h1>
          <p className="text-sm leading-relaxed text-muted-foreground">
            Masuk untuk mendaftar turnamen gratis maupun berbayar, menyimpan ID
            Uma kamu, melakukan check-in, dan memantau jadwal pertandingan.
          </p>
          <ul className="flex flex-col gap-3 text-sm text-muted-foreground">
            <li className="flex items-center gap-2.5">
              <CheckCircle2Icon
                className="size-4 shrink-0 text-emerald-400"
                aria-hidden="true"
              />
              <span>Daftar turnamen solo maupun tim hanya dalam hitungan detik</span>
            </li>
            <li className="flex items-center gap-2.5">
              <CalendarIcon
                className="size-4 shrink-0 text-cyan-400"
                aria-hidden="true"
              />
              <span>Pantau jadwal race, kode room, dan status check-in</span>
            </li>
            <li className="flex items-center gap-2.5">
              <DiscordIcon className="size-4 shrink-0 text-[#7984F5]" />
              <span>
                Hubungkan Discord untuk foto profil otomatis &amp; cek status via
                bot
              </span>
            </li>
          </ul>
        </div>

        <p className="relative text-xs text-muted-foreground">
          OWI · Portal Pendaftaran Turnamen Komunitas Uma Musume
        </p>
      </div>

      {/* Focused Single-Page Auth Panel */}
      <div className="flex flex-col justify-center px-4 py-8 sm:px-8">
        <div className="mx-auto flex w-full max-w-md flex-col gap-6">
          <div className="flex items-center justify-between lg:hidden">
            <Link href="/" className="flex items-center gap-2">
              <div className="flex size-8 items-center justify-center rounded-lg bg-gradient-to-br from-emerald-400 to-cyan-500 text-slate-950">
                <TrophyIcon className="size-4" aria-hidden="true" />
              </div>
              <div className="flex flex-col">
                <span className="text-sm font-bold leading-none">OWI</span>
                <span className="text-[10px] text-muted-foreground">
                  Uma Musume Tournaments
                </span>
              </div>
            </Link>
            <Button variant="ghost" size="sm" render={<Link href="/" />}>
              <ArrowLeftIcon data-icon="inline-start" aria-hidden="true" />
              Turnamen
            </Button>
          </div>

          <Card className="border-border/80 bg-card/80">
            <CardHeader>
              <CardTitle>
                {mode === "login" ? "Masuk ke Akun Peserta" : "Buat Akun Peserta"}
              </CardTitle>
              <CardDescription>
                {mode === "login"
                  ? "Masuk untuk mendaftar turnamen, check-in, dan pantau status registrasi kamu."
                  : "Buat akun untuk ikut turnamen Uma Musume gratis maupun berbayar."}
              </CardDescription>
            </CardHeader>
            <CardContent className="flex flex-col gap-5">
              {discordOAuthEnabled ? (
                <div className="flex flex-col gap-3">
                  <Button
                    type="button"
                    size="lg"
                    className="w-full bg-[#5865F2] text-white hover:bg-[#4752C4]"
                    render={<a href={getDiscordOAuthLoginUrl()} />}
                  >
                    <DiscordIcon className="size-4" />
                    Lanjutkan dengan Discord
                  </Button>
                  <div className="relative flex items-center justify-center">
                    <span className="w-full border-t border-border/70" />
                    <span className="absolute bg-card px-2.5 text-[11px] text-muted-foreground">
                      atau gunakan email
                    </span>
                  </div>
                </div>
              ) : null}

              <Tabs
                value={mode}
                onValueChange={(v) => {
                  setMode(v as "login" | "register");
                  setFormError(null);
                  setFieldErrors({});
                }}
              >
                <TabsList className="grid w-full grid-cols-2">
                  <TabsTrigger value="login">Masuk</TabsTrigger>
                  <TabsTrigger value="register">Daftar Akun</TabsTrigger>
                </TabsList>

                {formError ? (
                  <Alert variant="destructive" className="mt-4">
                    <AlertCircleIcon aria-hidden="true" />
                    <AlertTitle>
                      {mode === "login" ? "Gagal masuk" : "Gagal mendaftar"}
                    </AlertTitle>
                    <AlertDescription>{formError}</AlertDescription>
                  </Alert>
                ) : null}

                <TabsContent value="login" className="mt-4">
                  <form
                    onSubmit={handleLogin}
                    className="flex flex-col gap-4"
                    noValidate
                  >
                    <FieldGroup>
                      <Field data-invalid={Boolean(fieldErrors.email)}>
                        <FieldLabel htmlFor="auth-login-email">Email</FieldLabel>
                        <Input
                          id="auth-login-email"
                          type="email"
                          autoComplete="email"
                          required
                          value={email}
                          onChange={(e) => setEmail(e.target.value)}
                          aria-invalid={Boolean(fieldErrors.email)}
                          placeholder="trainer@email.com"
                        />
                        {fieldErrors.email ? (
                          <FieldError>{fieldErrors.email}</FieldError>
                        ) : null}
                      </Field>

                      <Field data-invalid={Boolean(fieldErrors.password)}>
                        <div className="flex items-center justify-between gap-2">
                          <FieldLabel htmlFor="auth-login-password">
                            Password
                          </FieldLabel>
                          <Button
                            type="button"
                            variant="ghost"
                            size="xs"
                            onClick={() => setShowPassword((prev) => !prev)}
                          >
                            {showPassword ? (
                              <EyeOffIcon
                                data-icon="inline-start"
                                aria-hidden="true"
                              />
                            ) : (
                              <EyeIcon
                                data-icon="inline-start"
                                aria-hidden="true"
                              />
                            )}
                            {showPassword ? "Sembunyikan" : "Lihat"}
                          </Button>
                        </div>
                        <Input
                          id="auth-login-password"
                          type={showPassword ? "text" : "password"}
                          autoComplete="current-password"
                          required
                          value={password}
                          onChange={(e) => setPassword(e.target.value)}
                          aria-invalid={Boolean(fieldErrors.password)}
                        />
                        {fieldErrors.password ? (
                          <FieldError>{fieldErrors.password}</FieldError>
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
                        <LogInIcon
                          data-icon="inline-start"
                          aria-hidden="true"
                        />
                      )}
                      {submitting ? "Memproses..." : "Masuk"}
                    </Button>
                  </form>
                </TabsContent>

                <TabsContent value="register" className="mt-4">
                  <form
                    onSubmit={handleRegister}
                    className="flex flex-col gap-4"
                    noValidate
                  >
                    <FieldGroup>
                      <Field data-invalid={Boolean(fieldErrors.display_name)}>
                        <FieldLabel htmlFor="auth-reg-name">
                          Nama Trainer
                        </FieldLabel>
                        <Input
                          id="auth-reg-name"
                          type="text"
                          autoComplete="name"
                          required
                          value={displayName}
                          onChange={(e) => setDisplayName(e.target.value)}
                          aria-invalid={Boolean(fieldErrors.display_name)}
                          placeholder="Symboli Rudolf"
                        />
                        {fieldErrors.display_name ? (
                          <FieldError>{fieldErrors.display_name}</FieldError>
                        ) : null}
                      </Field>

                      <Field data-invalid={Boolean(fieldErrors.username)}>
                        <FieldLabel htmlFor="auth-reg-user">Username</FieldLabel>
                        <Input
                          id="auth-reg-user"
                          type="text"
                          autoComplete="username"
                          required
                          value={username}
                          onChange={(e) => setUsername(e.target.value)}
                          aria-invalid={Boolean(fieldErrors.username)}
                          placeholder="tracen_lead"
                        />
                        <FieldDescription>
                          3–32 huruf kecil, angka, garis bawah, atau tanda hubung.
                        </FieldDescription>
                        {fieldErrors.username ? (
                          <FieldError>{fieldErrors.username}</FieldError>
                        ) : null}
                      </Field>

                      <Field data-invalid={Boolean(fieldErrors.uma_id)}>
                        <FieldLabel htmlFor="auth-reg-uma">
                          ID Uma / Trainer ID (opsional)
                        </FieldLabel>
                        <Input
                          id="auth-reg-uma"
                          type="text"
                          value={umaId}
                          onChange={(e) => setUmaId(e.target.value)}
                          aria-invalid={Boolean(fieldErrors.uma_id)}
                          placeholder="123456789"
                          className="font-mono"
                        />
                        <FieldDescription>
                          ID Trainer Uma Musume kamu untuk pendaftaran lebih cepat.
                        </FieldDescription>
                        {fieldErrors.uma_id ? (
                          <FieldError>{fieldErrors.uma_id}</FieldError>
                        ) : null}
                      </Field>

                      <Field data-invalid={Boolean(fieldErrors.email)}>
                        <FieldLabel htmlFor="auth-reg-email">Email</FieldLabel>
                        <Input
                          id="auth-reg-email"
                          type="email"
                          autoComplete="email"
                          required
                          value={email}
                          onChange={(e) => setEmail(e.target.value)}
                          aria-invalid={Boolean(fieldErrors.email)}
                          placeholder="trainer@email.com"
                        />
                        {fieldErrors.email ? (
                          <FieldError>{fieldErrors.email}</FieldError>
                        ) : null}
                      </Field>

                      <Field data-invalid={Boolean(fieldErrors.password)}>
                        <div className="flex items-center justify-between gap-2">
                          <FieldLabel htmlFor="auth-reg-pass">
                            Password
                          </FieldLabel>
                          <Button
                            type="button"
                            variant="ghost"
                            size="xs"
                            onClick={() => setShowPassword((prev) => !prev)}
                          >
                            {showPassword ? (
                              <EyeOffIcon
                                data-icon="inline-start"
                                aria-hidden="true"
                              />
                            ) : (
                              <EyeIcon
                                data-icon="inline-start"
                                aria-hidden="true"
                              />
                            )}
                            {showPassword ? "Sembunyikan" : "Lihat"}
                          </Button>
                        </div>
                        <Input
                          id="auth-reg-pass"
                          type={showPassword ? "text" : "password"}
                          autoComplete="new-password"
                          required
                          value={password}
                          onChange={(e) => setPassword(e.target.value)}
                          aria-invalid={Boolean(fieldErrors.password)}
                        />
                        <FieldDescription>Minimal 12 karakter.</FieldDescription>
                        {fieldErrors.password ? (
                          <FieldError>{fieldErrors.password}</FieldError>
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
                      {submitting ? "Membuat akun..." : "Daftar Sekarang"}
                    </Button>
                  </form>
                </TabsContent>
              </Tabs>
            </CardContent>
          </Card>
        </div>
      </div>
    </div>
  );
}

export default function LoginPage() {
  return (
    <Suspense fallback={<div className="min-h-dvh bg-background" />}>
      <AuthSinglePageContent />
    </Suspense>
  );
}
