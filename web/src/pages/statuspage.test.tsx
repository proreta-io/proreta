import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type {
  MonitorListItem,
  Project,
  StatusPage,
  StatusPageComponent,
  StatusPageSnapshot,
} from "../api/endpoints";
import { json, mockApi, permissionsBody, problem, renderApp, session } from "../test/utils";

const as = (role: string) => ({
  "GET /api/v1/auth/me": () => json({ ...session, role }),
});

const page = (over: Partial<StatusPage> = {}): StatusPage => ({
  id: "sp",
  projectId: null,
  slug: "acme",
  title: "Acme status",
  description: "",
  logoUrl: null,
  accentColor: null,
  published: false,
  passwordProtected: false,
  membersOnly: false,
  barSource: "checks",
  publicUrl: "https://proreta.example.com/status/acme",
  componentCount: 0,
  createdAt: "2026-11-01T00:00:00Z",
  updatedAt: "2026-11-01T00:00:00Z",
  ...over,
});

const days = Array.from({ length: 90 }, (_, i) => ({
  date: new Date(Date.UTC(2026, 7, 9 + i)).toISOString().slice(0, 10),
  status: "operational" as const,
  uptime: 100,
}));

const snapshot = (over: Partial<StatusPageSnapshot> = {}): StatusPageSnapshot => ({
  version: 1,
  page: { slug: "acme", title: "Acme status", description: "", logoUrl: null, accentColor: null },
  status: "operational",
  generatedAt: "2026-11-06T12:00:00Z",
  components: [{ name: "API", group: "Core", status: "operational", uptime: 99.98, days }],
  activeIncidents: [],
  pastIncidents: [],
  ...over,
});

const monitor = (id: string, name: string, type: "http" | "heartbeat" = "http") =>
  ({ id, name, type, projectId: "p" }) as MonitorListItem;

const component = (over: Partial<StatusPageComponent>): StatusPageComponent => ({
  monitorId: "m1",
  monitorName: "api-internal",
  monitorType: "http",
  projectId: "p",
  publicName: "API",
  groupName: "Core",
  position: 0,
  ...over,
});

const project = (id: string, name: string, role: string) => ({
  id,
  name,
  slug: name.toLowerCase(),
  isDefault: false,
  allMembers: false,
  role,
  monitorCount: 0,
  channelCount: 0,
  createdAt: "2026-11-01T00:00:00Z",
  updatedAt: "2026-11-01T00:00:00Z",
});

describe("status pages of projects", () => {
  it("lets a project-only maintainer create a page in its project", async () => {
    let body: unknown;
    let items: StatusPage[] = [];
    mockApi({
      "GET /api/v1/auth/me": () => json({ ...session, role: null }),
      "GET /api/v1/projects": () =>
        json({ items: [project("p1", "Web", "maintainer"), project("p2", "Data", "viewer")] }),
      "GET /api/v1/status-pages": () => json({ items }),
      "POST /api/v1/status-pages": async (r) => {
        body = await r.json();
        items = [page({ projectId: "p1" })];
        return json(items[0], 201);
      },
      "GET /api/v1/status-pages/sp/preview": () => json(snapshot()),
      "GET /api/v1/status-pages/sp/components": () => json({ items: [] }),
      "GET /api/v1/monitors": () => json({ items: [] }),
    });
    renderApp("/status-page");
    await userEvent.type(await screen.findByLabelText("Title"), "Web status");
    // The only project it maintains is the only choice, and it is shown.
    expect(screen.getByLabelText("Belongs to")).toHaveValue("p1");
    await userEvent.click(screen.getByRole("button", { name: "Create status page" }));
    expect(await screen.findByRole("button", { name: "Publish" })).toBeInTheDocument();
    expect(body).toEqual({ title: "Web status", slug: "web-status", projectId: "p1" });
    expect(screen.getByText(/Belongs to:/)).toHaveTextContent("Belongs to: Web");
  });

  it("offers the organization and the projects to an organization maintainer", async () => {
    mockApi({
      ...as("maintainer"),
      "GET /api/v1/projects": () =>
        json({ items: [project("p1", "Web", "maintainer"), project("p2", "Data", "maintainer")] }),
      "GET /api/v1/status-pages": () => json({ items: [] }),
    });
    renderApp("/status-page");
    const scope = await screen.findByLabelText("Belongs to");
    expect(
      within(scope)
        .getAllByRole("option")
        .map((o) => o.textContent),
    ).toEqual(["Organization", "Web", "Data"]);
  });

  it("shows a page of a project where the user is a viewer without settings", async () => {
    mockApi({
      "GET /api/v1/auth/me": () => json({ ...session, role: null }),
      "GET /api/v1/projects": () => json({ items: [project("p2", "Data", "viewer")] }),
      "GET /api/v1/status-pages": () =>
        json({ items: [page({ projectId: "p2", published: true })] }),
    });
    renderApp("/status-page");
    expect(await screen.findByLabelText("Public link")).toBeInTheDocument();
    expect(screen.getByText("Data")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Publish/ })).not.toBeInTheDocument();
  });
});

