import { ApiError } from "../api/client";
import type { IncidentEvent } from "../api/endpoints";
import {
  deadlineCountdown,
  eventSummary,
  fromLocalInput,
  incidentErrorMessage,
  incidentRef,
  incidentTitle,
  INCIDENT_PROBLEMS,
  mergedIncident,
  isConflict,
  isFeatureUnavailable,
  mayResolve,
  nextStatuses,
  parseTags,
  postmortemMoves,
  redactable,
  relatedMonitors,
  toLocalInput,
  validateCvss,
  validateHttpsUrl,
} from "./incidents";

const problem = (status: number, type: string, extra: object = {}) =>
  new ApiError({ type, title: "Problem", status, ...extra });

describe("nextStatuses", () => {
  it("offers every other unresolved status and resolving for manual incidents", () => {
    expect(nextStatuses({ source: "manual", status: "investigating" })).toEqual([
      "identified",
      "mitigated",
      "resolved",
    ]);
    expect(nextStatuses({ source: "security", status: "mitigated" })).toEqual([
      "investigating",
      "identified",
      "resolved",
    ]);
  });

  it("offers nothing for resolved or automatic incidents", () => {
    expect(nextStatuses({ source: "manual", status: "resolved" })).toEqual([]);
    expect(nextStatuses({ source: "monitor", status: "open" })).toEqual([]);
    expect(nextStatuses({ source: "specula", status: "open" })).toEqual([]);
  });
});

describe("mayResolve", () => {
  const i = { createdBy: "u1", commanderUserId: "u2" };
  it("allows the creator, the commander and managers", () => {
    expect(mayResolve(i, "u1", false)).toBe(true);
    expect(mayResolve(i, "u2", false)).toBe(true);
    expect(mayResolve(i, "u3", true)).toBe(true);
  });
  it("refuses anybody else", () => {
    expect(mayResolve(i, "u3", false)).toBe(false);
    expect(mayResolve({ createdBy: null, commanderUserId: null }, undefined, false)).toBe(false);
  });
});

describe("incident names", () => {
  it("numbers manual incidents and names automatic ones", () => {
    const inProject = { source: "manual", projectId: "p1" } as const;
    expect(incidentRef({ ...inProject, number: 12, numberKind: "incident" })).toBe("INC-12");
    expect(incidentRef({ ...inProject, number: 3, numberKind: "restricted" })).toBe("SEC-3");
    expect(
      incidentRef({ source: "manual", projectId: null, number: 2, numberKind: "incident" }),
    ).toBe("ORG-2");
    expect(
      incidentRef({ source: "monitor", projectId: "p1", number: null, numberKind: null }),
    ).toBeNull();
    expect(incidentTitle({ title: "DB down", source: "manual", reason: null })).toBe("DB down");
    expect(incidentTitle({ title: "", source: "monitor", reason: "http_status" })).toBe(
      "Monitor failing (http status)",
    );
    expect(incidentTitle({ title: " ", source: "specula", reason: null })).toBe(
      "Specula unreachable",
    );
  });
});

describe("incidentErrorMessage", () => {
  it("turns each rule problem into plain words", () => {
    expect(incidentErrorMessage(problem(409, INCIDENT_PROBLEMS.conflict))).toMatch(/Reload/);
    expect(incidentErrorMessage(problem(409, INCIDENT_PROBLEMS.automatic))).toMatch(
      /closes when the check recovers/,
    );
    expect(incidentErrorMessage(problem(409, INCIDENT_PROBLEMS.resolved))).toMatch(
      /cannot be reopened/,
    );
    expect(
      incidentErrorMessage(
        problem(409, INCIDENT_PROBLEMS.postmortemRule, { detail: "needs a public text" }),
      ),
    ).toBe("needs a public text");
    expect(incidentErrorMessage(problem(409, INCIDENT_PROBLEMS.limit))).toMatch(/limit/);
    expect(incidentErrorMessage(problem(409, INCIDENT_PROBLEMS.restricted))).toMatch(
      /separate incident/,
    );
    expect(incidentErrorMessage(problem(409, INCIDENT_PROBLEMS.invalidTransition))).toMatch(
      /not possible/,
    );
    expect(incidentErrorMessage(problem(403, INCIDENT_PROBLEMS.featureUnavailable))).toMatch(
      /plan/,
    );
  });

  it("explains 404, field errors and anything else", () => {
    expect(incidentErrorMessage(problem(404, "urn:proreta:problem:not-found"))).toMatch(
      /cannot see it/,
    );
    expect(
      incidentErrorMessage(
        problem(422, "urn:proreta:problem:validation", {
          fieldErrors: [{ field: "title", message: "is required" }],
        }),
      ),
    ).toBe("title: is required");
    expect(incidentErrorMessage(problem(500, "about:blank"))).toMatch(/server failed/);
    expect(incidentErrorMessage(new Error("x"))).toBe("Something went wrong. Try again.");
  });

  it("recognises conflicts and an unavailable feature", () => {
    expect(isConflict(problem(409, INCIDENT_PROBLEMS.conflict))).toBe(true);
    expect(isConflict(problem(409, INCIDENT_PROBLEMS.resolved))).toBe(false);
    expect(isFeatureUnavailable(problem(403, INCIDENT_PROBLEMS.featureUnavailable))).toBe(true);
    expect(isFeatureUnavailable(new Error("x"))).toBe(false);
  });
});

