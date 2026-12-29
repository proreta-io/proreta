import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { getCsrfToken } from "../api/client";
import type { Invitation, Member, MonitorDetail } from "../api/endpoints";
import { json, mockApi, permissionsBody, problem, renderApp, session } from "../test/utils";

const as = (role: string | null, over: object = {}) => ({
  "GET /api/v1/auth/me": () => json({ ...session, role, ...over }),
});

const member = (over: Partial<Member> = {}): Member => ({
  userId: "u2",
  login: "bob@example.com",
  displayName: "",
  role: "member",
  joinedAt: "2026-10-02T00:00:00Z",
  isPlatformAdmin: false,
  isSystemAdmin: false,
  ...over,
});

const me = member({ userId: "u1", login: "admin", role: "owner" });

const invitation = (over: Partial<Invitation> = {}): Invitation => ({
  id: "i1",
  role: "viewer",
  label: "Carol",
  status: "open",
  createdAt: "2026-11-01T00:00:00Z",
  expiresAt: "2026-11-08T00:00:00Z",
  createdBy: "admin",
  projectId: null,
  projectName: null,
  acceptedBy: null,
  acceptedAt: null,
  revokedAt: null,
  emailBound: false,
  ...over,
});

const requests = (mock: ReturnType<typeof mockApi>, method: string, path: string) =>
  mock.mock.calls
    .map(([r]) => r as Request)
    .filter((r) => r.method === method && new URL(r.url).pathname === path);

