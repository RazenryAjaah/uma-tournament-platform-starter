import type { Principal, RoleCode } from "@/lib/api/types";

export type Permission =
  | "platform.settings"
  | "org.manage"
  | "org.audit.read"
  | "tournament.config"
  | "tournament.ops"
  | "finance.verify_payment"
  | "race.manage"
  | "race.submit_result"
  | "race.verify_result"
  | "race.correct_result"
  | "scoring.modify_locked"
  | "public.view";

// UX mirror of docs/security/RBAC_MATRIX.md. Backend remains the sole authoritative enforcer.
const ROLE_PERMISSIONS: Record<RoleCode, Permission[]> = {
  platform_admin: [
    "platform.settings",
    "org.manage",
    "org.audit.read",
    "tournament.config",
    "tournament.ops",
    "finance.verify_payment",
    "race.manage",
    "race.submit_result",
    "race.verify_result",
    "race.correct_result",
    "scoring.modify_locked",
    "public.view",
  ],
  org_owner: [
    "org.manage",
    "org.audit.read",
    "tournament.config",
    "tournament.ops",
    "finance.verify_payment",
    "race.manage",
    "race.submit_result",
    "race.verify_result",
    "race.correct_result",
    "scoring.modify_locked",
    "public.view",
  ],
  org_admin: [
    "org.manage",
    "org.audit.read",
    "tournament.config",
    "tournament.ops",
    "race.manage",
    "race.submit_result",
    "race.verify_result",
    "public.view",
  ],
  tournament_admin: [
    "tournament.config",
    "tournament.ops",
    "race.manage",
    "race.submit_result",
    "race.verify_result",
    "race.correct_result",
    "scoring.modify_locked",
    "public.view",
  ],
  organizer: ["tournament.ops", "race.manage", "public.view"],
  finance: ["finance.verify_payment", "public.view"],
  race_operator: ["race.manage", "race.submit_result", "public.view"],
  result_verifier: ["race.verify_result", "race.correct_result", "public.view"],
  player: ["public.view"],
  spectator: ["public.view"],
};

export function roleHasPermission(role: RoleCode, perm: Permission): boolean {
  return ROLE_PERMISSIONS[role]?.includes(perm) ?? false;
}

export function principalCanInOrg(
  principal: Principal | null,
  orgId: string,
  perm: Permission,
): boolean {
  if (perm === "public.view") return true;
  if (!principal) return false;
  return principal.roles.some(
    (ra) =>
      (ra.scope_type === "platform" ||
        (ra.scope_type === "organization" && ra.organization_id === orgId)) &&
      roleHasPermission(ra.role_code, perm),
  );
}

export function principalCanInTournament(
  principal: Principal | null,
  orgId: string,
  tournamentId: string,
  perm: Permission,
): boolean {
  if (principalCanInOrg(principal, orgId, perm)) return true;
  if (!principal) return false;
  return principal.roles.some(
    (ra) =>
      ra.scope_type === "tournament" &&
      ra.organization_id === orgId &&
      ra.tournament_id === tournamentId &&
      roleHasPermission(ra.role_code, perm),
  );
}
