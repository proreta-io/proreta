import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { getCsrfToken } from "../api/client";
import { json, mockApi, problem, renderApp } from "../test/utils";

const noSession = { "GET /api/v1/auth/me": () => problem(401, "Unauthenticated") };
const config = (registrationEnabled: boolean) => ({
  "GET /api/v1/public/config": () => json({ registrationEnabled }),
});

const registered = {
  user: { id: "u2", login: "owner@example.com", displayName: "" },
  organization: { id: "t2", slug: "owner-k3x9qa", name: "example.com" },
  role: "owner",
  csrfToken: "csrf-reg",
  expiresAt: "2030-01-01T00:00:00Z",
  features: [],
};

const PASSWORD = "correct horse battery";

async function fill(email: string, password: string, confirm = password) {
  if (email) await userEvent.type(await screen.findByLabelText("Email"), email);
  if (password) await userEvent.type(screen.getByLabelText("Password"), password);
  if (confirm) await userEvent.type(screen.getByLabelText("Confirm password"), confirm);
  await userEvent.click(screen.getByRole("button", { name: "Create account" }));
}

const registerCalls = (fetchMock: ReturnType<typeof mockApi>) =>
  fetchMock.mock.calls.map(([r]) => r as Request).filter((r) => r.url.endsWith("/auth/register"));

describe("registration links", () => {
  it("shows Create account on the login page only when registration is enabled", async () => {
    mockApi({ ...noSession, ...config(true) });
    const { unmount } = renderApp("/login");
    expect(await screen.findByRole("link", { name: "Create account" })).toHaveAttribute(
      "href",
      "/register",
    );
    unmount();

    const disabled = mockApi({ ...noSession, ...config(false) });
    const second = renderApp("/login");
    expect(await screen.findByRole("heading", { name: "Sign in" })).toBeInTheDocument();
    await waitFor(() =>
      expect(disabled.mock.calls.some(([r]) => (r as Request).url.endsWith("/public/config"))).toBe(
        true,
      ),
    );
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(screen.queryByRole("link", { name: "Create account" })).not.toBeInTheDocument();
    second.unmount();

    // The public config cannot be loaded (every unknown route answers 501): no link either.
    mockApi({ ...noSession });
    renderApp("/login");
    expect(await screen.findByLabelText("Email or login")).toHaveAttribute("type", "text");
    expect(screen.queryByRole("link", { name: "Create account" })).not.toBeInTheDocument();
  });

  it("shows Sign in on the register page when enabled, and a notice when disabled", async () => {
    mockApi({ ...noSession, ...config(true) });
    const { unmount } = renderApp("/register");
    expect(await screen.findByRole("link", { name: "Sign in" })).toHaveAttribute("href", "/login");
    unmount();

    mockApi({ ...noSession, ...config(false) });
    renderApp("/register");
    expect(
      (await screen.findByText("Registration is turned off.")).closest("[role=status]"),
    ).toHaveTextContent("Registration is turned off. Ask the administrator for an account.");
    expect(screen.queryByLabelText("Email")).not.toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Sign in" })).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Go to sign in" })).toHaveAttribute("href", "/login");
  });
});

