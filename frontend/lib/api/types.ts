export interface ApiMeta {
  request_id?: string;
}

export interface ApiPagination {
  page: number;
  per_page: number;
  total: number;
  total_pages: number;
}

export interface ApiSuccessEnvelope<T> {
  data: T;
  meta?: ApiMeta;
}

export interface ApiListEnvelope<T> {
  data: T[];
  pagination: ApiPagination;
  meta?: ApiMeta;
}

export interface ApiFieldError {
  field: string;
  message: string;
}

export interface ApiErrorEnvelope {
  error: {
    code: string;
    message: string;
    request_id?: string;
    details?: ApiFieldError[];
  };
}

export interface ApiHealthResponse {
  status: string;
  service: string;
  env: string;
}

export interface ApiReadinessResponse {
  status: "ready" | "not_ready";
  service: string;
  checks: {
    postgres: string;
    redis: string;
  };
}

export type RoleCode =
  | "platform_admin"
  | "org_owner"
  | "org_admin"
  | "tournament_admin"
  | "organizer"
  | "race_operator"
  | "result_verifier"
  | "finance"
  | "player"
  | "spectator";

export type ScopeType = "platform" | "organization" | "tournament";

export interface User {
  id: string;
  email: string;
  username: string;
  display_name: string;
  uma_id: string;
  discord_id?: string;
  discord_username?: string;
  discord_avatar?: string;
  status: string;
  email_verified_at?: string;
  last_login_at?: string;
  created_at: string;
  updated_at: string;
}

export interface RoleAssignment {
  id: string;
  role_code: RoleCode;
  scope_type: ScopeType;
  organization_id?: string;
  tournament_id?: string;
  created_at: string;
}

export interface Principal {
  user: User;
  roles: RoleAssignment[];
}

export interface AuthResult {
  user: User;
  roles: RoleAssignment[];
  session_token: string;
  expires_at: string;
}

export interface Organization {
  id: string;
  slug: string;
  name: string;
  description: string;
  status: string;
  created_by: string;
  created_at: string;
  updated_at: string;
}

export interface OrganizationMember {
  user_id: string;
  email: string;
  username: string;
  display_name: string;
  status: string;
  joined_at?: string;
  roles: RoleCode[];
}

export interface AuditLogRecord {
  id: string;
  actor_user_id?: string;
  scope_type: string;
  organization_id?: string;
  tournament_id?: string;
  action: string;
  resource_type: string;
  resource_id: string;
  reason?: string;
  before_state?: Record<string, unknown>;
  after_state?: Record<string, unknown>;
  request_id?: string;
  created_at: string;
}
