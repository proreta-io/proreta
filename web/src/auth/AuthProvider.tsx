import { QueryClient, useQuery, useQueryClient } from "@tanstack/react-query";
import { createContext, useContext, useEffect, useMemo, useRef, type ReactNode } from "react";
import { setCsrfToken, setStaleSessionHandler, setUnauthorizedHandler } from "../api/client";
import * as api from "../api/endpoints";
import { queryKeys, type SessionInfo } from "../api/endpoints";

export interface AuthValue {
  /** "loading" until GET /auth/me answers; "error" when it failed for another reason than 401. */
  status: "loading" | "error" | "ready";
  session: SessionInfo | null;
  error: unknown;
  retry: () => void;
  login: (login: string, password: string) => Promise<void>;
  /**
   * Registers and signs in (the answer is a session like login's). With an invitation token the
   * account joins the inviting organization instead of getting its own.
   */
  register: (
    email: string,
    password: string,
    inviteToken?: string,
    displayName?: string,
    turnstileToken?: string,
  ) => Promise<void>;
  logout: () => Promise<void>;
  /** Changes the password; the other devices are signed out and this session is replaced. */
  changePassword: (currentPassword: string | undefined, newPassword: string) => Promise<void>;
  /** Moves the session to another organization; every cached answer of the old one is dropped. */
  switchOrganization: (organizationId: string) => Promise<void>;
  /** Joins an organization with an invitation; the session moves there. */
  acceptInvitation: (token: string) => Promise<void>;
  /** Asks for the session again, in every tab, after the email address was verified. */
  emailVerified: () => void;
  /** Forgets a session the server already ended (after leaving or deleting the organization). */
  endSession: () => void;
}

const AuthContext = createContext<AuthValue | null>(null);

/**
 * Answers that need no session and hold nothing of a user. Public pages read them while the
 * session check may still answer 401 (again); removing a query in flight would leave its page
 * loading for good, because nothing re-renders when the session was already empty.
 */
const PUBLIC_KEYS: ReadonlySet<unknown> = new Set([
  queryKeys.me[0],
  queryKeys.authProviders[0],
  queryKeys.publicConfig[0],
  queryKeys.invitationPreview("")[0],
]);

/** Forgets the session and every cached response of the previous user. */
function dropSession(queryClient: QueryClient) {
  setCsrfToken(null);
  queryClient.setQueryData(queryKeys.me, null);
  queryClient.removeQueries({ predicate: (q) => !PUBLIC_KEYS.has(q.queryKey[0]) });
}

/**
 * Takes a new session (another organization): nothing cached for the old one may show. Reset, not
 * remove: a page that stays mounted would keep showing the removed data; reset puts its queries
 * back to loading and refetches them with the new session.
 */
function replaceSession(queryClient: QueryClient, session: SessionInfo) {
  queryClient.setQueryData(queryKeys.me, session);
  // A used invitation must not be looked up again (a failed lookup counts against the limit).
  queryClient.removeQueries({ queryKey: [queryKeys.invitationPreview("")[0]] });
  void queryClient.resetQueries({ predicate: (q) => q.queryKey[0] !== queryKeys.me[0] });
}

/**
 * Tabs of the app tell each other when the session changed (login, logout, organization switch,
 * invitation accepted), so no tab keeps showing another organization's data or a dead session.
 * The message carries no token or id: the other tabs ask the server again. After "email-verified"
 * they ask only for the session: the data is the same, and a half-filled form must stay.
 */
export const SESSION_CHANNEL = "proreta-session";

function openSessionChannel(): BroadcastChannel | null {
  return typeof BroadcastChannel === "undefined" ? null : new BroadcastChannel(SESSION_CHANNEL);
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient();
  const me = useQuery({
    queryKey: queryKeys.me,
    queryFn: api.getMe,
    retry: false,
    staleTime: Infinity,
    refetchInterval: false,
    refetchOnWindowFocus: false,
  });

  // Any 401 ends the session in the UI; the route guard then redirects to /login with the target path.
  useEffect(() => setUnauthorizedHandler(() => dropSession(queryClient)), [queryClient]);

  useEffect(
    () =>
      setStaleSessionHandler(() => {
        void queryClient.invalidateQueries({ queryKey: queryKeys.me });
        // The verification banner also needs to know that verification is on.
        void queryClient.invalidateQueries({ queryKey: queryKeys.authProviders });
      }),
    [queryClient],
  );

  const channel = useRef<BroadcastChannel | null>(null);
  useEffect(() => {
    const ch = openSessionChannel();
    channel.current = ch;
    if (!ch) return;
    ch.onmessage = (event: MessageEvent<{ type?: string } | null>) => {
      if (event.data?.type !== "email-verified") {
        void queryClient.resetQueries({ predicate: (q) => q.queryKey[0] !== queryKeys.me[0] });
      }
      void queryClient.invalidateQueries({ queryKey: queryKeys.me });
    };
    return () => {
      ch.close();
      channel.current = null;
    };
  }, [queryClient]);

  const value = useMemo<AuthValue>(() => {
    const announce = (type = "session-changed") => channel.current?.postMessage({ type });
    return {
      status: me.isPending ? "loading" : me.isError ? "error" : "ready",
      session: me.data ?? null,
      error: me.error,
      retry: () => void me.refetch(),
      login: async (login, password) => {
        const session = await api.login(login, password);
        queryClient.setQueryData(queryKeys.me, session);
        announce();
      },
      register: async (email, password, inviteToken, displayName, turnstileToken) => {
        const session = await api.register(
          email,
          password,
          inviteToken,
          displayName,
          turnstileToken,
        );
        queryClient.setQueryData(queryKeys.me, session);
        announce();
      },
      changePassword: async (currentPassword, newPassword) => {
        const session = await api.changePassword(currentPassword, newPassword);
        queryClient.setQueryData(queryKeys.me, session);
        // Both end with the other sessions, and the profile shows them next to the form.
        void queryClient.invalidateQueries({ queryKey: queryKeys.telegramAccount });
        void queryClient.invalidateQueries({ queryKey: queryKeys.apiTokens });
        announce();
      },
      switchOrganization: async (organizationId) => {
        replaceSession(queryClient, await api.switchOrganization(organizationId));
        announce();
      },
      acceptInvitation: async (token) => {
        replaceSession(queryClient, await api.acceptInvitation(token));
        announce();
      },
      emailVerified: () => {
        void queryClient.invalidateQueries({ queryKey: queryKeys.me });
        announce("email-verified");
      },
      endSession: () => {
        dropSession(queryClient);
        announce();
      },
      logout: async () => {
        try {
          await api.logout();
        } catch {
          // The session is dropped locally even when the server call fails.
        }
        dropSession(queryClient);
        announce();
      },
    };
  }, [me, queryClient]);

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthValue {
  const value = useContext(AuthContext);
  const queryClient = useQueryClient();
  if (!value) throw new Error("useAuth must be used inside AuthProvider");
  // The context follows the cache one task later (query observers are notified asynchronously),
  // but a navigation right after a sign-in or sign-out is synchronous: the guard or the login page
  // would still see the old session and bounce through /login or /. Read the cache when rendering.
  const session = queryClient.getQueryData<SessionInfo | null>(queryKeys.me) ?? null;
  return session === value.session ? value : { ...value, session };
}