describe("register page", () => {
  it("checks the password rules as you type", async () => {
    mockApi({ ...noSession, ...config(true) });
    renderApp("/register");
    await userEvent.type(await screen.findByLabelText("Email"), "owner@example.com");
    await userEvent.type(screen.getByLabelText("Password"), "short");
    expect(screen.getByLabelText("Password")).toHaveAccessibleDescription(
      "12 to 128 characters: not met yet Not your email: met A passphrase works well.",
    );
    await userEvent.clear(screen.getByLabelText("Password"));
    await userEvent.type(screen.getByLabelText("Password"), "owner@example.com");
    expect(screen.getByLabelText("Password")).toHaveAccessibleDescription(
      expect.stringContaining("Not your email: not met"),
    );
    await userEvent.clear(screen.getByLabelText("Password"));
    await userEvent.type(screen.getByLabelText("Password"), PASSWORD);
    await userEvent.type(screen.getByLabelText("Confirm password"), PASSWORD);
    expect(screen.getByLabelText("Confirm password")).toHaveAccessibleDescription("Matches");
  });

  it("checks the fields on the client and does not call the server", async () => {
    const fetchMock = mockApi({ ...noSession, ...config(true) });
    renderApp("/register");
    await screen.findByRole("heading", { name: "Create account" });
    await fill("", "", "");
    expect(screen.getByRole("alert")).toHaveTextContent("Check the highlighted fields.");
    const email = screen.getByLabelText("Email");
    expect(email).toHaveAttribute("aria-invalid", "true");
    expect(email).toHaveAccessibleDescription("Enter your email address");
    // The error first, then the live password rules.
    expect(screen.getByLabelText("Password")).toHaveAccessibleDescription(
      expect.stringMatching(
        /^Use at least 12 characters 12 to 128 characters: not met.*Not your email/,
      ),
    );

    await fill("jörg@example.com", "short");
    expect(screen.getByLabelText("Email")).toHaveAccessibleDescription(
      "Use only letters a-z, digits and ._+-!#$%&'*/=?^{|}~ @",
    );

    await userEvent.clear(screen.getByLabelText("Email"));
    await userEvent.clear(screen.getByLabelText("Password"));
    await userEvent.clear(screen.getByLabelText("Confirm password"));
    await fill("owner@example.com", PASSWORD, "something else entirely");
    expect(screen.getByLabelText("Confirm password")).toHaveAccessibleDescription(
      "The passwords do not match",
    );
    expect(registerCalls(fetchMock)).toHaveLength(0);
  });

  it("registers, keeps the CSRF token and lands on the empty monitors page", async () => {
    let session: typeof registered | null = null;
    const fetchMock = mockApi({
      "GET /api/v1/auth/me": () => (session ? json(session) : problem(401, "Unauthenticated")),
      ...config(true),
      "POST /api/v1/auth/register": () => {
        session = registered;
        return json(registered, 201);
      },
      "GET /api/v1/monitors": () =>
        json({ summary: { up: 0, down: 0, paused: 0, unknown: 0 }, items: [] }),
      "GET /api/v1/usage": () =>
        json({
          plan: { key: "free", name: "Free" },
          limits: { monitors: 3, heartbeats: 1, channels: 1, members: 3 },
          usage: { monitors: 0, heartbeats: 0, channels: 0, members: 1 },
        }),
    });
    renderApp("/register");
    await fill("  Owner@Example.com ", PASSWORD);

    expect(await screen.findByRole("heading", { name: "Start your first monitor" })).toBeVisible();
    expect(await screen.findByText("Your Free plan includes 3 monitors.")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Add monitor" })).toHaveAttribute(
      "href",
      "/monitors/new",
    );
    expect(
      within(screen.getByRole("banner")).getByRole("button", { name: /, account$/ }),
    ).toHaveAttribute("title", "owner@example.com");
    expect(getCsrfToken()).toBe("csrf-reg");

    const [call] = registerCalls(fetchMock);
    expect(await call?.json()).toEqual({ email: "owner@example.com", password: PASSWORD });
    // Like login, registration needs no CSRF header (there is no session yet).
    expect(call?.headers.get("X-CSRF-Token")).toBeNull();
  });

  it("sends the optional name trimmed, and rejects invisible characters on the client", async () => {
    const fetchMock = mockApi({
      "GET /api/v1/auth/me": () => problem(401, "Unauthenticated"),
      ...config(true),
      "POST /api/v1/auth/register": () => problem(503, "Unavailable"),
    });
    renderApp("/register");
    const name = await screen.findByLabelText("Your name");
    await userEvent.type(name, "Ann\u200dLee");
    await fill("owner@example.com", PASSWORD);
    expect(await screen.findByText("Remove control or invisible characters")).toBeInTheDocument();
    expect(registerCalls(fetchMock)).toHaveLength(0);

    await userEvent.clear(name);
    await userEvent.type(name, "  Ann Lee ");
    await userEvent.click(screen.getByRole("button", { name: "Create account" }));
    await waitFor(() => expect(registerCalls(fetchMock)).toHaveLength(1));
    const [call] = registerCalls(fetchMock);
    expect(await call?.json()).toEqual({
      email: "owner@example.com",
      password: PASSWORD,
      displayName: "Ann Lee",
    });
  });

  it.each([
    [
      "an email that is taken",
      () =>
        problem(409, "This email is already registered", {
          type: "urn:proreta:problem:email-taken",
        }),
      "Email",
      "This email is already registered. Sign in instead.",
    ],
    [
      "a server-side policy failure",
      () =>
        problem(422, "Validation failed", {
          type: "urn:proreta:problem:validation",
          fieldErrors: [{ field: "password", message: "must not be the same as the email" }],
        }),
      "Password",
      "Password must not be the same as the email",
    ],
  ])("maps %s to the field", async (_name, answer, label, message) => {
    mockApi({ ...noSession, ...config(true), "POST /api/v1/auth/register": answer });
    renderApp("/register");
    await fill("owner@example.com", PASSWORD);
    const field = await screen.findByLabelText(label);
    await waitFor(() => expect(field).toHaveAttribute("aria-invalid", "true"));
    expect(field).toHaveAccessibleDescription(expect.stringContaining(message));
    expect(screen.getByRole("button", { name: "Create account" })).toBeEnabled();
  });

  it("explains a disabled registration answered by the server", async () => {
    mockApi({
      ...noSession,
      ...config(true),
      "POST /api/v1/auth/register": () =>
        problem(403, "Registration is turned off", {
          type: "urn:proreta:problem:registration-disabled",
        }),
    });
    renderApp("/register");
    await fill("owner@example.com", PASSWORD);
    expect(
      (await screen.findByText("Registration is turned off.")).closest("[role=status]"),
    ).toHaveTextContent("Registration is turned off. Ask the administrator for an account.");
    expect(screen.queryByRole("button", { name: "Create account" })).not.toBeInTheDocument();
  });

  it("shows the Retry-After of a rate-limited registration", async () => {
    mockApi({
      ...noSession,
      ...config(true),
      "POST /api/v1/auth/register": () =>
        new Response(
          JSON.stringify({
            type: "urn:proreta:problem:rate-limited",
            title: "Too many attempts",
            status: 429,
          }),
          {
            status: 429,
            headers: { "Content-Type": "application/problem+json", "Retry-After": "90" },
          },
        ),
    });
    renderApp("/register");
    await fill("owner@example.com", PASSWORD);
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Too many attempts. Try again in 1 min.",
    );
  });
});

