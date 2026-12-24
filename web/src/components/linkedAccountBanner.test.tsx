import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { json, mockApi, problem, renderApp, session } from "../test/utils";

const TEXT = /This account already existed with a password/;
const google = {
  provider: "google",
  email: "ada@example.com",
  createdAt: "2026-01-01T00:00:00Z",
  lastLoginAt: null,
};
const routes = (linkedBySignIn: boolean, userId = "u1") => ({
  "GET /api/v1/auth/me": () =>
    json({ ...session, linkedBySignIn, user: { ...session.user, id: userId } }),
  "GET /api/v1/monitors": () =>
    json({ summary: { up: 0, down: 0, paused: 0, unknown: 0 }, items: [] }),
});
const methods = (passwordLoginEnabled = true) => ({
  "GET /api/v1/auth/identities": () =>
    json({ items: [google], passwordSet: true, passwordLoginEnabled }),
});
const identityCalls = (mock: ReturnType<typeof mockApi>) =>
  mock.mock.calls.filter(([r]) => (r as Request).url.endsWith("/auth/identities"));

describe("the notice after a sign-in linked an account", () => {
  beforeEach(() => sessionStorage.clear());

  it("names the provider and leads to the password change", async () => {
    mockApi({ ...routes(true), ...methods() });
    renderApp("/");
    expect(await screen.findByText(TEXT)).toHaveTextContent("You signed in with Google.");
    expect(screen.getByRole("link", { name: "Change password" })).toHaveAttribute(
      "href",
      "/profile",
    );
  });

  it("still shows when the sign-in methods cannot be loaded", async () => {
    mockApi({
      ...routes(true),
      "GET /api/v1/auth/identities": () => problem(500, "Boom"),
    });
    renderApp("/");
    expect(await screen.findByText(TEXT)).toHaveTextContent("You signed in with a provider.");
  });

  it("is not shown after an ordinary sign-in", async () => {
    const mock = mockApi({ ...routes(false), ...methods() });
    renderApp("/");
    expect(await screen.findByRole("heading", { name: "Monitors" })).toBeInTheDocument();
    expect(screen.queryByText(TEXT)).not.toBeInTheDocument();
    expect(identityCalls(mock)).toHaveLength(0);
  });

  it("is not shown while password sign-in is off", async () => {
    const mock = mockApi({ ...routes(true), ...methods(false) });
    renderApp("/");
    expect(await screen.findByRole("heading", { name: "Monitors" })).toBeInTheDocument();
    await waitFor(() => expect(identityCalls(mock)).toHaveLength(1));
    expect(screen.queryByText(TEXT)).not.toBeInTheDocument();
  });

  it("stays dismissed for this user after a reload, not for another one", async () => {
    mockApi({ ...routes(true), ...methods() });
    const first = renderApp("/");
    await userEvent.click(await screen.findByRole("button", { name: "Dismiss" }));
    expect(screen.queryByText(TEXT)).not.toBeInTheDocument();
    first.unmount();

    const second = renderApp("/");
    expect(await screen.findByRole("heading", { name: "Monitors" })).toBeInTheDocument();
    expect(screen.queryByText(TEXT)).not.toBeInTheDocument();
    second.unmount();

    mockApi({ ...routes(true, "u2"), ...methods() });
    renderApp("/");
    expect(await screen.findByText(TEXT)).toBeInTheDocument();
  });
});