describe("members page", () => {
  it("shows and changes the role of one person in every project, under the person", async () => {
    const project = (id: string, name: string) => ({
      id,
      name,
      slug: id,
      isDefault: id === "d",
      allMembers: id === "d",
      role: "owner",
      monitorCount: 0,
      channelCount: 0,
      createdAt: "2026-10-01T00:00:00Z",
      updatedAt: "2026-10-01T00:00:00Z",
    });
    const bobIn = (projectRole: "member" | "maintainer") => ({
      userId: "u2",
      login: "bob@example.com",
      displayName: "",
      organizationRole: null,
      projectRole,
      effectiveRole: projectRole,
      explicit: true,
      allProjects: false,
    });
    const fetchMock = mockApi({
      ...as("owner"),
      "GET /api/v1/members": () => json({ items: [me, member({ role: null })] }),
      "GET /api/v1/invitations": () => json({ items: [] }),
      "GET /api/v1/projects": () => json({ items: [project("d", "Default"), project("w", "Web")] }),
      "GET /api/v1/projects/d/members": () => json({ items: [] }),
      "GET /api/v1/projects/w/members": () => json({ items: [bobIn("member")] }),
      "PUT /api/v1/projects/d/members/u2": () => json(bobIn("maintainer")),
      "DELETE /api/v1/projects/w/members/u2": () => new Response(null, { status: 204 }),
    });
    renderApp("/members");
    // The project roles show under the login without opening anything.
    const row = await screen.findByRole("row", { name: /bob@example.com/ });
    expect(await within(row).findByText("Web: Member")).toBeInTheDocument();

    await userEvent.click(within(row).getByRole("button", { name: "Projects of bob@example.com" }));
    const inDefault = await screen.findByLabelText("bob@example.com: role in Default");
    const inWeb = screen.getByLabelText("bob@example.com: role in Web");
    expect(inDefault).toHaveValue("");
    expect(within(inDefault).getByRole("option", { name: "No access" })).toBeInTheDocument();
    expect(inWeb).toHaveValue("member");

    await userEvent.selectOptions(inDefault, "maintainer");
    await waitFor(() =>
      expect(requests(fetchMock, "PUT", "/api/v1/projects/d/members/u2")).toHaveLength(1),
    );
    expect(await requests(fetchMock, "PUT", "/api/v1/projects/d/members/u2")[0]!.json()).toEqual({
      role: "maintainer",
    });
    // Back to the baseline removes the direct role.
    await userEvent.selectOptions(inWeb, "");
    await waitFor(() =>
      expect(requests(fetchMock, "DELETE", "/api/v1/projects/w/members/u2")).toHaveLength(1),
    );
  });

  it("shows the inherited role, not a lower direct one, in the project rows", async () => {
    const web = {
      id: "w",
      name: "Web",
      slug: "w",
      isDefault: false,
      allMembers: false,
      role: "owner",
      monitorCount: 0,
      channelCount: 0,
      createdAt: "2026-10-01T00:00:00Z",
      updatedAt: "2026-10-01T00:00:00Z",
    };
    mockApi({
      ...as("owner"),
      "GET /api/v1/members": () => json({ items: [me, member({ role: "maintainer" })] }),
      "GET /api/v1/invitations": () => json({ items: [] }),
      "GET /api/v1/projects": () => json({ items: [web] }),
      // A lowered override kept by the migration: the organization role still wins.
      "GET /api/v1/projects/w/members": () =>
        json({
          items: [
            {
              userId: "u2",
              login: "bob@example.com",
              displayName: "",
              organizationRole: "maintainer",
              projectRole: "viewer",
              effectiveRole: "maintainer",
              explicit: true,
              allProjects: false,
            },
          ],
        }),
    });
    renderApp("/members");
    const row = await screen.findByRole("row", { name: /bob@example.com/ });
    await userEvent.click(within(row).getByRole("button", { name: "Projects of bob@example.com" }));
    const inWeb = await screen.findByLabelText("bob@example.com: role in Web");
    expect(inWeb).toHaveValue("");
    expect(
      within(inWeb).getByRole("option", { name: "Inherited: Maintainer" }),
    ).toBeInTheDocument();
    expect(within(inWeb).queryByRole("option", { name: "Viewer" })).not.toBeInTheDocument();
    expect(within(row).queryByText(/Web:/)).not.toBeInTheDocument();
  });

  it("shows a person without an organization role only the leave section", async () => {
    const fetchMock = mockApi({ ...as(null) });
    renderApp("/members");
    expect(await screen.findByText(/through projects only/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Leave organization" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Invite someone" })).not.toBeInTheDocument();
    expect(requests(fetchMock, "GET", "/api/v1/members")).toHaveLength(0);
    // Without a role in any project there are no status pages to see.
    expect(screen.queryByRole("link", { name: "Status pages" })).not.toBeInTheDocument();
  });

  it("names a person without an organization role for people who cannot change roles", async () => {
    mockApi({
      ...as("viewer"),
      "GET /api/v1/members": () =>
        json({
          items: [
            member({ userId: "u1", login: null, displayName: "Olga", role: "owner" }),
            member({ userId: "u3", login: null, displayName: "Dana", role: null }),
          ],
        }),
    });
    renderApp("/members");
    expect(await screen.findByRole("row", { name: /Dana/ })).toHaveTextContent("Projects only");
  });

  it("loads the member list a page at a time", async () => {
    const dana = member({ userId: "u3", login: "dana@example.com", displayName: "Dana" });
    const fetchMock = mockApi({
      ...as("owner"),
      "GET /api/v1/members": (r) =>
        new URL(r.url).searchParams.get("cursor") === "p2"
          ? json({ items: [dana], nextCursor: null })
          : json({ items: [me, member({ role: "member" })], nextCursor: "p2" }),
      "GET /api/v1/invitations": () => json({ items: [] }),
      "GET /api/v1/projects": () => json({ items: [] }),
    });
    renderApp("/members");
    // Only the first page is read until someone asks for more.
    expect(await screen.findByText("Showing 2 people")).toBeInTheDocument();
    expect(screen.queryByLabelText("Role of dana@example.com")).not.toBeInTheDocument();
    expect(requests(fetchMock, "GET", "/api/v1/members")).toHaveLength(1);
    await userEvent.click(screen.getByRole("button", { name: "Load more" }));
    expect(await screen.findByLabelText("Role of dana@example.com")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Load more" })).not.toBeInTheDocument();
    expect(requests(fetchMock, "GET", "/api/v1/members")).toHaveLength(2);
  });

  it("shows the project of an invitation into a project", async () => {
    mockApi({
      ...as("maintainer"),
      "GET /api/v1/members": () => json({ items: [me] }),
      "GET /api/v1/invitations": () =>
        json({ items: [invitation({ role: "maintainer", projectId: "w", projectName: "Web" })] }),
    });
    renderApp("/members");
    expect(await screen.findByRole("row", { name: /Carol/ })).toHaveTextContent("in Web");
  });

  it("makes a member project-only and back", async () => {
    let bob = member({ role: "member" });
    const sent: unknown[] = [];
    const fetchMock = mockApi({
      ...as("owner"),
      "GET /api/v1/members": () => json({ items: [me, bob] }),
      "GET /api/v1/invitations": () => json({ items: [] }),
      "PATCH /api/v1/members/u2": async (r) => {
        const body = (await r.json()) as { role: Member["role"] };
        sent.push(body);
        bob = { ...bob, role: body.role };
        return json(bob);
      },
    });
    renderApp("/members");
    const select = await screen.findByLabelText("Role of bob@example.com");
    await userEvent.selectOptions(select, "Projects only");
    await waitFor(() => expect(requests(fetchMock, "PATCH", "/api/v1/members/u2")).toHaveLength(1));
    expect(sent).toEqual([{ role: null }]);
    expect(
      await screen.findByText("bob@example.com now belongs through projects only"),
    ).toBeInTheDocument();
    await waitFor(() =>
      expect(screen.getByLabelText("Role of bob@example.com")).toHaveValue("none"),
    );
    await userEvent.selectOptions(screen.getByLabelText("Role of bob@example.com"), "viewer");
    await waitFor(() => expect(requests(fetchMock, "PATCH", "/api/v1/members/u2")).toHaveLength(2));
    expect(sent).toEqual([{ role: null }, { role: "viewer" }]);
  });

  it("shows a viewer display names and roles, never logins", async () => {
    mockApi({
      ...as("viewer"),
      "GET /api/v1/members": () =>
        json({
          items: [
            member({ userId: "u1", login: null, displayName: "Admin", role: "owner" }),
            member({ login: null, displayName: "Bob" }),
            member({
              userId: "0192b9c4-7c5e-7000-8000-00000000c0de",
              login: null,
              displayName: "",
            }),
          ],
        }),
    });
    renderApp("/members");
    expect(await screen.findByText("Bob")).toBeInTheDocument();
    expect(screen.getByText("Member c0de")).toBeInTheDocument();
    expect(screen.queryByText(/@example\.com/)).not.toBeInTheDocument();
    expect(screen.queryByRole("combobox")).not.toBeInTheDocument();
  });

  it("does not load or show organization usage for a member", async () => {
    const fetchMock = mockApi({
      ...as("member"),
      "GET /api/v1/channels": () => json({ items: [] }),
    });
    renderApp("/settings");
    expect(await screen.findByRole("heading", { name: "Settings", level: 1 })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Plan" })).not.toBeInTheDocument();
    expect(requests(fetchMock, "GET", "/api/v1/usage")).toHaveLength(0);
  });

  it("lets an owner change a role, remove a member and invite with a link shown once", async () => {
    let members = [me, member()];
    const fetchMock = mockApi({
      ...as("owner"),
      "GET /api/v1/members": () => json({ items: members }),
      "GET /api/v1/invitations": () => json({ items: [invitation()] }),
      "PATCH /api/v1/members/u2": async (r) => {
        const body = (await r.json()) as { role: Member["role"] };
        members = [me, member({ role: body.role })];
        return json(members[1]);
      },
      "DELETE /api/v1/members/u2": () => {
        members = [me];
        return new Response(null, { status: 204 });
      },
      "POST /api/v1/invitations": () =>
        json(
          {
            invitation: invitation({ id: "i2", role: "maintainer", label: "" }),
            inviteUrl: "https://proreta.example.com/invite#SECRET-TOKEN",
          },
          201,
        ),
      "POST /api/v1/invitations/i1/revoke": () => new Response(null, { status: 204 }),
    });
    renderApp("/members");
    expect(await screen.findByRole("heading", { name: "Members", level: 1 })).toBeInTheDocument();
    const role = await screen.findByLabelText("Role of bob@example.com");
    expect(
      within(role)
        .getAllByRole("option")
        .map((o) => o.textContent),
    ).toEqual(["Projects only", "Owner", "Maintainer", "Member", "Viewer"]);
    // The owner's own row: a select (owners manage owners) but no Remove for oneself.
    expect(screen.getByText("You")).toBeInTheDocument();

    await userEvent.selectOptions(role, "viewer");
    await waitFor(() => expect(requests(fetchMock, "PATCH", "/api/v1/members/u2")).toHaveLength(1));
    expect(await screen.findByText("bob@example.com is now viewer")).toBeInTheDocument();

    await userEvent.click(screen.getByRole("button", { name: "Remove bob@example.com" }));
    const dialog = await screen.findByRole("dialog", { name: "Remove bob@example.com?" });
    await userEvent.click(within(dialog).getByRole("button", { name: "Remove member" }));
    await waitFor(() => expect(screen.queryByText("bob@example.com")).toBeNull());

    // Invite: the dialog asks for the role and a note; the link appears once.
    await userEvent.click(screen.getByRole("button", { name: "Invite someone" }));
    const invite = await screen.findByRole("dialog", { name: "Invite someone" });
    await userEvent.selectOptions(within(invite).getByLabelText("Role"), "maintainer");
    await userEvent.click(within(invite).getByRole("button", { name: "Create link" }));
    const link = await screen.findByLabelText("Invitation link");
    expect(link).toHaveValue("https://proreta.example.com/invite#SECRET-TOKEN");
    expect(screen.getByText("Copy it now: it is shown only once.")).toBeInTheDocument();
    const sent = requests(fetchMock, "POST", "/api/v1/invitations")[0]!;
    expect(await sent.clone().json()).toEqual({ role: "maintainer", expiresIn: "7d" });
    await userEvent.click(screen.getByRole("button", { name: "I sent it, hide the link" }));
    expect(screen.queryByDisplayValue(/SECRET-TOKEN/)).toBeNull();

    // Revoke an open invitation.
    const row = screen.getByText("Carol").closest("tr")!;
    await userEvent.click(within(row).getByRole("button", { name: "Revoke" }));
    const revoke = await screen.findByRole("dialog", { name: "Revoke this invitation?" });
    await userEvent.click(within(revoke).getByRole("button", { name: "Revoke invitation" }));
    await waitFor(() =>
      expect(requests(fetchMock, "POST", "/api/v1/invitations/i1/revoke")).toHaveLength(1),
    );
  });

  it("explains a full plan when inviting", async () => {
    mockApi({
      ...as("maintainer"),
      "GET /api/v1/members": () =>
        json({ items: [me, member({ userId: "u1", role: "maintainer" })] }),
      "GET /api/v1/invitations": () => json({ items: [] }),
      "POST /api/v1/invitations": () =>
        problem(409, "Plan limit reached", {
          type: "urn:proreta:problem:plan-limit-reached",
          limit: "members",
          max: 3,
        }),
    });
    renderApp("/members");
    await userEvent.click(await screen.findByRole("button", { name: "Invite someone" }));
    const dialog = await screen.findByRole("dialog", { name: "Invite someone" });
    // A maintainer cannot invite an owner, and the select never offers it.
    expect(
      within(within(dialog).getByLabelText("Role"))
        .getAllByRole("option")
        .map((o) => o.textContent),
    ).toEqual(["Maintainer", "Member", "Viewer"]);
    await userEvent.click(within(dialog).getByRole("button", { name: "Create link" }));
    expect(await within(dialog).findByText(/at most 3 members/)).toBeInTheDocument();
  });

  describe("inviting by email", () => {
    const providers = (emailEnabled: boolean) => ({
      "GET /api/v1/auth/providers": () =>
        json({
          providers: [],
          passwordLoginEnabled: true,
          registrationEnabled: false,
          emailEnabled,
          passwordResetEnabled: false,
          emailVerificationEnabled: false,
        }),
    });
    const base = () => ({
      ...as("owner"),
      "GET /api/v1/members": () => json({ items: [me] }),
      "GET /api/v1/invitations": () => json({ items: [] }),
    });

    it("offers sending only when the installation sends email, binding and expiry always", async () => {
      mockApi({ ...base(), ...providers(false) });
      renderApp("/members");
      await userEvent.click(await screen.findByRole("button", { name: "Invite someone" }));
      const dialog = await screen.findByRole("dialog", { name: "Invite someone" });
      expect(within(dialog).getByLabelText("Note (optional)")).toBeInTheDocument();
      expect(within(dialog).getByLabelText("Email address (optional)")).toBeInTheDocument();
      expect(within(dialog).queryByRole("checkbox", { name: "Send the link by email" })).toBeNull();
      expect(
        within(dialog).getByRole("checkbox", { name: "Only this address can use the link" }),
      ).not.toBeChecked();
      const expiry = within(dialog).getByLabelText("How long the link works");
      expect(
        within(expiry)
          .getAllByRole("option")
          .map((o) => o.textContent),
      ).toEqual(["1 hour", "1 day", "7 days", "30 days"]);
      expect(expiry).toHaveValue("7d");
    });

    it("binds the link to the address without sending it, and with another expiry", async () => {
      const fetchMock = mockApi({
        ...base(),
        ...providers(false),
        "POST /api/v1/invitations": () =>
          json(
            {
              invitation: invitation({ id: "i4", emailBound: true }),
              inviteUrl: "https://proreta.example.com/invite#BOUND",
              emailQueued: false,
            },
            201,
          ),
      });
      renderApp("/members");
      await userEvent.click(await screen.findByRole("button", { name: "Invite someone" }));
      const dialog = await screen.findByRole("dialog", { name: "Invite someone" });
      await userEvent.selectOptions(within(dialog).getByLabelText("How long the link works"), "1d");
      await userEvent.type(
        within(dialog).getByLabelText("Email address (optional)"),
        "guest@example.org",
      );
      await userEvent.click(
        within(dialog).getByRole("checkbox", { name: "Only this address can use the link" }),
      );
      await userEvent.click(within(dialog).getByRole("button", { name: "Create link" }));
      expect(
        await screen.findByText(/Only the owner of the address it is for/),
      ).toBeInTheDocument();
      const sent = requests(fetchMock, "POST", "/api/v1/invitations")[0]!;
      expect(await sent.clone().json()).toEqual({
        role: "member",
        email: "guest@example.org",
        sendEmail: false,
        bindToEmail: true,
        expiresIn: "1d",
      });
    });

    it("sends and binds when both boxes are checked", async () => {
      const fetchMock = mockApi({
        ...base(),
        ...providers(true),
        "POST /api/v1/invitations": () =>
          json(
            {
              invitation: invitation({ id: "i5", emailBound: true }),
              inviteUrl: "https://proreta.example.com/invite#BOTH",
              emailQueued: true,
            },
            201,
          ),
      });
      renderApp("/members");
      await userEvent.click(await screen.findByRole("button", { name: "Invite someone" }));
      const dialog = await screen.findByRole("dialog", { name: "Invite someone" });
      await userEvent.type(
        await within(dialog).findByLabelText("Email address (optional)"),
        "guest@example.org",
      );
      await userEvent.click(
        within(dialog).getByRole("checkbox", { name: "Send the link by email" }),
      );
      await userEvent.click(
        within(dialog).getByRole("checkbox", { name: "Only this address can use the link" }),
      );
      await userEvent.click(
        within(dialog).getByRole("button", { name: "Create link and send email" }),
      );
      await screen.findByLabelText("Invitation link");
      const sent = requests(fetchMock, "POST", "/api/v1/invitations")[0]!;
      expect(await sent.clone().json()).toEqual({
        role: "member",
        email: "guest@example.org",
        sendEmail: true,
        bindToEmail: true,
        expiresIn: "7d",
      });
    });

    it("shows the complaint about binding without an address", async () => {
      mockApi({
        ...base(),
        ...providers(false),
        "POST /api/v1/invitations": () =>
          problem(422, "Validation failed", {
            type: "urn:proreta:problem:validation",
            fieldErrors: [
              { field: "bindToEmail", message: "needs an email: the address the link is for" },
            ],
          }),
      });
      renderApp("/members");
      await userEvent.click(await screen.findByRole("button", { name: "Invite someone" }));
      const dialog = await screen.findByRole("dialog", { name: "Invite someone" });
      await userEvent.click(
        within(dialog).getByRole("checkbox", { name: "Only this address can use the link" }),
      );
      await userEvent.click(within(dialog).getByRole("button", { name: "Create link" }));
      expect(await within(dialog).findByText(/needs an email/)).toBeInTheDocument();
    });

    it("leaves the box unchecked unless the maintainer made emailing the default", async () => {
      mockApi({ ...base(), ...providers(true) });
      renderApp("/members");
      await userEvent.click(await screen.findByRole("button", { name: "Invite someone" }));
      const dialog = await screen.findByRole("dialog", { name: "Invite someone" });
      expect(
        await within(dialog).findByRole("checkbox", { name: "Send the link by email" }),
      ).not.toBeChecked();
    });

    it("pre-checks the box when the maintainer turned on emailing invitations", async () => {
      mockApi({
        ...base(),
        ...providers(true),
        "GET /api/v1/auth/me": () => json({ ...session, emailInvitations: true }),
      });
      renderApp("/members");
      await userEvent.click(await screen.findByRole("button", { name: "Invite someone" }));
      const dialog = await screen.findByRole("dialog", { name: "Invite someone" });
      expect(
        await within(dialog).findByRole("checkbox", { name: "Send the link by email" }),
      ).toBeChecked();
    });

    it("does not send the address when the box is unchecked", async () => {
      const fetchMock = mockApi({
        ...base(),
        ...providers(true),
        "POST /api/v1/invitations": () =>
          json(
            {
              invitation: invitation({ id: "i3" }),
              inviteUrl: "https://proreta.example.com/invite#OTHER",
              emailQueued: false,
            },
            201,
          ),
      });
      renderApp("/members");
      await userEvent.click(await screen.findByRole("button", { name: "Invite someone" }));
      const dialog = await screen.findByRole("dialog", { name: "Invite someone" });
      await userEvent.type(
        await within(dialog).findByLabelText("Email address (optional)"),
        "guest@example.org",
      );
      await userEvent.click(within(dialog).getByRole("button", { name: "Create link" }));
      expect(await screen.findByLabelText("Invitation link")).toBeInTheDocument();
      const sent = requests(fetchMock, "POST", "/api/v1/invitations")[0]!;
      expect(await sent.clone().json()).toEqual({
        role: "member",
        email: "guest@example.org",
        sendEmail: false,
        expiresIn: "7d",
      });
    });

    it("sends the address, still shows the link and says where the email goes", async () => {
      const fetchMock = mockApi({
        ...base(),
        ...providers(true),
        "POST /api/v1/invitations": () =>
          json(
            {
              invitation: invitation({ id: "i2", label: "guest@example.org" }),
              inviteUrl: "https://proreta.example.com/invite#SECRET-TOKEN",
              emailQueued: true,
            },
            201,
          ),
      });
      renderApp("/members");
      await userEvent.click(await screen.findByRole("button", { name: "Invite someone" }));
      const dialog = await screen.findByRole("dialog", { name: "Invite someone" });
      await userEvent.type(
        await within(dialog).findByLabelText("Email address (optional)"),
        "Guest@Example.org",
      );
      await userEvent.click(
        within(dialog).getByRole("checkbox", { name: "Send the link by email" }),
      );
      await userEvent.click(
        within(dialog).getByRole("button", { name: "Create link and send email" }),
      );
      expect(await screen.findByText("guest@example.org")).toBeInTheDocument();
      expect(screen.getByText(/An email with the link is on its way to/)).toBeInTheDocument();
      expect(await screen.findByLabelText("Invitation link")).toHaveValue(
        "https://proreta.example.com/invite#SECRET-TOKEN",
      );
      const sent = requests(fetchMock, "POST", "/api/v1/invitations")[0]!;
      expect(await sent.clone().json()).toEqual({
        role: "member",
        email: "Guest@Example.org",
        sendEmail: true,
        expiresIn: "7d",
      });
    });

    it("shows the server's complaint about the address in the dialog", async () => {
      mockApi({
        ...base(),
        ...providers(true),
        "POST /api/v1/invitations": () =>
          problem(422, "Validation failed", {
            type: "urn:proreta:problem:validation",
            fieldErrors: [{ field: "email", message: "must contain exactly one @" }],
          }),
      });
      renderApp("/members");
      await userEvent.click(await screen.findByRole("button", { name: "Invite someone" }));
      const dialog = await screen.findByRole("dialog", { name: "Invite someone" });
      await userEvent.type(
        await within(dialog).findByLabelText("Email address (optional)"),
        "nobody",
      );
      await userEvent.click(
        within(dialog).getByRole("checkbox", { name: "Send the link by email" }),
      );
      await userEvent.click(
        within(dialog).getByRole("button", { name: "Create link and send email" }),
      );
      expect(await within(dialog).findByText("must contain exactly one @")).toBeInTheDocument();
    });
  });

  it("keeps maintainers away from owners", async () => {
    mockApi({
      ...as("maintainer", { user: { ...session.user, id: "u3" } }),
      "GET /api/v1/members": () =>
        json({
          items: [
            me,
            member(),
            member({ userId: "u3", login: "me@example.com", role: "maintainer" }),
          ],
        }),
      "GET /api/v1/invitations": () => json({ items: [] }),
    });
    renderApp("/members");
    expect(await screen.findByLabelText("Role of bob@example.com")).toBeInTheDocument();
    expect(screen.queryByLabelText("Role of admin")).toBeNull();
    expect(screen.getByText("Only an owner can change an owner.")).toBeInTheDocument();
    expect(screen.getAllByRole("button", { name: /^Remove / })).toHaveLength(1);
    expect(screen.queryByRole("button", { name: "Delete organization" })).toBeNull();
  });

  it("is read-only for a viewer", async () => {
    const fetchMock = mockApi({
      ...as("viewer"),
      "GET /api/v1/members": () => json({ items: [me, member()] }),
    });
    renderApp("/members");
    expect(await screen.findByText("bob@example.com")).toBeInTheDocument();
    expect(screen.queryByRole("combobox")).toBeNull();
    expect(screen.queryByRole("button", { name: /^Remove / })).toBeNull();
    expect(screen.queryByRole("button", { name: "Invite someone" })).toBeNull();
    expect(
      screen.getAllByText("Only maintainers and owners can invite people or change roles.").length,
    ).toBeGreaterThan(0);
    // Invitations are never even requested.
    expect(requests(fetchMock, "GET", "/api/v1/invitations")).toHaveLength(0);
    expect(screen.getByRole("button", { name: "Leave organization" })).toBeInTheDocument();
  });

  it("shows why the last owner cannot leave", async () => {
    mockApi({
      ...as("owner"),
      "GET /api/v1/members": () => json({ items: [me] }),
      "GET /api/v1/invitations": () => json({ items: [] }),
      "POST /api/v1/organization/leave": () =>
        problem(409, "The organization needs an owner", {
          type: "urn:proreta:problem:last-owner",
          detail: "Make another member an owner first.",
        }),
    });
    renderApp("/members");
    await userEvent.click(await screen.findByRole("button", { name: "Leave organization" }));
    const dialog = await screen.findByRole("dialog", { name: "Leave Acme?" });
    await userEvent.click(within(dialog).getByRole("button", { name: "Leave" }));
    expect(await screen.findByText("Make another member an owner first.")).toBeInTheDocument();
    // The person stays signed in, so the next change still needs the token.
    expect(getCsrfToken()).toBe("csrf-1");
  });

  it("lets an owner delete the organization and signs out", async () => {
    const fetchMock = mockApi({
      ...as("owner"),
      "GET /api/v1/members": () => json({ items: [me] }),
      "GET /api/v1/invitations": () => json({ items: [] }),
      "DELETE /api/v1/organization": () => new Response(null, { status: 204 }),
    });
    renderApp("/members");
    await userEvent.click(await screen.findByRole("button", { name: "Delete organization" }));
    const dialog = await screen.findByRole("dialog", { name: "Delete Acme?" });
    await userEvent.click(within(dialog).getByRole("button", { name: "Delete organization" }));
    expect(await screen.findByRole("heading", { name: "Sign in" })).toBeInTheDocument();
    expect(requests(fetchMock, "DELETE", "/api/v1/organization")).toHaveLength(1);
  });
});

describe("role-aware pages", () => {
  const monitor: MonitorDetail = {
    id: "m1",
    projectId: "p-default",
    name: "Website",
    type: "http",
    notificationsEnabled: true,
    incidentsOnStatusPage: true,
    incidentsEnabled: true,
    pageOnCall: true,
    paused: false,
    status: "up",
    statusSince: "2026-11-01T00:00:00Z",
    lastErrorKind: null,
    lastCheckedAt: null,
    ongoingIncident: null,
    http: {
      url: "https://example.com/",
      intervalSeconds: 60,
      timeoutSeconds: 10,
      expectedStatus: "2xx",
      method: "GET",
      headerNames: [],
      bodySet: false,
      failureThreshold: 2,
      tlsExpiresAt: null,
      lastResponseMs: null,
    },
    uptime: { h24: null, d7: null, d30: null },
    channelIds: [],
    createdAt: "2026-10-01T00:00:00Z",
    updatedAt: "2026-10-01T00:00:00Z",
  };

  it("hides monitor changes from a viewer and says why", async () => {
    mockApi({
      ...as("viewer"),
      "GET /api/v1/monitors": () =>
        json({ summary: { up: 0, down: 0, paused: 0, unknown: 0 }, items: [] }),
      "GET /api/v1/monitors/m1": () => json(monitor),
    });
    const view = renderApp("/");
    expect(
      (await screen.findAllByText(/Viewers can look but not change monitors/)).length,
    ).toBeGreaterThan(0);
    expect(screen.queryByRole("link", { name: "Add monitor" })).toBeNull();
    view.unmount();

    renderApp("/monitors/m1");
    expect(await screen.findByRole("heading", { name: "Website", level: 1 })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Edit" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Pause" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Delete" })).toBeNull();
  });

  it("shows the monitor form as read only to a viewer", async () => {
    mockApi({ ...as("viewer") });
    renderApp("/monitors/new");
    expect(await screen.findByText("Read only.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Create/ })).toBeNull();
  });

  it("lets a member edit monitors but not channels", async () => {
    mockApi({
      ...as("member"),
      "GET /api/v1/monitors/m1": () => json(monitor),
      "GET /api/v1/channels": () =>
        json({
          items: [
            {
              id: "c1",
              name: "#ops",
              type: "slack_webhook",
              events: ["down"],
              mention: [],
              reminderMinutes: 0,
              status: "active",
              createdAt: "2026-10-01T00:00:00Z",
              updatedAt: "2026-10-01T00:00:00Z",
            },
          ],
        }),
    });
    const view = renderApp("/monitors/m1");
    expect(await screen.findByRole("link", { name: "Edit" })).toBeInTheDocument();
    view.unmount();

    renderApp("/channels");
    expect(await screen.findByText("#ops")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Add channel" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Edit #ops" })).toBeNull();
    expect(
      screen.getByText("Only maintainers and owners can change notification channels."),
    ).toBeInTheDocument();
  });
});

describe("organization switcher", () => {
  it("switches the session to another organization", async () => {
    const orgs = {
      items: [
        { id: "t1", slug: "acme", name: "Acme", role: "owner", status: "active", current: true },
        { id: "t2", slug: "beta", name: "Beta", role: "viewer", status: "active", current: false },
        {
          id: "t3",
          slug: "gone",
          name: "Gone",
          role: "maintainer",
          status: "suspended",
          current: false,
        },
      ],
    };
    let switched = false;
    const fetchMock = mockApi({
      ...as("owner"),
      "GET /api/v1/auth/organizations": () => json(orgs),
      "GET /api/v1/monitors": () =>
        json({ summary: { up: 0, down: 0, paused: 0, unknown: 0 }, items: [] }),
      "GET /api/v1/permissions": () => json(permissionsBody(switched ? "viewer" : "owner")),
      "POST /api/v1/auth/switch-organization": () => {
        switched = true;
        return json({
          ...session,
          organization: { id: "t2", slug: "beta", name: "Beta" },
          role: "viewer",
          csrfToken: "csrf-2",
        });
      },
    });
    renderApp("/");
    await waitFor(() => expect(requests(fetchMock, "GET", "/api/v1/monitors")).toHaveLength(1));
    const banner = await screen.findByRole("banner");
    await userEvent.click(within(banner).getByRole("button", { name: /, account$/ }));
    const select = await within(banner).findByLabelText("Organization");
    expect(
      within(select).getByRole("option", { name: "Gone · Maintainer (suspended)" }),
    ).toBeDisabled();
    await userEvent.selectOptions(select, "t2");
    expect(await screen.findByText("Switched to Beta")).toBeInTheDocument();
    const sent = requests(fetchMock, "POST", "/api/v1/auth/switch-organization")[0]!;
    expect(await sent.clone().json()).toEqual({ organizationId: "t2" });
    expect(sent.headers.get("X-CSRF-Token")).toBe("csrf-1");
    // The page that stayed mounted reloads its data with the new session.
    await waitFor(() => expect(requests(fetchMock, "GET", "/api/v1/monitors")).toHaveLength(2));
    // Now a viewer in Beta: the monitors page has no add link.
    expect(
      (await screen.findAllByText(/Viewers can look but not change monitors/)).length,
    ).toBeGreaterThan(0);
  });

  it("shows only the name with one organization", async () => {
    mockApi({
      ...as("owner"),
      "GET /api/v1/auth/organizations": () =>
        json({
          items: [
            {
              id: "t1",
              slug: "acme",
              name: "Acme",
              role: "owner",
              status: "active",
              current: true,
            },
          ],
        }),
      "GET /api/v1/monitors": () =>
        json({ summary: { up: 0, down: 0, paused: 0, unknown: 0 }, items: [] }),
    });
    renderApp("/");
    const banner = await screen.findByRole("banner");
    await userEvent.click(await within(banner).findByRole("button", { name: /, account$/ }));
    expect(within(banner).getByText("Acme")).toBeInTheDocument();
    expect(screen.queryByLabelText("Organization")).toBeNull();
  });
});

describe("invitation page: new account and invalid links", () => {
  const preview = { organizationName: "Acme", role: "member", expiresAt: "2026-11-12T10:00:00Z" };

  it("registers a new person through the link without a workspace of their own", async () => {
    const fetchMock = mockApi({
      "GET /api/v1/auth/me": () => problem(401, "Not authenticated"),
      "POST /api/v1/invitations/lookup": () => json(preview),
      "POST /api/v1/auth/register": () => json({ ...session, role: "member" }, 201),
      "GET /api/v1/monitors": () =>
        json({ summary: { up: 0, down: 0, paused: 0, unknown: 0 }, items: [] }),
    });
    renderApp("/invite#TOKEN-123");
    expect(await screen.findByRole("heading", { name: "Join Acme" })).toBeInTheDocument();
    const lookup = requests(fetchMock, "POST", "/api/v1/invitations/lookup")[0]!;
    expect(await lookup.clone().json()).toEqual({ token: "TOKEN-123" });
    expect(new URL(lookup.url).search).toBe("");

    await userEvent.type(await screen.findByLabelText("Email"), "new@example.com");
    await userEvent.type(screen.getByLabelText("Password"), "a long passphrase");
    await userEvent.type(screen.getByLabelText("Confirm password"), "a long passphrase");
    await userEvent.click(screen.getByRole("button", { name: "Create account and join" }));
    await waitFor(() =>
      expect(requests(fetchMock, "POST", "/api/v1/auth/register")).toHaveLength(1),
    );
    const sent = requests(fetchMock, "POST", "/api/v1/auth/register")[0]!;
    expect(await sent.clone().json()).toEqual({
      email: "new@example.com",
      password: "a long passphrase",
      inviteToken: "TOKEN-123",
    });
    expect(await screen.findByRole("heading", { name: "Monitors" })).toBeInTheDocument();
  });

  it("tells which project and role a project link is for", async () => {
    mockApi({
      "GET /api/v1/auth/me": () => problem(401, "Not authenticated"),
      "POST /api/v1/invitations/lookup": () =>
        json({ ...preview, projectName: "Storefront", role: "maintainer" }),
    });
    renderApp("/invite#TOKEN-123");
    expect(await screen.findByRole("heading", { name: "Join Acme" })).toBeInTheDocument();
    expect(screen.getByText("Storefront")).toBeInTheDocument();
    expect(screen.getByText(/in this project only/)).toBeInTheDocument();
  });

  it("says a bound link is for one address and explains a mismatch", async () => {
    const fetchMock = mockApi({
      "GET /api/v1/auth/me": () => problem(401, "Not authenticated"),
      "POST /api/v1/invitations/lookup": () => json({ ...preview, emailBound: true }),
      "POST /api/v1/auth/register": () =>
        problem(409, "This invitation is for another email address", {
          type: "urn:proreta:problem:invitation-email-mismatch",
        }),
    });
    renderApp("/invite#TOKEN-123");
    expect(await screen.findByText(/It is for one email address only/)).toBeInTheDocument();
    await userEvent.type(await screen.findByLabelText("Email"), "other@example.com");
    await userEvent.type(screen.getByLabelText("Password"), "a long passphrase");
    await userEvent.type(screen.getByLabelText("Confirm password"), "a long passphrase");
    await userEvent.click(screen.getByRole("button", { name: "Create account and join" }));
    expect(
      await screen.findByText(/This invitation is for another email address/),
    ).toBeInTheDocument();
    expect(requests(fetchMock, "POST", "/api/v1/auth/register")).toHaveLength(1);
  });

  it("joins as the signed-in user", async () => {
    const fetchMock = mockApi({
      ...as("owner"),
      "POST /api/v1/invitations/lookup": () => json(preview),
      "POST /api/v1/invitations/accept": () =>
        json({
          ...session,
          organization: { id: "t9", slug: "acme2", name: "Acme" },
          role: "member",
          csrfToken: "csrf-9",
        }),
      "GET /api/v1/monitors": () =>
        json({ summary: { up: 0, down: 0, paused: 0, unknown: 0 }, items: [] }),
    });
    renderApp("/invite#TOKEN-123");
    await userEvent.click(await screen.findByRole("button", { name: "Join Acme" }));
    expect(await screen.findByText("You joined Acme")).toBeInTheDocument();
    const sent = requests(fetchMock, "POST", "/api/v1/invitations/accept")[0]!;
    expect(await sent.clone().json()).toEqual({ token: "TOKEN-123" });
    // The used link is not looked up again.
    expect(requests(fetchMock, "POST", "/api/v1/invitations/lookup")).toHaveLength(1);
  });

  it("says the same thing for every invalid link", async () => {
    mockApi({
      "GET /api/v1/auth/me": () => problem(401, "Not authenticated"),
      "POST /api/v1/invitations/lookup": () =>
        problem(404, "This invitation link is not valid", {
          type: "urn:proreta:problem:invitation-invalid",
        }),
    });
    renderApp("/invite#USED");
    expect(await screen.findByText("This invitation link is not valid.")).toBeInTheDocument();
    expect(screen.getByText(/expired, been used or been revoked/)).toBeInTheDocument();
  });

  it("explains a link without its token", async () => {
    mockApi({ "GET /api/v1/auth/me": () => problem(401, "Not authenticated") });
    renderApp("/invite");
    expect(await screen.findByText(/This link is incomplete/)).toBeInTheDocument();
  });
});

describe("invitation page: existing account", () => {
  const preview = { organizationName: "Acme", role: "member", expiresAt: "2026-11-12T10:00:00Z" };

  it("removes the token from the address bar and joins with an existing account", async () => {
    window.history.replaceState(null, "", "/invite#TOKEN-123");
    let attempts = 0;
    const fetchMock = mockApi({
      "GET /api/v1/auth/me": () => problem(401, "Not authenticated"),
      "POST /api/v1/invitations/lookup": () => json(preview),
      "POST /api/v1/auth/register": () =>
        ++attempts === 1
          ? problem(401, "Wrong login or password", {
              type: "urn:proreta:problem:invalid-credentials",
            })
          : json({ ...session, role: "member" }, 201),
      "GET /api/v1/monitors": () =>
        json({ summary: { up: 0, down: 0, paused: 0, unknown: 0 }, items: [] }),
    });
    renderApp("/invite#TOKEN-123");
    expect(await screen.findByRole("heading", { name: "Join Acme" })).toBeInTheDocument();
    expect(window.location.hash).toBe("");
    expect(window.location.pathname).toBe("/invite");

    await userEvent.click(await screen.findByRole("button", { name: "Join with it" }));
    await userEvent.type(screen.getByLabelText("Email"), "old@example.com");
    await userEvent.type(screen.getByLabelText("Password"), "wrong one");
    await userEvent.click(screen.getByRole("button", { name: "Sign in and join Acme" }));
    expect(await screen.findByText("Wrong email or password. Try again.")).toBeInTheDocument();
    // Still on the page, not thrown out to the sign-in screen.
    expect(screen.getByRole("heading", { name: "Join Acme" })).toBeInTheDocument();

    await userEvent.type(screen.getByLabelText("Password"), "the right passphrase");
    await userEvent.click(screen.getByRole("button", { name: "Sign in and join Acme" }));
    expect(await screen.findByRole("heading", { name: "Monitors" })).toBeInTheDocument();
    const sent = requests(fetchMock, "POST", "/api/v1/auth/register")[1]!;
    expect(await sent.clone().json()).toEqual({
      email: "old@example.com",
      password: "the right passphrase",
      inviteToken: "TOKEN-123",
    });
  });

  it("explains a taken email with the wrong password on the new-account form", async () => {
    mockApi({
      "GET /api/v1/auth/me": () => problem(401, "Not authenticated"),
      "POST /api/v1/invitations/lookup": () => json(preview),
      "POST /api/v1/auth/register": () =>
        problem(401, "Wrong login or password", {
          type: "urn:proreta:problem:invalid-credentials",
        }),
    });
    renderApp("/invite#TOKEN-123");
    await screen.findByRole("heading", { name: "Join Acme" });
    await userEvent.type(await screen.findByLabelText("Email"), "old@example.com");
    await userEvent.type(screen.getByLabelText("Password"), "a long passphrase");
    await userEvent.type(screen.getByLabelText("Confirm password"), "a long passphrase");
    await userEvent.click(screen.getByRole("button", { name: "Create account and join" }));
    expect(
      await screen.findByText(/already has an account and the password does not match/),
    ).toBeInTheDocument();
  });
});

describe("session changes in other tabs", () => {
  it("reloads the session when another tab announces a change", async () => {
    const fetchMock = mockApi({
      ...as("owner"),
      "GET /api/v1/monitors": () =>
        json({ summary: { up: 0, down: 0, paused: 0, unknown: 0 }, items: [] }),
    });
    renderApp("/");
    await waitFor(() => expect(requests(fetchMock, "GET", "/api/v1/monitors")).toHaveLength(1));
    const meCalls = requests(fetchMock, "GET", "/api/v1/auth/me").length;
    const other = new BroadcastChannel("proreta-session");
    other.postMessage({ type: "session-changed" });
    other.close();
    await waitFor(() =>
      expect(requests(fetchMock, "GET", "/api/v1/auth/me").length).toBeGreaterThan(meCalls),
    );
    await waitFor(() => expect(requests(fetchMock, "GET", "/api/v1/monitors")).toHaveLength(2));
  });
});
