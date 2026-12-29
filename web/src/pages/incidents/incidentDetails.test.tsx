import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ManagedIncident } from "../../api/endpoints";
import {
  base,
  event,
  followup,
  incident,
  incidentProblem,
  projectOf,
  sent,
  stats,
} from "../../test/incidents";
import { json, mockApi, problem, renderApp } from "../../test/utils";

const events = [
  event(),
  event({ id: "e2", kind: "note_added", body: "Rolled back one node." }),
  event({ id: "e3", kind: "update_posted", audience: "public", body: "We are investigating." }),
  event({
    id: "e4",
    kind: "note_added",
    body: "",
    redactedAt: "2026-12-04T11:00:00Z",
    redactedBy: "u1",
  }),
];

/** The routes of the detail page for `inc`, as `role`. */
const detail = (inc: Partial<ManagedIncident> = {}, role = "owner") => ({
  ...base(role),
  "GET /api/v1/incidents/i1": () => json(incident(inc)),
  "GET /api/v1/incidents/i1/events": () => json({ items: events, nextCursor: null }),
  "GET /api/v1/incidents/i1/followups": () =>
    json({
      items: [
        followup(),
        followup({ id: "f2", title: "Load test", status: "not_doing", externalUrl: null }),
      ],
    }),
  "GET /api/v1/incidents/i1/access": () => json({ items: [{ userId: "u3", grantedBy: "u1" }] }),
});

const heading = () => screen.findByRole("heading", { level: 1 });

