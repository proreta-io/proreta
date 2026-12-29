import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { json, mockApi, problem, renderApp, session, signedIn } from "../test/utils";

const profile = (passwordSet = true) => ({
  ...signedIn,
  "GET /api/v1/auth/identities": () => json({ items: [], passwordSet, passwordLoginEnabled: true }),
  "GET /api/v1/auth/providers": () =>
    json({ providers: [], passwordLoginEnabled: true, registrationEnabled: false }),
  "GET /api/v1/auth/api-tokens": () => json({ items: [] }),
});
const organizations = (...items: { id: string; name: string; needsOwner: boolean }[]) => ({
  "GET /api/v1/auth/account-deletion": () => json({ organizations: items }),
});
const acme = { id: "t1", name: "Acme", needsOwner: false };
const POST = "POST /api/v1/auth/account-deletion";

async function openDialog() {
  await userEvent.click(await screen.findByRole("button", { name: "Delete account" }));
  return within(screen.getByRole("dialog", { name: "Delete your account?" }));
}

describe("delete the own account", () => {
  it("names the organizations that close, sends them and goes to the sign-in page", async () => {
    let body: unknown;
    mockApi({
      ...profile(),
      ...organizations(acme),
      [POST]: async (r) => {
        body = await r.json();
        return new Response(null, { status: 204 });
      },
    });
    renderApp("/profile");
    const dialog = await openDialog();
    expect(
      within(dialog.getByRole("list", { name: "Organizations that close" })).getByText("Acme"),
    ).toBeInTheDocument();
    expect(dialog.getByLabelText("Your current password")).toHaveFocus();

    await userEvent.click(dialog.getByRole("button", { name: "Delete account" }));
    expect(dialog.getByText("Enter your current password")).toBeInTheDocument();
    expect(body).toBeUndefined();

    await userEvent.type(dialog.getByLabelText("Your current password"), "old passphrase 1");
    await userEvent.click(dialog.getByRole("button", { name: "Delete account" }));
    expect(await screen.findByRole("button", { name: /^Sign in/ })).toBeInTheDocument();
    expect(body).toEqual({ currentPassword: "old passphrase 1", organizationIds: ["t1"] });
  });

  it("shows a wrong password on its field and keeps the dialog open", async () => {
    mockApi({
      ...profile(),
      [POST]: () =>
        problem(422, "Validation failed", {
          type: "urn:proreta:problem:validation",
          fieldErrors: [{ field: "currentPassword", message: "is not correct" }],
        }),
    });
    renderApp("/profile");
    const dialog = await openDialog();
    await userEvent.type(dialog.getByLabelText("Your current password"), "wrong");
    await userEvent.click(dialog.getByRole("button", { name: "Delete account" }));
    expect(await dialog.findByText("Current password is not correct")).toBeInTheDocument();
    expect(dialog.getByLabelText("Your current password")).toBeInvalid();
  });

  it("shows an organization that the server names after the dialog opened", async () => {
    let items: (typeof acme)[] = [];
    mockApi({
      ...profile(),
      "GET /api/v1/auth/account-deletion": () => json({ organizations: items }),
      [POST]: () => {
        items = [acme];
        return problem(409, "Your organizations changed", {
          type: "urn:proreta:problem:organizations-changed",
          detail: "Deleting the account would also delete Acme. Confirm this first.",
        });
      },
    });
    renderApp("/profile");
    const dialog = await openDialog();
    expect(dialog.queryByRole("list")).not.toBeInTheDocument();
    await userEvent.type(dialog.getByLabelText("Your current password"), "old passphrase 1");
    await userEvent.click(dialog.getByRole("button", { name: "Delete account" }));
    expect(await dialog.findByRole("alert")).toHaveTextContent("would also delete Acme");
    expect(await dialog.findByRole("list", { name: "Organizations that close" })).toHaveTextContent(
      "Acme",
    );
  });

  it("does not offer the deletion to the only owner of an organization with other people", async () => {
    mockApi({ ...profile(), ...organizations({ ...acme, needsOwner: true }) });
    renderApp("/profile");
    expect(
      await screen.findByRole("list", { name: "Organizations that need another owner" }),
    ).toHaveTextContent("Acme");
    expect(screen.queryByRole("button", { name: "Delete account" })).not.toBeInTheDocument();
  });

  it("does not ask for a password right after a provider sign-in", async () => {
    let body: unknown;
    mockApi({
      ...profile(false),
      "GET /api/v1/auth/me": () => json({ ...session, currentPasswordRequired: false }),
      [POST]: async (r) => {
        body = await r.json();
        return new Response(null, { status: 204 });
      },
    });
    renderApp("/profile");
    const dialog = await openDialog();
    expect(dialog.queryByLabelText("Your current password")).not.toBeInTheDocument();
    await userEvent.click(dialog.getByRole("button", { name: "Delete account" }));
    await waitFor(() => expect(body).toEqual({ organizationIds: [] }));
  });

  it("asks a person without a password to sign in with the provider again", async () => {
    mockApi(profile(false));
    renderApp("/profile");
    expect(await screen.findByText(/sign in with your provider again/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Delete account" })).not.toBeInTheDocument();
  });

  it("does not offer the deletion to a platform admin", async () => {
    mockApi({
      ...profile(),
      "GET /api/v1/auth/me": () =>
        json({ ...session, user: { ...session.user, isPlatformAdmin: true } }),
    });
    renderApp("/profile");
    expect(await screen.findByText(/You are a platform admin/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Delete account" })).not.toBeInTheDocument();
  });
});