describe("status page settings", () => {
  it("lets a maintainer create the page with a slug from the title", async () => {
    let items: StatusPage[] = [];
    let body: unknown;
    mockApi({
      ...as("maintainer"),
      "GET /api/v1/status-pages": () => json({ items }),
      "POST /api/v1/status-pages": async (r) => {
        body = await r.json();
        items = [page()];
        return json(items[0], 201);
      },
      "GET /api/v1/status-pages/sp/preview": () => json(snapshot()),
      "GET /api/v1/status-pages/sp/components": () => json({ items: [] }),
      "GET /api/v1/monitors": () => json({ items: [] }),
    });
    renderApp("/status-page");
    await userEvent.type(await screen.findByLabelText("Title"), "Acme Status");
    expect(screen.getByLabelText("Address")).toHaveValue("acme-status");
    await userEvent.clear(screen.getByLabelText("Address"));
    await userEvent.type(screen.getByLabelText("Address"), "status");
    await userEvent.click(screen.getByRole("button", { name: "Create status page" }));
    expect(await screen.findByText(/This address is reserved/)).toBeInTheDocument();
    await userEvent.clear(screen.getByLabelText("Address"));
    await userEvent.type(screen.getByLabelText("Address"), "acme");
    await userEvent.click(screen.getByRole("button", { name: "Create status page" }));
    expect(await screen.findByRole("button", { name: "Publish" })).toBeInTheDocument();
    expect(body).toEqual({ title: "Acme Status", slug: "acme" });
    expect(screen.getByText("Not published")).toBeInTheDocument();
  });

  it("shows viewers the link only, without settings", async () => {
    mockApi({
      ...as("viewer"),
      "GET /api/v1/status-pages": () => json({ items: [page({ published: true })] }),
    });
    renderApp("/status-page");
    expect(await screen.findByLabelText("Public link")).toHaveValue(
      "https://proreta.example.com/status/acme",
    );
    expect(
      screen.getByText(
        /Only maintainers and owners of the organization or of the page's project can change or publish/,
      ),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Publish/ })).not.toBeInTheDocument();
    expect(screen.queryByRole("complementary", { name: "Live preview" })).not.toBeInTheDocument();
  });

  it(
    "edits components from any project, saves them in order and publishes",
    { timeout: 20_000 },
    async () => {
      let saved: unknown;
      let current = page();
      mockApi({
        ...as("owner"),
        "GET /api/v1/status-pages": () => json({ items: [current] }),
        "GET /api/v1/status-pages/sp/preview": () => json(snapshot()),
        "GET /api/v1/status-pages/sp/components": () => json({ items: [component({})] }),
        "GET /api/v1/monitors": (r) => {
          const q = new URL(r.url).searchParams.get("q") ?? "";
          return json({
            items: [
              monitor("m1", "api-internal"),
              monitor("m2", "nightly-cron", "heartbeat"),
            ].filter((m) => m.name.includes(q)),
            nextCursor: null,
          });
        },
        "PUT /api/v1/status-pages/sp/components": async (r) => {
          saved = await r.json();
          return json({
            items: [
              component({
                monitorId: "m2",
                monitorName: "nightly-cron",
                monitorType: "heartbeat",
                publicName: "Nightly job",
                groupName: null,
                position: 0,
              }),
              component({ position: 1 }),
            ],
          });
        },
        "PATCH /api/v1/status-pages/sp": async (r) => {
          const b = (await r.json()) as { published?: boolean };
          current = page({ published: b.published ?? current.published });
          return json(current);
        },
      });
      renderApp("/status-page");
      const preview = await screen.findByRole("complementary", { name: "Live preview" });
      expect(await within(preview).findByText("All systems operational")).toBeInTheDocument();
      expect(within(preview).queryByText("api-internal")).not.toBeInTheDocument();

      await userEvent.type(await screen.findByLabelText("Add a monitor or heartbeat"), "night");
      await userEvent.click(await screen.findByRole("option", { name: /nightly-cron/ }));
      await userEvent.click(screen.getByRole("button", { name: "Add component" }));
      await userEvent.click(screen.getByRole("button", { name: "Save components" }));
      expect(await screen.findByText("Enter a public name.")).toBeInTheDocument();
      const names = screen.getAllByLabelText("Public name");
      await userEvent.type(names[1]!, "Bad\u202ename");
      await userEvent.click(screen.getByRole("button", { name: "Save components" }));
      expect(
        await screen.findByText("Remove invisible formatting characters."),
      ).toBeInTheDocument();
      await userEvent.clear(names[1]!);
      await userEvent.type(names[1]!, "Nightly job");
      await userEvent.click(screen.getByRole("button", { name: "Move Nightly job up" }));
      await userEvent.click(screen.getByRole("button", { name: "Save components" }));
      await waitFor(() =>
        expect(saved).toEqual({
          items: [
            { monitorId: "m2", publicName: "Nightly job" },
            { monitorId: "m1", publicName: "API", groupName: "Core" },
          ],
        }),
      );

      await userEvent.click(screen.getByRole("button", { name: "Publish" }));
      expect(await screen.findByRole("button", { name: "Unpublish" })).toBeInTheDocument();
      expect(screen.getByRole("link", { name: "Open public page" })).toHaveAttribute(
        "href",
        "https://proreta.example.com/status/acme",
      );
      expect(screen.getByLabelText("Badge script")).toHaveValue(
        '<script src="https://proreta.example.com/status/acme/embed.js" async></script>',
      );
    },
  );

  it("saves only the edited fields after a colleague changed the page", async () => {
    let current = page({ description: "First", slug: "acme" });
    const sent: unknown[] = [];
    mockApi({
      ...as("maintainer"),
      "GET /api/v1/status-pages": () => json({ items: [current] }),
      "GET /api/v1/status-pages/sp/preview": () => json(snapshot()),
      "GET /api/v1/status-pages/sp/components": () => json({ items: [] }),
      "PATCH /api/v1/status-pages/sp": async (r) => {
        const body = (await r.json()) as Partial<StatusPage>;
        sent.push(body);
        current = { ...current, ...body };
        return json(current);
      },
    });
    const { queryClient } = renderApp("/status-page");
    const title = await screen.findByLabelText("Title");
    const refetch = () => act(() => queryClient.invalidateQueries({ queryKey: ["status-pages"] }));
    await userEvent.type(title, "!");
    current = { ...current, description: "Colleague text" };
    await refetch();
    await waitFor(() => expect(screen.getByLabelText("Description")).toHaveValue("Colleague text"));
    expect(title).toHaveValue("Acme status!");
    await userEvent.click(screen.getByRole("button", { name: "Save page" }));
    expect(await screen.findByText("Status page saved")).toBeInTheDocument();

    // The saved title is no longer an edit: a colleague's next title stays.
    current = { ...current, title: "Colleague title" };
    await refetch();
    await waitFor(() => expect(title).toHaveValue("Colleague title"));
    await userEvent.type(screen.getByLabelText("Description"), "!");
    await userEvent.click(screen.getByRole("button", { name: "Save page" }));
    await waitFor(() =>
      expect(sent).toEqual([{ title: "Acme status!" }, { description: "Colleague text!" }]),
    );
  });

  it("explains no-data days in the preview only when there are some", async () => {
    const gappy = days.map((d, i) =>
      i === 3 ? { ...d, status: "no_data" as const, uptime: null } : d,
    );
    let snap = snapshot({
      components: [
        { name: "API", group: "Core", status: "operational", uptime: 99.98, days: gappy },
      ],
    });
    mockApi({
      ...as("maintainer"),
      "GET /api/v1/status-pages": () => json({ items: [page()] }),
      "GET /api/v1/status-pages/sp/preview": () => json(snap),
      "GET /api/v1/status-pages/sp/components": () => json({ items: [] }),
      "GET /api/v1/monitors": () => json({ items: [] }),
    });
    renderApp("/status-page");
    const preview = await screen.findByRole("complementary", { name: "Live preview" });
    expect(
      await within(preview).findByText(/A day without data is not downtime/),
    ).toBeInTheDocument();
    snap = snapshot();
  });

  it(
    "applies unsaved branding to the preview and shows server field errors",
    { timeout: 20_000 },
    async () => {
      mockApi({
        ...as("maintainer"),
        "GET /api/v1/status-pages": () => json({ items: [page()] }),
        "GET /api/v1/status-pages/sp/preview": () => json(snapshot({ status: "partial_outage" })),
        "GET /api/v1/status-pages/sp/components": () => json({ items: [] }),
        "GET /api/v1/monitors": () => json({ items: [] }),
        "PATCH /api/v1/status-pages/sp": () =>
          problem(409, "This address is already used by another status page", {
            type: "urn:proreta:problem:slug-taken",
          }),
      });
      renderApp("/status-page");
      const preview = await screen.findByRole("complementary", { name: "Live preview" });
      expect(await within(preview).findByText("Partial outage")).toBeInTheDocument();
      const title = screen.getByLabelText("Title");
      await userEvent.clear(title);
      await userEvent.type(title, "Shiny <b>status</b>");
      expect(within(preview).getByText("Shiny <b>status</b>")).toBeInTheDocument();
      await userEvent.type(screen.getByLabelText("Logo URL"), "http://cdn.example.com/x.png");
      await userEvent.type(screen.getByLabelText("Accent colour"), "red");
      await userEvent.click(screen.getByRole("button", { name: "Save page" }));
      expect(await screen.findByText(/Use an https:\/\/ address/)).toBeInTheDocument();
      expect(screen.getByText("Use a colour like #1f6feb.")).toBeInTheDocument();
      expect(within(preview).queryByText(/logo ·/)).not.toBeInTheDocument();

      await userEvent.clear(screen.getByLabelText("Logo URL"));
      await userEvent.type(screen.getByLabelText("Logo URL"), "https://cdn.example.com/x.png");
      await userEvent.clear(screen.getByLabelText("Accent colour"));
      await userEvent.type(screen.getByLabelText("Accent colour"), "#1f6feb");
      expect(within(preview).getByText("logo · cdn.example.com")).toBeInTheDocument();
      await userEvent.click(screen.getByRole("button", { name: "Save page" }));
      expect(await screen.findByText(/Save failed/)).toBeInTheDocument();
    },
  );

  it(
    "sets a write-only password and removes it after confirming",
    { timeout: 20_000 },
    async () => {
      let current = page({ published: true });
      let sent: unknown;
      mockApi({
        ...as("maintainer"),
        "GET /api/v1/status-pages": () => json({ items: [current] }),
        "GET /api/v1/status-pages/sp/preview": () => json(snapshot()),
        "GET /api/v1/status-pages/sp/components": () => json({ items: [] }),
        "GET /api/v1/monitors": () => json({ items: [] }),
        "PUT /api/v1/status-pages/sp/password": async (r) => {
          sent = await r.json();
          current = page({ published: true, passwordProtected: true });
          return new Response(null, { status: 204 });
        },
        "DELETE /api/v1/status-pages/sp/password": () => {
          current = page({ published: true });
          return new Response(null, { status: 204 });
        },
      });
      renderApp("/status-page");
      await userEvent.type(await screen.findByLabelText("New password"), "short");
      await userEvent.click(screen.getByRole("button", { name: "Set password" }));
      expect(await screen.findByText("Use at least 12 characters.")).toBeInTheDocument();
      await userEvent.type(screen.getByLabelText("New password"), " but now long enough");
      await userEvent.click(screen.getByRole("button", { name: "Set password" }));
      expect(await screen.findByText("Configured, hidden")).toBeInTheDocument();
      expect(sent).toEqual({ password: "short but now long enough" });
      expect(await screen.findByText(/A protected page has no badge/)).toBeInTheDocument();
      expect(screen.queryByLabelText("Badge script")).not.toBeInTheDocument();

      await userEvent.click(screen.getByRole("button", { name: "Remove password" }));
      const dialog = await screen.findByRole("dialog");
      await userEvent.click(within(dialog).getByRole("button", { name: "Remove password" }));
      expect(await screen.findByLabelText("New password")).toBeInTheDocument();
    },
  );

  it("limits a page to signed-in members and says what that excludes", async () => {
    let current = page({ published: true });
    let sent: unknown;
    mockApi({
      ...as("maintainer"),
      "GET /api/v1/status-pages": () => json({ items: [current] }),
      "GET /api/v1/status-pages/sp/preview": () => json(snapshot()),
      "GET /api/v1/status-pages/sp/components": () => json({ items: [] }),
      "GET /api/v1/status-pages/sp/domains": () => json({ items: [] }),
      "GET /api/v1/monitors": () => json({ items: [] }),
      "PATCH /api/v1/status-pages/sp": async (r) => {
        sent = await r.json();
        current = page({ published: true, membersOnly: true });
        return json(current);
      },
    });
    renderApp("/status-page");
    await userEvent.click(await screen.findByLabelText(/^Only people of /));
    expect(await screen.findByText(/A members-only page has no badge/)).toBeInTheDocument();
    expect(sent).toEqual({ membersOnly: true });
    expect(screen.queryByLabelText("New password")).not.toBeInTheDocument();
    // One note under Password and one under Custom domain.
    expect(screen.getAllByText(/Not available while the page is limited/)).toHaveLength(2);
  });

  describe("several pages", () => {
    const usage = (limit: number) =>
      json({
        plan: { key: "free", name: "Free" },
        limits: {
          monitors: 3,
          heartbeats: 1,
          channels: 1,
          members: 3,
          projects: 50,
          statusPages: limit,
          specula: 1,
          statusPageDomains: 0,
        },
        usage: {
          monitors: 0,
          heartbeats: 0,
          channels: 1,
          members: 1,
          projects: 2,
          statusPages: 1,
          specula: 0,
          statusPageDomains: 0,
        },
      });
    const twoProjects = {
      ...as("maintainer"),
      "GET /api/v1/projects": () =>
        json({ items: [project("p1", "Web", "maintainer"), project("p2", "Data", "maintainer")] }),
      "GET /api/v1/status-pages/sp/preview": () => json(snapshot()),
      "GET /api/v1/status-pages/sp/components": () => json({ items: [] }),
      "GET /api/v1/monitors": () => json({ items: [] }),
    };

    it("changes what colours the bars and explains the incidents mode", async () => {
      let current = page({ published: true });
      let sent: unknown;
      mockApi({
        ...as("maintainer"),
        "GET /api/v1/status-pages": () => json({ items: [current] }),
        "GET /api/v1/status-pages/sp/preview": () => json(snapshot()),
        "GET /api/v1/status-pages/sp/components": () => json({ items: [] }),
        "GET /api/v1/status-pages/sp/domains": () => json({ items: [] }),
        "GET /api/v1/monitors": () => json({ items: [] }),
        "PATCH /api/v1/status-pages/sp": async (r) => {
          sent = await r.json();
          current = page({ published: true, barSource: "incidents" });
          return json(current);
        },
      });
      renderApp("/status-page");
      const select = await screen.findByLabelText("Colour comes from");
      expect(select).toHaveValue("checks");
      await userEvent.selectOptions(select, "incidents");
      expect(await screen.findByText(/stays green/)).toBeInTheDocument();
      expect(sent).toEqual({ barSource: "incidents" });
    });

    it("offers a project its own page while the project is under the limit", async () => {
      mockApi({
        ...twoProjects,
        "GET /api/v1/usage": () => usage(1),
        "GET /api/v1/status-pages": () => json({ items: [page({ projectId: "p1" })] }),
      });
      renderApp("/status-page");
      await userEvent.click(await screen.findByRole("button", { name: "New status page" }));
      // Web is full (limit 1); Data and the organization still have room.
      const scope = await screen.findByLabelText("Belongs to");
      expect(
        within(scope)
          .getAllByRole("option")
          .map((o) => o.textContent),
      ).toEqual(["Organization", "Data"]);
    });

    it("lists every page and opens the organization's first", async () => {
      mockApi({
        ...twoProjects,
        "GET /api/v1/usage": () => usage(1),
        "GET /api/v1/status-pages": () =>
          json({
            items: [page({ id: "sp2", projectId: "p1", title: "Web page", slug: "web" }), page()],
          }),
      });
      renderApp("/status-page");
      expect(await screen.findByText(/Belongs to:/)).toHaveTextContent("Belongs to: Organization");
      const select = screen.getByLabelText("Page", { selector: "select" });
      expect(
        within(select)
          .getAllByRole("option")
          .map((o) => o.textContent),
      ).toEqual(["Acme status · Organization", "Web page · Web"]);
      expect(screen.queryByText(/Showing the pages of/)).not.toBeInTheDocument();
    });

    it("starts a new page in the project of its settings link", async () => {
      mockApi({
        ...twoProjects,
        "GET /api/v1/usage": () => usage(1),
        "GET /api/v1/status-pages": () => json({ items: [page({ projectId: "p1" })] }),
      });
      renderApp("/status-page?project=p2");
      // Data has no page: its create form opens; Cancel shows the pages there are.
      expect(await screen.findByLabelText("Belongs to")).toHaveValue("p2");
      await userEvent.click(screen.getByRole("button", { name: "Cancel" }));
      expect(await screen.findByText(/Belongs to:/)).toHaveTextContent("Belongs to: Web");
    });

    it("keeps the page on screen when a refetch brings one preferred above it", async () => {
      let items = [page({ projectId: "p1", title: "Web page" })];
      mockApi({
        ...twoProjects,
        "GET /api/v1/usage": () => usage(5),
        "GET /api/v1/status-pages": () => json({ items }),
        "PATCH /api/v1/status-pages/sp": () => {
          // Meanwhile someone created the organization's page.
          items = [page({ id: "org", title: "Acme status" }), ...items];
          return json({ ...items[1], published: true });
        },
      });
      renderApp("/status-page");
      expect(await screen.findByText(/Belongs to:/)).toHaveTextContent("Belongs to: Web");
      await userEvent.click(screen.getByRole("button", { name: "Publish" }));
      await screen.findByLabelText("Page", { selector: "select" });
      expect(screen.getByText(/Belongs to:/)).toHaveTextContent("Belongs to: Web");
    });

    it("keeps every page whatever project the switcher picks", async () => {
      mockApi({
        ...twoProjects,
        "GET /api/v1/usage": () => usage(5),
        "GET /api/v1/status-pages": () =>
          json({
            items: [
              page({ id: "sp2", projectId: "p2", title: "Data page", slug: "data" }),
              page({ id: "org" }),
            ],
          }),
      });
      renderApp("/status-page");
      // The organization's page first, though it is the newer one.
      expect(await screen.findByText(/Belongs to:/)).toHaveTextContent("Belongs to: Organization");
      await userEvent.selectOptions(
        screen.getByRole("combobox", { name: "Project filter" }),
        "Web",
      );
      expect(screen.getByText(/Belongs to:/)).toHaveTextContent("Belongs to: Organization");
      expect(
        within(screen.getByLabelText("Page", { selector: "select" }))
          .getAllByRole("option")
          .map((o) => o.textContent),
      ).toEqual(["Acme status · Organization", "Data page · Data"]);
    });

    it("opens the page the user manages before the organization's it can only read", async () => {
      mockApi({
        ...as("member"),
        "GET /api/v1/projects": () => json({ items: [project("p1", "Web", "maintainer")] }),
        "GET /api/v1/usage": () => usage(5),
        "GET /api/v1/status-pages": () =>
          json({ items: [page({ id: "org" }), page({ projectId: "p1", title: "Web page" })] }),
        "GET /api/v1/status-pages/sp/preview": () => json(snapshot()),
        "GET /api/v1/status-pages/sp/components": () => json({ items: [] }),
        "GET /api/v1/monitors": () => json({ items: [] }),
      });
      renderApp("/status-page");
      expect(await screen.findByText(/Belongs to:/)).toHaveTextContent("Belongs to: Web");
      expect(await screen.findByRole("button", { name: "Publish" })).toBeInTheDocument();
    });

    it("starts a new page in the linked project even when the projects arrive late", async () => {
      let arrive = () => {};
      const late = new Promise<void>((r) => (arrive = r));
      const fetchMock = mockApi({
        ...twoProjects,
        "GET /api/v1/projects": async () => {
          await late;
          return json({
            items: [project("p1", "Web", "maintainer"), project("p2", "Data", "maintainer")],
          });
        },
        // Permissions answer first; the project list is slower.
        "GET /api/v1/permissions": () =>
          json(
            permissionsBody("maintainer", [
              project("p1", "Web", "maintainer"),
              project("p2", "Data", "maintainer"),
            ] as Project[]),
          ),
        "GET /api/v1/usage": () => usage(1),
        "GET /api/v1/status-pages": () => json({ items: [] }),
      });
      renderApp("/status-page?project=p2");
      // Everything but the projects has answered: still no form to submit into the organization by
      // mistake.
      await waitFor(() =>
        expect(
          fetchMock.mock.calls.filter(([r]) =>
            ["/api/v1/status-pages", "/api/v1/usage", "/api/v1/permissions"].includes(
              new URL(new Request(r).url).pathname,
            ),
          ),
        ).toHaveLength(3),
      );
      await new Promise((r) => setTimeout(r, 100));
      expect(screen.getByText("Loading the status page…")).toBeInTheDocument();
      expect(screen.queryByLabelText("Belongs to")).not.toBeInTheDocument();
      arrive();
      expect(await screen.findByLabelText("Belongs to")).toHaveValue("p2");
    });

    it("says why a linked project without a page gets no create form", async () => {
      mockApi({
        ...twoProjects,
        // A plan without room for another page anywhere.
        "GET /api/v1/usage": () => usage(0),
        "GET /api/v1/status-pages": () => json({ items: [page()] }),
      });
      renderApp("/status-page?project=p2");
      expect(await screen.findByText(/has no status page/)).toHaveTextContent(
        "Data has no status page, and you cannot create one there",
      );
      expect(screen.getByText(/Belongs to:/)).toHaveTextContent("Belongs to: Organization");
    });

    it("lists several pages of one project once the limit allows it", async () => {
      mockApi({
        ...twoProjects,
        "GET /api/v1/usage": () => usage(2),
        "GET /api/v1/status-pages": () =>
          json({
            items: [
              page({ id: "sp", projectId: "p1", title: "Web one" }),
              page({ id: "sp2", projectId: "p1", title: "Web two", slug: "web-two" }),
            ],
          }),
      });
      renderApp("/status-page?project=p1");
      const select = await screen.findByLabelText("Page", { selector: "select" });
      expect(
        within(select)
          .getAllByRole("option")
          .map((o) => o.textContent),
      ).toEqual(["Web one · Web", "Web two · Web"]);
      // Web is full (limit 2): a new page goes to the organization or Data.
      await userEvent.click(screen.getByRole("button", { name: "New status page" }));
      expect(
        within(await screen.findByLabelText("Belongs to"))
          .getAllByRole("option")
          .map((o) => o.textContent),
      ).toEqual(["Organization", "Data"]);
    });
  });
});
