import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { AdminAuditEntry } from "../api/endpoints";
import { json, mockApi, problem, renderApp, session } from "../test/utils";

const asAdmin = {
  "GET /api/v1/auth/me": () =>
    json({ ...session, user: { ...session.user, isPlatformAdmin: true } }),
};
const ORG = "0192b9c4-7c5e-7000-8000-00000000000a";
const USER = "0192b9c4-7c5e-7000-8000-0000000000a1";

const entry = (over: Partial<AdminAuditEntry> = {}): AdminAuditEntry => ({
  id: "a-1",
  createdAt: "2025-10-20T14:02:31Z",
  organizationId: ORG,
  organizationSlug: "t-alpha",
  organizationName: "Alpha Corp",
  actorUserId: USER,
  actorLogin: "alice@alpha.example",
  actorDisplayName: "Alice",
  actorDeleted: false,
  action: "monitor.updated",
  entityType: "monitor",
  entityId: "m-1",
  ip: "203.0.113.7",
  metadata: { fields: ["url"] },
  ...over,
});

/** Serves the audit log and keeps the query of every request. */
function serve(answer: (query: URLSearchParams) => Response) {
  const seen: URLSearchParams[] = [];
  mockApi({
    ...asAdmin,
    "GET /api/v1/admin/audit-log": (req: Request) => {
      const query = new URL(req.url).searchParams;
      seen.push(query);
      return answer(query);
    },
  });
  return seen;
}

const page = (items: AdminAuditEntry[], nextCursor: string | null = null) =>
  json({ items, nextCursor });

