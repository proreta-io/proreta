import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { sent } from "../test/incidents";
import { json, mockApi, permissionsBody, renderApp, session } from "../test/utils";

const base = (role: "owner" | "member") => ({
  "GET /api/v1/auth/me": () => json({ ...session, role }),
  "GET /api/v1/permissions": () => json(permissionsBody(role)),
  "GET /api/v1/projects": () => json({ items: [] }),
  "GET /api/v1/monitors": () =>
    json({ summary: { up: 0, down: 0, paused: 0, unknown: 0 }, items: [] }),
  "GET /api/v1/channels": () => json({ items: [] }),
  "GET /api/v1/status-pages": () => json({ items: [] }),
  "GET /api/v1/finding-template": () => json({ bodyMd: "# F", custom: false }),
  "GET /api/v1/incident-reopen-window": () => json({ minutes: 10 }),
  "GET /api/v1/incident-template": () => json({ bodyMd: "# Built-in", custom: false }),
  "GET /api/v1/usage": () => json({ plan: "free", limits: {}, usage: {} }),
});

describe("template settings", () => {
  it("saves the organization's own template and goes back to the built-in one", async () => {
    let custom = false;
    const mock = mockApi({
      ...base("owner"),
      "GET /api/v1/postmortem-template": () =>
        json({ version: custom ? 0 : 1, custom, bodyMd: custom ? "# Ours" : "# Built-in" }),
      // The harness reads the body; the first save is the template, the second the reset.
      "PUT /api/v1/postmortem-template": () => {
        custom = !custom;
        return json({ version: custom ? 0 : 1, custom, bodyMd: custom ? "# Ours" : "# Built-in" });
      },
    });
    renderApp("/settings");
    const box = await screen.findByLabelText("Postmortem template (Markdown)");
    expect(box).toHaveValue("# Built-in");
    await userEvent.clear(box);
    await userEvent.type(box, "# Ours");
    await userEvent.click(screen.getByRole("button", { name: "Save postmortem template" }));
    expect(await screen.findByText("Template saved")).toBeInTheDocument();
    expect((await sent(mock, "PUT", "/api/v1/postmortem-template"))[0]!.body).toEqual({
      bodyMd: "# Ours",
    });
    await userEvent.click(screen.getByRole("button", { name: "Use the built-in template" }));
    expect(await screen.findByText("Back to the built-in template")).toBeInTheDocument();
    expect(screen.getByLabelText("Postmortem template (Markdown)")).toHaveValue("# Built-in");
  });

  it("seeds a new incident's summary from the incident template", async () => {
    mockApi({
      ...base("owner"),
      "GET /api/v1/incident-template": () => json({ bodyMd: "Severity\n\n* SEV1", custom: true }),
    });
    renderApp("/settings");
    expect(await screen.findByLabelText("Incident template (Markdown)")).toHaveValue(
      "Severity\n\n* SEV1",
    );
  });

  it("saves the reopen window", async () => {
    const mock = mockApi({
      ...base("owner"),
      "PUT /api/v1/incident-reopen-window": () => json({ minutes: 30 }),
    });
    renderApp("/settings");
    const box = await screen.findByLabelText("Reopen window (minutes)");
    expect(box).toHaveValue("10");
    await userEvent.clear(box);
    await userEvent.type(box, "30");
    await userEvent.click(screen.getByRole("button", { name: "Save reopen window" }));
    expect(await screen.findByText("Saved")).toBeInTheDocument();
    expect((await sent(mock, "PUT", "/api/v1/incident-reopen-window"))[0]!.body).toEqual({
      minutes: 30,
    });
    await userEvent.clear(box);
    await userEvent.type(box, "2000");
    expect(screen.getByRole("button", { name: "Save reopen window" })).toBeDisabled();
  });

  it("is not offered to a member", async () => {
    mockApi({ ...base("member") });
    renderApp("/settings");
    expect(await screen.findByRole("heading", { name: "Settings" })).toBeInTheDocument();
    expect(screen.queryByLabelText("Postmortem template (Markdown)")).not.toBeInTheDocument();
  });
});
