import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type {
  Specula,
  Channel,
  HeartbeatMonitor,
  HttpMonitor,
  MonitorDetail,
  MonitorListItem,
} from "../api/endpoints";
import { json, mockApi, problem, renderApp, session, signedIn } from "../test/utils";

const httpOf = (over: Partial<HttpMonitor> = {}): HttpMonitor => ({
  url: "https://example.com/",
  intervalSeconds: 60,
  timeoutSeconds: 10,
  expectedStatus: "2xx",
  method: "GET",
  headerNames: [],
  bodySet: false,
  failureThreshold: 2,
  tlsExpiresAt: null,
  lastResponseMs: 230,
  ...over,
});

const heartbeatOf = (over: Partial<HeartbeatMonitor> = {}): HeartbeatMonitor => ({
  expectedIntervalSeconds: 300,
  graceSeconds: 60,
  lastPingAt: new Date(Date.now() - 40_000).toISOString(),
  ...over,
});

const listItem = (over: Partial<MonitorListItem>): MonitorListItem => ({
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
  statusSince: new Date(Date.now() - 3_600_000).toISOString(),
  lastErrorKind: null,
  lastCheckedAt: new Date(Date.now() - 40_000).toISOString(),
  ongoingIncident: null,
  uptime24h: 99.5,
  http: httpOf(),
  ...over,
});

const detail = (over: Partial<MonitorDetail> = {}): MonitorDetail => {
  const base: Partial<MonitorListItem> = listItem({});
  delete base.uptime24h;
  return {
    ...(base as Omit<MonitorListItem, "uptime24h">),
    uptime: { h24: 99.5, d7: 99.9, d30: null },
    channelIds: [],
    http: httpOf({ tlsExpiresAt: new Date(Date.now() + 20.5 * 86_400_000).toISOString() }),
    createdAt: "2026-10-01T00:00:00Z",
    updatedAt: "2026-10-01T00:00:00Z",
    ...over,
  };
};

const speculaOf = (over: Partial<Specula> = {}): Specula => ({
  id: "s1",
  name: "Prod cluster",
  allProjects: true,
  projectIds: [],
  status: "online",
  version: "0.1.0",
  hostname: "pod-1",
  lastSeenAt: "2026-11-12T10:00:00Z",
  createdAt: "2026-11-01T00:00:00Z",
  revokedAt: null,
  capabilities: ["schedule/1"],
  scheduleIssuedAt: null,
  bufferDepth: null,
  oldestUnsentAt: null,
  bufferDegraded: false,
  clockOffsetMs: null,
  duplicateInstance: false,
  ...over,
});

const channel = (over: Partial<Channel> = {}): Channel => ({
  id: "c1",
  projectId: "p-default",
  name: "#ops",
  type: "slack_webhook",
  configHidden: false,
  allowRestricted: false,
  events: ["down", "recovered", "tls_expiring"],
  mention: [],
  reminderMinutes: 0,
  status: "active",
  createdAt: "2026-10-01T00:00:00Z",
  updatedAt: "2026-10-01T00:00:00Z",
  ...over,
});

const usageOf = (
  monitors: number,
  maxMonitors: number,
  plan = { key: "free", name: "Free" },
  heartbeats = 0,
  maxHeartbeats = 1,
) => ({
  plan,
  limits: {
    monitors: maxMonitors,
    heartbeats: maxHeartbeats,
    channels: 1,
    members: 3,
    projects: 50,
    statusPages: 1,
    specula: 1,
    statusPageDomains: 1,
  },
  usage: {
    monitors,
    heartbeats,
    channels: 1,
    members: 1,
    projects: 1,
    statusPages: 0,
    specula: 0,
    statusPageDomains: 0,
  },
});

describe("monitors list", () => {
  const list = {
    summary: { up: 1, down: 1, paused: 1, unknown: 0 },
    items: [
      listItem({
        id: "b",
        name: "API",
        http: httpOf({ url: "https://api.example.org/health" }),
        status: "down",
        statusSince: new Date(Date.now() - 12 * 60_000 - 5_000).toISOString(),
      }),
      listItem({ id: "a", name: "Website", http: httpOf({ url: "https://example.com/" }) }),
      listItem({
        id: "c",
        name: "Billing",
        http: httpOf({ url: "https://pay.example.net/" }),
        paused: true,
      }),
    ],
    nextCursor: null,
  };

  // The server filters by `q` and `status`; the summary stays the same.
  const serve = (request: Request) => {
    const params = new URL(request.url).searchParams;
    const q = (params.get("q") ?? "").toLowerCase();
    const wanted = params.get("status");
    const items = list.items.filter(
      (m) =>
        (!q || `${m.name} ${m.http?.url}`.toLowerCase().includes(q)) &&
        (!wanted || (m.paused ? "paused" : m.status) === wanted),
    );
    return json({ ...list, items });
  };
  const monitorCalls = (fetchMock: ReturnType<typeof mockApi>) =>
    fetchMock.mock.calls
      .map(([r]) => new URL(new Request(r).url))
      .filter((u) => u.pathname === "/api/v1/monitors");

  it("shows the summary, statuses and filters by name or URL on the server", async () => {
    const fetchMock = mockApi({ ...signedIn, "GET /api/v1/monitors": serve });
    renderApp("/");
    expect(await screen.findByText("3 monitors · 1 up · 1 down · 1 paused")).toBeInTheDocument();
    expect(screen.getByText("Down 12 min")).toBeInTheDocument();
    expect(within(screen.getByRole("table")).getByText("Paused")).toBeInTheDocument();
    expect(screen.getAllByText("40 s ago")).toHaveLength(3);
    expect(screen.getByText(/Last updated/)).toBeInTheDocument();

    await userEvent.type(screen.getByLabelText("Filter by name or URL"), "health");
    await waitFor(() =>
      expect(within(screen.getByRole("table")).getAllByRole("row")).toHaveLength(2),
    );
    expect(monitorCalls(fetchMock).at(-1)!.searchParams.get("q")).toBe("health");
    // Typing sent one request for the settled text, not one per letter.
    expect(monitorCalls(fetchMock).filter((u) => u.searchParams.has("q"))).toHaveLength(1);
    const rows = within(screen.getByRole("table")).getAllByRole("row");
    expect(within(rows[1]!).getByText("API")).toBeInTheDocument();
    expect(screen.getByText("3 monitors · 1 up · 1 down · 1 paused")).toBeInTheDocument();

    await userEvent.clear(screen.getByLabelText("Filter by name or URL"));
    await userEvent.type(screen.getByLabelText("Filter by name or URL"), "zzz");
    expect(await screen.findByText("No monitors match “zzz”.")).toBeInTheDocument();
    // The box and the summary stay while nothing matches.
    expect(screen.getByLabelText("Filter by name or URL")).toHaveValue("zzz");
    expect(screen.getByText("3 monitors · 1 up · 1 down · 1 paused")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Clear filter" }));
    expect(await screen.findByText("Website")).toBeInTheDocument();
  });

  it("filters by status on the server", async () => {
    const fetchMock = mockApi({ ...signedIn, "GET /api/v1/monitors": serve });
    renderApp("/");
    await userEvent.selectOptions(await screen.findByLabelText("Status"), "paused");
    await waitFor(() => expect(screen.queryByText("Website")).not.toBeInTheDocument());
    expect(screen.getByText("Billing")).toBeInTheDocument();
    expect(monitorCalls(fetchMock).at(-1)!.searchParams.get("status")).toBe("paused");
    expect(screen.getByText("3 monitors · 1 up · 1 down · 1 paused")).toBeInTheDocument();
  });

  describe("with more than one page", () => {
    const summary = { up: 3, down: 0, paused: 0, unknown: 0 };
    const page1 = [
      listItem({ id: "a", name: "Alpha", http: httpOf({ url: "https://alpha.example.com/" }) }),
      listItem({ id: "b", name: "Bravo", http: httpOf({ url: "https://bravo.example.com/" }) }),
    ];
    const page2 = [
      listItem({ id: "c", name: "Charlie", http: httpOf({ url: "https://charlie.example.com/" }) }),
    ];
    // The summary counts all three monitors on both pages.
    const pages = (request: Request) =>
      new URL(request.url).searchParams.get("cursor") === "next"
        ? json({ summary, items: page2, nextCursor: null })
        : json({ summary, items: page1, nextCursor: "next" });

    it("loads the next page on demand and counts every monitor", async () => {
      const fetchMock = mockApi({ ...signedIn, "GET /api/v1/monitors": pages });
      renderApp("/");
      expect(await screen.findByText("3 monitors · 3 up · 0 down · 0 paused")).toBeInTheDocument();
      expect(screen.getByText("Showing 2 of 3 monitors")).toBeInTheDocument();
      expect(screen.queryByText("Charlie")).not.toBeInTheDocument();

      await userEvent.click(screen.getByRole("button", { name: "Load more" }));
      expect(await screen.findByText("Charlie")).toBeInTheDocument();
      expect(screen.getByText("Alpha")).toBeInTheDocument();
      expect(screen.queryByRole("button", { name: "Load more" })).not.toBeInTheDocument();
      expect(
        fetchMock.mock.calls.filter(([r]) => new Request(r).url.includes("cursor=next")),
      ).toHaveLength(1);
    });

    it("asks the server for monitors on pages that are not loaded, without loading them", async () => {
      const fetchMock = mockApi({
        ...signedIn,
        "GET /api/v1/monitors": (request: Request) =>
          new URL(request.url).searchParams.get("q") === "charlie"
            ? json({ summary, items: page2, nextCursor: null })
            : pages(request),
      });
      renderApp("/");
      await userEvent.type(await screen.findByLabelText("Filter by name or URL"), "charlie");
      expect(await screen.findByText("Charlie")).toBeInTheDocument();
      await waitFor(() => expect(screen.queryByText("Alpha")).not.toBeInTheDocument());
      expect(fetchMock.mock.calls.some(([r]) => new Request(r).url.includes("cursor="))).toBe(
        false,
      );
    });
  });

  it("lists the server's order (down first) and works from the keyboard", async () => {
    mockApi({ ...signedIn, "GET /api/v1/monitors": serve });
    renderApp("/");
    const filter = await screen.findByLabelText("Filter by name or URL");
    const links = within(screen.getByRole("table")).getAllByRole("link");
    expect(links.map((l) => l.textContent)).toEqual(["API", "Website", "Billing"]);
    expect(document.title).toBe("▲ 1 down · Proreta");

    await userEvent.keyboard("/");
    expect(filter).toHaveFocus();
    await userEvent.keyboard("{ArrowDown}");
    expect(links[0]).toHaveFocus();
    await userEvent.keyboard("{ArrowDown}");
    expect(links[1]).toHaveFocus();
    await userEvent.keyboard("{ArrowUp}{ArrowUp}");
    expect(filter).toHaveFocus();

    await userEvent.keyboard("web");
    expect(await screen.findByText("1 down monitor is hidden by this filter.")).toBeInTheDocument();
    await userEvent.keyboard("{Escape}");
    expect(filter).toHaveValue("");
  });

  it("finds the filter by the / key on any layout and starts the arrows with nothing focused", async () => {
    mockApi({ ...signedIn, "GET /api/v1/monitors": serve });
    renderApp("/");
    const filter = await screen.findByLabelText("Filter by name or URL");
    const links = within(screen.getByRole("table")).getAllByRole("link");
    expect(document.body).toHaveFocus();
    await userEvent.keyboard("{ArrowDown}");
    expect(links[0]).toHaveFocus();
    // The "/" key types "." on a Ukrainian layout; its code stays "Slash".
    fireEvent.keyDown(links[0]!, { key: ".", code: "Slash" });
    expect(filter).toHaveFocus();
    expect(screen.queryByText("move")).not.toBeInTheDocument();

    // "?" shares the key with "/": it is not taken.
    filter.blur();
    fireEvent.keyDown(document.body, { key: "?", code: "Slash", shiftKey: true });
    expect(filter).not.toHaveFocus();
    // Scrolled past the first row, ArrowDown scrolls the page as usual.
    links[0]!.getBoundingClientRect = () => ({ top: -500, bottom: -480 }) as DOMRect;
    expect(fireEvent.keyDown(document.body, { key: "ArrowDown" })).toBe(true);
    expect(links[0]).not.toHaveFocus();
  });

  it("names each monitor's project when the list shows every project", async () => {
    const proj = (id: string, name: string) => ({
      id,
      name,
      slug: id,
      isDefault: false,
      allMembers: false,
      role: "maintainer",
      monitorCount: 1,
      channelCount: 0,
      createdAt: "2026-10-01T00:00:00Z",
      updatedAt: "2026-10-01T00:00:00Z",
    });
    mockApi({
      ...signedIn,
      "GET /api/v1/projects": () =>
        json({ items: [proj("p-default", "Default"), proj("p-web", "Web")] }),
      "GET /api/v1/monitors": () =>
        json({
          summary: { up: 1, down: 0, paused: 0, unknown: 0 },
          items: [listItem({ projectId: "p-web" })],
        }),
    });
    renderApp("/");
    await screen.findByRole("link", { name: "Website" });
    const table = screen.getByRole("table");
    expect(await within(table).findByRole("columnheader", { name: "Project" })).toBeInTheDocument();
    expect(within(table).getAllByText("Web")).not.toHaveLength(0);
  });

  it("opens the details when a row is clicked", async () => {
    mockApi({
      ...signedIn,
      "GET /api/v1/monitors": () => json(list),
      "GET /api/v1/monitors/a": () => json(detail({ id: "a", name: "Website" })),
    });
    renderApp("/");
    await userEvent.click(await screen.findByText("example.com/"));
    expect(await screen.findByRole("heading", { name: "Website", level: 1 })).toBeInTheDocument();
  });

  it("shows the empty state", async () => {
    mockApi({
      ...signedIn,
      "GET /api/v1/monitors": () =>
        json({ summary: { up: 0, down: 0, paused: 0, unknown: 0 }, items: [] }),
    });
    renderApp("/");
    expect(await screen.findByRole("heading", { name: "Start your first monitor" }));
    expect(screen.getByRole("link", { name: "Add monitor" })).toHaveAttribute(
      "href",
      "/monitors/new",
    );
  });

  it("replaces the add button when both of the plan's limits are reached", async () => {
    mockApi({
      ...signedIn,
      "GET /api/v1/monitors": () => json(list),
      "GET /api/v1/usage": () => json(usageOf(3, 3, undefined, 1, 1)),
    });
    renderApp("/");
    const note = await screen.findByText(
      "The Free plan allows 3 monitors and 1 watchdog. Delete one to add a new one.",
    );
    const button = screen.getByRole("button", { name: "Add monitor" });
    expect(button).toHaveAttribute("aria-disabled", "true");
    expect(button).not.toHaveAttribute("href");
    expect(button).toHaveAccessibleDescription(note.textContent);
    expect(screen.queryByRole("link", { name: "Add monitor" })).not.toBeInTheDocument();
  });

  it("keeps the add link below the limit and when usage cannot be loaded", async () => {
    let usage: Response | undefined = json(usageOf(2, 3));
    mockApi({
      ...signedIn,
      "GET /api/v1/monitors": () => json(list),
      "GET /api/v1/usage": () => usage ?? problem(500, "Internal server error"),
    });
    const { unmount } = renderApp("/");
    expect(await screen.findByText("3 monitors · 1 up · 1 down · 1 paused")).toBeInTheDocument();
    await waitFor(() =>
      expect(screen.getByRole("link", { name: "Add monitor" })).toHaveAttribute(
        "href",
        "/monitors/new",
      ),
    );
    unmount();

    usage = undefined;
    renderApp("/");
    expect(await screen.findByText("3 monitors · 1 up · 1 down · 1 paused")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Add monitor" })).toHaveAttribute(
      "href",
      "/monitors/new",
    );
  });

  it("explains the limit in the empty state of a plan without monitors", async () => {
    mockApi({
      ...signedIn,
      "GET /api/v1/monitors": () =>
        json({ summary: { up: 0, down: 0, paused: 0, unknown: 0 }, items: [] }),
      "GET /api/v1/usage": () => json(usageOf(0, 0, { key: "none", name: "Suspended" }, 0, 0)),
    });
    renderApp("/");
    expect(
      await screen.findByText(
        "The Suspended plan allows 0 monitors and 0 watchdogs. Delete one to add a new one.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Add monitor" })).toHaveAttribute(
      "aria-disabled",
      "true",
    );
  });

  it("shows an error state instead of crashing when the API fails", async () => {
    mockApi({ ...signedIn }); // every other route answers 501
    renderApp("/");
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Cannot load monitors");
    expect(alert).toHaveTextContent("The server failed to answer. Try again later.");
  });
});