describe("human check", () => {
  const protectedConfig = {
    "GET /api/v1/public/config": () =>
      json({ registrationEnabled: true, turnstileSiteKey: "0xSite" }),
  };
  type Options = {
    sitekey: string;
    callback: (token: string) => void;
    "expired-callback": () => void;
    "error-callback": () => boolean;
  };
  const script = () =>
    document.querySelector<HTMLScriptElement>('script[src^="https://challenges.cloudflare.com/"]');

  /** Installs a fake `window.turnstile`; `widgets` are the options of every rendered widget. */
  function fakeTurnstile() {
    const widgets: Options[] = [];
    const api = {
      render: vi.fn((_: HTMLElement, options: Options) => `w${widgets.push(options)}`),
      remove: vi.fn(),
    };
    vi.stubGlobal("turnstile", api);
    return { ...api, widgets };
  }

  afterEach(() => vi.unstubAllGlobals());

  it("loads nothing without a site key or with an invitation", async () => {
    const turnstile = fakeTurnstile();
    mockApi({ ...noSession, ...config(true) });
    const { unmount } = renderApp("/register");
    await screen.findByRole("link", { name: "Sign in" });
    unmount();

    mockApi({ ...noSession, ...protectedConfig });
    renderApp("/invite#token=abc");
    await screen.findByRole("heading");
    expect(turnstile.render).not.toHaveBeenCalled();
    expect(script()).toBeNull();
  });

  it("needs a token, sends it once and asks for a new one after a refusal", async () => {
    const turnstile = fakeTurnstile();
    const fetchMock = mockApi({
      ...noSession,
      ...protectedConfig,
      "POST /api/v1/auth/register": () =>
        problem(403, "The human check failed", { type: "urn:proreta:problem:challenge-failed" }),
    });
    const { unmount } = renderApp("/register");
    await waitFor(() => expect(turnstile.widgets).toHaveLength(1));
    expect(turnstile.widgets[0]?.sitekey).toBe("0xSite");

    await fill("owner@example.com", PASSWORD);
    expect(screen.getByRole("alert")).toHaveTextContent("Complete the human check first");
    act(() => turnstile.widgets[0]?.callback("old"));
    act(() => turnstile.widgets[0]?.["expired-callback"]());
    await userEvent.click(screen.getByRole("button", { name: "Create account" }));
    expect(registerCalls(fetchMock)).toHaveLength(0);

    act(() => turnstile.widgets[0]?.callback("tok-1"));
    await userEvent.click(screen.getByRole("button", { name: "Create account" }));
    expect(await screen.findByText(/The human check failed/)).toBeInTheDocument();
    expect(await registerCalls(fetchMock)[0]?.json()).toEqual({
      email: "owner@example.com",
      password: PASSWORD,
      turnstileToken: "tok-1",
    });

    // The used token is gone with its widget.
    await waitFor(() => expect(turnstile.widgets).toHaveLength(2));
    expect(turnstile.remove).toHaveBeenCalledWith("w1");
    await userEvent.click(screen.getByRole("button", { name: "Create account" }));
    expect(registerCalls(fetchMock)).toHaveLength(1);

    unmount();
    expect(turnstile.remove).toHaveBeenCalledWith("w2");
  });

  it("explains a check that cannot be verified now", async () => {
    const turnstile = fakeTurnstile();
    mockApi({
      ...noSession,
      ...protectedConfig,
      "POST /api/v1/auth/register": () =>
        problem(503, "Unavailable", { type: "urn:proreta:problem:challenge-unavailable" }),
    });
    renderApp("/register");
    await waitFor(() => expect(turnstile.widgets).toHaveLength(1));
    act(() => turnstile.widgets[0]?.callback("tok"));
    await fill("owner@example.com", PASSWORD);
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "The human check is unavailable now. Try again later.",
    );
  });

  it("says when the script or the widget is blocked, and recovers", async () => {
    mockApi({ ...noSession, ...protectedConfig });
    const { unmount } = renderApp("/register");
    await waitFor(() => expect(script()).not.toBeNull());
    act(() => {
      script()?.dispatchEvent(new Event("error"));
    });
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "The human check did not load. Allow challenges.cloudflare.com",
    );
    expect(script()).toBeNull();
    unmount();

    // The next visit loads the script again.
    renderApp("/register");
    await waitFor(() => expect(script()).not.toBeNull());
    const turnstile = fakeTurnstile();
    act(() => {
      script()?.dispatchEvent(new Event("load"));
    });
    await waitFor(() => expect(turnstile.widgets).toHaveLength(1));
    act(() => {
      turnstile.widgets[0]?.["error-callback"]();
    });
    expect(screen.getByRole("alert")).toHaveTextContent("The human check did not load.");
    act(() => turnstile.widgets[0]?.callback("tok"));
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    script()?.remove();
  });
});