describe("deadlineCountdown", () => {
  const now = Date.parse("2026-12-05T12:00:00Z");
  it.each([
    ["2026-12-08T14:00:00Z", null, "Due in 3 d 2 h", "ok"],
    ["2026-12-07T12:00:00Z", null, "Due in 2 d", "ok"],
    ["2026-12-06T11:30:00Z", null, "Due in 23 h 30 min", "soon"],
    ["2026-12-05T12:20:00Z", null, "Due in 20 min", "soon"],
    ["2026-12-05T12:00:30Z", null, "Due in less than a minute", "soon"],
    ["2026-12-05T09:00:00Z", null, "Overdue by 3 h 0 min", "overdue"],
    ["2026-12-05T12:00:00Z", null, "Overdue by less than a minute", "overdue"],
    ["2026-12-01T12:00:00Z", "2026-12-02T00:00:00Z", "Done", "done"],
  ])("%s (done %s) is %s", (due, done, text, tone) => {
    expect(deadlineCountdown(due, done, now)).toEqual({ text, tone });
  });
});

describe("postmortemMoves", () => {
  it("follows the server's steps and hides publishing steps without the right", () => {
    expect(postmortemMoves("draft", false).map((m) => m.to)).toEqual(["in_review"]);
    expect(postmortemMoves("in_review", false).map((m) => m.to)).toEqual(["draft"]);
    expect(postmortemMoves("in_review", true).map((m) => m.to)).toEqual(["draft", "approved"]);
    expect(postmortemMoves("approved", true).map((m) => m.to)).toEqual(["published", "draft"]);
    expect(postmortemMoves("approved", false)).toEqual([]);
    expect(postmortemMoves("published", true).map((m) => m.to)).toEqual(["draft"]);
  });
});

describe("form rules", () => {
  it("parses tags like the server", () => {
    expect(parseTags("DB, eu-west  db")).toEqual({ tags: ["db", "eu-west"] });
    expect(parseTags("").tags).toEqual([]);
    expect(parseTags("-bad").error).toMatch(/“-bad” is not a tag/);
    expect(parseTags("a_b").error).toMatch(/not a tag/);
    expect(parseTags(Array.from({ length: 21 }, (_, n) => `t${n}`).join(" ")).error).toMatch(
      /at most 20/,
    );
  });

  it("accepts only https links without credentials", () => {
    expect(validateHttpsUrl("https://tickets.example.com/T-1")).toBeUndefined();
    expect(validateHttpsUrl("http://tickets.example.com")).toMatch(/https/);
    expect(validateHttpsUrl("javascript:alert(1)")).toMatch(/https/);
    expect(validateHttpsUrl("tickets.example.com")).toMatch(/full https/);
    expect(validateHttpsUrl("https://u:p@example.com")).toMatch(/password/);
  });

  it("checks CVSS reference data", () => {
    expect(validateCvss("CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H", "9.8")).toEqual({});
    expect(validateCvss("", "")).toEqual({});
    expect(validateCvss("AV:N", "")).toHaveProperty("cvssVector");
    expect(validateCvss("", "10.5")).toHaveProperty("cvssScore");
    expect(validateCvss("", "7.25")).toHaveProperty("cvssScore");
    expect(validateCvss("", "10.0")).toEqual({});
    expect(validateCvss("", "-1")).toHaveProperty("cvssScore");
  });

  it("converts datetime-local values both ways", () => {
    expect(toLocalInput("2026-12-05T08:07:00Z")).toBe("2026-12-05T08:07");
    expect(toLocalInput(null)).toBe("");
    expect(fromLocalInput("2026-12-05T08:07")).toBe("2026-12-05T08:07:00.000Z");
    expect(fromLocalInput("")).toBeUndefined();
    expect(fromLocalInput("nonsense")).toBeUndefined();
  });
});

const event = (over: Partial<IncidentEvent>): IncidentEvent => ({
  id: "e1",
  incidentId: "i1",
  at: "2026-12-05T10:00:00Z",
  kind: "note_added",
  audience: "internal",
  actorUserId: "u1",
  actorLabel: "Ada",
  body: "text",
  data: {},
  redactedAt: null,
  redactedBy: null,
  ...over,
});

