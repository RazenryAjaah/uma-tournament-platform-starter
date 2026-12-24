"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import type { FormEvent } from "react";
import {
  AlertCircleIcon,
  ArrowRightIcon,
  Building2Icon,
  CheckCircle2Icon,
  LogInIcon,
  PlusIcon,
  SaveIcon,
  ShieldCheckIcon,
  Trash2Icon,
} from "lucide-react";

import { DiscordIcon } from "@/components/common/DiscordIcon";
import { AppShell, resetDiscordCommunityCache } from "@/components/layout/AppShell";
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
  EmptyContent,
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
import { Skeleton } from "@/components/ui/skeleton";
import { Spinner } from "@/components/ui/spinner";
import { ApiClientError } from "@/lib/api/client";
import {
  getPublicDiscordBotStatus,
  updatePlatformDiscordInvite,
} from "@/lib/api/discord";
import {
  createOrganization,
  deleteOrganization,
  listOrganizations,
} from "@/lib/api/organizations";
import type { Organization } from "@/lib/api/types";

function slugify(value: string): string {
  return value
    .toLowerCase()
    .trim()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 60);
}

export default function OrganizationsPage() {
  const { principal, loading: authLoading } = useAuth();
  const isPlatformAdmin = Boolean(
    principal?.roles.some(
      (r) => r.scope_type === "platform" && r.role_code === "platform_admin",
    ),
  );

  const [orgs, setOrgs] = useState<Organization[]>([]);
  const [loading, setLoading] = useState(true);
  const [unauthenticated, setUnauthenticated] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);

  const [slug, setSlug] = useState("");
  const [slugTouched, setSlugTouched] = useState(false);
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState<string | null>(null);
  const [createSuccess, setCreateSuccess] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [deleteTarget, setDeleteTarget] = useState<Organization | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [deleteError, setDeleteError] = useState<string | null>(null);
  const [deleteSuccess, setDeleteSuccess] = useState<string | null>(null);

  // Dynamic Top Bar Discord Server Invite state
  const [dcInviteUrl, setDcInviteUrl] = useState("");
  const [dcServerName, setDcServerName] = useState("Discord Server");
  const [savingDcInvite, setSavingDcInvite] = useState(false);
  const [dcInviteMsg, setDcInviteMsg] = useState<string | null>(null);
  const [dcInviteErr, setDcInviteErr] = useState<string | null>(null);

  const canManageTopBarDiscord = Boolean(
    isPlatformAdmin ||
      principal?.roles.some(
        (r) =>
          r.scope_type === "organization" &&
          (r.role_code === "org_owner" || r.role_code === "org_admin"),
      ),
  );

  useEffect(() => {
    getPublicDiscordBotStatus()
      .then((st) => {
        setDcInviteUrl(st.server_invite_url ?? "");
        if (st.server_name) setDcServerName(st.server_name);
      })
      .catch(() => {});
  }, []);

  async function handleSaveDiscordInvite(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSavingDcInvite(true);
    setDcInviteMsg(null);
    setDcInviteErr(null);
    try {
      const updated = await updatePlatformDiscordInvite({
        server_invite_url: dcInviteUrl,
        server_name: dcServerName,
      });
      setDcInviteUrl(updated.server_invite_url);
      setDcServerName(updated.server_name);
      resetDiscordCommunityCache();
      setDcInviteMsg(
        updated.server_invite_url
          ? "Link Discord Top Bar berhasil diperbarui! Muat ulang halaman untuk melihat perubahan langsung."
          : "Link Discord Top Bar disembunyikan.",
      );
    } catch (err) {
      setDcInviteErr(
        err instanceof Error
          ? err.message
          : "Gagal menyimpan link Discord server.",
      );
    } finally {
      setSavingDcInvite(false);
    }
  }

  function canDeleteOrg(orgId: string): boolean {
    if (isPlatformAdmin) return true;
    return Boolean(
      principal?.roles.some(
        (r) =>
          r.scope_type === "organization" &&
          r.organization_id === orgId &&
          r.role_code === "org_owner",
      ),
    );
  }

  const refreshOrganizations = useCallback(async () => {
    setLoading(true);
    setLoadError(null);
    setUnauthenticated(false);
    try {
      const res = await listOrganizations();
      setOrgs(res.data);
    } catch (err) {
      if (err instanceof ApiClientError && err.status === 401) {
        setUnauthenticated(true);
      } else {
        setLoadError(
          err instanceof Error ? err.message : "Failed to load organizations.",
        );
      }
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (!authLoading) {
      void refreshOrganizations();
    }
  }, [authLoading, refreshOrganizations]);

  async function handleCreate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setCreating(true);
    setCreateError(null);
    setCreateSuccess(null);
    setFieldErrors({});

    try {
      const created = await createOrganization({ slug, name, description });
      setSlug("");
      setSlugTouched(false);
      setName("");
      setDescription("");
      setCreateSuccess(
        `Internal organization "${created.name}" created. You were assigned org_owner scope.`,
      );
      await refreshOrganizations();
    } catch (err) {
      if (err instanceof ApiClientError) {
        if (err.details?.length) {
          const mapped: Record<string, string> = {};
          for (const d of err.details) {
            mapped[d.field] = d.message;
          }
          setFieldErrors(mapped);
        }
        setCreateError(err.message);
      } else {
        setCreateError("Unable to create organization.");
      }
    } finally {
      setCreating(false);
    }
  }

  return (
    <AppShell
      breadcrumbs={[
        { label: "Platform", href: "/" },
        { label: "Staff Console" },
      ]}
      title="Internal Staff Console"
      subtitle="Internal organization operations workspace. Organizations are provisioned exclusively by Platform Administrators."
    >
      {authLoading || loading ? (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          {[1, 2].map((i) => (
            <Card key={i}>
              <CardHeader>
                <Skeleton className="h-5 w-40" />
                <Skeleton className="h-4 w-64" />
              </CardHeader>
              <CardContent className="flex flex-col gap-2">
                <Skeleton className="h-4 w-full" />
              </CardContent>
            </Card>
          ))}
        </div>
      ) : unauthenticated ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <LogInIcon aria-hidden="true" />
            </EmptyMedia>
            <EmptyTitle>Sign in required</EmptyTitle>
            <EmptyDescription>
              Sign in with an authorized internal staff or Platform Admin
              account to access organization workspaces.
            </EmptyDescription>
          </EmptyHeader>
          <EmptyContent>
            <Button render={<Link href="/auth/login" />}>
              <LogInIcon data-icon="inline-start" aria-hidden="true" />
              Sign in
            </Button>
          </EmptyContent>
        </Empty>
      ) : loadError ? (
        <Alert variant="destructive">
          <AlertCircleIcon aria-hidden="true" />
          <AlertTitle>Unable to load organizations</AlertTitle>
          <AlertDescription>{loadError}</AlertDescription>
        </Alert>
      ) : (
        <div
          className={
            isPlatformAdmin
              ? "grid grid-cols-1 gap-6 lg:grid-cols-[1fr_360px]"
              : "flex flex-col gap-6"
          }
        >
          <div className="flex flex-col gap-4">
            {canManageTopBarDiscord ? (
              <Card className="border-[#5865F2]/30 bg-card/60">
                <CardHeader>
                  <CardTitle className="flex items-center gap-2 text-base">
                    <DiscordIcon className="size-4 text-[#7984F5]" />
                    Link Server Discord di Top Bar (Dinamis)
                  </CardTitle>
                  <CardDescription>
                    Atur link invite server Discord komunitas yang ditampilkan
                    sebagai tombol logo Discord di Top Bar seluruh halaman.
                  </CardDescription>
                </CardHeader>
                <CardContent>
                  <form
                    onSubmit={handleSaveDiscordInvite}
                    className="flex flex-col gap-3"
                  >
                    {dcInviteErr ? (
                      <Alert variant="destructive">
                        <AlertCircleIcon aria-hidden="true" />
                        <AlertDescription>{dcInviteErr}</AlertDescription>
                      </Alert>
                    ) : null}
                    {dcInviteMsg ? (
                      <Alert>
                        <CheckCircle2Icon aria-hidden="true" />
                        <AlertDescription>{dcInviteMsg}</AlertDescription>
                      </Alert>
                    ) : null}
                    <div className="grid grid-cols-1 gap-3 sm:grid-cols-[1fr_200px_auto] sm:items-end">
                      <Field>
                        <FieldLabel htmlFor="dc-inv-url">
                          Discord Invite URL
                        </FieldLabel>
                        <Input
                          id="dc-inv-url"
                          type="url"
                          value={dcInviteUrl}
                          onChange={(e) => setDcInviteUrl(e.target.value)}
                          placeholder="https://discord.gg/your-server"
                          className="font-mono text-xs"
                        />
                      </Field>
                      <Field>
                        <FieldLabel htmlFor="dc-inv-name">
                          Label Tombol
                        </FieldLabel>
                        <Input
                          id="dc-inv-name"
                          value={dcServerName}
                          onChange={(e) => setDcServerName(e.target.value)}
                          placeholder="OWI Discord"
                        />
                      </Field>
                      <Button type="submit" size="sm" disabled={savingDcInvite}>
                        {savingDcInvite ? (
                          <Spinner data-icon="inline-start" />
                        ) : (
                          <SaveIcon data-icon="inline-start" aria-hidden="true" />
                        )}
                        Simpan
                      </Button>
                    </div>
                  </form>
                </CardContent>
              </Card>
            ) : null}

            {deleteError ? (
              <Alert variant="destructive">
                <AlertCircleIcon aria-hidden="true" />
                <AlertTitle>Cannot delete organization</AlertTitle>
                <AlertDescription>{deleteError}</AlertDescription>
              </Alert>
            ) : null}
            {deleteSuccess ? (
              <Alert>
                <CheckCircle2Icon aria-hidden="true" />
                <AlertTitle>Organization deleted</AlertTitle>
                <AlertDescription>{deleteSuccess}</AlertDescription>
              </Alert>
            ) : null}
            {orgs.length === 0 ? (
              <Empty className="border">
                <EmptyHeader>
                  <EmptyMedia variant="icon">
                    <Building2Icon aria-hidden="true" />
                  </EmptyMedia>
                  <EmptyTitle>No assigned organizations</EmptyTitle>
                  <EmptyDescription>
                    {isPlatformAdmin
                      ? "Provision your internal operating organization on the right to start managing tournaments and staff."
                      : "This platform operates in Internal Organization mode. Regular player accounts cannot create organizations—ask a Platform Administrator to invite you as staff, or join tournaments via the discovery page."}
                  </EmptyDescription>
                </EmptyHeader>
                {!isPlatformAdmin ? (
                  <EmptyContent>
                    <div className="flex items-center gap-2">
                      <Button render={<Link href="/" />}>
                        Browse Tournaments
                      </Button>
                      <Button variant="outline" render={<Link href="/app" />}>
                        My Player Portal
                      </Button>
                    </div>
                  </EmptyContent>
                ) : null}
              </Empty>
            ) : (
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                {orgs.map((org) => (
                  <Card key={org.id}>
                    <CardHeader>
                      <CardTitle className="truncate">{org.name}</CardTitle>
                      <CardDescription className="font-mono text-xs">
                        /{org.slug}
                      </CardDescription>
                      <CardAction>
                        <Badge variant="secondary">{org.status}</Badge>
                      </CardAction>
                    </CardHeader>
                    <CardContent>
                      <p className="text-sm text-muted-foreground">
                        {org.description || "No description provided."}
                      </p>
                    </CardContent>
                    <CardFooter className="flex items-center gap-2">
                      <Button
                        variant="outline"
                        size="sm"
                        className="flex-1"
                        render={<Link href={`/organizations/${org.id}`} />}
                      >
                        Open workspace
                        <ArrowRightIcon
                          data-icon="inline-end"
                          aria-hidden="true"
                        />
                      </Button>
                      {canDeleteOrg(org.id) ? (
                        <Button
                          variant="ghost"
                          size="sm"
                          className="text-destructive hover:bg-destructive/10 hover:text-destructive"
                          aria-label={`Delete organization ${org.name}`}
                          onClick={() => {
                            setDeleteError(null);
                            setDeleteSuccess(null);
                            setDeleteTarget(org);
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

          {isPlatformAdmin ? (
            <Card className="h-fit">
              <CardHeader>
                <CardTitle className="flex items-center gap-2">
                  <ShieldCheckIcon
                    className="size-4 text-emerald-400"
                    aria-hidden="true"
                  />
                  Provision Organization
                </CardTitle>
                <CardDescription>
                  Platform Admin only. Creates an internal organization with
                  audit trail.
                </CardDescription>
              </CardHeader>
              <CardContent>
                <form
                  onSubmit={handleCreate}
                  className="flex flex-col gap-4"
                  noValidate
                >
                  {createError ? (
                    <Alert variant="destructive">
                      <AlertCircleIcon aria-hidden="true" />
                      <AlertTitle>Creation failed</AlertTitle>
                      <AlertDescription>{createError}</AlertDescription>
                    </Alert>
                  ) : null}

                  {createSuccess ? (
                    <Alert>
                      <CheckCircle2Icon aria-hidden="true" />
                      <AlertTitle>Organization created</AlertTitle>
                      <AlertDescription>{createSuccess}</AlertDescription>
                    </Alert>
                  ) : null}

                  <FieldGroup>
                    <Field data-invalid={Boolean(fieldErrors.name)}>
                      <FieldLabel htmlFor="org-name">
                        Organization name
                      </FieldLabel>
                      <Input
                        id="org-name"
                        required
                        value={name}
                        onChange={(e) => {
                          const v = e.target.value;
                          setName(v);
                          if (!slugTouched) setSlug(slugify(v));
                        }}
                        aria-invalid={Boolean(fieldErrors.name)}
                        placeholder="Tracen Cup Committee"
                      />
                      {fieldErrors.name ? (
                        <FieldError>{fieldErrors.name}</FieldError>
                      ) : null}
                    </Field>

                    <Field data-invalid={Boolean(fieldErrors.slug)}>
                      <FieldLabel htmlFor="org-slug">URL slug</FieldLabel>
                      <Input
                        id="org-slug"
                        required
                        value={slug}
                        onChange={(e) => {
                          setSlugTouched(true);
                          setSlug(e.target.value);
                        }}
                        aria-invalid={Boolean(fieldErrors.slug)}
                        placeholder="tracen-cup"
                      />
                      <FieldDescription>
                        Auto-generated from name; lowercase letters, digits, and
                        hyphens only.
                      </FieldDescription>
                      {fieldErrors.slug ? (
                        <FieldError>{fieldErrors.slug}</FieldError>
                      ) : null}
                    </Field>

                    <Field data-invalid={Boolean(fieldErrors.description)}>
                      <FieldLabel htmlFor="org-desc">Description</FieldLabel>
                      <Input
                        id="org-desc"
                        value={description}
                        onChange={(e) => setDescription(e.target.value)}
                        aria-invalid={Boolean(fieldErrors.description)}
                        placeholder="Official Uma Musume tournament operations"
                      />
                      {fieldErrors.description ? (
                        <FieldError>{fieldErrors.description}</FieldError>
                      ) : null}
                    </Field>
                  </FieldGroup>

                  <Button type="submit" disabled={creating} className="w-full">
                    {creating ? (
                      <Spinner data-icon="inline-start" />
                    ) : (
                      <PlusIcon data-icon="inline-start" aria-hidden="true" />
                    )}
                    {creating ? "Provisioning..." : "Create organization"}
                  </Button>
                </form>
              </CardContent>
            </Card>
          ) : null}
        </div>
      )}

      <ConfirmActionDialog
        open={deleteTarget !== null}
        title={
          deleteTarget
            ? `Delete Organization "${deleteTarget.name}"?`
            : "Delete Organization?"
        }
        description="This permanently deletes the organization and revokes all memberships. Allowed only when the organization has 0 tournaments; immutable audit logs remain preserved at platform scope."
        confirmLabel="Delete Organization Permanently"
        variant="destructive"
        requireReason
        reasonPlaceholder="Unused / test organization..."
        busy={deleting}
        onClose={() => setDeleteTarget(null)}
        onConfirm={async (auditReason) => {
          if (!deleteTarget) return;
          setDeleting(true);
          setDeleteError(null);
          setDeleteSuccess(null);
          try {
            await deleteOrganization(deleteTarget.id, auditReason);
            setDeleteSuccess(`Organization "${deleteTarget.name}" was deleted.`);
            setDeleteTarget(null);
            await refreshOrganizations();
          } catch (err) {
            setDeleteError(
              err instanceof Error
                ? err.message
                : "Failed to delete organization.",
            );
            setDeleteTarget(null);
          } finally {
            setDeleting(false);
          }
        }}
      />
    </AppShell>
  );
}
