import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { json, mockApi, renderApp, signedIn } from "../test/utils";

const base = {
  "GET /api/v1/auth/identities": () =>
    json({ items: [], passwordSet: true, passwordLoginEnabled: true }),
  "GET /api/v1/auth/providers": () =>
    json({ providers: [], passwordLoginEnabled: true, registrationEnabled: false }),
};

const live = {
  id: "t1",
  name: "Claude agent",
  scope: "write",
  createdAt: "2026-12-01T10:00:00Z",
  expiresAt: "2099-03-01T10:00:00Z",
};
const revoked = {
  ...live,
  id: "t2",
  name: "Old script",
  scope: "read",
  revokedAt: "2026-12-02T10:00:00Z",
};

describe("API tokens on the profile page", () => {
  it("lists tokens, hides revoke on a revoked one", async () => {
    mockApi({
      ...signedIn,
      ...base,
      "GET /api/v1/auth/api-tokens": () => json({ items: [live, revoked] }),
    });
    renderApp("/profile");
    const list = await screen.findByRole("list", { name: "API tokens" });
    expect(within(list).getByText("Claude agent")).toBeInTheDocument();
    expect(within(list).getByText("Revoked")).toBeInTheDocument();
    expect(within(list).getAllByRole("button")).toHaveLength(1);
  });

  it("creates a token and shows the secret once", async () => {
    let body: unknown;
    let items: unknown[] = [];
    mockApi({
      ...signedIn,
      ...base,
      "GET /api/v1/auth/api-tokens": () => json({ items }),
      "POST /api/v1/auth/api-tokens": async (r) => {
        body = await r.json();
        items = [live];
        return json({ token: "prt_" + "A".repeat(43), apiToken: live }, 201);
      },
    });
    renderApp("/profile");
    await userEvent.type(await screen.findByLabelText("Token name"), "Claude agent");
    await userEvent.selectOptions(screen.getByLabelText("Access"), "write");
    await userEvent.click(screen.getByRole("button", { name: "Create token" }));
    expect(await screen.findByDisplayValue(/^prt_A{43}$/)).toBeInTheDocument();
    expect(body).toEqual({ name: "Claude agent", scope: "write", expiresInDays: 90 });
    expect(await screen.findByRole("list", { name: "API tokens" })).toHaveTextContent(
      "Claude agent",
    );
    await userEvent.click(screen.getByRole("button", { name: "Done" }));
    expect(screen.queryByDisplayValue(/^prt_/)).not.toBeInTheDocument();
  });

  it("revokes after confirmation", async () => {
    let revokedId = "";
    mockApi({
      ...signedIn,
      ...base,
      "GET /api/v1/auth/api-tokens": () => json({ items: [live] }),
      "DELETE /api/v1/auth/api-tokens/t1": () => {
        revokedId = "t1";
        return new Response(null, { status: 204 });
      },
    });
    renderApp("/profile");
    await userEvent.click(await screen.findByRole("button", { name: "Revoke Claude agent" }));
    await userEvent.click(screen.getByRole("button", { name: "Revoke" }));
    expect(await screen.findByText("Token revoked")).toBeInTheDocument();
    expect(revokedId).toBe("t1");
  });

  it("refuses a bad expiry before sending", async () => {
    mockApi({ ...signedIn, ...base, "GET /api/v1/auth/api-tokens": () => json({ items: [] }) });
    renderApp("/profile");
    await userEvent.type(await screen.findByLabelText("Token name"), "x");
    await userEvent.clear(screen.getByLabelText("Expires in (days)"));
    await userEvent.type(screen.getByLabelText("Expires in (days)"), "400");
    expect(screen.getByRole("button", { name: "Create token" })).toBeDisabled();
    expect(screen.getByText("Enter a whole number from 1 to 365")).toBeInTheDocument();
  });
});