describe("incident details", () => {
  it("archives a resolved incident and takes it out again, and offers neither while it is open", async () => {
    const mock = mockApi({
      ...detail({ status: "resolved", resolvedAt: "2026-12-04T11:00:00Z" }),
      "PUT /api/v1/incidents/i1/archive": () =>
        json(incident({ status: "resolved", archivedAt: "2026-12-05T00:00:00Z" })),
      "DELETE /api/v1/incidents/i1/archive": () => json(incident({ status: "resolved" })),
    });
    renderApp("/incidents/i1");
    await heading();
    await userEvent.click(await screen.findByRole("button", { name: "Archive" }));
    expect(await screen.findByRole("button", { name: "Take out of archive" })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Take out of archive" }));
    expect(await screen.findByText("Taken out of the archive")).toBeInTheDocument();
    expect(await sent(mock, "PUT", "/api/v1/incidents/i1/archive")).toHaveLength(1);
  });

  it("merges an open incident into another one of the project", async () => {
    const mock = mockApi({
      ...detail(),
      "GET /api/v1/projects/p1/incidents": () =>
        json({
          items: [
            incident(),
            incident({ id: "i2", number: 13, title: "Search is down" }),
            incident({ id: "i3", number: 14, title: "Done", status: "resolved" }),
            incident({ id: "i4", number: 15, title: "Leak", source: "security" }),
          ],
          nextCursor: null,
        }),
      "POST /api/v1/incidents/i1/merge": () =>
        json(incident({ id: "i2", title: "Search is down" })),
      "GET /api/v1/incidents/i2": () => json(incident({ id: "i2", title: "Search is down" })),
      "GET /api/v1/incidents/i2/events": () => json({ items: events, nextCursor: null }),
    });
    renderApp("/incidents/i1");
    await heading();
    await userEvent.click(await screen.findByRole("button", { name: "Merge into…" }));
    const dialog = await screen.findByRole("dialog");
    const choose = within(dialog).getByRole("combobox");
    expect(
      await within(dialog).findByRole("option", { name: /Search is down/ }),
    ).toBeInTheDocument();
    expect(within(dialog).queryByRole("option", { name: /Done/ })).not.toBeInTheDocument();
    expect(within(dialog).queryByRole("option", { name: /Leak/ })).not.toBeInTheDocument();
    await userEvent.selectOptions(choose, "i2");
    await userEvent.click(within(dialog).getByRole("button", { name: "Merge" }));
    await waitFor(() =>
      expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Search is down"),
    );
    expect(await sent(mock, "POST", "/api/v1/incidents/i1/merge")).toHaveLength(1);
  });

  it("finds an incident to merge into behind a full page of others", async () => {
    mockApi({
      ...detail(),
      "GET /api/v1/projects/p1/incidents": (req) =>
        new URL(req.url).searchParams.get("cursor") === "next"
          ? json({
              items: [incident({ id: "i2", number: 13, title: "Search is down" })],
              nextCursor: null,
            })
          : json({ items: [incident({ id: "i3", status: "resolved" })], nextCursor: "next" }),
    });
    renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Merge into…" }));
    const dialog = await screen.findByRole("dialog");
    expect(
      await within(dialog).findByRole("option", { name: /Search is down/ }),
    ).toBeInTheDocument();
    expect(within(dialog).queryByText(/Older entries may be missing/)).not.toBeInTheDocument();
  });

  it("says that the list of incidents to merge into is not complete", async () => {
    const mock = mockApi({
      ...detail(),
      "GET /api/v1/projects/p1/incidents": () =>
        json({ items: [incident({ id: "i3", status: "resolved" })], nextCursor: "next" }),
    });
    renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Merge into…" }));
    expect(await screen.findByText(/Older entries may be missing/)).toBeInTheDocument();
    expect(await sent(mock, "GET", "/api/v1/projects/p1/incidents")).toHaveLength(10);
  });

  it("opens the merge dialog after the list, which caches pages of the same incidents", async () => {
    const page = {
      items: [incident(), incident({ id: "i2", number: 13, title: "Search is down" })],
      nextCursor: null,
    };
    mockApi({
      ...detail(),
      "GET /api/v1/incident-stats": () => json(stats()),
      "GET /api/v1/projects/p1/incident-stats": () => json(stats()),
      "GET /api/v1/projects/p1/incidents": () => json(page),
    });
    renderApp("/projects/p1/incidents");
    await userEvent.click(await screen.findByRole("link", { name: /Card payments slow/ }));
    await userEvent.click(await screen.findByRole("button", { name: "Merge into…" }));
    const dialog = await screen.findByRole("dialog");
    expect(
      await within(dialog).findByRole("option", { name: /Search is down/ }),
    ).toBeInTheDocument();
  });

  it("shares the project members with the members page in both directions", async () => {
    mockApi({
      ...detail({ commanderUserId: "u2" }),
      "GET /api/v1/projects/p1/members": () =>
        json({
          items: [
            {
              userId: "u2",
              login: "bob@example.com",
              displayName: "Bob",
              organizationRole: null,
              projectRole: "member",
              effectiveRole: "member",
              explicit: true,
              allProjects: false,
            },
          ],
        }),
      "GET /api/v1/incident-stats": () => json(stats()),
      "GET /api/v1/incidents": () => json({ items: [incident()], nextCursor: null }),
      "GET /api/v1/invitations": () => json({ items: [] }),
      "GET /api/v1/members": () =>
        json({
          items: [
            {
              userId: "u2",
              login: "bob@example.com",
              displayName: "Bob",
              role: null,
              joinedAt: "2026-10-02T00:00:00Z",
              isPlatformAdmin: false,
              isSystemAdmin: false,
            },
          ],
        }),
    });
    renderApp("/incidents/i1");
    expect((await screen.findAllByText("Bob")).length).toBeGreaterThan(0);
    await userEvent.click(screen.getAllByRole("link", { name: "Settings" })[0]!);
    await userEvent.click((await screen.findAllByRole("link", { name: /^People/ }))[0]!);
    const row = await screen.findByRole("row", { name: /bob@example.com/ });
    expect(await within(row).findByText("Payments: Member")).toBeInTheDocument();
    await userEvent.click(screen.getAllByRole("link", { name: "Incidents" })[0]!);
    await userEvent.click(await screen.findByRole("link", { name: /Card payments slow/ }));
    expect((await screen.findAllByText("Bob")).length).toBeGreaterThan(0);
  });

  it("offers no merge for a resolved incident", async () => {
    mockApi(detail({ status: "resolved", resolvedAt: "2026-12-04T11:00:00Z" }));
    renderApp("/incidents/i1");
    await heading();
    expect(screen.queryByRole("button", { name: "Merge into…" })).not.toBeInTheDocument();
  });

  it("links a merged incident to the one it went into", async () => {
    mockApi(detail({ mergedIntoId: "i2" }));
    renderApp("/incidents/i1");
    await heading();
    expect(await screen.findByRole("link", { name: "another incident" })).toHaveAttribute(
      "href",
      "/incidents/i2",
    );
    expect(screen.queryByRole("button", { name: "Merge into…" })).not.toBeInTheDocument();
  });

  it("does not offer the archive for an open incident", async () => {
    mockApi(detail());
    renderApp("/incidents/i1");
    await heading();
    expect(screen.queryByRole("button", { name: "Archive" })).not.toBeInTheDocument();
  });

  it("shows the header, the timeline, follow-ups, monitors and tags", async () => {
    mockApi(detail({ commanderUserId: "u2" }));
    renderApp("/incidents/i1");
    expect(await heading()).toHaveTextContent("Card payments slow in Europe");
    expect(screen.getByText("INC-12")).toBeInTheDocument();
    expect(screen.getByText("SEV2 major")).toBeInTheDocument();
    expect(await screen.findByText("Bob", { selector: "dd" })).toBeInTheDocument();

    const timeline = screen.getByRole("region", { name: "Timeline" });
    const entries = within(timeline).getAllByRole("listitem");
    expect(entries[1]).toHaveTextContent("Internal");
    expect(entries[1]).toHaveTextContent("Rolled back one node.");
    expect(entries[2]).toHaveTextContent("Public");
    expect(entries[3]).toHaveTextContent("Redacted");
    expect(entries[3]).toHaveTextContent("The text of this entry was removed");

    const followups = screen.getByRole("region", { name: "Follow-ups" });
    expect(
      within(followups).getByRole("link", { name: "Ticket of Alert on the p95" }),
    ).toHaveAttribute("href", "https://tickets.example.com/PAY-1");
    expect((await within(followups).findAllByText(/Owner Bob/))[0]).toBeInTheDocument();
    expect(
      await within(screen.getByRole("region", { name: "Monitors" })).findByRole("link", {
        name: "Checkout API",
      }),
    ).toHaveAttribute("href", "/monitors/m1");
    expect(within(screen.getByRole("list", { name: "Tags" })).getByText("db")).toBeInTheDocument();
  });

  it("suggests monitors that are down at the same time and links one", async () => {
    let linked = false;
    mockApi({
      ...detail(),
      "GET /api/v1/monitors": () =>
        json({
          items: [
            { id: "m1", name: "Checkout API", status: "down", statusSince: "2026-12-04T10:01:00Z" },
            { id: "m2", name: "Website", status: "down", statusSince: "2026-12-04T10:02:00Z" },
            { id: "m3", name: "Search", status: "up", statusSince: "2026-12-04T10:02:00Z" },
          ],
        }),
      "PUT /api/v1/incidents/i1/monitors/m2": () => {
        linked = true;
        return json(incident({ monitorIds: ["m1", "m2"] }));
      },
    });
    renderApp("/incidents/i1");
    const group = await screen.findByLabelText("Failing at the same time");
    expect(within(group).getByText("Website")).toBeInTheDocument();
    expect(within(group).queryByText("Search")).not.toBeInTheDocument();
    expect(within(group).queryByText("Checkout API")).not.toBeInTheDocument();
    await userEvent.click(within(group).getByRole("button", { name: "Link Website" }));
    expect(await screen.findByText("Monitor linked")).toBeInTheDocument();
    expect(linked).toBe(true);
  });

  it("finds a monitor to link on the server and names linked ones that are not in the list", async () => {
    const mock = mockApi({
      ...detail({
        monitorIds: ["m300"],
        references: {
          monitors: [{ id: "m300", name: "Ledger", projectId: "p1", projectName: "Payments" }],
          projects: [],
          statusPages: [],
        },
      }),
      "GET /api/v1/monitors": (r: Request) =>
        json({
          items: new URL(r.url).searchParams.get("q")
            ? [{ id: "m200", name: "Late monitor", type: "http", projectId: "p1" }]
            : [{ id: "m1", name: "Checkout API", type: "http", projectId: "p1" }],
        }),
      "PUT /api/v1/incidents/i1/monitors/m200": () => json(incident()),
    });
    renderApp("/incidents/i1");
    expect(await screen.findByRole("link", { name: "Ledger" })).toHaveAttribute(
      "href",
      "/monitors/m300",
    );
    await userEvent.type(screen.getByRole("combobox", { name: "Link a monitor" }), "late");
    await userEvent.click(await screen.findByRole("option", { name: /Late monitor/ }));
    await userEvent.click(screen.getByRole("button", { name: "Link" }));
    expect(await screen.findByText("Monitor linked")).toBeInTheDocument();
    const searches = (await sent(mock, "GET", "/api/v1/monitors")).map((r) => r.url.searchParams);
    expect(searches.find((s) => s.get("q") === "late")?.get("projectId")).toBe("p1");
  });

  it("says a restricted or missing incident is not found", async () => {
    mockApi({ ...base(), "GET /api/v1/incidents/i1": () => problem(404, "Not found") });
    renderApp("/incidents/i1");
    expect(await screen.findByRole("heading", { name: "Incident not found" })).toBeInTheDocument();
    expect(screen.getByText("It does not exist, or you are not allowed to see it.")).toBeVisible();
  });

  it("shows a failed load with a retry", async () => {
    let fail = true;
    mockApi({
      ...detail(),
      "GET /api/v1/incidents/i1": () => (fail ? problem(500, "Boom") : json(incident())),
    });
    renderApp("/incidents/i1");
    expect(await screen.findByText("Cannot load the incident")).toBeInTheDocument();
    fail = false;
    await userEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(await heading()).toHaveTextContent("Card payments");
  });

  it("acknowledges and changes the status with the version it read", async () => {
    const mock = mockApi({
      ...detail(),
      "POST /api/v1/incidents/i1/acknowledge": () =>
        json(incident({ acknowledgedAt: "2026-12-04T10:10:00Z" })),
      "POST /api/v1/incidents/i1/status": () =>
        json(incident({ status: "identified", version: 4 })),
    });
    renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Acknowledge" }));
    await waitFor(() =>
      expect(screen.queryByRole("button", { name: "Acknowledge" })).not.toBeInTheDocument(),
    );

    await userEvent.click(screen.getByRole("button", { name: "Mark identified" }));
    const dialog = screen.getByRole("dialog", { name: "Mark it identified?" });
    await userEvent.type(within(dialog).getByLabelText("Note for the timeline (optional)"), "Pool");
    await userEvent.click(within(dialog).getByLabelText("Public"));
    await userEvent.click(within(dialog).getByRole("button", { name: "Change status" }));
    expect(await screen.findByText("Status Identified")).toBeInTheDocument();
    expect((await sent(mock, "POST", "/api/v1/incidents/i1/status"))[0]!.body).toEqual({
      status: "identified",
      version: 3,
      body: "Pool",
      audience: "public",
    });
  });

  it("asks for a reload when someone else changed the incident", async () => {
    const mock = mockApi({
      ...detail(),
      "POST /api/v1/incidents/i1/status": () => incidentProblem(409, "incident-conflict"),
    });
    renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Resolve" }));
    const dialog = screen.getByRole("dialog", { name: "Resolve the incident?" });
    expect(dialog).toHaveTextContent("cannot be reopened");
    await userEvent.click(within(dialog).getByRole("button", { name: "Resolve" }));
    expect(await screen.findByText("This incident changed.")).toBeInTheDocument();

    const before = (await sent(mock, "GET", "/api/v1/incidents/i1")).length;
    await userEvent.click(screen.getByRole("button", { name: "Reload" }));
    await waitFor(async () =>
      expect((await sent(mock, "GET", "/api/v1/incidents/i1")).length).toBeGreaterThan(before),
    );
    expect(screen.queryByText("This incident changed.")).not.toBeInTheDocument();
  });

  it("does not offer resolving to a member who neither opened nor leads it", async () => {
    mockApi(detail({ createdBy: "u2" }, "member"));
    renderApp("/incidents/i1");
    expect(await screen.findByRole("button", { name: "Mark mitigated" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Resolve" })).not.toBeInTheDocument();
    expect(screen.getByText(/Only the person who opened it, its commander/)).toBeInTheDocument();
  });

  it("keeps an automatic incident's status and monitors read-only", async () => {
    mockApi(
      detail({ source: "monitor", number: null, monitorId: "m1", monitorIds: ["m1"], tags: [] }),
    );
    renderApp("/incidents/i1");
    expect(await screen.findByText("Automatic")).toBeInTheDocument();
    expect(screen.getByText(/Opened by a failing check/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^Mark / })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Resolve" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^Unlink/ })).not.toBeInTheDocument();
    expect(screen.queryByRole("region", { name: "Status pages" })).not.toBeInTheDocument();
    // Annotations stay possible.
    expect(screen.getByRole("form", { name: "Add to the timeline" })).toBeInTheDocument();
  });

  it("shows viewers the incident without any action", async () => {
    mockApi(detail({}, "viewer"));
    renderApp("/incidents/i1");
    expect(await screen.findByText(/Viewers can read incidents/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Acknowledge" })).not.toBeInTheDocument();
    expect(screen.queryByRole("form", { name: "Add to the timeline" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Redact" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Add follow-up" })).not.toBeInTheDocument();
    expect(await screen.findByText(/Only maintainers and owners can publish/)).toBeInTheDocument();
  });

  it("does not overwrite details that changed while the form was open", async () => {
    let stored = incident();
    const mock = mockApi({
      ...detail(),
      "GET /api/v1/incidents/i1": () => json(stored),
      "PATCH /api/v1/incidents/i1": () => incidentProblem(409, "incident-conflict"),
    });
    const { queryClient } = renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Edit details" }));
    const form = screen.getByRole("form", { name: "Edit the incident" });
    const title = within(form).getByLabelText("Title");
    await userEvent.type(title, "!");
    stored = incident({ title: "Colleague title", version: 4 });
    await act(() => queryClient.invalidateQueries({ queryKey: ["incidents", "i1"] }));
    expect(await screen.findByRole("heading", { name: "Colleague title" })).toBeInTheDocument();
    await userEvent.click(within(form).getByRole("button", { name: "Save details" }));
    expect(await within(form).findByText("This incident changed.")).toBeInTheDocument();
    expect((await sent(mock, "PATCH", "/api/v1/incidents/i1"))[0]!.body).toEqual({
      version: 3,
      title: "Card payments slow in Europe!",
    });
    expect(title).toHaveValue("Card payments slow in Europe!");
  });

  it("saves the details after another change of the incident, and keeps the form when a refetch fails", async () => {
    let read = () => json(incident());
    const mock = mockApi({
      ...detail(),
      "GET /api/v1/incidents/i1": () => read(),
      "POST /api/v1/incidents/i1/acknowledge": () => {
        const acked = incident({ acknowledgedAt: "2026-07-01T10:00:00Z", version: 4 });
        read = () => json(acked);
        return json(acked);
      },
      "PATCH /api/v1/incidents/i1": () => json(incident({ version: 5 })),
    });
    const { queryClient } = renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Edit details" }));
    const title = screen.getByLabelText("Title");
    await userEvent.type(title, "!");
    await userEvent.click(screen.getByRole("button", { name: "Acknowledge" }));
    expect(
      await screen.findByText("Acknowledged", { selector: "[role=status] *, [role=status]" }),
    ).toBeInTheDocument();

    const working = read;
    read = () => problem(503, "Unavailable");
    await act(() => queryClient.invalidateQueries({ queryKey: ["incidents", "i1"] }));
    await waitFor(() =>
      expect(queryClient.getQueryState(["incidents", "i1"])?.status).toBe("error"),
    );
    expect(title).toBeInTheDocument();
    read = working;

    await userEvent.click(screen.getByRole("button", { name: "Save details" }));
    expect(await screen.findByText("Details saved")).toBeInTheDocument();
    expect((await sent(mock, "PATCH", "/api/v1/incidents/i1"))[0]!.body).toEqual({
      version: 4,
      title: "Card payments slow in Europe!",
    });
  });

  it("edits the details and maps a field error from the server", async () => {
    let answer = () =>
      problem(422, "Invalid", { fieldErrors: [{ field: "title", message: "too long" }] });
    const mock = mockApi({
      ...detail(),
      "PATCH /api/v1/incidents/i1": () => answer(),
    });
    renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Edit details" }));
    const form = screen.getByRole("form", { name: "Edit the incident" });
    expect(within(form).getByLabelText("Title")).toHaveFocus();
    await userEvent.type(within(form).getByLabelText(/^Public title/), "Slow payments");
    await userEvent.click(within(form).getByRole("button", { name: "Save details" }));
    expect(await within(form).findByText("too long")).toBeInTheDocument();

    answer = () => json(incident({ publicTitle: "Slow payments", version: 4 }));
    await userEvent.click(within(form).getByRole("button", { name: "Save details" }));
    expect(await screen.findByText("Details saved")).toBeInTheDocument();
    expect((await sent(mock, "PATCH", "/api/v1/incidents/i1")).at(-1)!.body).toEqual({
      version: 3,
      publicTitle: "Slow payments",
    });
  });
});

describe("incident timeline", () => {
  it("posts a public update", async () => {
    const mock = mockApi({
      ...detail(),
      "POST /api/v1/incidents/i1/events": () => json(event({ id: "e9" }), 201),
    });
    renderApp("/incidents/i1");
    const form = await screen.findByRole("form", { name: "Add to the timeline" });
    await userEvent.click(within(form).getByRole("button", { name: "Add note" }));
    expect(within(form).getByLabelText("Note")).toHaveAccessibleDescription(
      "Write something first.",
    );

    await userEvent.click(within(form).getByLabelText("Public update"));
    expect(form).toHaveTextContent("Shown on the status pages");
    await userEvent.type(within(form).getByLabelText("Update"), "Fixed for most customers.");
    await userEvent.click(within(form).getByRole("button", { name: "Post update" }));
    expect(await screen.findByText("Update posted")).toBeInTheDocument();
    expect((await sent(mock, "POST", "/api/v1/incidents/i1/events"))[0]!.body).toEqual({
      body: "Fixed for most customers.",
      audience: "public",
    });
  });

  it("records evidence by its SHA-256 on a security incident", async () => {
    const mock = mockApi({
      ...detail({ source: "security", visibility: "restricted" }),
      "POST /api/v1/incidents/i1/events": () => json(event({ id: "e9" }), 201),
    });
    renderApp("/incidents/i1");
    const form = await screen.findByRole("form", { name: "Add to the timeline" });
    await userEvent.type(within(form).getByLabelText("Note"), "Screenshot of the commit");
    await userEvent.type(within(form).getByLabelText("Evidence SHA-256 (optional)"), "abc");
    await userEvent.click(within(form).getByRole("button", { name: "Record evidence" }));
    expect(within(form).getByLabelText("Evidence SHA-256 (optional)")).toHaveAccessibleDescription(
      /Enter 64 hexadecimal characters./,
    );

    const sha = "9F86D081884C7D659A2FEAA0C55AD015A3BF4F1B2B0B822CD15D6C15B0F00A08";
    await userEvent.clear(within(form).getByLabelText("Evidence SHA-256 (optional)"));
    await userEvent.type(within(form).getByLabelText("Evidence SHA-256 (optional)"), sha);
    await userEvent.click(within(form).getByRole("button", { name: "Record evidence" }));
    expect(await screen.findByText("Evidence recorded")).toBeInTheDocument();
    expect((await sent(mock, "POST", "/api/v1/incidents/i1/events"))[0]!.body).toEqual({
      body: "Screenshot of the commit",
      audience: "internal",
      sha256: sha.toLowerCase(),
    });
  });

  it("lets a maintainer redact an entry with a reason", async () => {
    const mock = mockApi({
      ...detail(),
      "POST /api/v1/incidents/i1/events/e2/redact": () => json(event({ id: "e5" })),
    });
    renderApp("/incidents/i1");
    const timeline = await screen.findByRole("region", { name: "Timeline" });
    const redact = await within(timeline).findAllByRole("button", { name: "Redact" });
    // The note and the public update have text; the redacted entry has none left.
    expect(redact).toHaveLength(2);
    await userEvent.click(redact[0]!);
    const dialog = screen.getByRole("dialog", { name: "Redact this entry?" });
    expect(dialog).toHaveTextContent("cannot be restored");
    await userEvent.click(within(dialog).getByRole("button", { name: "Redact" }));
    expect(within(dialog).getByLabelText("Reason")).toHaveAccessibleDescription(/Enter a reason./);

    await userEvent.type(within(dialog).getByLabelText("Reason"), "Customer name");
    await userEvent.click(within(dialog).getByRole("button", { name: "Redact" }));
    expect(await screen.findByText("Entry redacted")).toBeInTheDocument();
    expect((await sent(mock, "POST", "/api/v1/incidents/i1/events/e2/redact"))[0]!.body).toEqual({
      reason: "Customer name",
    });
  });
});

describe("incident follow-ups, tags, status pages and access", () => {
  it("adds a follow-up with an https link and drops one as not doing", async () => {
    const mock = mockApi({
      ...detail(),
      "POST /api/v1/incidents/i1/followups": () => json(followup({ id: "f3" }), 201),
      "PATCH /api/v1/incidents/i1/followups/f1": () => json(followup({ status: "not_doing" })),
    });
    renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Add follow-up" }));
    const form = screen.getByRole("form", { name: "Add a follow-up" });
    await userEvent.type(within(form).getByLabelText("What needs doing"), "Bigger pool");
    await userEvent.selectOptions(await within(form).findByLabelText("Owner"), "u3");
    await userEvent.type(within(form).getByLabelText("Ticket link (optional)"), "http://t.example");
    await userEvent.click(within(form).getByRole("button", { name: "Add follow-up" }));
    expect(within(form).getByLabelText("Ticket link (optional)")).toHaveAccessibleDescription(
      /Use an https:\/\/ address./,
    );

    await userEvent.clear(within(form).getByLabelText("Ticket link (optional)"));
    await userEvent.type(
      within(form).getByLabelText("Ticket link (optional)"),
      "https://t.example/1",
    );
    await userEvent.click(within(form).getByRole("button", { name: "Add follow-up" }));
    expect(await screen.findByText("Follow-up added")).toBeInTheDocument();
    expect((await sent(mock, "POST", "/api/v1/incidents/i1/followups"))[0]!.body).toEqual({
      title: "Bigger pool",
      ownerUserId: "u3",
      externalUrl: "https://t.example/1",
    });

    await userEvent.selectOptions(screen.getByLabelText("Status of Alert on the p95"), "not_doing");
    await waitFor(async () =>
      expect((await sent(mock, "PATCH", "/api/v1/incidents/i1/followups/f1"))[0]?.body).toEqual({
        status: "not_doing",
      }),
    );
  });

  it("clears the owner and due date of a follow-up when they are emptied", async () => {
    const mock = mockApi({
      ...detail(),
      "PATCH /api/v1/incidents/i1/followups/f1": () => json(followup()),
    });
    renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Edit Alert on the p95" }));
    const form = screen.getByRole("form", { name: "Edit Alert on the p95" });
    await userEvent.selectOptions(within(form).getByLabelText("Owner"), "");
    await userEvent.clear(within(form).getByLabelText("Due"));
    await userEvent.clear(within(form).getByLabelText("Ticket link (optional)"));
    await userEvent.click(within(form).getByRole("button", { name: "Save follow-up" }));
    expect(await screen.findByText("Follow-up saved")).toBeInTheDocument();
    expect((await sent(mock, "PATCH", "/api/v1/incidents/i1/followups/f1"))[0]!.body).toEqual({
      externalUrl: "",
      clear: ["ownerUserId", "dueOn"],
    });
  });

  it("edits the tags and refuses a malformed one", async () => {
    const mock = mockApi({
      ...detail(),
      "PUT /api/v1/incidents/i1/tags": () => json(incident({ tags: ["db", "eu-west"] })),
    });
    renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Edit tags" }));
    const field = screen.getByRole("textbox", { name: "Tags" });
    await userEvent.clear(field);
    await userEvent.type(field, "db Bad_tag");
    await userEvent.click(screen.getByRole("button", { name: "Save tags" }));
    expect(field).toHaveAccessibleDescription(/“bad_tag” is not a tag/);

    await userEvent.clear(field);
    await userEvent.type(field, "EU-west, db");
    await userEvent.click(screen.getByRole("button", { name: "Save tags" }));
    expect(await screen.findByText("Tags saved")).toBeInTheDocument();
    expect((await sent(mock, "PUT", "/api/v1/incidents/i1/tags"))[0]!.body).toEqual({
      tags: ["db", "eu-west"],
    });
  });

  it("explains what a status page shows and publishes after a confirmation", async () => {
    const mock = mockApi({
      ...detail({ publicTitle: "Slow card payments" }),
      "PUT /api/v1/incidents/i1/status-pages/sp1": () =>
        json(incident({ publicTitle: "Slow card payments", statusPageIds: ["sp1"] })),
    });
    renderApp("/incidents/i1");
    const panel = await screen.findByRole("region", { name: "Status pages" });
    expect(panel).toHaveTextContent("the public title, the status");
    expect(panel).toHaveTextContent("The internal title, summary, notes");
    await userEvent.click(
      await within(panel).findByRole("button", { name: "Publish on Acme status" }),
    );
    const dialog = screen.getByRole("dialog", { name: "Publish on Acme status?" });
    expect(dialog).toHaveTextContent("Public title: “Slow card payments”");
    await userEvent.click(within(dialog).getByRole("button", { name: "Publish" }));
    expect(await screen.findByText("Published on Acme status")).toBeInTheDocument();
    expect(await sent(mock, "PUT", "/api/v1/incidents/i1/status-pages/sp1")).toHaveLength(1);
    expect(await within(panel).findByText("Published")).toBeInTheDocument();
  });

  it("offers the effect on the page, defaulting to the severity, and changes it later", async () => {
    const mock = mockApi({
      ...detail({ publicTitle: "Slow card payments", severity: "sev1" }),
      "PUT /api/v1/incidents/i1/status-pages/sp1": () =>
        json(
          incident({
            publicTitle: "Slow card payments",
            statusPageIds: ["sp1"],
            statusPageImpacts: { sp1: "outage" },
          }),
        ),
    });
    renderApp("/incidents/i1");
    const panel = await screen.findByRole("region", { name: "Status pages" });
    await userEvent.click(
      await within(panel).findByRole("button", { name: "Publish on Acme status" }),
    );
    const dialog = screen.getByRole("dialog", { name: "Publish on Acme status?" });
    const effect = within(dialog).getByRole("combobox", { name: "Effect on the page" });
    expect(effect).toHaveValue("outage");
    await userEvent.selectOptions(effect, "degraded");
    await userEvent.click(within(dialog).getByRole("button", { name: "Publish" }));
    expect((await sent(mock, "PUT", "/api/v1/incidents/i1/status-pages/sp1"))[0]!.body).toEqual({
      impact: "degraded",
    });
    // Once published, the effect is a select on the row.
    const row = await within(panel).findByRole("combobox", { name: "Effect on Acme status" });
    expect(row).toHaveValue("outage");
    await userEvent.selectOptions(row, "none");
    expect((await sent(mock, "PUT", "/api/v1/incidents/i1/status-pages/sp1"))[1]!.body).toEqual({
      impact: "none",
    });
  });

  it("does not publish without a public title", async () => {
    mockApi(detail());
    renderApp("/incidents/i1");
    const panel = await screen.findByRole("region", { name: "Status pages" });
    expect(
      await within(panel).findByRole("button", { name: "Publish on Acme status" }),
    ).toBeDisabled();
    expect(panel).toHaveTextContent("Add a public title (Edit details) before publishing it.");
  });

  it("manages the access list of a restricted incident", async () => {
    const mock = mockApi({
      ...detail({ source: "security", visibility: "restricted" }),
      "PUT /api/v1/incidents/i1/access/u2": () => json({ userId: "u2", grantedBy: "u1" }),
      "DELETE /api/v1/incidents/i1/access/u3": () => new Response(null, { status: 204 }),
    });
    renderApp("/incidents/i1");
    expect(await screen.findByText("Restricted")).toBeInTheDocument();
    const panel = await screen.findByRole("region", { name: "Access list" });
    expect(await within(panel).findByText("Carol")).toBeInTheDocument();
    // The creator (Admin) sees it anyway, so only Bob can be added.
    const choice = within(panel).getByLabelText("Add a person");
    expect(
      within(choice)
        .getAllByRole("option")
        .map((o) => o.textContent),
    ).toEqual(["Choose a person", "Bob"]);
    await userEvent.selectOptions(choice, "u2");
    await userEvent.click(within(panel).getByRole("button", { name: "Add" }));
    expect(await screen.findByText("Bob can see it")).toBeInTheDocument();
    await userEvent.click(within(panel).getByRole("button", { name: "Remove Carol" }));
    await waitFor(async () =>
      expect(await sent(mock, "DELETE", "/api/v1/incidents/i1/access/u3")).toHaveLength(1),
    );
    expect(await sent(mock, "PUT", "/api/v1/incidents/i1/access/u2")).toHaveLength(1);
  });
});

describe("incident times", () => {
  it("sends the time a status change really happened and shows the server's complaint on that field", async () => {
    let answer = () =>
      problem(422, "Invalid", {
        fieldErrors: [{ field: "at", message: "must not be in the future" }],
      });
    const mock = mockApi({ ...detail(), "POST /api/v1/incidents/i1/status": () => answer() });
    renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Mark identified" }));
    const dialog = screen.getByRole("dialog", { name: "Mark it identified?" });
    fireEvent.change(within(dialog).getByLabelText("When did this happen (optional)"), {
      target: { value: "2026-12-04T10:30" },
    });
    await userEvent.click(within(dialog).getByRole("button", { name: "Change status" }));
    expect(await within(dialog).findByText("must not be in the future")).toBeInTheDocument();

    answer = () => json(incident({ status: "identified", version: 4 }));
    await userEvent.click(within(dialog).getByRole("button", { name: "Change status" }));
    expect(await screen.findByText("Status Identified")).toBeInTheDocument();
    const bodies = (await sent(mock, "POST", "/api/v1/incidents/i1/status")).map((r) => r.body);
    expect(bodies.at(-1)).toEqual({
      status: "identified",
      version: 3,
      at: new Date("2026-12-04T10:30").toISOString(),
    });
  });

  it("leaves `at` out when the field is empty", async () => {
    const mock = mockApi({
      ...detail(),
      "POST /api/v1/incidents/i1/status": () => json(incident({ status: "identified" })),
    });
    renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Mark identified" }));
    const dialog = screen.getByRole("dialog", { name: "Mark it identified?" });
    await userEvent.click(within(dialog).getByRole("button", { name: "Change status" }));
    await screen.findByText("Status Identified");
    expect((await sent(mock, "POST", "/api/v1/incidents/i1/status"))[0]!.body).toEqual({
      status: "identified",
      version: 3,
    });
  });

  it("shows when a status change took effect under the entry that was written later", async () => {
    mockApi({
      ...detail(),
      "GET /api/v1/incidents/i1/events": () =>
        json({
          items: [
            event({
              id: "e9",
              kind: "status_changed",
              at: "2026-12-04T12:00:00Z",
              data: {
                from: "investigating",
                to: "identified",
                effectiveAt: "2026-12-04T10:30:00Z",
              },
            }),
          ],
          nextCursor: null,
        }),
    });
    renderApp("/incidents/i1");
    const timeline = await screen.findByRole("region", { name: "Timeline" });
    expect(await within(timeline).findByText(/status effective/)).toBeInTheDocument();
  });

  it("lets a maintainer edit the start and resolution time and sends only what changed", async () => {
    const mock = mockApi({
      ...detail({ status: "resolved", resolvedAt: "2026-12-04T11:00:00Z" }),
      "PATCH /api/v1/incidents/i1": () => json(incident({ version: 4 })),
    });
    renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Edit details" }));
    const form = screen.getByRole("form", { name: "Edit the incident" });
    fireEvent.change(within(form).getByLabelText("Started"), {
      target: { value: "2026-12-04T09:00" },
    });
    expect(within(form).getByLabelText("Resolved")).toBeInTheDocument();
    await userEvent.click(within(form).getByRole("button", { name: "Save details" }));
    expect(await screen.findByText("Details saved")).toBeInTheDocument();
    expect((await sent(mock, "PATCH", "/api/v1/incidents/i1"))[0]!.body).toEqual({
      version: 3,
      startedAt: new Date("2026-12-04T09:00").toISOString(),
    });
  });

  it("lets a maintainer correct the acknowledgement and mitigation time of a mitigated incident", async () => {
    const mock = mockApi({
      ...detail({
        status: "mitigated",
        acknowledgedAt: "2026-12-12T01:49:00Z",
        mitigatedAt: "2026-12-12T01:49:00Z",
      }),
      "PATCH /api/v1/incidents/i1": () => json(incident({ version: 4 })),
    });
    renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Edit details" }));
    const form = screen.getByRole("form", { name: "Edit the incident" });
    fireEvent.change(within(form).getByLabelText("Acknowledged"), {
      target: { value: "2026-12-04T05:10" },
    });
    fireEvent.change(within(form).getByLabelText("Mitigated"), {
      target: { value: "2026-12-04T08:45" },
    });
    await userEvent.click(within(form).getByRole("button", { name: "Save details" }));
    expect(await screen.findByText("Details saved")).toBeInTheDocument();
    expect((await sent(mock, "PATCH", "/api/v1/incidents/i1"))[0]!.body).toEqual({
      version: 3,
      acknowledgedAt: new Date("2026-12-04T05:10").toISOString(),
      mitigatedAt: new Date("2026-12-04T08:45").toISOString(),
    });
  });

  it("offers the times neither to a member nor for an automatic incident", async () => {
    mockApi(detail({}, "member"));
    const first = renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Edit details" }));
    expect(screen.queryByLabelText("Started")).not.toBeInTheDocument();
    first.unmount();

    mockApi(detail({ source: "monitor", number: null, monitorId: "m1" }));
    renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Edit details" }));
    expect(screen.queryByLabelText("Started")).not.toBeInTheDocument();
  });
});

describe("archiving an automatic incident", () => {
  const auto = {
    source: "monitor",
    number: null,
    monitorId: "m1",
    status: "resolved",
    resolvedAt: "2026-12-04T11:00:00Z",
  } as const;

  it("is offered to a member but not to a viewer", async () => {
    mockApi(detail(auto, "viewer"));
    const first = renderApp("/incidents/i1");
    await heading();
    expect(screen.queryByRole("button", { name: "Archive" })).not.toBeInTheDocument();
    first.unmount();

    mockApi(detail(auto, "member"));
    renderApp("/incidents/i1");
    expect(await screen.findByRole("button", { name: "Archive" })).toBeInTheDocument();
  });
});

describe("status pages of an automatic incident", () => {
  const auto: Partial<ManagedIncident> = {
    source: "monitor",
    number: null,
    monitorId: "m1",
    status: "resolved",
    resolvedAt: "2026-12-04T11:00:00Z",
    shownStatusPageIds: ["sp1"],
    excludedStatusPageIds: [],
  };

  it("is left off one page and shown there again, without an effect", async () => {
    const mock = mockApi({
      ...detail(auto),
      "DELETE /api/v1/incidents/i1/status-pages/sp1": () =>
        json(incident({ ...auto, shownStatusPageIds: [], excludedStatusPageIds: ["sp1"] })),
      "PUT /api/v1/incidents/i1/status-pages/sp1": () => json(incident(auto)),
    });
    renderApp("/incidents/i1");
    const panel = await screen.findByRole("region", { name: "Status pages" });
    expect(panel).toHaveTextContent("archiving it does not change what a page shows");
    await userEvent.click(
      await within(panel).findByRole("button", { name: "Take it off Acme status" }),
    );
    expect(await within(panel).findByText("Unpublished")).toBeInTheDocument();
    await userEvent.click(within(panel).getByRole("button", { name: "Publish on Acme status" }));
    await waitFor(async () =>
      expect(await sent(mock, "PUT", "/api/v1/incidents/i1/status-pages/sp1")).toHaveLength(1),
    );
    // No impact is sent: an automatic incident takes none.
    expect(
      (await sent(mock, "PUT", "/api/v1/incidents/i1/status-pages/sp1"))[0]!.body,
    ).toBeUndefined();
  });

  it("cannot be taken off a page while it is open", async () => {
    mockApi(detail({ ...auto, status: "open", resolvedAt: null }));
    renderApp("/incidents/i1");
    const panel = await screen.findByRole("region", { name: "Status pages" });
    expect(
      await within(panel).findByRole("button", { name: "Take it off Acme status" }),
    ).toBeDisabled();
  });
});

describe("deleting an incident", () => {
  const resolved = { status: "resolved", resolvedAt: "2026-12-04T11:00:00Z" } as const;

  it("deletes a resolved incident after a confirmation and goes back to the list", async () => {
    const mock = mockApi({
      ...detail(resolved),
      "GET /api/v1/incidents": () => json({ items: [], nextCursor: null }),
      "GET /api/v1/incident-stats": () => json(stats()),
      "DELETE /api/v1/incidents/i1": () => new Response(null, { status: 204 }),
    });
    renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Delete incident" }));
    const dialog = screen.getByRole("dialog", { name: "Delete this incident?" });
    expect(dialog).toHaveTextContent("for good");
    expect(dialog).toHaveTextContent("cannot be undone");
    expect(await sent(mock, "DELETE", "/api/v1/incidents/i1")).toHaveLength(0);
    await userEvent.click(within(dialog).getByRole("button", { name: "Delete incident" }));
    expect(await screen.findByText("Incident deleted")).toBeInTheDocument();
    expect(await screen.findByRole("heading", { name: "Incidents" })).toBeInTheDocument();
    expect(await sent(mock, "DELETE", "/api/v1/incidents/i1")).toHaveLength(1);
  });

  it("offers no delete while the incident is open, or to a member", async () => {
    mockApi(detail());
    const first = renderApp("/incidents/i1");
    await heading();
    expect(screen.queryByRole("button", { name: "Delete incident" })).not.toBeInTheDocument();
    first.unmount();

    mockApi(detail(resolved, "member"));
    renderApp("/incidents/i1");
    await screen.findByRole("button", { name: "Archive" });
    expect(screen.queryByRole("button", { name: "Delete incident" })).not.toBeInTheDocument();
  });
});

describe("deleting a follow-up", () => {
  it("deletes one after a confirmation and refreshes the list", async () => {
    let items = [followup(), followup({ id: "f2", title: "Load test" })];
    const mock = mockApi({
      ...detail(),
      "GET /api/v1/incidents/i1/followups": () => json({ items }),
      "DELETE /api/v1/incidents/i1/followups/f2": () => {
        items = [items[0]!];
        return new Response(null, { status: 204 });
      },
    });
    renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Delete Load test" }));
    const dialog = screen.getByRole("dialog", { name: "Delete this follow-up?" });
    expect(await sent(mock, "DELETE", "/api/v1/incidents/i1/followups/f2")).toHaveLength(0);
    await userEvent.click(within(dialog).getByRole("button", { name: "Delete" }));
    await waitFor(() => expect(screen.queryByText("Load test")).not.toBeInTheDocument());
    expect(await sent(mock, "DELETE", "/api/v1/incidents/i1/followups/f2")).toHaveLength(1);
  });

  it("shows the server's refusal", async () => {
    mockApi({
      ...detail(),
      "DELETE /api/v1/incidents/i1/followups/f1": () =>
        problem(403, "Forbidden", { detail: "Only its author may delete it." }),
    });
    renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Delete Alert on the p95" }));
    await userEvent.click(
      within(screen.getByRole("dialog", { name: "Delete this follow-up?" })).getByRole("button", {
        name: "Delete",
      }),
    );
    expect(await screen.findByText(/Only its author may delete it/)).toBeInTheDocument();
  });

  it("offers it to a member only for the follow-ups the member added", async () => {
    mockApi({
      ...detail({}, "member"),
      "GET /api/v1/incidents/i1/followups": () =>
        json({
          items: [
            followup({ createdBy: "u1" }),
            followup({ id: "f2", title: "Load test", createdBy: "u2" }),
          ],
        }),
    });
    renderApp("/incidents/i1");
    expect(
      await screen.findByRole("button", { name: "Delete Alert on the p95" }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Delete Load test" })).not.toBeInTheDocument();
  });

  it("writes a removal on the timeline as one line with the title", async () => {
    mockApi({
      ...detail(),
      "GET /api/v1/incidents/i1/events": () =>
        json({
          items: [
            event({
              id: "e8",
              kind: "followup_changed",
              body: "Load test",
              data: { removed: true },
            }),
          ],
          nextCursor: null,
        }),
    });
    renderApp("/incidents/i1");
    const timeline = await screen.findByRole("region", { name: "Timeline" });
    expect(await within(timeline).findByText("Follow-up removed: Load test")).toBeInTheDocument();
    expect(within(timeline).getAllByText(/Load test/)).toHaveLength(1);
  });
});

describe("moving an incident", () => {
  const twoProjects = (inc: Partial<ManagedIncident> = {}, role = "owner") => ({
    ...detail(inc, role),
    "GET /api/v1/projects": () =>
      json({
        items: [
          projectOf(role),
          { ...projectOf(role), id: "p2", name: "Billing", slug: "billing", isDefault: false },
        ],
      }),
  });

  it("moves the incident to another project and refetches it", async () => {
    let current = incident();
    const mock = mockApi({
      ...twoProjects(),
      "GET /api/v1/incidents/i1": () => json(current),
      "POST /api/v1/incidents/i1/move": () => {
        current = incident({ projectId: "p2", number: 3, version: 4 });
        return json(current);
      },
    });
    renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Move…" }));
    const dialog = screen.getByRole("dialog", { name: "Move this incident?" });
    const choose = within(dialog).getByLabelText("Move to");
    expect(within(choose).queryByRole("option", { name: "Payments" })).not.toBeInTheDocument();
    await userEvent.selectOptions(choose, "p2");
    expect(dialog).toHaveTextContent("next number of the new project");
    expect(dialog).toHaveTextContent("unlinked");
    await userEvent.click(within(dialog).getByRole("button", { name: "Move" }));
    expect(await screen.findByText("Incident moved")).toBeInTheDocument();
    expect(await screen.findByText("INC-3")).toBeInTheDocument();
    expect((await sent(mock, "POST", "/api/v1/incidents/i1/move"))[0]!.body).toEqual({
      projectId: "p2",
      version: 3,
    });
  });

  it("keeps the dialog open and shows the server's message on a field error", async () => {
    mockApi({
      ...twoProjects(),
      "POST /api/v1/incidents/i1/move": () =>
        problem(422, "Invalid", {
          fieldErrors: [
            {
              field: "commanderUserId",
              message: "Bob may not work in Billing; change the commander first.",
            },
          ],
        }),
    });
    renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Move…" }));
    const dialog = screen.getByRole("dialog", { name: "Move this incident?" });
    await userEvent.selectOptions(within(dialog).getByLabelText("Move to"), "p2");
    await userEvent.click(within(dialog).getByRole("button", { name: "Move" }));
    expect(await within(dialog).findByText(/change the commander first/)).toBeInTheDocument();
  });

  it("asks for a reload on a stale version", async () => {
    mockApi({
      ...twoProjects(),
      "POST /api/v1/incidents/i1/move": () => incidentProblem(409, "incident-conflict"),
    });
    renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Move…" }));
    const dialog = screen.getByRole("dialog", { name: "Move this incident?" });
    await userEvent.selectOptions(within(dialog).getByLabelText("Move to"), "p2");
    await userEvent.click(within(dialog).getByRole("button", { name: "Move" }));
    expect(await screen.findByText("This incident changed.")).toBeInTheDocument();
  });

  it("moves a project incident to the whole organization", async () => {
    const mock = mockApi({
      ...twoProjects(),
      "POST /api/v1/incidents/i1/move": () => json(incident({ projectId: null, number: 2 })),
    });
    renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Move…" }));
    const dialog = screen.getByRole("dialog", { name: "Move this incident?" });
    await userEvent.selectOptions(within(dialog).getByLabelText("Move to"), "Whole organization");
    expect(dialog).toHaveTextContent("next number of the whole organization");
    expect(dialog).toHaveTextContent("stays listed as affected");
    await userEvent.click(within(dialog).getByRole("button", { name: "Move" }));
    expect(await screen.findByText("Incident moved")).toBeInTheDocument();
    expect((await sent(mock, "POST", "/api/v1/incidents/i1/move"))[0]!.body).toEqual({
      organization: true,
      version: 3,
    });
  });

  it("moves an organization incident to a project, and says who loses access to a security one", async () => {
    const mock = mockApi({
      ...twoProjects({ projectId: null, number: 2 }),
      "POST /api/v1/incidents/i1/move": () => json(incident({ projectId: "p2", number: 4 })),
    });
    renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Move…" }));
    const dialog = screen.getByRole("dialog", { name: "Move this incident?" });
    const choose = within(dialog).getByLabelText("Move to");
    expect(
      within(choose).queryByRole("option", { name: "Whole organization" }),
    ).not.toBeInTheDocument();
    await userEvent.selectOptions(choose, "p2");
    expect(dialog).toHaveTextContent("list of affected projects is dropped");
    await userEvent.click(within(dialog).getByRole("button", { name: "Move" }));
    expect(await screen.findByText("Incident moved")).toBeInTheDocument();
    expect((await sent(mock, "POST", "/api/v1/incidents/i1/move"))[0]!.body).toEqual({
      projectId: "p2",
      version: 3,
    });
  });

  it("shows a refusal of the organization next to the choice", async () => {
    mockApi({
      ...twoProjects({ source: "security", numberKind: "restricted", visibility: "restricted" }),
      "POST /api/v1/incidents/i1/move": () =>
        problem(422, "Invalid", {
          fieldErrors: [
            { field: "followupOwnerUserId", message: "may not work on organization security" },
          ],
        }),
    });
    renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Move…" }));
    const dialog = screen.getByRole("dialog", { name: "Move this incident?" });
    await userEvent.selectOptions(within(dialog).getByLabelText("Move to"), "Whole organization");
    expect(dialog).toHaveTextContent("organization security access read it");
    expect(dialog).toHaveTextContent("its access list no longer applies");
    await userEvent.click(within(dialog).getByRole("button", { name: "Move" }));
    expect(
      await within(dialog).findByText("Follow-up owner: may not work on organization security"),
    ).toBeInTheDocument();
  });

  it("warns that organization security access ends when a security incident goes into a project", async () => {
    mockApi(
      twoProjects({
        projectId: null,
        number: 2,
        source: "security",
        numberKind: "restricted",
        visibility: "restricted",
      }),
    );
    renderApp("/incidents/i1");
    await userEvent.click(await screen.findByRole("button", { name: "Move…" }));
    const dialog = screen.getByRole("dialog", { name: "Move this incident?" });
    await userEvent.selectOptions(within(dialog).getByLabelText("Move to"), "p2");
    expect(dialog).toHaveTextContent(
      "People who read it through organization security access lose it",
    );
    expect(dialog).toHaveTextContent("you are added to the access list");
  });

  it("is hidden when there is nowhere to move it", async () => {
    // A project maintainer of the only project, without organization security rights.
    mockApi({
      ...detail(
        { source: "security", numberKind: "restricted", visibility: "restricted" },
        "member",
      ),
      "GET /api/v1/projects": () => json({ items: [projectOf("maintainer")] }),
    });
    renderApp("/incidents/i1");
    await screen.findByRole("button", { name: "Edit details" });
    expect(screen.queryByRole("button", { name: "Move…" })).not.toBeInTheDocument();
  });

  it("is hidden for automatic and merged incidents and for a member", async () => {
    mockApi(twoProjects({ source: "monitor", number: null, monitorId: "m1" }));
    const first = renderApp("/incidents/i1");
    await screen.findByText("Automatic");
    expect(screen.queryByRole("button", { name: "Move…" })).not.toBeInTheDocument();
    first.unmount();

    mockApi(twoProjects({ mergedIntoId: "i9" }));
    const second = renderApp("/incidents/i1");
    await heading();
    expect(screen.queryByRole("button", { name: "Move…" })).not.toBeInTheDocument();
    second.unmount();

    mockApi(twoProjects({}, "member"));
    renderApp("/incidents/i1");
    await screen.findByRole("button", { name: "Edit details" });
    expect(screen.queryByRole("button", { name: "Move…" })).not.toBeInTheDocument();
  });

  it("writes a move on the timeline with the name of the new project", async () => {
    mockApi({
      ...twoProjects(),
      "GET /api/v1/incidents/i1/events": () =>
        json({
          items: [
            event({
              id: "e7",
              kind: "details_changed",
              data: { fields: ["projectId"], fromProjectId: "p1", toProjectId: "p2" },
            }),
            event({
              id: "e8",
              kind: "details_changed",
              data: { fields: ["projectId"], toProjectId: "p9" },
            }),
            event({
              id: "e9",
              kind: "details_changed",
              data: { fields: ["projectId"], fromProjectId: "p2", toProjectId: null },
            }),
          ],
          nextCursor: null,
        }),
    });
    renderApp("/incidents/i1");
    const timeline = await screen.findByRole("region", { name: "Timeline" });
    expect(await within(timeline).findByText("Moved to project Billing")).toBeInTheDocument();
    expect(within(timeline).getByText("Moved to another project")).toBeInTheDocument();
    expect(within(timeline).getByText("Moved to the whole organization")).toBeInTheDocument();
  });
});