describe("monitor form", () => {
  it("validates on the client without calling the API", async () => {
    const fetchMock = mockApi({ ...signedIn });
    renderApp("/monitors/new");
    await userEvent.type(await screen.findByLabelText("URL"), "http://user:pw@example.com");
    await userEvent.click(screen.getByRole("button", { name: "Create monitor" }));

    expect(screen.getByLabelText("Name")).toHaveAttribute("aria-invalid", "true");
    expect(screen.getByLabelText("Name")).toHaveAccessibleDescription("Enter a name.");
    expect(screen.getByLabelText("URL")).toHaveAccessibleDescription("Use an https:// URL.");
    expect(fetchMock.mock.calls.some(([r]) => (r as Request).method === "POST")).toBe(false);
  });

  it("shows server field errors next to the fields", async () => {
    mockApi({
      ...signedIn,
      "POST /api/v1/monitors": () =>
        problem(422, "Validation failed", {
          fieldErrors: [{ field: "url", message: "host resolves to a private address" }],
        }),
    });
    renderApp("/monitors/new");
    await userEvent.type(await screen.findByLabelText("Name"), "Internal");
    await userEvent.type(screen.getByLabelText("URL"), "https://intranet.example");
    await userEvent.click(screen.getByRole("button", { name: "Create monitor" }));

    await waitFor(() =>
      expect(screen.getByLabelText("URL")).toHaveAttribute("aria-invalid", "true"),
    );
    expect(screen.getByText("Host resolves to a private address")).toBeInTheDocument();
    expect(screen.getByRole("alert")).toHaveTextContent("Check the highlighted fields.");
  });

  it("creates a monitor and opens it", async () => {
    let body: unknown;
    const created = detail({ id: "new1", name: "Website", status: "unknown" });
    mockApi({
      ...signedIn,
      "POST /api/v1/monitors": async (req) => {
        body = await req.json();
        return json(created, 201);
      },
      "GET /api/v1/monitors/new1": () => json(created),
    });
    renderApp("/monitors/new");
    await userEvent.type(await screen.findByLabelText("Name"), "Website");
    await userEvent.type(screen.getByLabelText("URL"), "https://example.com/");
    await userEvent.click(screen.getByLabelText("Exact code"));
    await userEvent.clear(screen.getByLabelText("Status code"));
    await userEvent.type(screen.getByLabelText("Status code"), "204");
    await userEvent.click(screen.getByRole("radio", { name: "3" }));
    // The plain-English summary is split into spans; match its whole paragraph.
    expect(
      screen.getByText(
        (_, el) =>
          el?.tagName === "P" &&
          el.textContent ===
            "Checks example.com every minute, expects HTTP 204, and sends an alert after 3 failures in a row.",
      ),
    ).toBeInTheDocument();
    await userEvent.click(screen.getByLabelText("Send alerts"));
    await userEvent.click(screen.getByRole("button", { name: "Create monitor" }));

    expect(await screen.findByRole("heading", { name: "Website", level: 1 })).toBeInTheDocument();
    expect(body).toEqual({
      type: "http",
      name: "Website",
      http: {
        url: "https://example.com/",
        expectedStatus: "204",
        failureThreshold: 3,
        method: "GET",
        headers: [],
      },
      notificationsEnabled: false,
      incidentsOnStatusPage: true,
      incidentsEnabled: true,
      pageOnCall: true,
      channelIds: [],
    });
    expect(screen.getByRole("status")).toHaveTextContent("Monitor created");
  });

  it("creates a TCP monitor from a host and a port, without the HTTP fields", async () => {
    let body: unknown;
    const created = detail({
      id: "tcp1",
      name: "Postgres",
      type: "tcp",
      status: "unknown",
      http: undefined,
      tcp: {
        host: "db.example.com",
        port: 5432,
        intervalSeconds: 60,
        timeoutSeconds: 10,
        failureThreshold: 2,
        lastResponseMs: null,
      },
    });
    mockApi({
      ...signedIn,
      "POST /api/v1/monitors": async (req) => {
        body = await req.json();
        return json(created, 201);
      },
      "GET /api/v1/monitors/tcp1": () => json(created),
    });
    renderApp("/monitors/new");
    await userEvent.click(await screen.findByRole("radio", { name: /TCP port/ }));
    expect(screen.queryByLabelText("URL")).not.toBeInTheDocument();
    expect(screen.queryByLabelText("Exact code")).not.toBeInTheDocument();
    await userEvent.type(screen.getByLabelText("Name"), "Postgres");
    await userEvent.type(screen.getByLabelText("Host"), "db.example.com");
    await userEvent.type(screen.getByLabelText("Port"), "5432");
    expect(
      screen.getByText(
        (_, el) =>
          el?.tagName === "P" &&
          el.textContent ===
            "Connects to db.example.com:5432 every minute and sends an alert after 2 failures in a row.",
      ),
    ).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Create monitor" }));

    expect(await screen.findByRole("heading", { name: "Postgres", level: 1 })).toBeInTheDocument();
    expect(body).toEqual({
      type: "tcp",
      name: "Postgres",
      tcp: { host: "db.example.com", port: 5432, failureThreshold: 2 },
      notificationsEnabled: true,
      incidentsOnStatusPage: true,
      incidentsEnabled: true,
      pageOnCall: true,
      channelIds: [],
    });
    expect(screen.getByText("db.example.com:5432")).toBeInTheDocument();
    expect(screen.getByText("TCP")).toBeInTheDocument();
  });

  it("creates a TCP monitor that sends bytes and expects a reply", async () => {
    let body: unknown;
    const created = detail({
      id: "tcp2",
      name: "Orders service",
      type: "tcp",
      status: "unknown",
      http: undefined,
      tcp: {
        host: "orders.prod.svc",
        port: 3000,
        intervalSeconds: 60,
        timeoutSeconds: 10,
        failureThreshold: 2,
        lastResponseMs: null,
        sendSet: true,
        expect: { mode: "contains", value: '"status":"ok"' },
        readTimeoutSeconds: 5,
        maxResponseBytes: 4096,
      },
    });
    mockApi({
      ...signedIn,
      "POST /api/v1/monitors": async (req) => {
        body = await req.json();
        return json(created, 201);
      },
      "GET /api/v1/monitors/tcp2": () => json(created),
    });
    renderApp("/monitors/new");
    await userEvent.click(await screen.findByRole("radio", { name: /TCP port/ }));
    await userEvent.type(screen.getByLabelText("Name"), "Orders service");
    await userEvent.type(screen.getByLabelText("Host"), "orders.prod.svc");
    await userEvent.type(screen.getByLabelText("Port"), "3000");
    expect(screen.queryByLabelText("Reply timeout (seconds)")).not.toBeInTheDocument();
    await userEvent.selectOptions(screen.getByLabelText("Send as"), "hex");
    await userEvent.type(screen.getByLabelText("Send"), "0000001a");
    await userEvent.click(screen.getByRole("button", { name: "Create monitor" }));
    // Something is sent, so a reply to expect is required.
    expect(await screen.findByText("Enter what the reply must contain.")).toBeInTheDocument();
    await userEvent.type(screen.getByLabelText("Expected reply"), '"status":"ok"');
    expect(screen.getByLabelText("Reply timeout (seconds)")).toHaveValue("5");
    await userEvent.click(screen.getByRole("button", { name: "Create monitor" }));

    expect(
      await screen.findByRole("heading", { name: "Orders service", level: 1 }),
    ).toBeInTheDocument();
    expect(body).toMatchObject({
      type: "tcp",
      tcp: {
        host: "orders.prod.svc",
        port: 3000,
        send: { encoding: "hex", value: "0000001a" },
        expect: { mode: "contains", value: '"status":"ok"' },
        readTimeoutSeconds: 5,
        maxResponseBytes: 4096,
      },
    });
    expect(
      screen.getByText(/Check: sends bytes \(hidden\) · expects a reply containing "status":"ok"/),
    ).toBeInTheDocument();
  });

  it("adds a JSON field rule and a response time limit, and shows them on the monitor", async () => {
    let body: unknown;
    const created = detail({
      id: "h9",
      name: "Orders API",
      http: httpOf({
        content: { mode: "json_field", field: "status", value: "ok" },
        maxResponseMs: 800,
      }),
    });
    mockApi({
      ...signedIn,
      "POST /api/v1/monitors": async (req) => {
        body = await req.json();
        return json(created, 201);
      },
      "GET /api/v1/monitors/h9": () => json(created),
    });
    renderApp("/monitors/new");
    await userEvent.type(await screen.findByLabelText("Name"), "Orders API");
    await userEvent.type(screen.getByLabelText("URL"), "example.com/health");
    await userEvent.type(screen.getByLabelText("Response time limit (ms)"), "800");
    await userEvent.selectOptions(screen.getByLabelText("Answer must"), "Have a JSON field");
    await userEvent.type(screen.getByLabelText("Expected value"), "ok");
    await userEvent.click(screen.getByRole("button", { name: "Create monitor" }));
    expect(screen.getByLabelText("JSON field")).toHaveFocus();
    expect(screen.getByLabelText("JSON field")).toHaveAccessibleDescription(/Enter up to 10 names/);
    await userEvent.type(screen.getByLabelText("JSON field"), "status");
    await userEvent.click(screen.getByRole("button", { name: "Create monitor" }));

    expect(
      await screen.findByRole("heading", { name: "Orders API", level: 1 }),
    ).toBeInTheDocument();
    expect(body).toMatchObject({
      http: { content: { mode: "json_field", field: "status", value: "ok" }, maxResponseMs: 800 },
    });
    expect(screen.getByText("Check: the JSON field status is ok")).toBeInTheDocument();
    expect(screen.getByText(/answers within 800 ms/)).toBeInTheDocument();
  });

  it("warns when the chosen Specula is too old for a content rule", async () => {
    const specula = (id: string, over: Partial<Specula>): Specula => ({
      id,
      name: id,
      allProjects: true,
      projectIds: [],
      status: "online",
      version: "0.4.0",
      hostname: "pod-1",
      lastSeenAt: null,
      createdAt: "2026-11-01T00:00:00Z",
      revokedAt: null,
      capabilities: ["tcp"],
      scheduleIssuedAt: null,
      bufferDepth: null,
      oldestUnsentAt: null,
      bufferDegraded: false,
      clockOffsetMs: null,
      duplicateInstance: false,
      ...over,
    });
    mockApi({
      ...signedIn,
      "GET /api/v1/specula": () =>
        json({
          items: [
            specula("old", {}),
            specula("new", { capabilities: ["http/content"] }),
            specula("waiting", { status: "pending", capabilities: [] }),
          ],
        }),
    });
    renderApp("/monitors/new");
    await userEvent.type(await screen.findByLabelText("Text"), "ok");
    const notice = "This Specula cannot check the content yet.";
    expect(screen.queryByText(notice)).not.toBeInTheDocument();
    await userEvent.selectOptions(await screen.findByLabelText("Run from"), "old");
    expect(screen.getByText(notice)).toBeInTheDocument();
    for (const id of ["new", "waiting"]) {
      await userEvent.selectOptions(screen.getByLabelText("Run from"), id);
      expect(screen.queryByText(notice)).not.toBeInTheDocument();
    }
  });

  it("validates a TCP monitor's host and port on the client", async () => {
    const fetchMock = mockApi({ ...signedIn });
    renderApp("/monitors/new");
    await userEvent.click(await screen.findByRole("radio", { name: /TCP port/ }));
    await userEvent.type(screen.getByLabelText("Host"), "https://db.example.com");
    await userEvent.type(screen.getByLabelText("Port"), "70000");
    await userEvent.click(screen.getByRole("button", { name: "Create monitor" }));
    expect(screen.getByLabelText("Host")).toHaveAccessibleDescription(
      "Enter only the host: no http://, path, user name or spaces.",
    );
    expect(screen.getByLabelText("Port")).toHaveAccessibleDescription(
      "Enter a port from 1 to 65535.",
    );
    expect(fetchMock.mock.calls.some(([r]) => (r as Request).method === "POST")).toBe(false);
  });

  it("sends a method, headers and a body, and warns for a non-safe method", async () => {
    let body: unknown;
    const created = detail({ id: "new2", name: "Orders" });
    mockApi({
      ...signedIn,
      "POST /api/v1/monitors": async (req) => {
        body = await req.json();
        return json(created, 201);
      },
      "GET /api/v1/monitors/new2": () => json(created),
    });
    renderApp("/monitors/new");
    await userEvent.type(await screen.findByLabelText("Name"), "Orders");
    await userEvent.type(screen.getByLabelText("URL"), "https://example.com/ping");
    // GET has no body field and no warning.
    expect(screen.queryByLabelText("Request body")).not.toBeInTheDocument();
    await userEvent.selectOptions(screen.getByLabelText("Method"), "POST");
    expect(screen.getByText("This check sends POST every minute.")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Add header" }));
    await userEvent.type(screen.getByLabelText("Header 1 name"), "Authorization");
    await userEvent.type(screen.getByLabelText("Header 1 value"), "Bearer s3cret");
    await userEvent.click(screen.getByLabelText("Request body"));
    await userEvent.paste('{"check":true}');
    await userEvent.click(screen.getByRole("button", { name: "Create monitor" }));

    expect(await screen.findByRole("heading", { name: "Orders", level: 1 })).toBeInTheDocument();
    expect(body).toMatchObject({
      http: {
        method: "POST",
        headers: [{ name: "Authorization", value: "Bearer s3cret" }],
        body: '{"check":true}',
      },
    });
  });

  it("keeps stored header values and the body unless they are replaced", async () => {
    let body: unknown;
    const current = detail({
      id: "m8",
      name: "Orders",
      http: httpOf({ method: "POST", headerNames: ["Authorization"], bodySet: true }),
    });
    mockApi({
      ...signedIn,
      "GET /api/v1/monitors/m8": () => json(current),
      "PATCH /api/v1/monitors/m8": async (req) => {
        body = await req.json();
        return json(current);
      },
    });
    renderApp("/monitors/m8/edit");
    // The stored value is hidden; the body is a write-only value, not a text box.
    expect(await screen.findByLabelText("Header 1 name")).toHaveValue("Authorization");
    expect(screen.getByLabelText("Header 1 value")).toHaveValue("");
    expect(screen.getByLabelText("Header 1 value")).toHaveAttribute("placeholder", "Unchanged");
    expect(screen.queryByLabelText("Request body")).not.toBeInTheDocument();
    expect(screen.getByText("Configured, hidden")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(body).toBeDefined());
    // Absent settings keep what the server has.
    expect(body).toEqual({});
  });

  it("runs a monitor at a Specula and accepts a target inside the network", async () => {
    let body: unknown;
    const created = detail({ id: "new3", name: "Orders" });
    mockApi({
      ...signedIn,
      "GET /api/v1/specula": () =>
        json({
          items: [
            { ...speculaOf(), id: "s1", name: "Prod cluster" },
            { ...speculaOf(), id: "s2", name: "Lab", status: "offline" },
          ],
        }),
      "POST /api/v1/monitors": async (req) => {
        body = await req.json();
        return json(created, 201);
      },
      "GET /api/v1/monitors/new3": () => json(created),
    });
    renderApp("/monitors/new");
    await userEvent.type(await screen.findByLabelText("Name"), "Orders");
    await userEvent.type(screen.getByLabelText("URL"), "http://orders.shop.svc:8080/health");
    // From Proreta's own worker the private http target is refused on the client.
    await userEvent.click(screen.getByRole("button", { name: "Create monitor" }));
    expect(await screen.findByText("Use an https:// URL.")).toBeInTheDocument();
    const select = screen.getByLabelText("Run from");
    expect(within(select).getByRole("option", { name: "Lab (offline)" })).toBeInTheDocument();
    await userEvent.selectOptions(select, "s1");
    expect(screen.getByText(/http or https, any port/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Create monitor" }));
    expect(await screen.findByRole("heading", { name: "Orders", level: 1 })).toBeInTheDocument();
    expect(body).toMatchObject({
      location: { type: "specula", speculaId: "s1" },
      http: { url: "http://orders.shop.svc:8080/health" },
    });
  });

  it("hides Run from when no Specula can be used", async () => {
    mockApi({ ...signedIn, "GET /api/v1/specula": () => json({ items: [] }) });
    renderApp("/monitors/new");
    await screen.findByLabelText("Name");
    await waitFor(() => expect(screen.queryByLabelText("Run from")).not.toBeInTheDocument());
  });

  it("shows a server error about a header next to the headers", async () => {
    mockApi({
      ...signedIn,
      "POST /api/v1/monitors": () =>
        problem(422, "Validation failed", {
          fieldErrors: [{ field: "http.headers[0].name", message: "cannot be set" }],
        }),
    });
    renderApp("/monitors/new");
    await userEvent.type(await screen.findByLabelText("Name"), "Site");
    await userEvent.type(screen.getByLabelText("URL"), "example.com");
    await userEvent.click(screen.getByRole("button", { name: "Add header" }));
    await userEvent.type(screen.getByLabelText("Header 1 name"), "X-Api-Key");
    await userEvent.type(screen.getByLabelText("Header 1 value"), "k");
    await userEvent.click(screen.getByRole("button", { name: "Create monitor" }));
    expect(await screen.findByText("Header 1: cannot be set")).toBeInTheDocument();
  });

  it("shows a server error about alerts under the Send alerts choice", async () => {
    mockApi({
      ...signedIn,
      "POST /api/v1/monitors": () =>
        problem(422, "Validation failed", {
          fieldErrors: [
            { field: "notificationsEnabled", message: "no Slack webhook is configured" },
          ],
        }),
    });
    renderApp("/monitors/new");
    await userEvent.type(await screen.findByLabelText("Name"), "Website");
    await userEvent.type(screen.getByLabelText("URL"), "example.com");
    await userEvent.click(screen.getByRole("button", { name: "Create monitor" }));
    const checkbox = await screen.findByLabelText("Send alerts");
    await waitFor(() => expect(checkbox).toHaveAttribute("aria-invalid", "true"));
    expect(checkbox).toHaveAccessibleDescription(
      expect.stringContaining("No Slack webhook is configured"),
    );
  });

  it("selects notification channels for a monitor", async () => {
    let body: unknown;
    const created = detail({ id: "new2", name: "Shop", channelIds: ["c2"] });
    mockApi({
      ...signedIn,
      "GET /api/v1/channels": () =>
        json({ items: [channel(), channel({ id: "c2", name: "#on-call", status: "failed" })] }),
      "POST /api/v1/monitors": async (req) => {
        body = await req.json();
        return json(created, 201);
      },
      "GET /api/v1/monitors/new2": () => json(created),
    });
    renderApp("/monitors/new");
    await userEvent.type(await screen.findByLabelText("Name"), "Shop");
    await userEvent.type(screen.getByLabelText("URL"), "shop.example.com");
    const picker = await screen.findByRole("group", { name: "Notification channels" });
    expect(picker).toHaveAccessibleDescription(/active channels of this project/);
    expect(within(picker).getByLabelText("#on-call")).toHaveAccessibleDescription(/Webhook failed/);
    await userEvent.click(within(picker).getByLabelText("#on-call"));
    await userEvent.click(screen.getByRole("button", { name: "Create monitor" }));
    await screen.findByRole("heading", { name: "Shop", level: 1 });
    expect(body).toMatchObject({ name: "Shop", notificationsEnabled: true, channelIds: ["c2"] });
  });

  it("lets a monitor keep its incidents off the status pages", async () => {
    let body: unknown;
    const created = detail({ id: "new3", name: "Shop", incidentsOnStatusPage: false });
    mockApi({
      ...signedIn,
      "POST /api/v1/monitors": async (req) => {
        body = await req.json();
        return json(created, 201);
      },
      "GET /api/v1/monitors/new3": () => json(created),
    });
    renderApp("/monitors/new");
    await userEvent.type(await screen.findByLabelText("Name"), "Shop");
    await userEvent.type(screen.getByLabelText("URL"), "shop.example.com");
    const box = screen.getByLabelText("Show its incidents on status pages");
    expect(box).toBeChecked();
    await userEvent.click(box);
    await userEvent.click(screen.getByRole("button", { name: "Create monitor" }));
    await screen.findByRole("heading", { name: "Shop", level: 1 });
    expect(body).toMatchObject({ incidentsOnStatusPage: false });
  });

  it("hides the status page switch while the monitor opens no incidents and keeps its value", async () => {
    let body: unknown;
    const created = detail({ id: "new4", name: "Shop", incidentsEnabled: false });
    mockApi({
      ...signedIn,
      "POST /api/v1/monitors": async (req) => {
        body = await req.json();
        return json(created, 201);
      },
      "GET /api/v1/monitors/new4": () => json(created),
    });
    renderApp("/monitors/new");
    await userEvent.type(await screen.findByLabelText("Name"), "Shop");
    await userEvent.type(screen.getByLabelText("URL"), "shop.example.com");
    await userEvent.click(screen.getByLabelText("Open incidents"));
    expect(screen.queryByLabelText("Show its incidents on status pages")).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Create monitor" }));
    await screen.findByRole("heading", { name: "Shop", level: 1 });
    expect(body).toMatchObject({ incidentsEnabled: false, incidentsOnStatusPage: true });
  });

  it("hides the channel picker when Slack is off and links to Settings without channels", async () => {
    mockApi({ ...signedIn, "GET /api/v1/channels": () => json({ items: [] }) });
    renderApp("/monitors/new");
    expect(await screen.findByText(/No notification channels yet/)).toBeInTheDocument();
    await userEvent.click(screen.getByLabelText("Send alerts"));
    expect(screen.queryByText(/No notification channels yet/)).not.toBeInTheDocument();
  });

  it("links an empty channel list to Channels with the monitor's project, for those who may add one", async () => {
    const proj = (role: string) => ({
      id: "p-web",
      name: "Web",
      slug: "web",
      isDefault: true,
      allMembers: false,
      role,
      monitorCount: 0,
      channelCount: 0,
      createdAt: "2026-10-01T00:00:00Z",
      updatedAt: "2026-10-01T00:00:00Z",
    });
    mockApi({
      "GET /api/v1/auth/me": () => json({ ...session, role: null }),
      "GET /api/v1/projects": () => json({ items: [proj("maintainer")] }),
      "GET /api/v1/channels": () => json({ items: [] }),
    });
    const { unmount } = renderApp("/monitors/new");
    const link = await screen.findByRole("link", { name: /Channels \(opens in a new tab\)/ });
    expect(link).toHaveAttribute("href", "/channels?project=p-web");
    expect(link).toHaveAttribute("target", "_blank");
    unmount();

    mockApi({
      "GET /api/v1/auth/me": () => json({ ...session, role: null }),
      "GET /api/v1/projects": () => json({ items: [proj("member")] }),
      "GET /api/v1/channels": () => json({ items: [] }),
    });
    renderApp("/monitors/new");
    expect(await screen.findByText(/A maintainer of the project can add one/)).toBeInTheDocument();
  });

  it("starts a new channel in the linked project only where the user may add one", async () => {
    const proj = (id: string, name: string, role: string) => ({
      id,
      name,
      slug: id,
      isDefault: false,
      allMembers: false,
      role,
      monitorCount: 0,
      channelCount: 0,
      createdAt: "2026-10-01T00:00:00Z",
      updatedAt: "2026-10-01T00:00:00Z",
    });
    mockApi({
      "GET /api/v1/auth/me": () => json({ ...session, role: null }),
      "GET /api/v1/projects": () =>
        json({
          items: [
            proj("p1", "Web", "maintainer"),
            proj("p2", "Data", "viewer"),
            proj("p3", "Ops", "maintainer"),
          ],
        }),
      "GET /api/v1/channels": () => json({ items: [] }),
      "POST /api/v1/channels": async (req) => {
        sent = await req.json();
        return json(channel({ name: "#web" }), 201);
      },
    });
    let sent: unknown;
    const { unmount } = renderApp("/channels?project=p3");
    await userEvent.click(await screen.findByRole("button", { name: "Add channel" }));
    expect(screen.getByLabelText("Project")).toHaveValue("p3");
    unmount();
    // Data is only viewed: the form falls back to a project it offers, and sends that one.
    renderApp("/channels?project=p2");
    await userEvent.click(await screen.findByRole("button", { name: "Add channel" }));
    expect(screen.getByLabelText("Project")).toHaveValue("p1");
    await userEvent.type(screen.getByLabelText("Name"), "#web");
    await userEvent.type(
      screen.getByLabelText("Slack webhook URL"),
      "https://hooks.slack.com/services/T0/B0/secret",
    );
    await userEvent.click(screen.getByRole("button", { name: "Add channel" }));
    await waitFor(() => expect(sent).toMatchObject({ projectId: "p1" }));
  });

  it("reloads an empty channel list when the window gets the focus back", async () => {
    let items: Channel[] = [];
    mockApi({ ...signedIn, "GET /api/v1/channels": () => json({ items }) });
    renderApp("/monitors/new");
    expect(await screen.findByText(/No notification channels yet/)).toBeInTheDocument();
    items = [channel({ name: "#alerts" })];
    fireEvent.focus(window);
    expect(await screen.findByLabelText("#alerts")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: /Channels \(opens/ })).not.toBeInTheDocument();
  });

  it("drops a selected channel that was deleted before saving", async () => {
    let body: unknown;
    const current = detail({ id: "m7", name: "Shop", channelIds: ["gone", "c1"] });
    const more = channel({ id: "c2", name: "#more" });
    mockApi({
      ...signedIn,
      "GET /api/v1/channels": () => json({ items: [channel(), more] }),
      "GET /api/v1/monitors/m7": () => json(current),
      "PATCH /api/v1/monitors/m7": async (req) => {
        body = await req.json();
        return json(current);
      },
    });
    renderApp("/monitors/m7/edit");
    const picker = await screen.findByRole("group", { name: "Notification channels" });
    expect(within(picker).getByLabelText("#ops")).toBeChecked();
    await userEvent.click(within(picker).getByLabelText("#more"));
    await userEvent.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(body).toEqual({ channelIds: ["c1", "c2"] }));
  });

  it("asks for the stored header and body again before it saves a new location", async () => {
    const bodies: unknown[] = [];
    const current = detail({
      id: "m8",
      name: "Orders",
      http: httpOf({ method: "POST", headerNames: ["Authorization"], bodySet: true }),
    });
    mockApi({
      ...signedIn,
      "GET /api/v1/specula": () =>
        json({ items: [{ ...speculaOf(), id: "s1", name: "Prod cluster" }] }),
      "GET /api/v1/monitors/m8": () => json(current),
      "PATCH /api/v1/monitors/m8": async (req) => {
        bodies.push(await req.json());
        return json(current);
      },
    });
    renderApp("/monitors/m8/edit");
    await screen.findByRole("option", { name: "Prod cluster" });
    await userEvent.selectOptions(screen.getByLabelText("Run from"), "s1");
    await userEvent.click(screen.getByRole("button", { name: "Save changes" }));
    expect(screen.getAllByText(/enter the value again, or remove it/)).toHaveLength(2);
    expect(bodies).toEqual([]);

    await userEvent.type(screen.getByLabelText("Header 1 value"), "again");
    await userEvent.click(screen.getByRole("button", { name: "Replace" }));
    await userEvent.type(screen.getByLabelText("Request body"), "ping");
    await userEvent.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() =>
      expect(bodies).toEqual([
        {
          location: { type: "specula", speculaId: "s1" },
          http: { headers: [{ name: "Authorization", value: "again" }], body: "ping" },
        },
      ]),
    );
  });

  it("saves only the edited fields after a colleague changed the monitor", async () => {
    let body: unknown;
    let current = detail({ id: "m7", name: "Shop" });
    mockApi({
      ...signedIn,
      "GET /api/v1/monitors/m7": () => json(current),
      "PATCH /api/v1/monitors/m7": async (req) => {
        body = await req.json();
        return json(current);
      },
    });
    const { queryClient } = renderApp("/monitors/m7/edit");
    await userEvent.type(await screen.findByLabelText("Name"), " EU");
    current = detail({
      id: "m7",
      name: "Colleague name",
      notificationsEnabled: false,
      http: httpOf({ failureThreshold: 3 }),
    });
    await act(() => queryClient.invalidateQueries({ queryKey: ["monitors", "m7"] }));
    expect(await screen.findByRole("heading", { name: "Edit Colleague name" })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(body).toEqual({ name: "Shop EU" }));
  });

  it("explains a plan-limit refusal and refreshes the usage", async () => {
    let usageCalls = 0;
    mockApi({
      ...signedIn,
      "GET /api/v1/usage": () => {
        usageCalls++;
        return json(usageOf(3, 3));
      },
      "POST /api/v1/monitors": () =>
        problem(409, "Plan limit reached", {
          type: "urn:proreta:problem:plan-limit-reached",
          detail: "The Free plan allows at most 3 monitors.",
          limit: "monitors",
          max: 3,
        }),
    });
    renderApp("/monitors/new");
    await userEvent.type(await screen.findByLabelText("Name"), "Website");
    await userEvent.type(screen.getByLabelText("URL"), "https://example.com/");
    await userEvent.click(screen.getByRole("button", { name: "Create monitor" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Your plan allows at most 3 monitors, and the limit is reached. Delete a monitor to add a new one.",
    );
    // The form shows which type is full, so the stale usage is fetched again.
    await waitFor(() => expect(usageCalls).toBeGreaterThanOrEqual(2));
    expect(screen.getByText("Your plan's HTTP monitor limit is reached.")).toBeInTheDocument();
  });

  it("rejects 1xx and 3xx expected status codes before calling the API", async () => {
    const fetchMock = mockApi({ ...signedIn });
    renderApp("/monitors/new");
    await userEvent.type(await screen.findByLabelText("Name"), "Website");
    await userEvent.type(screen.getByLabelText("URL"), "https://example.com/");
    await userEvent.click(screen.getByLabelText("Exact code"));
    for (const code of ["101", "301"]) {
      await userEvent.clear(screen.getByLabelText("Status code"));
      await userEvent.type(screen.getByLabelText("Status code"), code);
      await userEvent.click(screen.getByRole("button", { name: "Create monitor" }));
      expect(screen.getByLabelText("Status code")).toHaveAccessibleDescription(
        "Use 2xx, a code from 200 to 299, or a code from 400 to 599",
      );
    }
    expect(fetchMock.mock.calls.some(([r]) => (r as Request).method === "POST")).toBe(false);
  });

  it("shows the not-found view when the monitor to edit does not exist", async () => {
    mockApi({ ...signedIn, "GET /api/v1/monitors/gone": () => problem(404, "Not found") });
    renderApp("/monitors/gone/edit");
    expect(await screen.findByRole("heading", { name: "Monitor not found" })).toBeInTheDocument();
  });

  it("loads the monitor for editing", async () => {
    mockApi({
      ...signedIn,
      "GET /api/v1/monitors/m1": () => json(detail({ http: httpOf({ expectedStatus: "204" }) })),
    });
    renderApp("/monitors/m1/edit");
    expect(await screen.findByLabelText("Name")).toHaveValue("Website");
    expect(screen.getByLabelText("Status code")).toHaveValue("204");
    expect(screen.getByRole("button", { name: "Save changes" })).toBeInTheDocument();
  });
});

describe("monitor details", () => {
  it("shows the monitor while stats, checks and incidents fail with 501", async () => {
    mockApi({ ...signedIn, "GET /api/v1/monitors/m1": () => json(detail()) });
    renderApp("/monitors/m1");
    expect(await screen.findByRole("heading", { name: "Website", level: 1 })).toBeInTheDocument();
    expect(screen.getByText("Up for 1 h · since", { exact: false })).toBeInTheDocument();
    expect(screen.getByText("99.5%")).toBeInTheDocument();
    expect(screen.getByText("in 20 days")).toBeInTheDocument();
    await waitFor(() => expect(screen.getAllByRole("alert")).toHaveLength(3));
    expect(screen.getByText("Cannot load response times")).toBeInTheDocument();
    expect(screen.getByText("Cannot load incidents")).toBeInTheDocument();
    expect(screen.getByText("Cannot load checks")).toBeInTheDocument();
  });

  it("draws the chart and switches the range", async () => {
    const ranges: string[] = [];
    mockApi({
      ...signedIn,
      "GET /api/v1/monitors/m1": () => json(detail()),
      "GET /api/v1/monitors/m1/stats": (req) => {
        const range = new URL(req.url).searchParams.get("range") ?? "24h";
        ranges.push(range);
        return json({
          range,
          avgMs: 120,
          p95Ms: 300,
          series: [
            { t: "2026-10-20T10:00:00Z", avgMs: 100, okRatio: 1 },
            { t: "2026-10-20T11:00:00Z", avgMs: 140, okRatio: 1 },
          ],
        });
      },
      "GET /api/v1/monitors/m1/checks": () =>
        json({
          items: [
            {
              checkedAt: "2026-10-20T11:00:00Z",
              location: "home",
              ok: false,
              httpStatus: 503,
              responseMs: 80,
              errorKind: "unexpected_status",
            },
          ],
        }),
      "GET /api/v1/monitors/m1/incidents": () =>
        json({
          items: [
            {
              id: "i1",
              startedAt: "2026-10-20T10:00:00Z",
              resolvedAt: "2026-10-20T10:12:00Z",
              reason: "timeout",
              openedLate: false,
              resolvedLate: true,
            },
          ],
        }),
    });
    renderApp("/monitors/m1");
    expect(
      await screen.findByRole("group", { name: /Response time, last 24 hours/ }),
    ).toBeInTheDocument();
    expect(screen.getByText("Average 120 ms · p95 300 ms")).toBeInTheDocument();
    expect(screen.getByRole("cell", { name: "12 min" })).toBeInTheDocument();
    expect(screen.getByRole("cell", { name: "Failed" })).toBeInTheDocument();
    expect(screen.getByText("Recovery reported late")).toBeInTheDocument();
    expect(screen.queryByText("Start reported late")).not.toBeInTheDocument();

    await userEvent.click(screen.getByRole("radio", { name: "7d" }));
    expect(
      await screen.findByRole("group", { name: /Response time, last 7 days/ }),
    ).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: "7d" })).toBeChecked();
    expect(ranges).toEqual(["24h", "7d"]);
  });

  it("explains an outage from the latest checks and warns about the TLS certificate", async () => {
    const at = (min: number) => new Date(Date.now() - min * 60_000).toISOString();
    const check = (min: number, ok: boolean) => ({
      checkedAt: at(min),
      location: "home",
      ok,
      httpStatus: null,
      responseMs: ok ? 120 : null,
      errorKind: ok ? null : "timeout",
    });
    mockApi({
      ...signedIn,
      "GET /api/v1/monitors/m1": () =>
        json(
          detail({
            status: "down",
            statusSince: at(3),
            lastErrorKind: "timeout",
            http: httpOf({ tlsExpiresAt: new Date(Date.now() + 9.5 * 86_400_000).toISOString() }),
          }),
        ),
      "GET /api/v1/monitors/m1/checks": () =>
        json({ items: [check(1, false), check(2, false), check(3, false), check(4, true)] }),
    });
    renderApp("/monitors/m1");
    const brief = await screen.findByRole("region", { name: "Ongoing incident" });
    expect(brief).toHaveTextContent("Timed out after 10 s");
    expect(
      await within(brief).findByText(/3 failed checks in a row\. Last success at/),
    ).toBeInTheDocument();
    expect(screen.getByText(/The TLS certificate expires in 9 days/)).toBeInTheDocument();
  });

  it("explains that the open incident of a failing monitor was merged into another one", async () => {
    mockApi({
      ...signedIn,
      "GET /api/v1/monitors/m1": () => json(detail({ status: "down", lastErrorKind: "timeout" })),
      "GET /api/v1/monitors/m1/incidents": () =>
        json({
          items: [
            {
              id: "i1",
              startedAt: "2026-10-20T10:00:00Z",
              resolvedAt: null,
              reason: "timeout",
              openedLate: false,
              resolvedLate: false,
              mergedIntoId: "i9",
            },
          ],
        }),
    });
    renderApp("/monitors/m1");
    expect(
      await screen.findByText(/was merged into another one, so no new incident opens/),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Merged into another incident" })).toHaveAttribute(
      "href",
      "/incidents/i9",
    );
  });

  it("says a paused monitor is paused, not new, when its range is empty", async () => {
    mockApi({
      ...signedIn,
      "GET /api/v1/monitors/m1": () => json(detail({ paused: true, status: "unknown" })),
      "GET /api/v1/monitors/m1/stats": () =>
        json({
          range: "24h",
          avgMs: null,
          p95Ms: null,
          series: [{ t: "2026-10-20T10:00:00Z", avgMs: null, okRatio: null }],
        }),
    });
    renderApp("/monitors/m1");
    expect(await screen.findByText("Paused: no checks ran in this range.")).toBeInTheDocument();
    expect(screen.queryByText(/No checks yet/)).not.toBeInTheDocument();
  });

  it("explains that a break in the ribbon is no data, not downtime", async () => {
    mockApi({
      ...signedIn,
      "GET /api/v1/monitors/m1": () => json(detail()),
      "GET /api/v1/monitors/m1/stats": () =>
        json({
          range: "24h",
          avgMs: 100,
          p95Ms: 120,
          series: [{ t: "2026-10-20T10:00:00Z", avgMs: 100, okRatio: 1 }],
        }),
    });
    renderApp("/monitors/m1");
    expect(await screen.findByText("Break: no data, not downtime")).toBeInTheDocument();
    expect(screen.getByText(/arrive late and fill the gap/)).toBeInTheDocument();
  });

  const atSpecula = () =>
    json(detail({ location: { type: "specula", speculaId: "s1", speculaName: "Prod" } }));
  const gap = (from: string, to: string, skippedSlots: number, reason: string) => ({
    from: `2026-10-20T${from}:00Z`,
    to: `2026-10-20T${to}:00Z`,
    skippedSlots,
    reason,
  });

  it("lists the checks a Specula skipped, at most 7 days back", async () => {
    const ranges: (string | null)[] = [];
    mockApi({
      ...signedIn,
      "GET /api/v1/monitors/m1": atSpecula,
      "GET /api/v1/monitors/m1/gaps": (req) => {
        ranges.push(new URL(req.url).searchParams.get("range"));
        return json({
          items: [
            gap("11:00", "11:04", 5, "busy"),
            gap("10:00", "10:00", 1, "unknown"),
            gap("09:00", "09:01", 2, "late"),
            gap("08:00", "08:01", 2, "tooOld"),
          ],
        });
      },
    });
    renderApp("/monitors/m1");
    const list = await screen.findByRole("group", { name: "Skipped checks, last 24 hours" });
    expect(
      within(list).getByText(/^5 checks skipped between .+ and .+: Still busy$/),
    ).toBeVisible();
    expect(within(list).getByText(/^1 check skipped at .+: Reason unknown$/)).toBeVisible();
    expect(list).toHaveTextContent("what the Specula reported for that hour");
    expect(list).toHaveTextContent("can still fill");
    expect(within(list).getAllByRole("listitem")).toHaveLength(3);
    await userEvent.click(within(list).getByRole("button", { name: "Show all 4" }));
    expect(within(list).getAllByRole("listitem")).toHaveLength(4);

    await userEvent.click(screen.getByRole("radio", { name: "30d" }));
    expect(
      await screen.findByRole("group", { name: "Skipped checks, last 7 days" }),
    ).toBeInTheDocument();
    expect(ranges).toEqual(["24h", "7d"]);
  });

  it("shows no skipped checks when there are none, and an error when they cannot be loaded", async () => {
    let fail = false;
    const fetchMock = mockApi({
      ...signedIn,
      "GET /api/v1/monitors/m1": atSpecula,
      "GET /api/v1/monitors/m1/gaps": () => (fail ? problem(500, "boom") : json({ items: [] })),
    });
    renderApp("/monitors/m1");
    await waitFor(() =>
      expect(fetchMock.mock.calls.some(([r]) => (r as Request).url.includes("/gaps"))).toBe(true),
    );
    expect(screen.queryByText(/Skipped checks/)).not.toBeInTheDocument();
    fail = true;
    await userEvent.click(screen.getByRole("radio", { name: "7d" }));
    expect(await screen.findByText("Cannot load skipped checks")).toBeInTheDocument();
  });

  it("does not ask for skipped checks of a monitor that runs in the cloud", async () => {
    const fetchMock = mockApi({ ...signedIn, "GET /api/v1/monitors/m1": () => json(detail()) });
    renderApp("/monitors/m1");
    expect(await screen.findByText("Cannot load checks")).toBeInTheDocument();
    expect(fetchMock.mock.calls.some(([r]) => (r as Request).url.includes("/gaps"))).toBe(false);
  });

  it("keeps the labels of the shown range until the new range arrives", async () => {
    let release: (() => void) | undefined;
    const stats = (range: string) => ({
      range,
      avgMs: 120,
      p95Ms: 300,
      series: [{ t: "2026-10-20T10:00:00Z", avgMs: 100, okRatio: 1 }],
    });
    mockApi({
      ...signedIn,
      "GET /api/v1/monitors/m1": () => json(detail()),
      "GET /api/v1/monitors/m1/stats": (req) => {
        const range = new URL(req.url).searchParams.get("range") ?? "24h";
        if (range === "24h") return json(stats(range));
        return new Promise<Response>((resolve) => (release = () => resolve(json(stats(range)))));
      },
    });
    renderApp("/monitors/m1");
    await screen.findByRole("group", { name: /last 24 hours/ });
    await userEvent.click(screen.getByRole("radio", { name: "7d" }));
    expect(screen.getByRole("radio", { name: "7d" })).toBeChecked();
    expect(screen.getByRole("group", { name: /last 24 hours/ })).toBeInTheDocument();
    expect(screen.getByText("average per 15 min bucket")).toBeInTheDocument();
    await waitFor(() => expect(release).toBeDefined());
    act(() => release!());
    expect(await screen.findByRole("group", { name: /last 7 days/ })).toBeInTheDocument();
    expect(screen.getByText("average per hour bucket")).toBeInTheDocument();
  });

  it("deletes only after confirmation", async () => {
    const fetchMock = mockApi({
      ...signedIn,
      "GET /api/v1/monitors/m1": () => json(detail()),
      "DELETE /api/v1/monitors/m1": () => new Response(null, { status: 204 }),
      "GET /api/v1/monitors": () =>
        json({ summary: { up: 0, down: 0, paused: 0, unknown: 0 }, items: [] }),
    });
    const deletes = () =>
      fetchMock.mock.calls.filter(([r]) => (r as Request).method === "DELETE").length;
    renderApp("/monitors/m1");
    await userEvent.click(await screen.findByRole("button", { name: "Delete" }));
    expect(screen.getByRole("dialog", { name: "Delete Website?" })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(deletes()).toBe(0);

    await userEvent.click(screen.getByRole("button", { name: "Delete" }));
    await userEvent.click(screen.getByRole("button", { name: "Delete monitor" }));
    expect(await screen.findByRole("heading", { name: "Start your first monitor" }));
    expect(deletes()).toBe(1);
    expect(screen.getByRole("status")).toHaveTextContent("Monitor deleted");
  });

  it("pauses a monitor", async () => {
    let paused = false;
    mockApi({
      ...signedIn,
      "GET /api/v1/monitors/m1": () => json(detail({ paused })),
      "POST /api/v1/monitors/m1/pause": () => {
        paused = true;
        return json(detail({ paused }));
      },
    });
    renderApp("/monitors/m1");
    await userEvent.click(await screen.findByRole("button", { name: "Pause" }));
    expect(await screen.findByRole("button", { name: "Resume" })).toBeInTheDocument();
    expect(screen.getByRole("status")).toHaveTextContent("Monitor paused");
  });

  it("keeps the data and notes a failed refresh", async () => {
    let fail = false;
    mockApi({
      ...signedIn,
      "GET /api/v1/monitors/m1": () => (fail ? problem(500, "Boom") : json(detail())),
    });
    renderApp("/monitors/m1");
    expect(await screen.findByRole("heading", { name: "Website", level: 1 })).toBeInTheDocument();
    expect(screen.queryByText("Last update failed")).not.toBeInTheDocument();

    fail = true;
    act(() => {
      window.dispatchEvent(new Event("visibilitychange"));
    });
    expect(await screen.findByText("Last update failed")).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Website", level: 1 })).toBeInTheDocument();
    expect(screen.getByText(/Last updated/)).toBeInTheDocument();
  });

  it("switches to the not-found view when a refresh answers 404 after data existed", async () => {
    let gone = false;
    mockApi({
      ...signedIn,
      "GET /api/v1/monitors/m1": () => (gone ? problem(404, "Not found") : json(detail())),
    });
    renderApp("/monitors/m1");
    expect(await screen.findByRole("heading", { name: "Website", level: 1 })).toBeInTheDocument();

    gone = true;
    act(() => {
      window.dispatchEvent(new Event("visibilitychange"));
    });
    expect(await screen.findByRole("heading", { name: "Monitor not found" })).toBeInTheDocument();
  });

  it("refreshes the monitor list after a pause", async () => {
    let paused = false;
    const fetchMock = mockApi({
      ...signedIn,
      "GET /api/v1/monitors": () =>
        json({
          summary: { up: paused ? 0 : 1, down: 0, paused: paused ? 1 : 0, unknown: 0 },
          items: [listItem({ id: "m1", paused })],
        }),
      "GET /api/v1/monitors/m1": () => json(detail({ paused })),
      "POST /api/v1/monitors/m1/pause": () => {
        paused = true;
        return json(detail({ paused }));
      },
    });
    const listCalls = () =>
      fetchMock.mock.calls.filter(
        ([r]) =>
          (r as Request).method === "GET" &&
          new URL((r as Request).url).pathname === "/api/v1/monitors",
      ).length;
    renderApp("/");
    expect(await screen.findByText("1 monitor · 1 up · 0 down · 0 paused")).toBeInTheDocument();
    await userEvent.click(screen.getByText("example.com/"));
    await userEvent.click(await screen.findByRole("button", { name: "Pause" }));
    expect(await screen.findByRole("button", { name: "Resume" })).toBeInTheDocument();

    const before = listCalls();
    await userEvent.click(screen.getByRole("link", { name: "Monitors" }));
    expect(await screen.findByText("1 monitor · 0 up · 0 down · 1 paused")).toBeInTheDocument();
    expect(listCalls()).toBeGreaterThan(before);
  });

  it("says when the monitor does not exist", async () => {
    mockApi({ ...signedIn, "GET /api/v1/monitors/gone": () => problem(404, "Not found") });
    renderApp("/monitors/gone");
    expect(await screen.findByRole("heading", { name: "Monitor not found" })).toBeInTheDocument();
  });
});

