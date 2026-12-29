import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { setCsrfToken } from "../api/client";
import type { MembershipRole, Project } from "../api/endpoints";
import App from "../App";
import { AuthProvider } from "../auth/AuthProvider";
import { ToastProvider } from "../components/Toasts";
import { permissionsBody } from "./permissions";

export { permissionsBody };

type Handler = (request: Request) => Response | Promise<Response>;

export const json = (body: unknown, status = 200) => Response.json(body, { status });

export const problem = (status: number, title: string, extra: object = {}) =>
  new Response(JSON.stringify({ type: "about:blank", title, status, ...extra }), {
    status,
    headers: { "Content-Type": "application/problem+json" },
  });

/**
 * Replaces the global fetch with a router keyed by "METHOD /path" (no query string). Unknown
 * routes answer 501, so a test fails visibly on a call it did not expect. Returns the mock.
 */
export function mockApi(routes: Record<string, Handler>) {
  const mock = vi.fn(async (input: RequestInfo | URL) => {
    const request = input instanceof Request ? input : new Request(input);
    const url = new URL(request.url);
    const handler = routes[`${request.method} ${url.pathname}`];
    if (!handler && request.method === "GET" && url.pathname === "/api/v1/permissions") {
      // Derived from the session and project list the test already serves.
      const me = routes["GET /api/v1/auth/me"];
      const list = routes["GET /api/v1/projects"];
      const who = me
        ? ((await (await me(request)).json()) as { role?: MembershipRole | null })
        : {};
      const projects = list
        ? (((await (await list(request)).json()) as { items?: Project[] }).items ?? [])
        : [];
      return json(permissionsBody(who.role, projects));
    }
    if (!handler && request.method === "GET" && url.pathname === "/api/v1/auth/account-deletion") {
      return json({ organizations: [] });
    }
    // Most installations have no on-call schedule; the dashboard asks on every load.
    if (!handler && request.method === "GET" && url.pathname === "/api/v1/on-call/schedules")
      return json({ items: [] });
    if (
      !handler &&
      request.method === "GET" &&
      /^\/api\/v1\/projects\/[^/]+\/on-call$/.test(url.pathname)
    )
      return json({ schedule: null, now: null });
    // Nor a Telegram bot; the schedules, the profile and the channels ask for it.
    if (!handler && request.method === "GET" && url.pathname === "/api/v1/on-call/contacts")
      return json({ telegramBot: false, telegramUserIds: [] });
    if (!handler && request.method === "GET" && url.pathname === "/api/v1/telegram/account")
      return json({ botUsername: null, linked: false, active: false, name: null, linkedAt: null });
    if (!handler) return problem(501, "Not implemented yet");
    return handler(request);
  });
  vi.stubGlobal("fetch", mock);
  return mock;
}

export const session = {
  user: { id: "u1", login: "admin", displayName: "Admin", isPlatformAdmin: false },
  organization: { id: "t1", slug: "acme", name: "Acme" },
  role: "owner",
  csrfToken: "csrf-1",
  expiresAt: "2030-01-01T00:00:00Z",
  features: [] as string[],
  mustChangePassword: false,
};

export const signedIn = { "GET /api/v1/auth/me": () => json(session) };

export function renderApp(path: string) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  const view = render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[path]}>
        <AuthProvider>
          <ToastProvider>
            <App />
          </ToastProvider>
        </AuthProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  );
  return { ...view, queryClient };
}

afterEach(() => {
  vi.unstubAllGlobals();
  setCsrfToken(null);
});
