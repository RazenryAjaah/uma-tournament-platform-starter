"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
} from "react";
import type { ReactNode } from "react";

import { fetchSessionState, logoutAccount } from "@/lib/api/auth";
import type { Principal } from "@/lib/api/types";
import {
  principalCanInOrg,
  principalCanInTournament,
  type Permission,
} from "@/lib/rbac";

interface AuthContextValue {
  principal: Principal | null;
  loading: boolean;
  refreshSession: () => Promise<void>;
  signOut: () => Promise<void>;
  canInOrg: (orgId: string, perm: Permission) => boolean;
  canInTournament: (
    orgId: string,
    tournamentId: string,
    perm: Permission,
  ) => boolean;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [principal, setPrincipal] = useState<Principal | null>(null);
  const [loading, setLoading] = useState(true);

  const refreshSession = useCallback(async () => {
    try {
      const state = await fetchSessionState();
      setPrincipal(state.authenticated ? state.principal : null);
    } catch {
      setPrincipal(null);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void refreshSession();
  }, [refreshSession]);

  const signOut = useCallback(async () => {
    try {
      await logoutAccount();
    } finally {
      setPrincipal(null);
    }
  }, []);

  const canInOrg = useCallback(
    (orgId: string, perm: Permission) =>
      principalCanInOrg(principal, orgId, perm),
    [principal],
  );

  const canInTournament = useCallback(
    (orgId: string, tournamentId: string, perm: Permission) =>
      principalCanInTournament(principal, orgId, tournamentId, perm),
    [principal],
  );

  const value = useMemo<AuthContextValue>(
    () => ({
      principal,
      loading,
      refreshSession,
      signOut,
      canInOrg,
      canInTournament,
    }),
    [principal, loading, refreshSession, signOut, canInOrg, canInTournament],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error("useAuth must be used inside AuthProvider");
  }
  return ctx;
}