describe("admin audit log", () => {
  it("is only for the platform admin", async () => {
    mockApi({ "GET /api/v1/auth/me": () => json(session) });
    renderApp("/admin/audit-log");
    expect(await screen.findByRole("heading", { name: "Page not found" })).toBeInTheDocument();
  });

  it("shows who did what, where and with which details, as text", async () => {
    serve(() =>
      page([
        entry({ metadata: { reason: "<img src=x onerror=alert(1)>" } }),
        entry({
          id: "a-2",
          actorLogin: null,
          actorDisplayName: null,
          actorDeleted: true,
          metadata: {},
        }),
        entry({
          id: "a-3",
          actorUserId: null,
          actorLogin: null,
          actorDisplayName: null,
          action: "auth.login_failed",
          entityId: null,
          ip: null,
        }),
      ]),
    );
    renderApp("/admin/audit-log");
    const rows = within(await screen.findByRole("table"))
      .getAllByRole("row")
      .slice(1);
    const first = within(rows[0]!);
    expect(first.getByText(/2025/)).toHaveAttribute("datetime", "2025-10-20T14:02:31Z");
    expect(first.getByText("monitor.updated")).toBeInTheDocument();
    expect(first.getByText("monitor m-1")).toBeInTheDocument();
    expect(first.getByText("203.0.113.7")).toBeInTheDocument();
    expect(first.getByRole("link", { name: "alice@alpha.example" })).toHaveAttribute(
      "href",
      `/admin/users/${USER}`,
    );
    expect(first.getByRole("link", { name: "Alpha Corp" })).toHaveAttribute(
      "href",
      `/admin/organizations/${ORG}`,
    );
    expect(first.getByText('{"reason":"<img src=x onerror=alert(1)>"}')).toBeInTheDocument();
    expect(document.querySelector("img")).toBeNull();
    expect(within(rows[1]!).getByRole("link", { name: "Deleted account" })).toBeInTheDocument();
    expect(within(rows[2]!).getByText("No signed-in user")).toBeInTheDocument();
  });

  it("sends every filter, keeps them in the form and clears them", async () => {
    const seen = serve(() => page([entry()]));
    renderApp("/admin/audit-log");
    await screen.findByRole("table");
    expect([...seen[0]!.keys()]).toEqual(["limit"]);

    const type = (label: string, text: string) =>
      userEvent.type(screen.getByLabelText(label), text);
    await type("Action", " admin. ");
    await type("Entity type", "plan");
    await type("Entity id", "gold");
    await type("Actor (user id)", USER);
    await type("Organization id", ORG);
    await type("From", "2025-10-01T08:00");
    await type("Before", "2025-11-01T09:30");
    expect(seen).toHaveLength(1);
    await userEvent.click(screen.getByRole("button", { name: "Apply filters" }));
    await waitFor(() => expect(seen).toHaveLength(2));
    expect(Object.fromEntries(seen[1]!)).toEqual({
      action: "admin.",
      entityType: "plan",
      entityId: "gold",
      actorUserId: USER,
      organizationId: ORG,
      from: new Date("2025-10-01T08:00").toISOString(),
      to: new Date("2025-11-01T09:30").toISOString(),
      limit: "50",
    });
    expect(screen.getByLabelText("Action")).toHaveValue("admin.");

    await userEvent.click(screen.getByRole("button", { name: "Clear" }));
    expect(screen.getByLabelText("Action")).toHaveValue("");
    expect(await screen.findByRole("table")).toBeInTheDocument();
  });

  it("takes the filters from the URL", async () => {
    const seen = serve(() => page([]));
    renderApp(`/admin/audit-log?organizationId=${ORG}`);
    expect(await screen.findByText("No audit rows match these filters.")).toBeInTheDocument();
    expect(seen[0]!.get("organizationId")).toBe(ORG);
    expect(screen.getByLabelText("Organization id")).toHaveValue(ORG);
  });

  it("shows the time of a link in the form and ignores a value that is no time", async () => {
    const seen = serve(() => page([]));
    renderApp("/admin/audit-log?from=2025-10-01T08:00:00Z&to=garbage");
    await screen.findByText("No audit rows match these filters.");
    expect(seen[0]!.get("from")).toBe("2025-10-01T08:00:00.000Z");
    expect(seen[0]!.has("to")).toBe(false);
    const shown = screen.getByLabelText<HTMLInputElement>("From").value;
    expect(new Date(shown).toISOString()).toBe("2025-10-01T08:00:00.000Z");
    expect(screen.getByLabelText("Before")).toHaveValue("");
  });

  it("reads the log again when the same filters are applied, and keeps the rows when that fails", async () => {
    let fail = false;
    const seen = serve(() => (fail ? problem(500, "Internal error") : page([entry()])));
    renderApp("/admin/audit-log?action=monitor.");
    await screen.findByRole("table");
    await userEvent.click(screen.getByRole("button", { name: "Apply filters" }));
    await waitFor(() => expect(seen).toHaveLength(2));
    fail = true;
    await userEvent.click(screen.getByRole("button", { name: "Apply filters" }));
    expect(await screen.findByText("Cannot load the audit log")).toBeInTheDocument();
    expect(screen.getByText("monitor.updated")).toBeInTheDocument();
  });

  it("empties the form when the URL loses its filters", async () => {
    const seen = serve(() => page([entry()]));
    renderApp("/admin/audit-log?action=admin.");
    expect(await screen.findByLabelText("Action")).toHaveValue("admin.");
    await userEvent.click(screen.getByRole("link", { name: "Audit log" }));
    await waitFor(() => expect(seen.at(-1)!.has("action")).toBe(false));
    expect(screen.getByLabelText("Action")).toHaveValue("");
  });

  it("explains a wrong value and does not send it", async () => {
    const seen = serve(() => page([entry()]));
    renderApp("/admin/audit-log");
    await screen.findByRole("table");
    await userEvent.type(screen.getByLabelText("Organization id"), "Alpha Corp");
    await userEvent.click(screen.getByRole("button", { name: "Apply filters" }));
    expect(screen.getByLabelText("Organization id")).toBeInvalid();
    expect(screen.getByText(/Enter the organization id/)).toBeInTheDocument();
    expect(seen).toHaveLength(1);
  });

  it("loads the next page after the first and keeps the rows when that fails", async () => {
    let fail = true;
    const seen = serve((query) => {
      if (query.get("cursor") === null) return page([entry()], "next-1");
      if (fail) return problem(500, "Internal error");
      return page([entry({ id: "a-2", action: "monitor.created" })]);
    });
    renderApp("/admin/audit-log?action=monitor.");
    const more = await screen.findByRole("button", { name: "Load more" });
    await userEvent.click(more);
    expect(await screen.findByText("Cannot load more rows.")).toBeInTheDocument();
    expect(screen.getByText("monitor.updated")).toBeInTheDocument();

    fail = false;
    await userEvent.click(screen.getByRole("button", { name: "Load more" }));
    expect(await screen.findByText("monitor.created")).toBeInTheDocument();
    expect(screen.getByText("monitor.updated")).toBeInTheDocument();
    expect(Object.fromEntries(seen.at(-1)!)).toEqual({
      action: "monitor.",
      limit: "50",
      cursor: "next-1",
    });
    expect(screen.queryByRole("button", { name: "Load more" })).toBeNull();
  });

  it("offers a retry when the first page fails", async () => {
    let fail = true;
    serve(() => (fail ? problem(500, "Internal error") : page([])));
    renderApp("/admin/audit-log");
    expect(await screen.findByText("Cannot load the audit log")).toBeInTheDocument();
    fail = false;
    await userEvent.click(screen.getByRole("button", { name: /retry|try again/i }));
    expect(await screen.findByText("The audit log is empty.")).toBeInTheDocument();
  });
});
