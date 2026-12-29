import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  base,
  incident,
  incidentProblem,
  meAs,
  projectOf,
  sent,
  stats,
} from "../../test/incidents";
import { json, mockApi, problem, renderApp } from "../../test/utils";

const page = (items: unknown[], nextCursor: string | null = null) => json({ items, nextCursor });

const listRoutes = (role = "owner") => ({
  ...base(role),
  "GET /api/v1/incident-stats": () => json(stats()),
});

describe("incidents navigation", () => {
  it("shows Incidents in the navigation only when the plan has the feature", async () => {
    mockApi({ ...listRoutes(), ...meAs("owner", []), "GET /api/v1/incidents": () => page([]) });
    const { unmount } = renderApp("/incidents");
    expect(
      await screen.findByRole("heading", { name: "Incident management is not available" }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Incidents" })).not.toBeInTheDocument();
    unmount();

    mockApi({ ...listRoutes(), "GET /api/v1/incidents": () => page([]) });
    renderApp("/incidents");
    expect(await screen.findByText("No incidents yet.")).toBeInTheDocument();
    expect(screen.getAllByRole("link", { name: "Incidents" })[0]).toHaveAttribute(
      "href",
      "/incidents",
    );
  });

  it("explains it when the server says the plan has no incident management", async () => {
    mockApi({
      ...listRoutes(),
      "GET /api/v1/incidents": () => incidentProblem(403, "feature-unavailable"),
    });
    renderApp("/incidents");
    expect(
      await screen.findByRole("heading", { name: "Incident management is not available" }),
    ).toBeInTheDocument();
  });
});

describe("responsible column", () => {
  it("shows the commander of each incident", async () => {
    mockApi({
      ...listRoutes(),
      "GET /api/v1/incident-people": () => json({ items: [{ userId: "u2", name: "Bob" }] }),
      "GET /api/v1/incidents": () =>
        page([
          incident({ commanderUserId: "u2" }),
          incident({ id: "i3", number: 3, title: "Other" }),
        ]),
    });
    renderApp("/incidents");
    expect(await screen.findByRole("columnheader", { name: "Responsible" })).toBeInTheDocument();
    expect(await screen.findByText("Bob")).toBeInTheDocument();
    expect(screen.getByText("—")).toBeInTheDocument();
  });
});

describe("incidents list", () => {
  it("lists incidents with the period's figures and loads more", async () => {
    const mock = mockApi({
      ...listRoutes(),
      "GET /api/v1/incidents": (req) =>
        new URL(req.url).searchParams.get("cursor") === "c2"
          ? page([incident({ id: "i2", number: 11, title: "Older incident", status: "resolved" })])
          : page(
              [
                incident(),
                incident({ id: "i3", source: "monitor", number: null, title: "Checkout API down" }),
              ],
              "c2",
            ),
    });
    renderApp("/incidents");

    const figures = await screen.findByRole("region", { name: "The last 30 days" });
    expect(within(figures).getByText("Open now")).toBeInTheDocument();
    expect(figures).toHaveTextContent("4 in 30 days");
    expect(figures).toHaveTextContent("SEV1 1 · SEV2 3 · SEV3 0 · SEV4 0");

    const row = await screen.findByRole("row", { name: /Card payments slow in Europe/ });
    expect(row).toHaveTextContent("INC-12");
    expect(row).toHaveTextContent("SEV2 major");
    expect(row).toHaveTextContent("Investigating");
    expect(screen.getByRole("link", { name: "Card payments slow in Europe" })).toHaveAttribute(
      "href",
      "/incidents/i1",
    );
    expect(screen.getByRole("row", { name: /Checkout API down/ })).toHaveTextContent("Monitor");

    await userEvent.click(screen.getByRole("button", { name: "Load more" }));
    expect(await screen.findByRole("row", { name: /Older incident/ })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Load more" })).not.toBeInTheDocument();
    const calls = await sent(mock, "GET", "/api/v1/incidents");
    expect(calls.at(-1)!.url.searchParams.get("cursor")).toBe("c2");
  });

  it("filters, says when nothing matches and clears the filters", async () => {
    const mock = mockApi({
      ...listRoutes(),
      "GET /api/v1/incidents": (req) => (new URL(req.url).search ? page([]) : page([incident()])),
    });
    renderApp("/incidents");
    await screen.findByRole("row", { name: /Card payments/ });

    await userEvent.selectOptions(screen.getByLabelText("Status"), "resolved");
    await userEvent.selectOptions(screen.getByLabelText("Severity"), "sev1");
    await userEvent.selectOptions(screen.getByLabelText("Source"), "security");
    await userEvent.click(screen.getByLabelText("Mine"));
    expect(await screen.findByText("No incidents match these filters.")).toBeInTheDocument();
    const last = (await sent(mock, "GET", "/api/v1/incidents")).at(-1)!.url.searchParams;
    expect(Object.fromEntries(last)).toEqual({
      status: "resolved",
      severity: "sev1",
      source: "security",
      mine: "true",
    });

    await userEvent.click(screen.getByRole("button", { name: "Clear filters" }));
    expect(await screen.findByRole("row", { name: /Card payments/ })).toBeInTheDocument();
  });

  it("lists the archive on its own and archives the resolved incidents after a confirmation", async () => {
    let archivedCalls = 0;
    const mock = mockApi({
      ...listRoutes(),
      "GET /api/v1/incidents": () => page([incident()]),
      "POST /api/v1/incident-archive": () => {
        archivedCalls++;
        return json({ archived: 3 });
      },
    });
    renderApp("/incidents");
    await screen.findByRole("row", { name: /Card payments/ });
    await userEvent.click(screen.getByRole("button", { name: "Archive resolved" }));
    await userEvent.click(
      within(await screen.findByRole("dialog")).getByRole("button", { name: "Archive" }),
    );
    expect(await screen.findByText("3 incidents archived")).toBeInTheDocument();
    expect(archivedCalls).toBe(1);

    await userEvent.selectOptions(screen.getByLabelText("View"), "archive");
    await waitFor(async () =>
      expect(
        (await sent(mock, "GET", "/api/v1/incidents")).at(-1)!.url.searchParams.get("archived"),
      ).toBe("true"),
    );
    expect(screen.queryByRole("button", { name: "Archive resolved" })).not.toBeInTheDocument();
  });

  it("deletes the archived incidents after a confirmation, for owners and maintainers only", async () => {
    const mock = mockApi({
      ...listRoutes(),
      "GET /api/v1/incidents": () => page([incident()]),
      "POST /api/v1/incident-archive/purge": () => json({ deleted: 2 }),
    });
    renderApp("/incidents");
    await screen.findByRole("row", { name: /Card payments/ });
    expect(
      screen.queryByRole("button", { name: "Delete archived incidents" }),
    ).not.toBeInTheDocument();
    await userEvent.selectOptions(screen.getByLabelText("View"), "archive");
    await userEvent.click(await screen.findByRole("button", { name: "Delete archived incidents" }));
    const dialog = await screen.findByRole("dialog", { name: "Delete the archived incidents?" });
    expect(dialog).toHaveTextContent("cannot be undone");
    await userEvent.click(within(dialog).getByRole("button", { name: "Delete incidents" }));
    expect(await screen.findByText("Deleted 2 incidents")).toBeInTheDocument();
    expect((await sent(mock, "POST", "/api/v1/incident-archive/purge"))[0]!.body).toEqual({});
  });

  it("offers a member no bulk delete", async () => {
    mockApi({
      ...listRoutes("member"),
      "GET /api/v1/incidents": () => page([incident()]),
    });
    renderApp("/incidents");
    await screen.findByRole("row", { name: /Card payments/ });
    await userEvent.selectOptions(screen.getByLabelText("View"), "archive");
    expect(
      screen.queryByRole("button", { name: "Delete archived incidents" }),
    ).not.toBeInTheDocument();
  });

  it("marks a merged incident in the archive", async () => {
    mockApi({
      ...listRoutes(),
      "GET /api/v1/incidents": () => page([incident({ mergedIntoId: "i2" })]),
    });
    renderApp("/incidents");
    const row = await screen.findByRole("row", { name: /Card payments/ });
    expect(within(row).getByText("Merged")).toBeInTheDocument();
  });

  it("shows an error with a retry and a failing figures strip on its own", async () => {
    let fail = true;
    mockApi({
      ...listRoutes(),
      "GET /api/v1/incident-stats": () => problem(500, "Internal error"),
      "GET /api/v1/incidents": () => (fail ? problem(500, "Internal error") : page([incident()])),
    });
    renderApp("/incidents");
    expect(await screen.findByText("Cannot load incidents")).toBeInTheDocument();
    expect(await screen.findByText("Cannot load the incident figures")).toBeInTheDocument();
    fail = false;
    await userEvent.click(screen.getAllByRole("button", { name: "Retry" }).at(-1)!);
    expect(await screen.findByRole("row", { name: /Card payments/ })).toBeInTheDocument();
  });

  it("shows one project's list and a missing project", async () => {
    mockApi({
      ...listRoutes(),
      "GET /api/v1/projects/p1/incidents": () => page([incident()]),
      "GET /api/v1/projects/gone/incidents": () => problem(404, "Not found"),
    });
    const { unmount } = renderApp("/projects/p1/incidents");
    expect(await screen.findByText(/Project Payments/)).toBeInTheDocument();
    expect(await screen.findByRole("row", { name: /Card payments/ })).toBeInTheDocument();
    unmount();

    renderApp("/projects/gone/incidents");
    expect(await screen.findByText("Project not found")).toBeInTheDocument();
  });

  it("hides opening incidents and the findings register from viewers", async () => {
    mockApi({ ...listRoutes("viewer"), "GET /api/v1/incidents": () => page([incident()]) });
    renderApp("/incidents");
    expect(
      await screen.findByText(/Viewers can read incidents. Ask a maintainer/),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Open incident" })).not.toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Security findings" })).not.toBeInTheDocument();
  });

  it("keeps people without incident.read out of the page", async () => {
    mockApi({
      ...meAs("owner"),
      "GET /api/v1/projects": () => json({ items: [projectOf(null)] }),
      "GET /api/v1/permissions": () =>
        json({ organizationRole: null, organization: ["account.use"], projects: [] }),
    });
    renderApp("/incidents");
    expect(await screen.findByRole("heading", { name: /not found/i })).toBeInTheDocument();
  });
});

describe("organization incidents", () => {
  it("opens an incident of the whole organization and names it ORG-n", async () => {
    const mock = mockApi({
      ...listRoutes(),
      "GET /api/v1/incidents": () => page([]),
      "POST /api/v1/incidents": () =>
        json(incident({ id: "i8", number: 2, title: "Database down", projectId: null }), 201),
      "GET /api/v1/incidents/i8": () =>
        json(incident({ id: "i8", number: 2, title: "Database down", projectId: null })),
      "GET /api/v1/incidents/i8/events": () => page([]),
      "GET /api/v1/incidents/i8/followups": () => json({ items: [] }),
    });
    renderApp("/incidents");
    await userEvent.click(await screen.findByRole("button", { name: "Open incident" }));
    const dialog = screen.getByRole("form", { name: "Open an incident" });
    await userEvent.selectOptions(within(dialog).getByLabelText("Project"), "Whole organization");
    // An owner may open either kind for the whole organization.
    expect(within(dialog).getByText("Security incident")).toBeInTheDocument();
    await userEvent.type(within(dialog).getByLabelText("Title"), "Database down");
    const affected = within(dialog).getByRole("group", { name: /Affected projects/ });
    await userEvent.click(within(affected).getAllByRole("checkbox")[0]!);
    await userEvent.click(within(dialog).getByRole("button", { name: "Open incident" }));
    expect(await screen.findByRole("heading", { name: "Database down" })).toBeInTheDocument();
    expect(screen.getByText("ORG-2 opened")).toBeInTheDocument();
    expect((await sent(mock, "POST", "/api/v1/incidents")).at(-1)!.body).toEqual({
      source: "manual",
      title: "Database down",
      severity: "sev3",
      projectIds: ["p1"],
    });
  });
});

describe("backdated incidents", () => {
  it("sends the start time only when it was filled in", async () => {
    const mock = mockApi({
      ...listRoutes(),
      "GET /api/v1/incidents": () => page([]),
      "POST /api/v1/projects/p1/incidents": () => json(incident({ id: "i9" }), 201),
      "GET /api/v1/incidents/i9": () => json(incident({ id: "i9" })),
      "GET /api/v1/incidents/i9/events": () => page([]),
      "GET /api/v1/incidents/i9/followups": () => json({ items: [] }),
    });
    renderApp("/incidents");
    await userEvent.click(await screen.findByRole("button", { name: "Open incident" }));
    const dialog = screen.getByRole("form", { name: "Open an incident" });
    await userEvent.type(within(dialog).getByLabelText("Title"), "Slow");
    fireEvent.change(within(dialog).getByLabelText("Started at (optional)"), {
      target: { value: "2026-12-03T08:15" },
    });
    await userEvent.click(within(dialog).getByRole("button", { name: "Open incident" }));
    await screen.findByRole("heading", { level: 1 });
    expect((await sent(mock, "POST", "/api/v1/projects/p1/incidents"))[0]!.body).toMatchObject({
      startedAt: new Date("2026-12-03T08:15").toISOString(),
    });
  });
});

describe("organization security", () => {
  it("offers a plain member no security incident for the whole organization", async () => {
    mockApi({ ...listRoutes("member"), "GET /api/v1/incidents": () => page([]) });
    renderApp("/incidents");
    await userEvent.click(await screen.findByRole("button", { name: "Open incident" }));
    const dialog = screen.getByRole("form", { name: "Open an incident" });
    expect(within(dialog).getByText("Security incident")).toBeInTheDocument();
    await userEvent.selectOptions(within(dialog).getByLabelText("Project"), "Whole organization");
    expect(within(dialog).queryByText("Security incident")).not.toBeInTheDocument();
  });
});

describe("affected projects", () => {
  it("lists a project on an organization incident", async () => {
    let affected: string[] = [];
    const current = () =>
      incident({
        id: "i8",
        number: 2,
        title: "Database down",
        projectId: null,
        affectedProjectIds: affected,
      });
    const mock = mockApi({
      ...listRoutes(),
      "GET /api/v1/incidents/i8": () => json(current()),
      "GET /api/v1/incidents/i8/events": () => page([]),
      "GET /api/v1/incidents/i8/followups": () => json({ items: [] }),
      "PUT /api/v1/incidents/i8/projects/p1": () => {
        affected = ["p1"];
        return json(current());
      },
    });
    renderApp("/incidents/i8");
    const panel = (await screen.findByRole("heading", { name: "Affected projects" })).closest(
      "section",
    )!;
    await userEvent.selectOptions(within(panel).getByLabelText("List a project"), "p1");
    await userEvent.click(within(panel).getByRole("button", { name: "List" }));
    expect(await within(panel).findByRole("button", { name: /Take off/ })).toBeInTheDocument();
    expect(await sent(mock, "PUT", "/api/v1/incidents/i8/projects/p1")).toHaveLength(1);
  });
});

describe("open incident dialog", () => {
  it("checks the form, maps the server's field errors and opens the incident", async () => {
    let answer = () => problem(422, "Invalid");
    const mock = mockApi({
      ...listRoutes(),
      "GET /api/v1/incidents": () => page([]),
      "POST /api/v1/projects/p1/incidents": () => answer(),
      "GET /api/v1/incidents/i9": () =>
        json(incident({ id: "i9", number: 13, title: "Login loop" })),
      "GET /api/v1/incidents/i9/events": () => page([]),
      "GET /api/v1/incidents/i9/followups": () => json({ items: [] }),
    });
    renderApp("/incidents");
    await userEvent.click(await screen.findByRole("button", { name: "Open incident" }));
    const dialog = screen.getByRole("form", { name: "Open an incident" });
    expect(within(dialog).getByLabelText("Title")).toHaveFocus();

    await userEvent.click(within(dialog).getByRole("button", { name: "Open incident" }));
    expect(within(dialog).getByLabelText("Title")).toHaveAccessibleDescription(/Enter a title./);
    expect(await sent(mock, "POST", "/api/v1/projects/p1/incidents")).toHaveLength(0);

    answer = () =>
      problem(422, "Invalid", {
        fieldErrors: [{ field: "publicTitle", message: "must not contain control characters" }],
      });
    await userEvent.type(within(dialog).getByLabelText("Title"), "Login loop");
    await userEvent.type(within(dialog).getByLabelText("Public title (optional)"), "Sign-in");
    const picker = within(dialog).getByRole("combobox", { name: "Add a monitor" });
    await userEvent.type(picker, "check");
    await userEvent.click(await within(dialog).findByRole("option", { name: /Checkout API/ }));
    await userEvent.click(within(dialog).getByRole("button", { name: "Add" }));
    expect(within(dialog).getByRole("button", { name: "Remove Checkout API" })).toBeVisible();
    // Chosen but not added yet: it counts too.
    await userEvent.type(picker, "web");
    await userEvent.click(await within(dialog).findByRole("option", { name: /Website/ }));
    await userEvent.click(within(dialog).getByRole("button", { name: "Open incident" }));
    expect(
      await within(dialog).findByText("must not contain control characters"),
    ).toBeInTheDocument();

    answer = () => json(incident({ id: "i9", number: 13, title: "Login loop" }), 201);
    await userEvent.click(within(dialog).getByRole("button", { name: "Open incident" }));
    expect(await screen.findByRole("heading", { name: "Login loop" })).toBeInTheDocument();
    expect(screen.getByText("INC-13 opened")).toBeInTheDocument();
    expect((await sent(mock, "POST", "/api/v1/projects/p1/incidents")).at(-1)!.body).toEqual({
      source: "manual",
      title: "Login loop",
      severity: "sev3",
      publicTitle: "Sign-in",
      monitorIds: ["m1", "m2"],
    });
    const searches = (await sent(mock, "GET", "/api/v1/monitors")).map((r) => r.url.searchParams);
    expect(searches.map((s) => s.get("projectId"))).toEqual(searches.map(() => "p1"));
  });

  it("opens a security incident with the time of awareness", async () => {
    const mock = mockApi({
      ...listRoutes(),
      "GET /api/v1/incidents": () => page([]),
      "POST /api/v1/projects/p1/incidents": () =>
        json(incident({ id: "i9", source: "security", visibility: "restricted" }), 201),
      "GET /api/v1/incidents/i9": () =>
        json(incident({ id: "i9", source: "security", visibility: "restricted" })),
      "GET /api/v1/incidents/i9/events": () => page([]),
      "GET /api/v1/incidents/i9/followups": () => json({ items: [] }),
      "GET /api/v1/incidents/i9/access": () => json({ items: [] }),
    });
    renderApp("/incidents");
    await userEvent.click(await screen.findByRole("button", { name: "Open incident" }));
    const dialog = screen.getByRole("form", { name: "Open an incident" });
    await userEvent.click(within(dialog).getByLabelText("Security incident"));
    expect(dialog).toHaveTextContent(/Restricted: only you, its commander/);
    await userEvent.type(within(dialog).getByLabelText("Title"), "Token leaked");
    const aware = within(dialog).getByLabelText("Aware since");
    await userEvent.clear(aware);
    await userEvent.type(aware, "2026-12-04T09:30");
    await userEvent.click(within(dialog).getByRole("button", { name: "Open incident" }));

    await waitFor(async () =>
      expect(await sent(mock, "POST", "/api/v1/projects/p1/incidents")).toHaveLength(1),
    );
    expect((await sent(mock, "POST", "/api/v1/projects/p1/incidents"))[0]!.body).toEqual({
      source: "security",
      title: "Token leaked",
      severity: "sev3",
      awareAt: "2026-12-04T09:30:00.000Z",
    });
  });

  it("starts a new incident's summary from the organization's template", async () => {
    mockApi({
      ...listRoutes(),
      "GET /api/v1/incidents": () => page([]),
      "GET /api/v1/incident-template": () =>
        json({ bodyMd: "Severity\n\n* SEV1: production is down", custom: true }),
    });
    renderApp("/incidents");
    await userEvent.click(await screen.findByRole("button", { name: "Open incident" }));
    const dialog = screen.getByRole("form", { name: "Open an incident" });
    await waitFor(() =>
      expect(within(dialog).getByLabelText("Summary (optional)")).toHaveValue(
        "Severity\n\n* SEV1: production is down",
      ),
    );
  });
});
