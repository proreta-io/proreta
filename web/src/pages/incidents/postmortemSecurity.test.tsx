import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ManagedIncident } from "../../api/endpoints";
import {
  base,
  deadline,
  finding,
  followup,
  incident,
  incidentProblem,
  postmortem,
  projectOf,
  sent,
} from "../../test/incidents";
import { json, mockApi, permissionsBody, problem, renderApp } from "../../test/utils";
import { DEADLINE_DISCLAIMER } from "./SecurityPanel";

const routes = (inc: Partial<ManagedIncident> = {}, role = "owner") => ({
  ...base(role),
  "GET /api/v1/incidents/i1": () => json(incident(inc)),
  "GET /api/v1/postmortem-template": () =>
    json({ version: 1, bodyMd: "# Summary\n\nWhat happened.\n" }),
});

describe("postmortem", () => {
  it("names the monitors, projects and public status pages of an organization incident to a reader outside those projects", async () => {
    mockApi({
      ...routes(
        {
          projectId: null,
          number: 1,
          monitorIds: ["m9"],
          affectedProjectIds: ["p9"],
          statusPageIds: ["sp9"],
          references: {
            monitors: [{ id: "m9", name: "Billing API", projectId: "p9", projectName: "Billing" }],
            projects: [{ id: "p9", name: "Billing" }],
            statusPages: [{ id: "sp9", name: "Billing status" }],
          },
        },
        "viewer",
      ),
      "GET /api/v1/status-pages": () => json({ items: [] }),
      "GET /api/v1/monitors": () => json({ items: [] }),
    });
    renderApp("/incidents/i1");
    expect(await screen.findByText("Billing API")).toBeInTheDocument();
    expect(screen.getAllByText("Billing").length).toBeGreaterThan(0);
    expect(await screen.findByText(/Published on Billing status/)).toBeInTheDocument();
  });

  it("lets a person with the incident access work write the postmortem of an organization incident", async () => {
    mockApi({
      ...routes({ projectId: null, number: 1 }),
      "GET /api/v1/permissions": () => json({ ...permissionsBody(null), incidentAccess: "work" }),
      "GET /api/v1/incidents/i1/postmortem": () => problem(404, "Not found"),
    });
    renderApp("/incidents/i1/postmortem");
    expect(await screen.findByRole("button", { name: "Write the postmortem" })).toBeInTheDocument();
  });

  it("does not ask a reader for the status page list and shows no error", async () => {
    const mock = mockApi({
      ...routes(
        {
          projectId: null,
          number: 1,
          statusPageIds: ["sp9"],
          postmortemStatus: "in_review",
          references: {
            monitors: [],
            projects: [],
            statusPages: [{ id: "sp9", name: "Public status" }],
          },
        },
        "viewer",
      ),
      "GET /api/v1/status-pages": () => problem(403, "Not allowed"),
    });
    renderApp("/incidents/i1");
    expect(await screen.findByText(/Published on Public status/)).toBeInTheDocument();
    expect(screen.getByText("Postmortem in review")).toBeInTheDocument();
    expect(screen.queryByText("Cannot load the status pages")).not.toBeInTheDocument();
    expect(
      mock.mock.calls.some((c) => String((c[0] as Request).url).includes("/status-pages")),
    ).toBe(false);
  });

  it("shows an organization incident's status page even when the person cannot list it", async () => {
    mockApi({
      ...routes({ projectId: null, number: 1, statusPageIds: ["sp-hidden"] }, "viewer"),
      "GET /api/v1/status-pages": () => json({ items: [] }),
    });
    renderApp("/incidents/i1");
    expect(
      await screen.findByText(/Published on 1 status page you cannot see/),
    ).toBeInTheDocument();
  });

  it("shows the summary as Markdown without rendering unsafe links or HTML", async () => {
    mockApi({
      ...routes({
        summary:
          "## Root cause\n\nRun `id` and read **www-data**.\n\n[bad](javascript:alert(1)) <img src=x>",
      }),
    });
    renderApp("/incidents/i1");
    expect(await screen.findByRole("heading", { name: "Root cause" })).toBeInTheDocument();
    expect(screen.getByText("www-data").tagName).toBe("STRONG");
    expect(screen.getByText("id").tagName).toBe("CODE");
    expect(document.querySelector('a[href^="javascript"]')).toBeNull();
    expect(document.querySelector("img")).toBeNull();
  });

  it("asks for an approval, shows who asked and lets a maintainer decide", async () => {
    const asked = {
      id: "ap1",
      kind: "incident",
      status: "pending",
      requestedFrom: "Legal team",
      note: "Customer data may be involved",
      requestedByName: "Ann",
      requestedAt: "2026-12-04T12:00:00Z",
      decisionNote: "",
    };
    const mock = mockApi({
      ...routes({ approvals: [], pendingApprovals: [] }),
      "POST /api/v1/incidents/i1/approvals": () =>
        json(incident({ approvals: [asked], pendingApprovals: ["incident"] } as never)),
      "POST /api/v1/incidents/i1/approvals/ap1/decision": () =>
        json(
          incident({
            approvals: [{ ...asked, status: "approved", decidedByName: "Bob" }],
            pendingApprovals: [],
          } as never),
        ),
    });
    renderApp("/incidents/i1");
    await userEvent.type(await screen.findByLabelText("Request came from"), "Legal team");
    await userEvent.type(screen.getByLabelText("What needs approving"), "Customer data");
    await userEvent.click(screen.getByRole("button", { name: "Ask for approval" }));
    expect(await screen.findByText("Asked by Ann for Legal team")).toBeInTheDocument();
    expect((await sent(mock, "POST", "/api/v1/incidents/i1/approvals"))[0]!.body).toEqual({
      kind: "incident",
      requestedFrom: "Legal team",
      note: "Customer data",
    });
    expect(screen.getAllByText("Needs approval").length).toBeGreaterThan(0);
    await userEvent.click(screen.getByRole("button", { name: "Approve" }));
    expect(await screen.findByText(/decided by Bob/)).toBeInTheDocument();
    expect(screen.queryByText("Needs approval")).not.toBeInTheDocument();
  });

  it("keeps the text typed before the template arrives", async () => {
    let answer = () => {};
    const arrived = new Promise<void>((resolve) => (answer = resolve));
    mockApi({
      ...routes({ status: "resolved", resolvedAt: "2026-12-04T12:00:00Z" }),
      "GET /api/v1/incidents/i1/postmortem": () => problem(404, "Not found"),
      "GET /api/v1/postmortem-template": async () => {
        await arrived;
        return json({ version: 1, bodyMd: "# Summary" });
      },
    });
    renderApp("/incidents/i1/postmortem");
    await userEvent.click(await screen.findByRole("button", { name: "Write the postmortem" }));
    const internal = await screen.findByLabelText("Internal postmortem");
    await userEvent.type(internal, "My text");
    answer();
    await waitFor(() =>
      expect(screen.getByRole("button", { name: "Insert template" })).toBeEnabled(),
    );
    expect(internal).toHaveValue("My text");
  });

  it("starts from the template, previews safely and creates it", async () => {
    const mock = mockApi({
      ...routes({ status: "resolved", resolvedAt: "2026-12-04T12:00:00Z" }),
      "GET /api/v1/incidents/i1/postmortem": () => problem(404, "Not found"),
      "PUT /api/v1/incidents/i1/postmortem": () => json(postmortem({ version: 1 })),
    });
    renderApp("/incidents/i1/postmortem");
    expect(await screen.findByText(/No postmortem yet/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Write the postmortem" }));
    const internal = await screen.findByLabelText("Internal postmortem");
    await waitFor(() => expect(internal).toHaveValue("# Summary\n\nWhat happened.\n"));

    await userEvent.click(screen.getByRole("button", { name: "Insert template" }));
    expect((internal as HTMLTextAreaElement).value.match(/# Summary/g)).toHaveLength(2);

    const unsafe = "<img src=x onerror=alert(1)> [click](javascript:alert(1)) **fine**";
    await userEvent.click(screen.getByLabelText("Public text"));
    await userEvent.paste(unsafe);
    await userEvent.click(
      within(
        screen.getByRole("radiogroup", { name: "Public text: write or preview" }),
      ).getByLabelText("Preview"),
    );
    const preview = screen.getByRole("region", { name: "Public text preview" });
    expect(preview.querySelector("img")).toBeNull();
    expect(within(preview).queryByRole("link")).not.toBeInTheDocument();
    expect(within(preview).getByText("fine").tagName).toBe("STRONG");
    expect(preview).toHaveTextContent("<img src=x onerror=alert(1)>");

    await userEvent.click(screen.getByRole("button", { name: "Create postmortem" }));
    expect(await screen.findByText("Postmortem saved")).toBeInTheDocument();
    const body = (await sent(mock, "PUT", "/api/v1/incidents/i1/postmortem"))[0]!.body as {
      version: number;
      publicBodyMd: string;
    };
    expect(body.version).toBe(0);
    expect(body.publicBodyMd).toBe(unsafe);
  });

  it("saves with the version the text started from and keeps the text on a conflict", async () => {
    let stored = postmortem();
    const mock = mockApi({
      ...routes(),
      "GET /api/v1/incidents/i1/postmortem": () => json(stored),
      "PUT /api/v1/incidents/i1/postmortem": async (r) => {
        const { version, bodyMd } = (await r.clone().json()) as { version: number; bodyMd: string };
        if (version !== stored.version) return incidentProblem(409, "incident-conflict");
        stored = postmortem({ bodyMd, version: version + 1 });
        return json(stored);
      },
    });
    const { queryClient } = renderApp("/incidents/i1/postmortem");
    const internal = await screen.findByLabelText("Internal postmortem");
    const save = screen.getByRole("button", { name: "Save postmortem" });
    const colleagueSaves = (bodyMd: string, version: number) => {
      stored = postmortem({ bodyMd, version });
      return act(() => queryClient.invalidateQueries({ queryKey: ["incidents", "i1"] }));
    };
    const versions = async () =>
      (await sent(mock, "PUT", "/api/v1/incidents/i1/postmortem")).map(
        (r) => (r.body as { version: number }).version,
      );

    // Without unsaved text the form follows the refetch.
    await colleagueSaves("Second text", 3);
    await waitFor(() => expect(internal).toHaveValue("Second text"));

    await userEvent.clear(internal);
    await userEvent.type(internal, "My text");
    await colleagueSaves("Colleague text", 4);
    await userEvent.click(save);
    expect(await screen.findByText(/Could not save the postmortem/)).toBeInTheDocument();
    expect(screen.getByText("This postmortem changed.")).toBeInTheDocument();
    expect(await versions()).toEqual([3]);
    expect(stored.bodyMd).toBe("Colleague text");
    expect(internal).toHaveValue("My text");

    await userEvent.click(screen.getByRole("button", { name: "Load the latest version" }));
    expect(internal).toHaveValue("Colleague text");
    expect(screen.queryByText("This postmortem changed.")).not.toBeInTheDocument();
    await userEvent.type(internal, " and mine");
    await userEvent.click(save);
    await waitFor(() => expect(stored.version).toBe(5));
    await waitFor(() => expect(save).toBeDisabled());
    await userEvent.type(internal, ", again");
    await userEvent.click(save);
    await waitFor(() => expect(stored.version).toBe(6));
    expect(await versions()).toEqual([3, 4, 5]);
  });

  it("says why it cannot be published yet and keeps an approved text read-only", async () => {
    mockApi({
      ...routes(),
      "GET /api/v1/incidents/i1/postmortem": () =>
        json(postmortem({ status: "approved", publicBodyMd: "" })),
    });
    renderApp("/incidents/i1/postmortem");
    expect(await screen.findByText(/is approved and cannot be edited/)).toBeInTheDocument();
    expect(screen.queryByLabelText("Internal postmortem")).not.toBeInTheDocument();
    const publish = screen.getByRole("button", { name: "Publish" });
    expect(publish).toHaveAttribute("aria-disabled", "true");
    expect(publish).toHaveAccessibleDescription("Publish: The incident must be resolved first.");
  });

  it("publishes after a confirmation and shows the server's rule message", async () => {
    let answer = () =>
      incidentProblem(409, "postmortem-rule", "The incident is no longer on a status page.");
    const mock = mockApi({
      ...routes({ status: "resolved", statusPageIds: ["sp1"] }),
      "GET /api/v1/incidents/i1/postmortem": () =>
        json(postmortem({ status: "approved", publicBodyMd: "We fixed it." })),
      "POST /api/v1/incidents/i1/postmortem/status": () => answer(),
    });
    renderApp("/incidents/i1/postmortem");
    await userEvent.click(await screen.findByRole("button", { name: "Publish" }));
    let dialog = screen.getByRole("dialog", { name: "Publish the postmortem?" });
    expect(dialog).toHaveTextContent("The public text becomes public at once");
    await userEvent.click(within(dialog).getByRole("button", { name: "Publish" }));
    expect(
      await screen.findByText(
        "Could not change the postmortem. The incident is no longer on a status page.",
      ),
    ).toBeInTheDocument();

    answer = () =>
      json(postmortem({ status: "published", publicBodyMd: "We fixed it.", version: 3 }));
    await userEvent.click(screen.getByRole("button", { name: "Publish" }));
    dialog = screen.getByRole("dialog", { name: "Publish the postmortem?" });
    await userEvent.click(within(dialog).getByRole("button", { name: "Publish" }));
    expect(await screen.findByText("Postmortem published")).toBeInTheDocument();
    expect(
      (await sent(mock, "POST", "/api/v1/incidents/i1/postmortem/status")).at(-1)!.body,
    ).toEqual({ status: "published", version: 2 });
  });

  it("lets a member send a draft to review but not approve it", async () => {
    mockApi({
      ...routes({}, "member"),
      "GET /api/v1/incidents/i1/postmortem": () => json(postmortem({ status: "in_review" })),
    });
    renderApp("/incidents/i1/postmortem");
    expect(await screen.findByRole("button", { name: "Back to draft" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Approve" })).not.toBeInTheDocument();
    expect(
      screen.getByText("Maintainers and owners approve and publish postmortems."),
    ).toBeVisible();
  });

  it("shows a viewer the postmortem without editing", async () => {
    mockApi({
      ...routes({}, "viewer"),
      "GET /api/v1/incidents/i1/postmortem": () => problem(404, "Not found"),
    });
    renderApp("/incidents/i1/postmortem");
    expect(
      await screen.findByText("Members, maintainers and owners can write postmortems."),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Write the postmortem" })).not.toBeInTheDocument();
  });
});

describe("security deadlines", () => {
  const security = { source: "security" as const, visibility: "restricted" as const };

  it("counts down, states what Proreta does not do and marks one done", async () => {
    const mock = mockApi({
      ...routes({ ...security, awareAt: "2026-12-04T08:00:00Z" }),
      "GET /api/v1/incidents/i1/deadlines": () =>
        json({
          items: [
            deadline(),
            deadline({
              id: "d2",
              label: "Tell the customer",
              preset: "custom",
              dueAt: new Date(Date.now() - 2 * 3_600_000).toISOString(),
            }),
            deadline({ id: "d3", label: "GDPR", doneAt: "2026-12-04T12:00:00Z", doneBy: "u2" }),
          ],
        }),
      "POST /api/v1/incidents/i1/deadlines/d1/complete": () =>
        json(deadline({ doneAt: new Date().toISOString(), doneBy: "u1" })),
    });
    renderApp("/incidents/i1/security");
    expect(await screen.findByText(DEADLINE_DISCLAIMER)).toBeInTheDocument();
    expect(screen.getByText(/Due in 3 h 59 min|Due in 4 h/)).toBeInTheDocument();
    expect(screen.getByText(/Overdue by (1 h 59 min|2 h)/)).toBeInTheDocument();
    expect(screen.getByText("Done")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Mark GDPR done" })).not.toBeInTheDocument();

    await userEvent.click(
      screen.getByRole("button", { name: "Mark NIS2 early warning (24 h) done" }),
    );
    expect(await screen.findByText("NIS2 early warning (24 h) done")).toBeInTheDocument();
    expect(await sent(mock, "POST", "/api/v1/incidents/i1/deadlines/d1/complete")).toHaveLength(1);
  });

  it("records a preset and checks a custom deadline", async () => {
    const mock = mockApi({
      ...routes({ ...security, awareAt: "2026-12-04T08:00:00Z" }),
      "GET /api/v1/incidents/i1/deadlines": () => json({ items: [] }),
      "POST /api/v1/incidents/i1/deadlines": () => json(deadline(), 201),
    });
    renderApp("/incidents/i1/security");
    expect(await screen.findByText("No deadlines recorded.")).toBeInTheDocument();
    const form = screen.getByRole("form", { name: "Record a deadline" });
    await userEvent.selectOptions(within(form).getByLabelText("Deadline"), "custom");
    await userEvent.click(within(form).getByRole("button", { name: "Record deadline" }));
    expect(within(form).getByLabelText("Name")).toHaveAccessibleDescription("Name the deadline.");
    expect(within(form).getByLabelText("Due")).toHaveAccessibleDescription(
      "Enter the date and time it is due.",
    );

    await userEvent.selectOptions(within(form).getByLabelText("Deadline"), "gdpr_72h");
    await userEvent.click(within(form).getByRole("button", { name: "Record deadline" }));
    expect(await screen.findByText("NIS2 early warning (24 h) recorded")).toBeInTheDocument();
    expect((await sent(mock, "POST", "/api/v1/incidents/i1/deadlines"))[0]!.body).toEqual({
      preset: "gdpr_72h",
    });
  });

  it("shows no Security section on other incidents", async () => {
    mockApi(routes());
    renderApp("/incidents/i1/security");
    expect(
      await screen.findByText("Only security incidents have reporting deadlines."),
    ).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Security" })).not.toBeInTheDocument();
  });
});

describe("security findings register", () => {
  const register = (role = "owner") => ({
    ...base(role),
    "GET /api/v1/security-findings": () =>
      json({
        items: [
          finding(),
          finding({
            id: "sf2",
            number: 7,
            severity: "critical",
            incidentId: "i1",
            cvssVector: null,
            cvssScore: null,
          }),
        ],
        nextCursor: null,
      }),
    "GET /api/v1/projects/p1/incidents": () =>
      json({ items: [incident({ source: "security" })], nextCursor: null }),
    "GET /api/v1/security-finding-stats": () =>
      json({
        total: 9,
        open: 5,
        overdue: 2,
        unassigned: 3,
        fixedLast30Days: 4,
        openBySeverity: { critical: 1, high: 2, medium: 1, low: 1, info: 0 },
        oldestOpenSeconds: 864000,
      }),
  });

  it("has a Security findings menu entry and shows an incident's linked findings", async () => {
    const urls: string[] = [];
    mockApi({
      ...register(),
      ...routes(),
      "GET /api/v1/security-findings": (req) => {
        urls.push(req.url);
        return json({
          items: [finding({ title: "Leaked key", incidentId: "i1" })],
          nextCursor: null,
        });
      },
    });
    renderApp("/incidents/i1");
    const panel = (await screen.findByRole("heading", { name: "Linked findings" })).closest(
      "section",
    )!;
    expect(await within(panel).findByText("Leaked key")).toBeInTheDocument();
    expect(new URL(urls[0]!).searchParams.get("incidentId")).toBe("i1");
    expect(screen.getAllByRole("link", { name: "Security findings" })[0]).toHaveAttribute(
      "href",
      "/security-findings",
    );
  });

  it("shows the menu entry without security.read only when a finding is visible to the person", async () => {
    const items = [finding({ assigneeUserId: "u1" })];
    mockApi({
      ...register("member"),
      ...routes(),
      "GET /api/v1/security-findings": () => json({ items, nextCursor: null }),
    });
    renderApp("/incidents/i1");
    expect((await screen.findAllByRole("link", { name: "Security findings" }))[0]).toHaveAttribute(
      "href",
      "/security-findings",
    );
  });

  it("links an unlinked finding to the incident and takes one off", async () => {
    let linked = [finding({ id: "sf2", number: 7, title: "Leaked key", incidentId: "i1" })];
    const free = finding({ id: "sf1", title: "Weak TLS", incidentId: null });
    const mock = mockApi({
      ...routes(),
      "GET /api/v1/security-findings": (req) =>
        new URL(req.url).searchParams.get("incidentId")
          ? json({ items: linked, nextCursor: null })
          : json({ items: [...linked, free], nextCursor: null }),
      "PATCH /api/v1/security-findings/sf1": () => {
        linked = [...linked, { ...free, incidentId: "i1" }];
        return json({ ...free, incidentId: "i1" });
      },
      "PATCH /api/v1/security-findings/sf2": () => json(finding({ id: "sf2", incidentId: null })),
    });
    renderApp("/incidents/i1");
    const panel = (await screen.findByRole("heading", { name: "Linked findings" })).closest(
      "section",
    )!;
    expect(await within(panel).findByText("Leaked key")).toBeInTheDocument();
    // Only a finding that is linked to nothing can be picked.
    const picker = await within(panel).findByRole("combobox", { name: "Link a finding" });
    expect(
      within(picker)
        .getAllByRole("option")
        .map((o) => o.textContent),
    ).toEqual(["Link a finding…", "FND-6 Weak TLS"]);
    await userEvent.selectOptions(picker, "sf1");
    await userEvent.click(within(panel).getByRole("button", { name: "Link" }));
    expect((await sent(mock, "PATCH", "/api/v1/security-findings/sf1"))[0]!.body).toEqual({
      version: 2,
      incidentId: "i1",
    });
    await userEvent.click(within(panel).getByRole("button", { name: "Take off Leaked key" }));
    expect((await sent(mock, "PATCH", "/api/v1/security-findings/sf2"))[0]!.body).toEqual({
      version: 2,
      clear: ["incidentId"],
    });
  });

  it("links a finding of the organization to an organization incident", async () => {
    const free = finding({ id: "sf9", number: 3, title: "Shared secret", projectId: null });
    const mock = mockApi({
      ...routes({ projectId: null, number: 1 }),
      "GET /api/v1/security-findings": (req) =>
        new URL(req.url).searchParams.get("incidentId")
          ? json({ items: [], nextCursor: null })
          : json({ items: [free], nextCursor: null }),
      "PATCH /api/v1/security-findings/sf9": () => json({ ...free, incidentId: "i1" }),
    });
    renderApp("/incidents/i1");
    const panel = (await screen.findByRole("heading", { name: "Linked findings" })).closest(
      "section",
    )!;
    await userEvent.selectOptions(
      await within(panel).findByRole("combobox", { name: "Link a finding" }),
      "sf9",
    );
    await userEvent.click(within(panel).getByRole("button", { name: "Link" }));
    expect((await sent(mock, "PATCH", "/api/v1/security-findings/sf9"))[0]!.body).toEqual({
      version: 2,
      incidentId: "i1",
    });
  });

  it("lists findings with their severity, CVSS reference and linked incident", async () => {
    mockApi(register());
    renderApp("/security-findings");
    const row = await screen.findByRole("row", { name: /FND-6/ });
    expect(row).toHaveTextContent("TLS 1.0 still accepted");
    expect(row).toHaveTextContent("3.7");
    expect(row).toHaveTextContent("Triaged");
    const critical = screen.getByRole("row", { name: /FND-7/ });
    expect(critical).toHaveTextContent("Critical");
    expect(within(critical).getByRole("link", { name: "Linked incident" })).toHaveAttribute(
      "href",
      "/incidents/i1",
    );
  });

  it("adds a finding of the whole organization without a project", async () => {
    const mock = mockApi({
      ...register(),
      "POST /api/v1/security-findings": () =>
        json(finding({ id: "sf4", number: 1, projectId: null }), 201),
    });
    renderApp("/security-findings");
    await userEvent.click(await screen.findByRole("button", { name: "Add finding" }));
    const form = screen.getByRole("form", { name: "Add a finding" });
    await userEvent.selectOptions(within(form).getByLabelText("Project"), "Whole organization");
    await userEvent.type(within(form).getByLabelText("Title"), "Leaked key");
    await userEvent.click(within(form).getByRole("button", { name: "Add finding" }));
    expect(await screen.findByText("FND-1 added")).toBeInTheDocument();
    expect((await sent(mock, "POST", "/api/v1/security-findings"))[0]!.body).toEqual({
      title: "Leaked key",
      severity: "medium",
      status: "open",
    });
  });

  it("validates the CVSS data and adds a finding linked to an incident", async () => {
    const mock = mockApi({
      ...register(),
      "POST /api/v1/security-findings": () => json(finding({ id: "sf3", number: 8 }), 201),
    });
    renderApp("/security-findings");
    await userEvent.click(await screen.findByRole("button", { name: "Add finding" }));
    const form = screen.getByRole("form", { name: "Add a finding" });
    expect(within(form).getByLabelText("Title")).toHaveFocus();
    await userEvent.type(within(form).getByLabelText("Title"), "Open redirect");
    await userEvent.type(within(form).getByLabelText("CVSS vector (optional)"), "AV:N");
    await userEvent.type(within(form).getByLabelText("CVSS score (optional)"), "10.5");
    await userEvent.click(within(form).getByRole("button", { name: "Add finding" }));
    expect(within(form).getByLabelText("CVSS vector (optional)")).toHaveAccessibleDescription(
      /Use the form CVSS:3.1/,
    );
    expect(within(form).getByLabelText("CVSS score (optional)")).toHaveAccessibleDescription(
      /Enter 0.0 to 10.0/,
    );

    await userEvent.clear(within(form).getByLabelText("CVSS vector (optional)"));
    await userEvent.type(
      within(form).getByLabelText("CVSS vector (optional)"),
      "CVSS:3.1/AV:N/AC:L/PR:N/UI:R/S:U/C:L/I:L/A:N",
    );
    await userEvent.clear(within(form).getByLabelText("CVSS score (optional)"));
    await userEvent.type(within(form).getByLabelText("CVSS score (optional)"), "5.4");
    await userEvent.selectOptions(
      await within(form).findByRole("combobox", { name: "Linked incident (optional)" }),
      "i1",
    );
    await userEvent.click(within(form).getByRole("button", { name: "Add finding" }));
    expect(await screen.findByText("FND-8 added")).toBeInTheDocument();
    expect((await sent(mock, "POST", "/api/v1/security-findings"))[0]!.body).toEqual({
      projectId: "p1",
      title: "Open redirect",
      severity: "medium",
      status: "open",
      cvssVector: "CVSS:3.1/AV:N/AC:L/PR:N/UI:R/S:U/C:L/I:L/A:N",
      cvssScore: 5.4,
      incidentId: "i1",
    });
  });

  it("edits a finding, clears an emptied field and reports a conflict", async () => {
    let answer = () => incidentProblem(409, "incident-conflict");
    const mock = mockApi({
      ...register(),
      "PATCH /api/v1/security-findings/sf1": () => answer(),
    });
    renderApp("/security-findings");
    await userEvent.click(await screen.findByRole("button", { name: "Edit FND-6" }));
    const form = screen.getByRole("form", { name: "Edit FND-6" });
    await userEvent.clear(within(form).getByLabelText("Component (optional)"));
    await userEvent.selectOptions(within(form).getByLabelText("Status"), "fixed");
    await userEvent.click(within(form).getByRole("button", { name: "Save finding" }));
    expect(await within(form).findByText("This finding changed.")).toBeInTheDocument();

    answer = () => json(finding({ status: "fixed", component: null }));
    await userEvent.click(within(form).getByRole("button", { name: "Save finding" }));
    expect(await screen.findByText("FND-6 saved")).toBeInTheDocument();
    expect((await sent(mock, "PATCH", "/api/v1/security-findings/sf1")).at(-1)!.body).toEqual({
      version: 2,
      status: "fixed",
      clear: ["component"],
    });
  });

  it("starts the form again when another finding is edited", async () => {
    mockApi({
      ...register(),
      "GET /api/v1/incident-people": () => json({ items: [{ userId: "u2", name: "Bob" }] }),
      "GET /api/v1/security-findings": () =>
        json({
          items: [
            finding({ assigneeUserId: "u9" }),
            finding({ id: "sf2", number: 7, title: "Leaked key" }),
          ],
          nextCursor: null,
        }),
    });
    renderApp("/security-findings");
    // Somebody with a project role only is not in the organization's list, but has not left.
    const row = await screen.findByRole("row", { name: /FND-6/ });
    expect(await within(row).findByText("Assigned")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Edit FND-6" }));
    await userEvent.click(screen.getByRole("button", { name: "Edit FND-7" }));
    const form = screen.getByRole("form", { name: "Edit FND-7" });
    expect(within(form).getByLabelText("Title")).toHaveValue("Leaked key");
  });

  it("shows the figures above the register and due, overdue and age in its rows", async () => {
    mockApi({
      ...register(),
      "GET /api/v1/security-findings": () =>
        json({
          items: [finding({ dueOn: "2020-01-01", createdAt: "2020-01-01T00:00:00Z" })],
          nextCursor: null,
        }),
    });
    renderApp("/security-findings");
    const strip = await screen.findByRole("region", { name: "Findings at a glance" });
    expect(within(strip).getByText("Overdue").closest("div")).toHaveTextContent("2");
    expect(within(strip).getByText("Critical and high").closest("div")).toHaveTextContent("3");
    expect(within(strip).getByText("Nobody responsible").closest("div")).toHaveTextContent("3");
    const row = await screen.findByRole("row", { name: /FND-6/ });
    expect(within(row).getByText("Overdue")).toBeInTheDocument();
    expect(within(row).getByRole("link", { name: "TLS 1.0 still accepted" })).toHaveAttribute(
      "href",
      "/security-findings/sf1",
    );
  });

  it("lists and adds follow-ups of a finding, and counts them in the register", async () => {
    let items = [followup({ id: "f9", incidentId: null, findingId: "sf1", title: "Patch it" })];
    const mock = mockApi({
      ...register(),
      "GET /api/v1/security-findings": () =>
        json({
          items: [finding({ openFollowups: 2, overdueFollowups: 1 })],
          nextCursor: null,
        }),
      "GET /api/v1/security-findings/sf1": () => json(finding()),
      "GET /api/v1/security-findings/sf1/followups": () => json({ items }),
      "POST /api/v1/security-findings/sf1/followups": () => {
        items = [
          ...items,
          followup({ id: "f10", incidentId: null, findingId: "sf1", title: "Rotate keys" }),
        ];
        return json(items[1]!, 201);
      },
    });
    const { unmount } = renderApp("/security-findings");
    const row = await screen.findByRole("row", { name: /FND-6/ });
    expect(within(row).getByText("2 open")).toBeInTheDocument();
    expect(within(row).getByText("1 overdue")).toBeInTheDocument();
    unmount();

    renderApp("/security-findings/sf1");
    expect(await screen.findByText("Patch it")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Add follow-up" }));
    await userEvent.type(screen.getByLabelText("What needs doing"), "Rotate keys");
    await userEvent.click(screen.getByRole("button", { name: "Add follow-up", hidden: false }));
    expect(await screen.findByText("Rotate keys")).toBeInTheDocument();
    expect((await sent(mock, "POST", "/api/v1/security-findings/sf1/followups"))[0]!.body).toEqual({
      title: "Rotate keys",
    });
  });

  it("deletes a follow-up of a finding after a confirmation", async () => {
    let items = [followup({ id: "f9", incidentId: null, findingId: "sf1", title: "Patch it" })];
    const mock = mockApi({
      ...register(),
      "GET /api/v1/security-findings/sf1": () => json(finding()),
      "GET /api/v1/security-findings/sf1/followups": () => json({ items }),
      "DELETE /api/v1/security-findings/sf1/followups/f9": () => {
        items = [];
        return new Response(null, { status: 204 });
      },
    });
    renderApp("/security-findings/sf1");
    await userEvent.click(await screen.findByRole("button", { name: "Delete Patch it" }));
    const dialog = screen.getByRole("dialog", { name: "Delete this follow-up?" });
    await userEvent.click(within(dialog).getByRole("button", { name: "Delete" }));
    expect(await screen.findByText("No follow-ups.")).toBeInTheDocument();
    expect(await sent(mock, "DELETE", "/api/v1/security-findings/sf1/followups/f9")).toHaveLength(
      1,
    );
  });

  it("opens a finding in full and edits it from there", async () => {
    const mock = mockApi({
      ...register(),
      "GET /api/v1/security-findings/sf1": () =>
        json(finding({ description: "Seen on the legacy webhook host.", incidentId: "i1" })),
      "GET /api/v1/incidents/i1": () => json(incident({ source: "security" })),
      "PATCH /api/v1/security-findings/sf1": () => json(finding({ status: "fixed" })),
    });
    renderApp("/security-findings/sf1");
    expect(await screen.findByRole("heading", { level: 1 })).toHaveTextContent(
      "TLS 1.0 still accepted",
    );
    expect(screen.getByText("Seen on the legacy webhook host.")).toBeInTheDocument();
    expect(await screen.findByRole("link", { name: /Card payments/ })).toHaveAttribute(
      "href",
      "/incidents/i1",
    );
    await userEvent.click(screen.getByRole("button", { name: "Edit finding" }));
    const form = screen.getByRole("form", { name: "Edit FND-6" });
    await userEvent.selectOptions(within(form).getByLabelText("Status"), "fixed");
    await userEvent.click(within(form).getByRole("button", { name: "Save finding" }));
    expect(await screen.findByText("FND-6 saved")).toBeInTheDocument();
    expect((await sent(mock, "PATCH", "/api/v1/security-findings/sf1")).at(-1)!.body).toEqual({
      version: 2,
      status: "fixed",
    });
  });

  it("does not overwrite a finding that changed while the form was open", async () => {
    let stored = finding({ description: "First" });
    const mock = mockApi({
      ...register(),
      "GET /api/v1/security-findings/sf1": () => json(stored),
      "PATCH /api/v1/security-findings/sf1": () => incidentProblem(409, "incident-conflict"),
    });
    const { queryClient } = renderApp("/security-findings/sf1");
    await userEvent.click(await screen.findByRole("button", { name: "Edit finding" }));
    const form = screen.getByRole("form", { name: "Edit FND-6" });
    const title = within(form).getByLabelText("Title");
    await userEvent.type(title, "!");
    stored = finding({ description: "Colleague text", version: 3 });
    await act(() => queryClient.invalidateQueries({ queryKey: ["security-findings"] }));
    expect(await screen.findByText("Colleague text")).toBeInTheDocument();
    await userEvent.click(within(form).getByRole("button", { name: "Save finding" }));
    expect(await within(form).findByText("This finding changed.")).toBeInTheDocument();
    expect((await sent(mock, "PATCH", "/api/v1/security-findings/sf1"))[0]!.body).toEqual({
      version: 2,
      title: "TLS 1.0 still accepted!",
    });
    expect(title).toHaveValue("TLS 1.0 still accepted!");
  });

  describe("moving a finding", () => {
    const twoProjects = (role = "owner") => ({
      ...register(role),
      "GET /api/v1/projects": () =>
        json({
          items: [
            projectOf(role),
            { ...projectOf(role), id: "p2", name: "Core", slug: "core", isDefault: false },
          ],
        }),
      "GET /api/v1/security-findings/sf1": () => json(finding()),
    });

    it("moves a finding to another project", async () => {
      const mock = mockApi({
        ...twoProjects(),
        "POST /api/v1/security-findings/sf1/move": () =>
          json(finding({ projectId: "p2", number: 1, version: 3 })),
      });
      renderApp("/security-findings/sf1");
      await userEvent.click(await screen.findByRole("button", { name: "Move…" }));
      const dialog = screen.getByRole("dialog", { name: "Move this finding?" });
      const choose = within(dialog).getByLabelText("Move to");
      expect(within(choose).queryByRole("option", { name: "Payments" })).not.toBeInTheDocument();
      await userEvent.selectOptions(choose, "p2");
      expect(dialog).toHaveTextContent("next number of the new project");
      await userEvent.click(within(dialog).getByRole("button", { name: "Move" }));
      expect(await screen.findByText("Finding moved, now FND-1")).toBeInTheDocument();
      expect((await sent(mock, "POST", "/api/v1/security-findings/sf1/move"))[0]!.body).toEqual({
        projectId: "p2",
        version: 2,
      });
    });

    it("moves a finding to the organization and shows what blocks it", async () => {
      const mock = mockApi({
        ...twoProjects(),
        "POST /api/v1/security-findings/sf1/move": () =>
          problem(422, "Invalid", {
            fieldErrors: [
              { field: "incidentId", message: "may not link this incident" },
              {
                field: "assigneeUserId",
                message: "may not change security findings in the project",
              },
            ],
          }),
      });
      renderApp("/security-findings/sf1");
      await userEvent.click(await screen.findByRole("button", { name: "Move…" }));
      const dialog = screen.getByRole("dialog", { name: "Move this finding?" });
      await userEvent.selectOptions(within(dialog).getByLabelText("Move to"), "Whole organization");
      await userEvent.click(within(dialog).getByRole("button", { name: "Move" }));
      expect(
        await within(dialog).findByText("Linked incident: may not link this incident"),
      ).toBeInTheDocument();
      expect(
        within(dialog).getByText("Responsible: may not change security findings in the project"),
      ).toBeInTheDocument();
      expect((await sent(mock, "POST", "/api/v1/security-findings/sf1/move"))[0]!.body).toEqual({
        organization: true,
        version: 2,
      });
    });

    it("offers no move when there is nowhere to go", async () => {
      // A project maintainer of the only project, without organization security rights, may edit it.
      mockApi({
        ...register("member"),
        "GET /api/v1/projects": () => json({ items: [projectOf("maintainer")] }),
        "GET /api/v1/security-findings/sf1": () => json(finding()),
      });
      renderApp("/security-findings/sf1");
      await screen.findByRole("button", { name: "Edit finding" });
      expect(screen.queryByRole("button", { name: "Move…" })).not.toBeInTheDocument();
    });

    it("offers no move to a member", async () => {
      mockApi(twoProjects("member"));
      renderApp("/security-findings/sf1");
      await screen.findByRole("heading", { level: 1 });
      expect(screen.queryByRole("button", { name: "Move…" })).not.toBeInTheDocument();
    });
  });

  it("says when a finding does not exist", async () => {
    mockApi({
      ...register(),
      "GET /api/v1/security-findings/nope": () => incidentProblem(404, "not-found"),
    });
    renderApp("/security-findings/nope");
    expect(await screen.findByRole("heading", { name: "Finding not found" })).toBeInTheDocument();
  });

  it("names the responsible person of a finding and lets it be changed or cleared", async () => {
    const members = {
      "GET /api/v1/incident-people": () => json({ items: [{ userId: "u2", name: "Bob" }] }),
      "GET /api/v1/projects/p1/members": () =>
        json({ items: [{ userId: "u2", login: "bob@example.com", displayName: "Bob" }] }),
    };
    const mock = mockApi({
      ...register(),
      ...members,
      "GET /api/v1/security-findings": () =>
        json({ items: [finding({ assigneeUserId: "u2" })], nextCursor: null }),
      "PATCH /api/v1/security-findings/sf1": () => json(finding({ assigneeUserId: null })),
    });
    renderApp("/security-findings");
    const row = await screen.findByRole("row", { name: /FND-6/ });
    expect(await within(row).findByText("Bob")).toBeInTheDocument();
    await userEvent.click(within(row).getByRole("button", { name: "Edit FND-6" }));
    const form = screen.getByRole("form", { name: "Edit FND-6" });
    const select = within(form).getByLabelText("Responsible (optional)");
    await waitFor(() => expect(select).toHaveValue("u2"));
    await userEvent.selectOptions(select, "");
    await userEvent.click(within(form).getByRole("button", { name: "Save finding" }));
    expect(await screen.findByText("FND-6 saved")).toBeInTheDocument();
    expect((await sent(mock, "PATCH", "/api/v1/security-findings/sf1")).at(-1)!.body).toEqual({
      version: 2,
      clear: ["assigneeUserId"],
    });
  });

  it("offers only people who may change findings as the responsible person of a project finding", async () => {
    mockApi({
      ...register(),
      "GET /api/v1/projects/p1/members": () =>
        json({
          items: [
            {
              userId: "u2",
              login: "bob@example.com",
              displayName: "Bob",
              effectiveRole: "maintainer",
            },
            { userId: "u3", login: "cy@example.com", displayName: "Cy", effectiveRole: "member" },
            { userId: "u4", login: "di@example.com", displayName: "Di", effectiveRole: "viewer" },
          ],
        }),
      "GET /api/v1/security-findings": () =>
        json({ items: [finding({ assigneeUserId: null })], nextCursor: null }),
    });
    renderApp("/security-findings");
    const row = await screen.findByRole("row", { name: /FND-6/ });
    await userEvent.click(within(row).getByRole("button", { name: "Edit FND-6" }));
    const select = within(screen.getByRole("form", { name: "Edit FND-6" })).getByLabelText(
      "Responsible (optional)",
    );
    await waitFor(() =>
      expect(within(select).getByRole("option", { name: "Bob" })).toBeInTheDocument(),
    );
    expect(within(select).queryByRole("option", { name: "Cy" })).not.toBeInTheDocument();
    expect(within(select).queryByRole("option", { name: "Di" })).not.toBeInTheDocument();
  });

  it("starts a new finding's description from the finding template", async () => {
    mockApi({
      ...register(),
      "GET /api/v1/security-findings": () => json({ items: [], nextCursor: null }),
      "GET /api/v1/finding-template": () =>
        json({ bodyMd: "## Summary\n\nWhat it is", custom: false }),
    });
    renderApp("/security-findings");
    await userEvent.click(await screen.findByRole("button", { name: "Add finding" }));
    const form = screen.getByRole("form", { name: "Add a finding" });
    await waitFor(() =>
      expect(within(form).getByLabelText("Description (optional)")).toHaveValue(
        "## Summary\n\nWhat it is",
      ),
    );
  });

  it("writes and shows a finding description as Markdown", async () => {
    mockApi({
      ...register(),
      "GET /api/v1/security-findings/sf1": () =>
        json(finding({ description: "## Root cause\n\nRun `id`.\n\n[x](javascript:alert(1))" })),
    });
    renderApp("/security-findings/sf1");
    expect(await screen.findByRole("heading", { name: "Root cause" })).toBeInTheDocument();
    expect(screen.getByText("id").tagName).toBe("CODE");
    expect(document.querySelector('a[href^="javascript"]')).toBeNull();
  });

  it("shows an empty register and no editing to people without security.manage", async () => {
    mockApi({
      ...base("member"),
      "GET /api/v1/security-findings": () => json({ items: [], nextCursor: null }),
    });
    renderApp("/security-findings");
    expect(await screen.findByText("No findings recorded.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Add finding" })).not.toBeInTheDocument();
  });
});

describe("channels and incidents", () => {
  it("sends incident events and the restricted switch", async () => {
    const mock = mockApi({
      ...base(),
      "GET /api/v1/channels": () => json({ items: [] }),
      "POST /api/v1/channels": () =>
        json(
          {
            id: "c1",
            projectId: "p1",
            name: "#sec",
            type: "slack_webhook",
            configHidden: false,
            allowRestricted: true,
            events: ["incident_opened"],
            mention: [],
            reminderMinutes: 0,
            status: "active",
            createdAt: "2026-12-01T00:00:00Z",
            updatedAt: "2026-12-01T00:00:00Z",
          },
          201,
        ),
    });
    renderApp("/channels");
    await userEvent.click(await screen.findByRole("button", { name: "Add channel" }));
    await userEvent.type(screen.getByLabelText("Name"), "#sec");
    await userEvent.type(
      screen.getByLabelText("Slack webhook URL"),
      "https://hooks.slack.com/services/T0/B0/x",
    );
    await userEvent.click(screen.getByLabelText("Down"));
    await userEvent.click(screen.getByLabelText("Recovered"));
    await userEvent.click(screen.getByLabelText("TLS certificate expiring"));
    await userEvent.click(screen.getByLabelText("Incident opened"));
    const restricted = screen.getByLabelText("Also send restricted security incidents");
    expect(restricted).not.toBeChecked();
    await userEvent.click(restricted);
    await userEvent.click(screen.getByRole("button", { name: "Add channel" }));
    await waitFor(async () => expect(await sent(mock, "POST", "/api/v1/channels")).toHaveLength(1));
    expect((await sent(mock, "POST", "/api/v1/channels"))[0]!.body).toMatchObject({
      events: ["incident_opened"],
      allowRestricted: true,
    });
  });
});
