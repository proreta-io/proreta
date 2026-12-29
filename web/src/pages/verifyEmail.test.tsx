import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { json, mockApi, problem, renderApp, session } from "../test/utils";

const noSession = { "GET /api/v1/auth/me": () => problem(401, "Not authenticated") };
const providers = (emailEnabled: boolean) => ({
  "GET /api/v1/auth/providers": () =>
    json({
      providers: [],
      passwordLoginEnabled: true,
      registrationEnabled: true,
      emailEnabled,
      passwordResetEnabled: emailEnabled,
      emailVerificationEnabled: emailEnabled,
    }),
});
const user = (login: string, emailVerified: boolean, isSystemAdmin = false) => ({
  "GET /api/v1/auth/me": () =>
    json({ ...session, user: { ...session.user, login, emailVerified, isSystemAdmin } }),
  "GET /api/v1/monitors": () =>
    json({ summary: { up: 0, down: 0, paused: 0, unknown: 0 }, items: [] }),
});

const requests = (mock: ReturnType<typeof mockApi>, method: string, path: string) =>
  mock.mock.calls
    .map(([r]) => r as Request)
    .filter((r) => r.method === method && new URL(r.url).pathname === path);

describe("the verification page", () => {
  it("verifies the token of the link once, without a session", async () => {
    const mock = mockApi({
      ...noSession,
      "POST /api/v1/auth/verify-email": () => new Response(null, { status: 204 }),
    });
    renderApp("/verify-email#TOKEN-123");
    expect(await screen.findByText("Your email address is verified.")).toBeInTheDocument();
    const calls = requests(mock, "POST", "/api/v1/auth/verify-email");
    expect(calls).toHaveLength(1);
    expect(await calls[0]!.clone().json()).toEqual({ token: "TOKEN-123" });
    expect(new URL(calls[0]!.url).search).toBe("");
    expect(screen.getByRole("link", { name: "Go to sign in" })).toHaveAttribute("href", "/login");
    expect(globalThis.location.hash).toBe("");
  });

  it("offers the way back into the app to a signed-in user", async () => {
    mockApi({
      ...user("ada@example.com", false),
      ...providers(true),
      "POST /api/v1/auth/verify-email": () => new Response(null, { status: 204 }),
    });
    renderApp("/verify-email#TOKEN-123");
    expect(await screen.findByText("Your email address is verified.")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Continue to Proreta" })).toHaveAttribute("href", "/");
  });

  it("says the same thing for every link that does not work", async () => {
    mockApi({
      ...noSession,
      "POST /api/v1/auth/verify-email": () =>
        problem(404, "Not found", { type: "urn:proreta:problem:not-found" }),
    });
    renderApp("/verify-email#USED");
    expect(await screen.findByText("This link is not valid.")).toBeInTheDocument();
    expect(screen.getByText(/expired, been used or been replaced/)).toBeInTheDocument();
  });

  it("says when to try again after too many attempts", async () => {
    mockApi({
      ...noSession,
      "POST /api/v1/auth/verify-email": () =>
        new Response(
          JSON.stringify({
            type: "urn:proreta:problem:rate-limited",
            title: "Slow down",
            status: 429,
          }),
          {
            status: 429,
            headers: { "Content-Type": "application/problem+json", "Retry-After": "120" },
          },
        ),
    });
    renderApp("/verify-email#T");
    expect(await screen.findByText("Too many attempts.")).toBeInTheDocument();
    expect(screen.getByText("Try again in 2 min.")).toBeInTheDocument();
  });

  it("explains a link without its token and calls nothing", async () => {
    const mock = mockApi(noSession);
    renderApp("/verify-email");
    expect(await screen.findByText("This link is incomplete.")).toBeInTheDocument();
    expect(requests(mock, "POST", "/api/v1/auth/verify-email")).toHaveLength(0);
  });
});

describe("the verification banner", () => {
  it("asks an unverified user to verify and sends the email on request", async () => {
    const mock = mockApi({
      ...user("ada@example.com", false),
      ...providers(true),
      "POST /api/v1/auth/resend-verification": () => new Response(null, { status: 204 }),
    });
    renderApp("/");
    expect(await screen.findByText("Your email address is not verified.")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Send verification email" }));
    expect(
      await screen.findByText("Verification email sent. Check your inbox."),
    ).toBeInTheDocument();
    expect(requests(mock, "POST", "/api/v1/auth/resend-verification")).toHaveLength(1);
  });

  it("says what is blocked while a verified email is required, and sends the email", async () => {
    const mock = mockApi({
      ...user("ada@example.com", false),
      ...providers(true),
      "GET /api/v1/auth/me": () =>
        json({
          ...session,
          user: { ...session.user, login: "ada@example.com", emailVerified: false },
          emailVerificationRequired: true,
        }),
      "POST /api/v1/auth/resend-verification": () => new Response(null, { status: 204 }),
    });
    renderApp("/");
    expect(await screen.findByText("Verify your email address.")).toBeInTheDocument();
    expect(
      screen.getByText(/cannot create monitors, notification channels or invitations/),
    ).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Send verification email" }));
    expect(
      await screen.findByText("Verification email sent. Check your inbox."),
    ).toBeInTheDocument();
    expect(requests(mock, "POST", "/api/v1/auth/resend-verification")).toHaveLength(1);
  });

  it("shows the wait when the server limits the resend", async () => {
    mockApi({
      ...user("ada@example.com", false),
      ...providers(true),
      "POST /api/v1/auth/resend-verification": () =>
        new Response(
          JSON.stringify({
            type: "urn:proreta:problem:rate-limited",
            title: "Slow down",
            status: 429,
          }),
          {
            status: 429,
            headers: { "Content-Type": "application/problem+json", "Retry-After": "45" },
          },
        ),
    });
    renderApp("/");
    await userEvent.click(await screen.findByRole("button", { name: "Send verification email" }));
    expect(await screen.findByText("Too many requests. Try again in 45 s.")).toBeInTheDocument();
  });

  it.each([
    ["the installation sends no email", user("ada@example.com", false), providers(false)],
    ["the address is verified", user("ada@example.com", true), providers(true)],
    ["the login is not an address", user("admin", false), providers(true)],
    ["the user is the system admin", user("ops@example.com", false, true), providers(true)],
    [
      "the providers cannot be loaded",
      user("ada@example.com", false),
      { "GET /api/v1/auth/providers": () => problem(500, "Boom") },
    ],
  ])("is not shown when %s", async (_name, me, config) => {
    const mock = mockApi({ ...me, ...config });
    renderApp("/");
    expect(await screen.findByRole("heading", { name: "Monitors" })).toBeInTheDocument();
    await waitFor(() => expect(requests(mock, "GET", "/api/v1/auth/providers")).toHaveLength(1));
    expect(screen.queryByText("Your email address is not verified.")).not.toBeInTheDocument();
  });
});

describe("a session that is out of date about the verification", () => {
  const me = (required: boolean) =>
    json({
      ...session,
      user: { ...session.user, login: "ada@example.com", emailVerified: !required },
      emailVerificationRequired: required,
    });

  it("shows the banner after a refusal when the switch was turned on after the page loaded", async () => {
    let on = false;
    mockApi({
      "GET /api/v1/auth/me": () =>
        on ? me(true) : json({ ...session, user: { ...session.user, login: "ada@example.com" } }),
      "GET /api/v1/auth/providers": () =>
        json({
          providers: [],
          passwordLoginEnabled: true,
          registrationEnabled: true,
          emailEnabled: on,
          passwordResetEnabled: on,
          emailVerificationEnabled: on,
        }),
      "POST /api/v1/monitors": () => {
        on = true;
        return problem(403, "Email address not verified", {
          type: "urn:proreta:problem:email-not-verified",
        });
      },
    });
    renderApp("/monitors/new");
    await userEvent.type(await screen.findByLabelText("Name"), "Website");
    await userEvent.type(screen.getByLabelText("URL"), "https://example.com/");
    expect(screen.queryByText("Verify your email address.")).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Create monitor" }));
    expect(await screen.findByText("Verify your email address.")).toBeInTheDocument();
    expect(screen.getByLabelText("Name")).toHaveValue("Website");
  });

  it("tells the other tabs when the address is verified", async () => {
    mockApi({
      "GET /api/v1/auth/me": () => me(false),
      "POST /api/v1/auth/verify-email": () => new Response(null, { status: 204 }),
    });
    const other = new BroadcastChannel("proreta-session");
    const received = vi.fn();
    other.onmessage = (event: MessageEvent<unknown>) => void received(event.data);
    renderApp("/verify-email#TOKEN-123");
    await waitFor(() => expect(received).toHaveBeenCalledWith({ type: "email-verified" }));
    other.close();
  });

  it("drops the banner when another tab verified the address, and keeps the page", async () => {
    let required = true;
    const mock = mockApi({
      ...providers(true),
      "GET /api/v1/auth/me": () => me(required),
      "GET /api/v1/monitors": () =>
        json({ summary: { up: 0, down: 0, paused: 0, unknown: 0 }, items: [] }),
    });
    renderApp("/");
    expect(await screen.findByText("Verify your email address.")).toBeInTheDocument();
    await waitFor(() => expect(requests(mock, "GET", "/api/v1/monitors")).toHaveLength(1));
    required = false;
    const other = new BroadcastChannel("proreta-session");
    other.postMessage({ type: "email-verified" });
    other.close();
    await waitFor(() =>
      expect(screen.queryByText("Verify your email address.")).not.toBeInTheDocument(),
    );
    expect(requests(mock, "GET", "/api/v1/monitors")).toHaveLength(1);
  });
});

describe("a create refused because the email is not verified", () => {
  const refused = () =>
    problem(403, "Email address not verified", {
      type: "urn:proreta:problem:email-not-verified",
      detail: "Verify your email address first.",
    });
  const usage = {
    "GET /api/v1/usage": () =>
      json({
        plan: { code: "free", name: "Free" },
        limits: { monitors: 3, heartbeats: 3, channels: 3, members: 3 },
        usage: { monitors: 0, heartbeats: 0, channels: 0, members: 1 },
      }),
  };

  it("is shown by the monitor form", async () => {
    mockApi({ ...user("ada@example.com", false), ...usage, "POST /api/v1/monitors": refused });
    renderApp("/monitors/new");
    await userEvent.type(await screen.findByLabelText("Name"), "Website");
    await userEvent.type(screen.getByLabelText("URL"), "https://example.com/");
    await userEvent.click(screen.getByRole("button", { name: "Create monitor" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Verify your email address first.");
  });

  it("is shown by the channel form", async () => {
    mockApi({
      ...user("ada@example.com", false),
      ...usage,
      "GET /api/v1/channels": () => json({ items: [] }),
      "POST /api/v1/channels": refused,
    });
    renderApp("/channels");
    await userEvent.click(await screen.findByRole("button", { name: "Add channel" }));
    await userEvent.type(screen.getByLabelText("Name"), "ops");
    await userEvent.type(
      screen.getByLabelText("Slack webhook URL"),
      "https://hooks.slack.com/services/T0/B0/x",
    );
    await userEvent.click(screen.getByRole("button", { name: "Add channel" }));
    expect(await screen.findByText("Verify your email address first.")).toBeInTheDocument();
  });

  it("is shown by the invite dialog", async () => {
    mockApi({
      ...user("ada@example.com", false),
      "GET /api/v1/members": () => json({ items: [] }),
      "GET /api/v1/invitations": () => json({ items: [] }),
      "POST /api/v1/invitations": refused,
    });
    renderApp("/members");
    await userEvent.click(await screen.findByRole("button", { name: "Invite someone" }));
    const dialog = await screen.findByRole("dialog", { name: "Invite someone" });
    await userEvent.click(within(dialog).getByRole("button", { name: "Create link" }));
    expect(await within(dialog).findByText("Verify your email address first.")).toBeInTheDocument();
  });
});