describe("timeline entries", () => {
  const nameOf = (id: string) => (id === "u2" ? "Grace" : "someone");
  it("summarises each kind", () => {
    expect(
      eventSummary(
        event({ kind: "status_changed", data: { from: "investigating", to: "mitigated" } }),
        nameOf,
      ),
    ).toBe("Status Investigating → Mitigated");
    expect(eventSummary(event({ kind: "commander_changed", data: { userId: "u2" } }), nameOf)).toBe(
      "Commander set to Grace",
    );
    expect(eventSummary(event({ kind: "commander_changed", data: { userId: null } }), nameOf)).toBe(
      "Commander cleared",
    );
    expect(eventSummary(event({ kind: "resolved", data: { reason: "recovered" } }), nameOf)).toBe(
      "Resolved: the check recovered",
    );
    expect(eventSummary(event({ kind: "reopened" }), nameOf)).toBe(
      "Reopened: the check failed again",
    );
    const moved = { fields: ["projectId"], fromNumber: 1, numberKind: "restricted" };
    expect(
      eventSummary(
        event({
          kind: "details_changed",
          data: { ...moved, fromProjectId: "p1", toProjectId: null },
        }),
        nameOf,
      ),
    ).toBe("Moved to the whole organization (was SEC-1)");
    expect(
      eventSummary(
        event({
          kind: "details_changed",
          data: { ...moved, numberKind: "incident", fromProjectId: null, toProjectId: "p2" },
        }),
        nameOf,
        () => "Billing",
      ),
    ).toBe("Moved to project Billing (was ORG-1)");
    expect(
      eventSummary(
        event({ kind: "details_changed", data: { fields: ["projectId"], toProjectId: null } }),
        nameOf,
      ),
    ).toBe("Moved to the whole organization");
    const ended = (state: string, reason = "") =>
      eventSummary(event({ kind: "page_ended", data: { userId: "u2", state, reason } }), nameOf);
    const who = nameOf("u2");
    expect(eventSummary(event({ kind: "paged", data: { userId: "u2" } }), nameOf)).toBe(
      `Paged ${who}`,
    );
    expect(ended("acknowledged")).toBe(`${who} acknowledged the page`);
    expect(ended("acknowledged", "incident_acknowledged")).toContain(
      "the incident is acknowledged",
    );
    expect(ended("no_answer")).toBe(`No answer to the page from ${who}`);
    expect(ended("cancelled")).toContain("the incident is resolved");
    expect(ended("cancelled", "incident_restricted")).toContain("the incident is restricted");
    expect(ended("failed", "bot_blocked")).toBe(`The page did not reach ${who}`);
    expect(ended("failed", "nobody_on_call")).toBe("Nobody was on call, so nobody was paged");
    expect(eventSummary(event({ kind: "merged", data: { intoId: "i2" } }), nameOf)).toBe(
      "Merged into",
    );
    expect(eventSummary(event({ kind: "merged", data: { incidentId: "i3" } }), nameOf)).toBe(
      "Merged in",
    );
    expect(
      mergedIncident(
        event({
          kind: "merged",
          data: { incidentId: "i3", title: "Checkout", number: 4, numberKind: "incident" },
        }),
      ),
    ).toEqual({ id: "i3", label: "INC-4 Checkout" });
    expect(
      mergedIncident(
        event({ kind: "merged", data: { intoId: "i2", title: "", reason: "heartbeat_missed" } }),
      ),
    ).toEqual({
      id: "i2",
      label: "Monitor failing (heartbeat missed)",
    });
    expect(mergedIncident(event({ kind: "merged" }))).toBeNull();
    expect(eventSummary(event({ kind: "something_new" }), nameOf)).toBe("something new");
  });

  it("allows redacting only entries with text that are not redacted", () => {
    expect(redactable(event({}))).toBe(true);
    expect(redactable(event({ body: "" }))).toBe(false);
    expect(redactable(event({ redactedAt: "2026-12-05T11:00:00Z" }))).toBe(false);
    expect(redactable(event({ kind: "redacted" }))).toBe(false);
  });
});

describe("relatedMonitors", () => {
  const open = {
    startedAt: "2026-12-04T10:00:00Z",
    resolvedAt: null,
    monitorId: null,
    monitorIds: ["m1"],
  };
  const down = (id: string, statusSince: string, status = "down") => ({ id, status, statusSince });

  it("suggests down monitors that failed shortly before or after the incident began", () => {
    const got = relatedMonitors(open, [
      down("m1", "2026-12-04T10:05:00Z"),
      down("early", "2026-12-04T09:31:00Z"),
      down("late", "2026-12-04T11:00:00Z"),
      down("old", "2026-12-04T09:29:00Z"),
      down("fine", "2026-12-04T10:05:00Z", "up"),
    ]);
    expect(got.map((m) => m.id)).toEqual(["early", "late"]);
  });

  it("suggests nothing for a resolved incident or for the monitor that opened it", () => {
    const m = down("m2", "2026-12-04T10:05:00Z");
    expect(relatedMonitors({ ...open, resolvedAt: "2026-12-04T10:30:00Z" }, [m])).toEqual([]);
    expect(relatedMonitors({ ...open, monitorId: "m2" }, [m])).toEqual([]);
  });
});