describe("settings", () => {
  it("shows the plan and the usage against its limits", async () => {
    mockApi({
      ...signedIn,
      "GET /api/v1/channels": () => json({ items: [channel()] }),
      "GET /api/v1/usage": () => json(usageOf(2, 3)),
    });
    renderApp("/settings");
    expect(await screen.findByText(/Your organization is on the/)).toHaveTextContent(
      "Your organization is on the Free plan.",
    );
    const meters = screen.getAllByRole("meter");
    expect(
      meters.map((m) => [
        m.getAttribute("aria-label"),
        m.getAttribute("aria-valuenow"),
        m.getAttribute("aria-valuemax"),
      ]),
    ).toEqual([
      ["Monitors", "2", "3"],
      ["Heartbeat monitors", "0", "1"],
      ["Notification channels", "1", "1"],
      ["Members and open invitations", "1", "3"],
      ["Projects", "1", "50"],
      ["Status pages in the fullest project", "0", "1"],
      ["Specula", "0", "1"],
      ["Status page domains", "0", "1"],
    ]);
    expect(screen.getByText("Limit reached")).toBeInTheDocument();
  });

  it("shows an error for the plan without hiding the other settings", async () => {
    mockApi({ ...signedIn, "GET /api/v1/channels": () => json({ items: [] }) });
    renderApp("/settings");
    expect(await screen.findByText("Cannot load plan and usage")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Notification channels" })).toHaveAttribute(
      "href",
      "/channels",
    );
    expect(screen.getByText(/Signed in as/)).toHaveTextContent(
      "Signed in as admin. The password is managed outside the app.",
    );
  });

  it("lists channels with their events, mention, reminder and status", async () => {
    mockApi({
      ...signedIn,
      "GET /api/v1/channels": () =>
        json({
          items: [
            channel(),
            channel({
              id: "c2",
              name: "#on-call",
              events: ["down"],
              mention: ["@here"],
              reminderMinutes: 60,
              status: "failed",
            }),
          ],
        }),
    });
    renderApp("/channels");
    const oncall = await screen.findByRole("row", { name: /#on-call/ });
    expect(oncall).toHaveTextContent("#on-callSlackDown@hereEvery 1 hFailed");
    expect(screen.getByRole("row", { name: /#ops/ })).toHaveTextContent(
      "#opsSlackDown, Recovered, TLS certificate expiringNoneOffActive",
    );
    expect(screen.getByText(/was refused by/)).toBeInTheDocument();
  });

  it("shows project-only maintainers an organization-wide channel without settings or actions", async () => {
    mockApi({
      "GET /api/v1/auth/me": () => json({ ...session, role: null }),
      "GET /api/v1/projects": () =>
        json({
          items: [
            {
              id: "p-web",
              name: "Web",
              slug: "web",
              isDefault: false,
              allMembers: false,
              role: "maintainer",
              monitorCount: 0,
              channelCount: 1,
              createdAt: "2026-10-01T00:00:00Z",
              updatedAt: "2026-10-01T00:00:00Z",
            },
          ],
        }),
      "GET /api/v1/channels": () =>
        json({
          items: [
            channel({
              id: "c-org",
              projectId: null,
              name: "#all-hands",
              configHidden: true,
              events: [],
            }),
            channel({ id: "c-web", projectId: "p-web", name: "#web" }),
          ],
        }),
    });
    renderApp("/channels");
    const org = await screen.findByRole("row", { name: /#all-hands/ });
    expect(org).toHaveTextContent("Settings are managed by the organization.");
    expect(within(org).queryByRole("button")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Edit #web" })).toBeInTheDocument();
  });

  it("adds a channel without showing the webhook again", async () => {
    let items: Channel[] = [];
    let sent: unknown;
    mockApi({
      ...signedIn,
      "GET /api/v1/channels": () => json({ items }),
      "POST /api/v1/channels": async (req) => {
        sent = await req.json();
        items = [channel({ name: "#alerts", mention: ["@here"], reminderMinutes: 30 })];
        return json(items[0], 201);
      },
    });
    renderApp("/channels");
    await userEvent.click(await screen.findByRole("button", { name: "Add channel" }));
    const url = screen.getByLabelText("Slack webhook URL");
    expect(url).toHaveAttribute("type", "text");
    expect(url).toHaveAttribute("autocomplete", "off");
    expect(url).toHaveAttribute("spellcheck", "false");
    expect(url).toHaveClass("secret-text");
    expect(screen.getByLabelText("Name")).toHaveFocus();
    await userEvent.type(screen.getByLabelText("Name"), " #alerts ");
    await userEvent.type(url, "https://hooks.slack.com/services/T0/B0/secret");
    await userEvent.click(screen.getByLabelText("TLS certificate expiring"));
    await userEvent.type(screen.getByLabelText("Mention (optional)"), "@here @here");
    await userEvent.clear(screen.getByLabelText("Reminder every (minutes)"));
    await userEvent.type(screen.getByLabelText("Reminder every (minutes)"), "30");
    await userEvent.click(screen.getByRole("button", { name: "Add channel" }));

    expect(await screen.findByRole("row", { name: /#alerts/ })).toBeInTheDocument();
    expect(sent).toEqual({
      name: "#alerts",
      webhookUrl: "https://hooks.slack.com/services/T0/B0/secret",
      events: ["down", "recovered"],
      mention: ["@here"],
      reminderMinutes: 30,
      allowRestricted: false,
    });
    expect(screen.queryByLabelText("Slack webhook URL")).not.toBeInTheDocument();
    expect(screen.getByRole("status")).toHaveTextContent("Channel #alerts added");
  });

  it("checks the form before sending it", async () => {
    const fetchMock = mockApi({ ...signedIn, "GET /api/v1/channels": () => json({ items: [] }) });
    renderApp("/channels");
    await userEvent.click(await screen.findByRole("button", { name: "Add channel" }));
    await userEvent.type(screen.getByLabelText("Name"), "x");
    await userEvent.type(screen.getByLabelText("Slack webhook URL"), "https://example.com");
    await userEvent.type(screen.getByLabelText("Mention (optional)"), "@everyone");
    await userEvent.clear(screen.getByLabelText("Reminder every (minutes)"));
    await userEvent.type(screen.getByLabelText("Reminder every (minutes)"), "3");
    await userEvent.click(screen.getByRole("button", { name: "Add channel" }));
    for (const label of ["Slack webhook URL", "Mention (optional)", "Reminder every (minutes)"]) {
      expect(screen.getByLabelText(label)).toHaveAttribute("aria-invalid", "true");
    }
    expect(fetchMock.mock.calls.some(([r]) => (r as Request).method === "POST")).toBe(false);
  });

  it("disables adding at the plan limit and explains a refused create", async () => {
    let limit = 1;
    mockApi({
      ...signedIn,
      "GET /api/v1/channels": () => json({ items: limit === 1 ? [channel()] : [] }),
      "GET /api/v1/usage": () => json(usageOf(0, 3)),
      "POST /api/v1/channels": () =>
        problem(409, "Plan limit reached", {
          type: "urn:proreta:problem:plan-limit-reached",
          detail: "The Free plan allows at most 1 channels.",
          limit: "channels",
          max: 1,
        }),
    });
    const { queryClient } = renderApp("/channels");
    expect(await screen.findByRole("button", { name: "Add channel" })).toBeDisabled();
    expect(screen.getByText(/limit is reached/)).toBeInTheDocument();

    // Usage that is out of date: the create is refused by the server.
    limit = 0;
    await act(() => queryClient.invalidateQueries({ queryKey: ["channels"] }));
    queryClient.setQueryData(["usage"], {
      ...usageOf(0, 3),
      usage: { monitors: 0, heartbeats: 0, channels: 0, members: 1 },
    });
    await userEvent.click(await screen.findByRole("button", { name: "Add channel" }));
    await userEvent.type(screen.getByLabelText("Name"), "x");
    await userEvent.type(
      screen.getByLabelText("Slack webhook URL"),
      "https://hooks.slack.com/services/T0/B0/x",
    );
    await userEvent.click(screen.getByRole("button", { name: "Add channel" }));
    expect(
      await screen.findByText(/Your plan allows at most 1 notification channel/),
    ).toBeInTheDocument();
  });

  it("edits a channel and keeps the stored webhook unless it is replaced", async () => {
    let sent: unknown;
    mockApi({
      ...signedIn,
      "GET /api/v1/channels": () => json({ items: [channel()] }),
      "PATCH /api/v1/channels/c1": async (req) => {
        sent = await req.json();
        return json(channel({ name: "#ops2" }));
      },
    });
    renderApp("/channels");
    await userEvent.click(await screen.findByRole("button", { name: "Edit #ops" }));
    expect(screen.queryByLabelText(/webhook URL/)).not.toBeInTheDocument();
    expect(screen.getByText("Configured, hidden")).toBeInTheDocument();
    await userEvent.clear(screen.getByLabelText("Name"));
    await userEvent.type(screen.getByLabelText("Name"), "#ops2");
    await userEvent.click(screen.getByRole("button", { name: "Save channel" }));
    await waitFor(() => expect(screen.getByRole("status")).toHaveTextContent("Changes saved"));
    expect(sent).toEqual({ name: "#ops2" });
  });

  it("adds a Telegram channel, edits its chat and keeps the token hidden", async () => {
    let items: Channel[] = [];
    const sent: unknown[] = [];
    const telegram = channel({ name: "Ops", type: "telegram", chatId: "-1001234567890" });
    mockApi({
      ...signedIn,
      "GET /api/v1/channels": () => json({ items }),
      "POST /api/v1/channels": async (req) => {
        sent.push(await req.json());
        items = [telegram];
        return json(telegram, 201);
      },
      "PATCH /api/v1/channels/c1": async (req) => {
        sent.push(await req.json());
        return json(telegram);
      },
      "POST /api/v1/channels/c1/test": () => new Response(null, { status: 204 }),
    });
    renderApp("/channels");
    await userEvent.click(await screen.findByRole("button", { name: "Add channel" }));
    await userEvent.click(screen.getByLabelText("Telegram"));
    expect(screen.queryByLabelText("Slack webhook URL")).not.toBeInTheDocument();
    expect(screen.queryByLabelText("Mention (optional)")).not.toBeInTheDocument();
    await userEvent.type(screen.getByLabelText("Name"), "Ops");
    await userEvent.click(screen.getByRole("button", { name: "Add channel" }));
    for (const label of ["Bot token", "Chat ID"]) {
      expect(screen.getByLabelText(label)).toHaveAttribute("aria-invalid", "true");
    }
    expect(sent).toHaveLength(0);
    const token = screen.getByLabelText("Bot token");
    expect(token).toHaveClass("secret-text");
    await userEvent.type(token, "123456:TESTsecretTESTsecret");
    await userEvent.type(screen.getByLabelText("Chat ID"), "-1001234567890");
    await userEvent.click(screen.getByRole("button", { name: "Add channel" }));
    const row = await screen.findByRole("row", { name: /Ops/ });
    expect(row).toHaveTextContent("Telegram");
    expect(sent[0]).toEqual({
      type: "telegram",
      name: "Ops",
      botToken: "123456:TESTsecretTESTsecret",
      chatId: "-1001234567890",
      events: ["down", "recovered", "tls_expiring"],
      reminderMinutes: 0,
      allowRestricted: false,
    });

    await userEvent.click(screen.getByRole("button", { name: "Send a test message to Ops" }));
    expect(await screen.findByText(/Look for it in your Telegram chat/)).toBeInTheDocument();

    await userEvent.click(screen.getByRole("button", { name: "Edit Ops" }));
    expect(screen.queryByLabelText(/bot token/i)).not.toBeInTheDocument();
    expect(screen.getByText("Configured, hidden")).toBeInTheDocument();
    const chat = screen.getByLabelText("Chat ID");
    expect(chat).toHaveValue("-1001234567890");
    await userEvent.clear(chat);
    await userEvent.type(chat, "@ops_alerts");
    await userEvent.click(screen.getByRole("button", { name: "Save channel" }));
    await waitFor(() => expect(sent).toHaveLength(2));
    expect(sent[1]).toEqual({ chatId: "@ops_alerts" });
  });

  it("sends the chat of a failed Telegram channel, which turns it on again", async () => {
    let sent: unknown;
    const failed = channel({
      name: "Ops",
      type: "telegram",
      chatId: "-1001234567890",
      status: "failed",
    });
    mockApi({
      ...signedIn,
      "GET /api/v1/channels": () => json({ items: [failed] }),
      "PATCH /api/v1/channels/c1": async (req) => {
        sent = await req.json();
        return json({ ...failed, status: "active" });
      },
    });
    renderApp("/channels");
    await userEvent.click(await screen.findByRole("button", { name: "Edit Ops" }));
    await userEvent.click(screen.getByRole("button", { name: "Save channel" }));
    await waitFor(() => expect(sent).toEqual({ chatId: "-1001234567890" }));
  });

  it("replaces the webhook of a channel", async () => {
    let sent: unknown;
    mockApi({
      ...signedIn,
      "GET /api/v1/channels": () => json({ items: [channel({ status: "failed" })] }),
      "PATCH /api/v1/channels/c1": async (req) => {
        sent = await req.json();
        return json(channel());
      },
    });
    renderApp("/channels");
    await userEvent.click(await screen.findByRole("button", { name: "Edit #ops" }));
    await userEvent.click(screen.getByRole("button", { name: "Replace" }));
    const url = screen.getByLabelText("New Slack webhook URL");
    expect(url).toHaveFocus();
    await userEvent.type(url, "https://hooks.slack.com/services/T0/B0/new");
    await userEvent.click(screen.getByRole("button", { name: "Save channel" }));
    await waitFor(() =>
      expect(sent).toMatchObject({ webhookUrl: "https://hooks.slack.com/services/T0/B0/new" }),
    );
  });

  it("shows a delivered test and a failed one", async () => {
    let fail = false;
    mockApi({
      ...signedIn,
      "GET /api/v1/channels": () => json({ items: [channel()] }),
      "POST /api/v1/channels/c1/test": () =>
        fail
          ? problem(429, "Too many attempts", { detail: "Try again later." })
          : new Response(null, { status: 204 }),
    });
    renderApp("/channels");
    await userEvent.click(
      await screen.findByRole("button", { name: "Send a test message to #ops" }),
    );
    expect(await screen.findByText(/Test message sent to #ops at/)).toBeInTheDocument();
    fail = true;
    await userEvent.click(screen.getByRole("button", { name: "Send a test message to #ops" }));
    expect(await screen.findByText("Test message to #ops failed.")).toBeInTheDocument();
  });

  it("deletes a channel after confirmation", async () => {
    let items = [channel()];
    const fetchMock = mockApi({
      ...signedIn,
      "GET /api/v1/channels": () => json({ items }),
      "DELETE /api/v1/channels/c1": () => {
        items = [];
        return new Response(null, { status: 204 });
      },
    });
    renderApp("/channels");
    await userEvent.click(await screen.findByRole("button", { name: "Delete #ops" }));
    const dialog = screen.getByRole("dialog", { name: "Delete #ops?" });
    expect(dialog).toHaveTextContent(/notify every active channel/);
    await userEvent.click(within(dialog).getByRole("button", { name: "Cancel" }));
    expect(fetchMock.mock.calls.some(([r]) => (r as Request).method === "DELETE")).toBe(false);

    await userEvent.click(screen.getByRole("button", { name: "Delete #ops" }));
    await userEvent.click(
      within(screen.getByRole("dialog")).getByRole("button", { name: "Delete channel" }),
    );
    expect(await screen.findByText(/No notification channels yet/)).toBeInTheDocument();
    expect(screen.getByRole("status")).toHaveTextContent("Channel #ops deleted");
  });

  it("switches the theme and remembers it in this browser", async () => {
    mockApi({ ...signedIn, "GET /api/v1/channels": () => json({ items: [] }) });
    renderApp("/settings");
    await userEvent.click(await screen.findByRole("radio", { name: "Dark" }));
    expect(document.documentElement).toHaveClass("theme-dark");
    expect(localStorage.getItem("proreta-theme")).toBe("dark");
    await userEvent.click(screen.getByRole("radio", { name: "System" }));
    expect(document.documentElement).not.toHaveClass("theme-dark");
    expect(localStorage.getItem("proreta-theme")).toBeNull();
  });

  it("switches the theme from the top bar, in step with Settings", async () => {
    mockApi({ ...signedIn, "GET /api/v1/channels": () => json({ items: [] }) });
    renderApp("/settings");
    const bar = within(await screen.findByRole("banner"));
    await userEvent.click(bar.getByRole("button", { name: /, account$/ }));
    await userEvent.click(bar.getByRole("button", { name: "Light theme" }));
    expect(document.documentElement).toHaveClass("theme-light");
    expect(bar.getByRole("button", { name: "Light theme" })).toHaveAttribute(
      "aria-pressed",
      "true",
    );
    expect(screen.getByRole("radio", { name: "Light" })).toBeChecked();
    // Pressed again: back to the system setting.
    await userEvent.click(bar.getByRole("button", { name: "Light theme" }));
    expect(document.documentElement).not.toHaveClass("theme-light");
    expect(screen.getByRole("radio", { name: "System" })).toBeChecked();
  });
});

const heartbeat = (over: Partial<MonitorDetail> = {}): MonitorDetail =>
  detail({
    id: "hb1",
    type: "heartbeat",
    name: "Alertmanager",
    http: undefined,
    heartbeat: heartbeatOf(),
    uptime: { h24: null, d7: null, d30: null },
    ...over,
  });

describe("watchdogs", () => {
  const url = "https://proreta.example.com/api/v1/heartbeat/s3cr3t-token";

  it("marks watchdogs in the list with their expectation and last ping", async () => {
    mockApi({
      ...signedIn,
      "GET /api/v1/monitors": () =>
        json({
          summary: { up: 1, down: 0, paused: 0, unknown: 0 },
          items: [
            listItem({
              id: "hb1",
              type: "heartbeat",
              name: "Alertmanager",
              http: undefined,
              heartbeat: heartbeatOf({ lastPingAt: new Date(Date.now() - 125_000).toISOString() }),
              lastCheckedAt: null,
              uptime24h: null,
            }),
          ],
        }),
    });
    renderApp("/");
    const row = (await screen.findByRole("link", { name: "Alertmanager" })).closest("tr")!;
    expect(within(row).getByText("Watchdog")).toBeInTheDocument();
    expect(within(row).getByText("Ping every 5 min, grace 1 min")).toBeInTheDocument();
    // Twice in the DOM: the column on wide screens, the row's second line on phones.
    expect(within(row).getAllByText("2 min ago")).toHaveLength(2);
  });

  it("creates a watchdog and shows its URL once with the Alertmanager snippet", async () => {
    let body: unknown;
    mockApi({
      ...signedIn,
      "POST /api/v1/monitors": async (req) => {
        body = await req.json();
        return json(
          heartbeat({
            id: "hb1",
            heartbeat: heartbeatOf({ expectedIntervalSeconds: 900, pingUrl: url }),
          }),
          201,
        );
      },
      "GET /api/v1/monitors/hb1": () => json(heartbeat()),
      "GET /api/v1/monitors/hb1/incidents": () => json({ items: [] }),
    });
    renderApp("/monitors/new");
    await userEvent.click(await screen.findByLabelText("Watchdog (heartbeat)"));
    expect(screen.queryByLabelText("URL")).not.toBeInTheDocument();
    await userEvent.type(screen.getByLabelText("Name"), "Alertmanager");
    await userEvent.click(screen.getByRole("button", { name: "15 min" }));
    expect(screen.getByLabelText("Expected interval (seconds)")).toHaveValue(900);
    await userEvent.clear(screen.getByLabelText("Grace (seconds)"));
    await userEvent.type(screen.getByLabelText("Grace (seconds)"), "120");
    await userEvent.click(screen.getByRole("button", { name: "Create monitor" }));

    expect(await screen.findByRole("heading", { name: "Your heartbeat URL" })).toBeInTheDocument();
    expect(body).toEqual({
      type: "heartbeat",
      name: "Alertmanager",
      heartbeat: { expectedIntervalSeconds: 900, graceSeconds: 120 },
      notificationsEnabled: true,
      incidentsOnStatusPage: true,
      incidentsEnabled: true,
      pageOnCall: true,
      channelIds: [],
    });
    expect(screen.getByLabelText("Heartbeat URL")).toHaveValue(url);
    expect(screen.getByLabelText("Heartbeat URL")).toHaveAccessibleDescription(/shown only once/);
    const snippet = screen.getByLabelText("Alertmanager configuration");
    expect(snippet).toHaveTextContent('alertname = "Watchdog"');
    expect(snippet).toHaveTextContent("repeat_interval: 450s");
    expect(snippet).toHaveTextContent("url_file:");
    expect(snippet).not.toHaveTextContent(url);
    const secret = screen.getByLabelText("Secret with the URL");
    expect(secret).toHaveTextContent("--from-file=url=/dev/stdin");
    expect(secret).not.toHaveTextContent(url);

    await userEvent.click(screen.getByRole("link", { name: "I saved the URL, open the monitor" }));
    expect(
      await screen.findByRole("heading", { name: "Alertmanager", level: 1 }),
    ).toBeInTheDocument();
    expect(screen.queryByLabelText("Heartbeat URL")).not.toBeInTheDocument();
  });

  it("validates the interval and grace before calling the API", async () => {
    const fetchMock = mockApi({ ...signedIn });
    renderApp("/monitors/new");
    await userEvent.click(await screen.findByLabelText("Watchdog (heartbeat)"));
    await userEvent.type(screen.getByLabelText("Name"), "x");
    await userEvent.clear(screen.getByLabelText("Expected interval (seconds)"));
    await userEvent.type(screen.getByLabelText("Expected interval (seconds)"), "30");
    await userEvent.clear(screen.getByLabelText("Grace (seconds)"));
    await userEvent.type(screen.getByLabelText("Grace (seconds)"), "3601");
    await userEvent.click(screen.getByRole("button", { name: "Create monitor" }));
    expect(screen.getByLabelText("Expected interval (seconds)")).toHaveAccessibleDescription(
      expect.stringContaining("Enter whole seconds from 60 to 86400."),
    );
    expect(screen.getByLabelText("Grace (seconds)")).toHaveAccessibleDescription(
      expect.stringContaining("Enter whole seconds from 0 to 3600."),
    );
    expect(fetchMock.mock.calls.some(([r]) => (r as Request).method === "POST")).toBe(false);
  });

  it("shows the last ping and incidents, no response times, and regenerates after confirmation", async () => {
    const fetchMock = mockApi({
      ...signedIn,
      "GET /api/v1/monitors/hb1": () =>
        json(
          heartbeat({
            status: "down",
            statusSince: new Date(Date.now() - 10 * 60_000).toISOString(),
            lastErrorKind: "heartbeat_missed",
          }),
        ),
      "GET /api/v1/monitors/hb1/incidents": () =>
        json({
          items: [
            {
              id: "i1",
              startedAt: new Date(Date.now() - 10 * 60_000).toISOString(),
              resolvedAt: null,
              reason: "heartbeat_missed",
            },
          ],
        }),
      "POST /api/v1/monitors/hb1/heartbeat-token": () => json({ pingUrl: url }),
    });
    renderApp("/monitors/hb1");
    expect(await screen.findByText(/Down for 10 min · no ping in time/)).toBeInTheDocument();
    expect(screen.getByText("Watchdog · Ping every 5 min, grace 1 min")).toBeInTheDocument();
    expect(await screen.findByText("Heartbeat missed")).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Response time" })).not.toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Recent checks" })).not.toBeInTheDocument();
    const posts = () =>
      fetchMock.mock.calls.filter(([r]) => (r as Request).url.endsWith("/heartbeat-token")).length;

    await userEvent.click(screen.getByRole("button", { name: "Regenerate URL" }));
    expect(
      screen.getByRole("dialog", { name: "Regenerate the URL of Alertmanager?" }),
    ).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(posts()).toBe(0);

    await userEvent.click(screen.getByRole("button", { name: "Regenerate URL" }));
    await userEvent.click(
      within(screen.getByRole("dialog")).getByRole("button", { name: "Regenerate URL" }),
    );
    expect(await screen.findByLabelText("Heartbeat URL")).toHaveValue(url);
    expect(posts()).toBe(1);
    await userEvent.click(screen.getByRole("button", { name: "I saved the URL, hide it" }));
    expect(screen.queryByLabelText("Heartbeat URL")).not.toBeInTheDocument();
  });

  it("edits a watchdog without http fields", async () => {
    let body: unknown;
    mockApi({
      ...signedIn,
      "GET /api/v1/monitors/hb1": () => json(heartbeat()),
      "GET /api/v1/monitors/hb1/incidents": () => json({ items: [] }),
      "PATCH /api/v1/monitors/hb1": async (req) => {
        body = await req.json();
        return json(heartbeat({ heartbeat: heartbeatOf({ expectedIntervalSeconds: 60 }) }));
      },
    });
    renderApp("/monitors/hb1/edit");
    await userEvent.click(await screen.findByRole("button", { name: "1 min" }));
    expect(screen.queryByLabelText("Watchdog (heartbeat)")).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Save changes" }));
    await screen.findByRole("heading", { name: "Alertmanager", level: 1 });
    expect(body).toEqual({ heartbeat: { expectedIntervalSeconds: 60 } });
  });

  describe("editing an HTTP monitor across projects", () => {
    const proj = (id: string, name: string, isDefault: boolean) => ({
      id,
      name,
      slug: id,
      isDefault,
      allMembers: isDefault,
      role: "owner" as const,
      monitorCount: 0,
      channelCount: 0,
      createdAt: "2026-11-01T00:00:00Z",
      updatedAt: "2026-11-01T00:00:00Z",
    });
    const setup = () => {
      const sent: { body?: Record<string, unknown> } = {};
      const current = detail({ id: "m7", name: "Shop", projectId: "p-default" });
      mockApi({
        ...signedIn,
        "GET /api/v1/projects": () =>
          json({ items: [proj("p-default", "Default", true), proj("p-web", "Web", false)] }),
        "GET /api/v1/channels": () => json({ items: [] }),
        "GET /api/v1/monitors/m7": () => json(current),
        "GET /api/v1/monitors/m7/incidents": () => json({ items: [] }),
        "PATCH /api/v1/monitors/m7": async (req) => {
          sent.body = (await req.json()) as Record<string, unknown>;
          return json(current);
        },
      });
      return sent;
    };

    it("omits projectId while the project is unchanged", async () => {
      const sent = setup();
      renderApp("/monitors/m7/edit");
      await screen.findByLabelText("Project");
      await userEvent.click(screen.getByRole("button", { name: "Save changes" }));
      await waitFor(() => expect(sent.body).toBeDefined());
      expect(sent.body).toEqual({});
    });

    it("sends projectId when the monitor moves to another project", async () => {
      const sent = setup();
      renderApp("/monitors/m7/edit");
      await userEvent.selectOptions(await screen.findByLabelText("Project"), "p-web");
      await userEvent.click(screen.getByRole("button", { name: "Save changes" }));
      await waitFor(() => expect(sent.body).toBeDefined());
      expect(sent.body).toEqual({ projectId: "p-web" });
    });
  });
});
