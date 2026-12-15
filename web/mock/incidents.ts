/**
 * Incident management for the mock API (mock/api.ts): manual, security and automatic incidents,
 * their timelines, follow-ups, postmortems, deadlines, access lists and the findings register,
 * with the server's main rules (versions, transitions, postmortem steps) so error paths can be
 * tried in the browser too. Titles starting with "conflict" make the next change answer 409.
 */
import type { components } from "../src/api/generated/schema";
import type { Route } from "./api";

type S = components["schemas"];
type Incident = S["ManagedIncident"] & {
  monitorIds: string[];
  statusPageIds: string[];
  tags: string[];
};

export interface IncidentMockContext {
  userId: () => string;
  nameOf: (userId: string) => string;
  /** The projects of the session's organization the user sees. */
  projectIds: () => string[];
  monitorProject: (monitorId: string) => string | undefined;
}

const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();
let seq = 5000;
const nextId = (prefix: string) => `${prefix}-${++seq}`;

const PROBLEM = "urn:proreta:problem:";
const problem = (status: number, type: string, title: string, extra: object = {}) => ({
  status,
  body: { type: `${PROBLEM}${type}`, title, status, ...extra },
});
const invalid = (field: string, message: string) =>
  problem(422, "validation", "The request is not valid", { fieldErrors: [{ field, message }] });
const notFound = () => problem(404, "not-found", "Not found");
const conflict = () =>
  problem(409, "incident-conflict", "The incident changed", {
    detail: "The incident changed since it was read; reload it and try again.",
  });

function incident(over: Partial<Incident> & Pick<Incident, "id" | "title">): Incident {
  return {
    source: "manual",
    status: "investigating",
    projectId: "p-pay",
    number: null,
    numberKind:
      over.number == null
        ? null
        : over.source === "security" || over.visibility === "restricted"
          ? "restricted"
          : "incident",
    publicTitle: null,
    severity: "sev3",
    summary: "",
    commanderUserId: null,
    createdBy: "u-me",
    startedAt: ago(90),
    detectedAt: ago(95),
    acknowledgedAt: ago(85),
    mitigatedAt: null,
    resolvedAt: null,
    resolveReason: null,
    awareAt: null,
    visibility: "tenant",
    reason: null,
    monitorId: null,
    speculaId: null,
    createdAt: ago(90),
    updatedAt: ago(10),
    version: 3,
    monitorIds: [],
    statusPageIds: [],
    tags: [],
    ...over,
  };
}

const incidents: Incident[] = [
  incident({
    id: "inc-sec",
    source: "security",
    number: 1,
    title: "API token of the billing integration found in a public repository",
    severity: "sev1",
    status: "identified",
    visibility: "restricted",
    awareAt: ago(60 * 20),
    startedAt: ago(60 * 21),
    commanderUserId: "u-yk",
    summary: "A contractor pushed a .env file. The token was rotated within the hour.",
    tags: ["credentials", "payments"],
  }),
  incident({
    id: "inc-pay",
    number: 3,
    title: "Card authorisations slow for EU customers",
    publicTitle: "Slow card payments in Europe",
    severity: "sev2",
    commanderUserId: "u-yk",
    summary: "p95 of the authorisation endpoint above 4 s since the 14:00 deploy.",
    monitorIds: ["m-3"],
    statusPageIds: ["sp-acme"],
    tags: ["eu-west", "payments"],
  }),
  incident({
    id: "inc-1",
    source: "monitor",
    status: "open",
    title: "",
    severity: null,
    monitorId: "m-3",
    reason: "http_status",
    createdBy: null,
    startedAt: ago(42),
    detectedAt: null,
    acknowledgedAt: null,
    version: 1,
  }),
  incident({
    id: "inc-graf",
    projectId: "p-int",
    number: 2,
    title: "Grafana login loop after the SSO change",
    severity: "sev3",
    status: "resolved",
    resolvedAt: ago(60 * 24 * 2),
    resolveReason: "manual",
    mitigatedAt: ago(60 * 24 * 2 + 30),
    startedAt: ago(60 * 24 * 2 + 120),
  }),
  incident({
    id: "inc-web",
    projectId: "p-def",
    number: 1,
    title: "Website returned 502 during the CDN migration",
    publicTitle: "Website unavailable",
    severity: "sev2",
    status: "resolved",
    resolvedAt: ago(60 * 24 * 9),
    resolveReason: "manual",
    mitigatedAt: ago(60 * 24 * 9 + 20),
    startedAt: ago(60 * 24 * 9 + 55),
    statusPageIds: ["sp-acme"],
  }),
];

const events: S["IncidentEvent"][] = [];
function addEvent(
  incidentId: string,
  kind: string,
  over: Partial<S["IncidentEvent"]> = {},
  actor: string | null = "u-me",
  label = "Jonathan Whitfield",
) {
  const e: S["IncidentEvent"] = {
    id: nextId("ev"),
    incidentId,
    at: new Date().toISOString(),
    kind,
    audience: "internal",
    actorUserId: actor,
    actorLabel: actor ? label : "",
    body: "",
    data: {},
    redactedAt: null,
    redactedBy: null,
    ...over,
  };
  events.push(e);
  return e;
}
addEvent("inc-pay", "created", { at: ago(90), data: { source: "manual" } });
addEvent("inc-pay", "commander_changed", { at: ago(88), data: { userId: "u-yk" } });
addEvent("inc-pay", "update_posted", {
  at: ago(80),
  audience: "public",
  body: "Some card payments in Europe take longer than usual. We are investigating.",
});
addEvent("inc-pay", "note_added", {
  at: ago(60),
  body: "Rolled back the 14:00 deploy on one node: no change. Looking at the database pool now.",
});
addEvent("inc-sec", "created", { at: ago(60 * 20), data: { source: "security" } });
addEvent("inc-sec", "evidence_added", {
  at: ago(60 * 19),
  body: "Screenshot of the public commit",
  data: { sha256: "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08" },
});
addEvent("inc-sec", "note_added", {
  at: ago(60 * 18),
  body: "",
  redactedAt: ago(60 * 17),
  redactedBy: "u-me",
});
addEvent("inc-1", "created", { at: ago(42), data: { reason: "http_status" } }, null);
addEvent("inc-graf", "created", { at: ago(60 * 50) });
addEvent("inc-graf", "status_changed", {
  at: ago(60 * 48),
  data: { from: "investigating", to: "resolved" },
});
addEvent("inc-web", "created", { at: ago(60 * 24 * 9 + 55) });

const followups: S["IncidentFollowup"][] = [
  {
    id: "fu-1",
    incidentId: "inc-pay",
    findingId: null,
    title: "Alert on the authorisation p95, not only on errors",
    ownerUserId: "u-yk",
    status: "outstanding",
    dueOn: "2026-12-20",
    externalUrl: "https://tickets.example.com/browse/PAY-311",
    notes: "",
    createdBy: "u-me",
    createdAt: ago(50),
    updatedAt: ago(50),
    completedAt: null,
  },
  {
    id: "fu-2",
    incidentId: "inc-pay",
    findingId: null,
    title: "Load test the pool size before the next release",
    ownerUserId: null,
    status: "not_doing",
    dueOn: null,
    externalUrl: null,
    notes: "",
    createdBy: "u-me",
    createdAt: ago(40),
    updatedAt: ago(20),
    completedAt: null,
  },
];

const postmortems = new Map<string, S["Postmortem"]>([
  [
    "inc-web",
    {
      id: "pm-web",
      incidentId: "inc-web",
      status: "published",
      bodyMd:
        "# Summary\n\nThe CDN migration sent traffic to an origin pool that was **not warmed up**.\n\n## Action items\n\n- Warm the pool before switching\n- [Runbook](https://wiki.example.com/cdn)",
      publicBodyMd:
        "For 35 minutes our website answered with errors while we moved it to a new network provider. No data was affected.",
      templateVersion: 1,
      publishedAt: ago(60 * 24 * 7),
      createdBy: "u-me",
      updatedBy: "u-me",
      createdAt: ago(60 * 24 * 8),
      updatedAt: ago(60 * 24 * 7),
      version: 4,
    },
  ],
  [
    "inc-graf",
    {
      id: "pm-graf",
      incidentId: "inc-graf",
      status: "draft",
      bodyMd: "# Summary\n\nAfter the SSO change, Grafana looped between login and callback.\n",
      publicBodyMd: "",
      templateVersion: 1,
      publishedAt: null,
      createdBy: "u-me",
      updatedBy: "u-me",
      createdAt: ago(60 * 24),
      updatedAt: ago(60 * 24),
      version: 1,
    },
  ],
]);

const TEMPLATE =
  "# Summary\n\nWhat happened, in two or three sentences.\n\n## Impact\n\nWho was affected, how, and for how long.\n\n## Timeline\n\n- 00:00 First signal\n\n## Detection\n\nHow we found out.\n\n## Root cause and contributing factors\n\n## What went well\n\n## What went badly\n\n## Action items\n\n- \n";

const PRESET_HOURS: Record<string, number> = {
  gdpr_72h: 72,
  nis2_early_24h: 24,
  nis2_notification_72h: 72,
  nis2_final_1m: 24 * 30,
  cra_early_24h: 24,
};
const PRESET_NAMES: Record<string, string> = {
  gdpr_72h: "GDPR notification to the supervisory authority (72 h)",
  nis2_early_24h: "NIS2 early warning (24 h)",
  nis2_notification_72h: "NIS2 incident notification (72 h)",
  nis2_final_1m: "NIS2 final report (1 month)",
  cra_early_24h: "CRA early warning (24 h)",
  cra_final_14d: "CRA final report (14 days after the fix)",
};
const deadlines: S["IncidentDeadline"][] = [
  ["nis2_early_24h", 4, ago(60 * 2)],
  ["gdpr_72h", 52, null],
  ["nis2_notification_72h", 52, null],
].map(([preset, hoursLeft, doneAt]) => ({
  id: nextId("dl"),
  incidentId: "inc-sec",
  label: PRESET_NAMES[preset as string]!,
  preset: preset as S["IncidentDeadlinePreset"],
  dueAt: new Date(Date.now() + (hoursLeft as number) * 3_600_000).toISOString(),
  doneAt: doneAt as string | null,
  doneBy: doneAt ? "u-yk" : null,
  createdBy: "u-me",
  createdAt: ago(60 * 19),
}));
// One already late, to show the overdue state.
deadlines.push({
  ...deadlines[0]!,
  id: nextId("dl"),
  label: "Tell the customer's security team",
  preset: "custom",
  dueAt: ago(30),
  doneAt: null,
  doneBy: null,
});

const access = new Map<string, string[]>([["inc-sec", ["u-ext"]]]);

const findings: S["SecurityFinding"][] = [
  {
    openFollowups: 0,
    overdueFollowups: 0,
    id: "sf-1",
    projectId: "p-pay",
    number: 7,
    title: "Billing token committed to a public repository",
    description: "See the linked incident.",
    severity: "critical",
    cvssVector: null,
    cvssScore: null,
    status: "in_progress",
    component: "billing-integration",
    incidentId: "inc-sec",
    dueOn: "2026-12-12",
    reportedBy: "Secret scanning",
    createdBy: "u-me",
    assigneeUserId: null,
    createdAt: ago(60 * 20),
    updatedAt: ago(60 * 3),
    version: 2,
  },
  {
    openFollowups: 0,
    overdueFollowups: 0,
    id: "sf-2",
    projectId: "p-pay",
    number: 6,
    title: "TLS 1.0 still accepted on the legacy webhook host",
    description: "",
    severity: "medium",
    cvssVector: "CVSS:3.1/AV:N/AC:H/PR:N/UI:N/S:U/C:L/I:N/A:N",
    cvssScore: 3.7,
    status: "triaged",
    component: "webhooks-legacy",
    incidentId: null,
    dueOn: null,
    reportedBy: "Quarterly scan",
    createdBy: "u-me",
    assigneeUserId: null,
    createdAt: ago(60 * 24 * 12),
    updatedAt: ago(60 * 24 * 10),
    version: 1,
  },
  {
    openFollowups: 0,
    overdueFollowups: 0,
    id: "sf-3",
    projectId: "p-int",
    number: 2,
    title: "Grafana anonymous access enabled on an internal dashboard",
    description: "",
    severity: "low",
    cvssVector: null,
    cvssScore: 2.1,
    status: "fixed",
    component: "grafana",
    incidentId: null,
    dueOn: null,
    reportedBy: "Internal review",
    createdBy: "u-me",
    assigneeUserId: null,
    createdAt: ago(60 * 24 * 30),
    updatedAt: ago(60 * 24 * 20),
    version: 3,
  },
];

const pageOf = <T>(all: T[], query: URLSearchParams) => {
  const start = Number(query.get("cursor") ?? 0);
  const end = start + Number(query.get("limit") ?? 25);
  return { items: all.slice(start, end), nextCursor: end < all.length ? String(end) : null };
};

const bare = ({ monitorIds: _m, statusPageIds: _s, tags: _t, ...rest }: Incident) => rest;

// Restricted incidents count apart from the others, as on the server.
const counter = new Map<string, number>([
  ["p-pay:incident", 3],
  ["p-pay:restricted", 1],
  ["p-int:incident", 2],
  ["p-def:incident", 1],
]);

/** The next number of a kind in a project, or in the organization when projectId is null. */
const nextNumber = (projectId: string | null, kind: string) => {
  const key = `${projectId ?? "org"}:${kind}`;
  const number = (counter.get(key) ?? 0) + 1;
  counter.set(key, number);
  return number;
};

export function incidentRoutes(ctx: IncidentMockContext): Route[] {
  const me = ctx.userId;
  const visible = (i: Incident) => {
    const project = i.projectId ?? (i.monitorId ? ctx.monitorProject(i.monitorId) : undefined);
    if (project && !ctx.projectIds().includes(project)) return false;
    if (i.visibility !== "restricted") return true;
    return (
      i.createdBy === me() ||
      i.commanderUserId === me() ||
      (access.get(i.id) ?? []).includes(me()) ||
      me() === "u-me"
    );
  };
  const find = (id: string) => incidents.find((i) => i.id === id && visible(i));
  const touch = (i: Incident) => {
    i.version++;
    i.updatedAt = new Date().toISOString();
  };
  const actor = () => ({ actor: me(), label: ctx.nameOf(me()) });
  const log = (i: Incident, kind: string, over: Partial<S["IncidentEvent"]> = {}) =>
    addEvent(i.id, kind, over, actor().actor, actor().label);
  const automatic = (i: Incident) => i.source === "monitor" || i.source === "specula";

  const list = (query: URLSearchParams, projectId?: string | null) => {
    const items = incidents
      .filter(
        (i) =>
          visible(i) &&
          (!projectId ||
            (i.projectId ?? (i.monitorId ? ctx.monitorProject(i.monitorId) : null)) ===
              projectId) &&
          (!query.get("status") || i.status === query.get("status")) &&
          (!query.get("severity") || i.severity === query.get("severity")) &&
          (!query.get("source") || i.source === query.get("source")) &&
          (query.get("mine") !== "true" || i.createdBy === me() || i.commanderUserId === me()) &&
          Boolean(i.archivedAt) === (query.get("archived") === "true"),
      )
      .sort((a, b) => b.startedAt.localeCompare(a.startedAt))
      .map(bare);
    return { body: pageOf(items, query) };
  };

  return [
    ["GET", "/api/v1/incidents", ({ query }) => list(query, query.get("projectId"))],
    ["GET", "/api/v1/projects/:id/incidents", ({ params, query }) => list(query, params.id)],
    [
      "POST",
      "/api/v1/projects/:id/incidents",
      ({ params, body }) => {
        const title = String(body.title ?? "").trim();
        if (!title) return invalid("title", "is required");
        const projectId = params.id!;
        const source = body.source === "security" ? "security" : "manual";
        const visibility =
          (body.visibility as S["IncidentVisibility"] | undefined) ??
          (source === "security" ? "restricted" : "tenant");
        const restricted = source === "security" || visibility === "restricted";
        const number = nextNumber(projectId, restricted ? "restricted" : "incident");
        const i = incident({
          id: nextId("inc"),
          projectId,
          number,
          title,
          source,
          publicTitle: (body.publicTitle as string | undefined) || null,
          severity: body.severity as S["IncidentSeverity"],
          summary: String(body.summary ?? ""),
          status: (body.status as S["IncidentStatus"] | undefined) ?? "investigating",
          visibility,
          awareAt: source === "security" ? String(body.awareAt ?? new Date().toISOString()) : null,
          createdBy: me(),
          startedAt: new Date().toISOString(),
          detectedAt: new Date().toISOString(),
          acknowledgedAt: new Date().toISOString(),
          createdAt: new Date().toISOString(),
          updatedAt: new Date().toISOString(),
          version: 1,
          monitorIds: (body.monitorIds as string[] | undefined) ?? [],
        });
        incidents.unshift(i);
        log(i, "created", { data: { source } });
        return { status: 201, body: i };
      },
    ],
    [
      "GET",
      "/api/v1/incidents/:id",
      ({ params }) => {
        const i = find(params.id!);
        return i ? { body: i } : notFound();
      },
    ],
    [
      "PATCH",
      "/api/v1/incidents/:id",
      ({ params, body }) => {
        const i = find(params.id!);
        if (!i) return notFound();
        if (body.version !== i.version || i.title.startsWith("conflict")) return conflict();
        if (body.title !== undefined && !String(body.title).trim())
          return invalid("title", "is required");
        if (body.severity !== undefined && body.severity !== i.severity)
          log(i, "severity_changed", { data: { from: i.severity, to: body.severity } });
        Object.assign(i, {
          ...(body.title !== undefined ? { title: String(body.title) } : {}),
          ...(body.publicTitle !== undefined
            ? { publicTitle: String(body.publicTitle) || null }
            : {}),
          ...(body.severity !== undefined ? { severity: body.severity } : {}),
          ...(body.summary !== undefined ? { summary: String(body.summary) } : {}),
          ...(body.visibility !== undefined ? { visibility: body.visibility } : {}),
          ...(body.awareAt !== undefined ? { awareAt: body.awareAt } : {}),
        });
        touch(i);
        log(i, "details_changed");
        return { body: i };
      },
    ],
    [
      "GET",
      "/api/v1/incidents/:id/events",
      ({ params, query }) =>
        find(params.id!)
          ? {
              body: pageOf(
                events.filter((e) => e.incidentId === params.id),
                query,
              ),
            }
          : notFound(),
    ],
    [
      "POST",
      "/api/v1/incidents/:id/events",
      ({ params, body }) => {
        const i = find(params.id!);
        if (!i) return notFound();
        const text = String(body.body ?? "").trim();
        if (!text) return invalid("body", "is required");
        const sha = body.sha256 as string | undefined;
        if (sha && body.audience === "public")
          return invalid("sha256", "evidence is internal only");
        const e = log(
          i,
          sha ? "evidence_added" : body.audience === "public" ? "update_posted" : "note_added",
          {
            body: text,
            audience: body.audience === "public" ? "public" : "internal",
            data: sha ? { sha256: sha } : {},
          },
        );
        return { status: 201, body: e };
      },
    ],
    [
      "POST",
      "/api/v1/incidents/:id/events/:eventId/redact",
      ({ params, body }) => {
        const i = find(params.id!);
        const e = events.find((x) => x.id === params.eventId && x.incidentId === params.id);
        if (!i || !e) return notFound();
        if (e.redactedAt || !e.body) return problem(409, "invalid-transition", "Already redacted");
        e.body = "";
        e.data = {};
        e.redactedAt = new Date().toISOString();
        e.redactedBy = me();
        return { body: log(i, "redacted", { body: String(body.reason), data: { eventId: e.id } }) };
      },
    ],
    [
      "POST",
      "/api/v1/incidents/:id/status",
      ({ params, body }) => {
        const i = find(params.id!);
        if (!i) return notFound();
        if (automatic(i))
          return problem(409, "incident-automatic", "Automatic incidents follow their checks");
        if (i.status === "resolved")
          return problem(409, "incident-resolved", "A resolved incident does not reopen");
        if (body.version !== undefined && body.version !== i.version) return conflict();
        const to = body.status as S["IncidentStatus"];
        if (to === i.status) return problem(409, "invalid-transition", `Already ${to}`);
        const now = new Date().toISOString();
        log(i, "status_changed", {
          data: { from: i.status, to, ...(body.at ? { effectiveAt: body.at } : {}) },
          body: String(body.body ?? ""),
          audience: body.audience === "public" ? "public" : "internal",
        });
        i.status = to;
        if ((to === "mitigated" || to === "resolved") && !i.mitigatedAt) i.mitigatedAt = now;
        if (to === "resolved") {
          i.resolvedAt = now;
          i.resolveReason = "manual";
        }
        touch(i);
        return { body: i };
      },
    ],
    [
      "POST",
      "/api/v1/incidents/:id/acknowledge",
      ({ params }) => {
        const i = find(params.id!);
        if (!i) return notFound();
        if (!i.acknowledgedAt && i.status !== "resolved") {
          i.acknowledgedAt = new Date().toISOString();
          touch(i);
          log(i, "acknowledged");
        }
        return { body: i };
      },
    ],
    [
      "PUT",
      "/api/v1/incidents/:id/archive",
      ({ params }) => {
        const i = find(params.id!);
        if (!i) return notFound();
        if (i.status !== "resolved") return problem(409, "invalid-transition", "Not resolved");
        i.archivedAt = new Date().toISOString();
        return { body: i };
      },
    ],
    [
      "DELETE",
      "/api/v1/incidents/:id/archive",
      ({ params }) => {
        const i = find(params.id!);
        if (!i) return notFound();
        i.archivedAt = null;
        return { body: i };
      },
    ],
    [
      "POST",
      "/api/v1/incident-archive",
      () => {
        const done = incidents.filter(
          (i) => i.status === "resolved" && !i.archivedAt && visible(i),
        );
        for (const i of done) i.archivedAt = new Date().toISOString();
        return { body: { archived: done.length } };
      },
    ],
    [
      "DELETE",
      "/api/v1/incidents/:id",
      ({ params }) => {
        const i = find(params.id!);
        if (!i) return notFound();
        if (i.status !== "resolved") return problem(409, "invalid-transition", "Not resolved");
        incidents.splice(incidents.indexOf(i), 1);
        return { status: 204 };
      },
    ],
    [
      "POST",
      "/api/v1/incident-archive/purge",
      () => {
        const gone = incidents.filter((i) => i.archivedAt && visible(i));
        for (const i of gone) incidents.splice(incidents.indexOf(i), 1);
        return { body: { deleted: gone.length } };
      },
    ],
    [
      "POST",
      "/api/v1/incidents/:id/move",
      ({ params, body }) => {
        const i = find(params.id!);
        if (!i) return notFound();
        if (automatic(i)) return problem(409, "incident-automatic", "Automatic incident");
        if (body.version !== i.version) return conflict();
        const to = body.organization === true ? null : String(body.projectId);
        if (to === i.projectId || (to !== null && !ctx.projectIds().includes(to)))
          return invalid(to ? "projectId" : "organization", "it is already there");
        const number = nextNumber(to, i.numberKind === "restricted" ? "restricted" : "incident");
        log(i, "details_changed", {
          data: { fields: ["projectId"], fromProjectId: i.projectId, toProjectId: to },
        });
        i.projectId = to;
        i.number = number;
        touch(i);
        return { body: i };
      },
    ],
    [
      "PUT",
      "/api/v1/incidents/:id/commander",
      ({ params, body }) => {
        const i = find(params.id!);
        if (!i) return notFound();
        i.commanderUserId = (body.userId as string | null) ?? null;
        touch(i);
        log(i, "commander_changed", { data: { userId: i.commanderUserId } });
        return { body: i };
      },
    ],
    [
      "PUT",
      "/api/v1/incidents/:id/monitors/:monitorId",
      ({ params }) => {
        const i = find(params.id!);
        if (!i) return notFound();
        if (automatic(i)) return problem(409, "incident-automatic", "Monitors are fixed");
        if (!i.monitorIds.includes(params.monitorId!)) i.monitorIds.push(params.monitorId!);
        log(i, "monitor_linked", { data: { monitorId: params.monitorId } });
        return { body: i };
      },
    ],
    [
      "DELETE",
      "/api/v1/incidents/:id/monitors/:monitorId",
      ({ params }) => {
        const i = find(params.id!);
        if (!i || !i.monitorIds.includes(params.monitorId!)) return notFound();
        i.monitorIds = i.monitorIds.filter((m) => m !== params.monitorId);
        log(i, "monitor_unlinked", { data: { monitorId: params.monitorId } });
        return { body: i };
      },
    ],
    [
      "PUT",
      "/api/v1/incidents/:id/status-pages/:pageId",
      ({ params }) => {
        const i = find(params.id!);
        if (!i) return notFound();
        if (i.visibility === "restricted")
          return problem(409, "incident-restricted", "Restricted incidents are never public");
        if (!i.publicTitle) return invalid("publicTitle", "is required to publish");
        if (!i.statusPageIds.includes(params.pageId!)) i.statusPageIds.push(params.pageId!);
        log(i, "page_published", { data: { statusPageId: params.pageId } });
        return { body: i };
      },
    ],
    [
      "DELETE",
      "/api/v1/incidents/:id/status-pages/:pageId",
      ({ params }) => {
        const i = find(params.id!);
        if (!i || !i.statusPageIds.includes(params.pageId!)) return notFound();
        i.statusPageIds = i.statusPageIds.filter((p) => p !== params.pageId);
        log(i, "page_unpublished", { data: { statusPageId: params.pageId } });
        return { body: i };
      },
    ],
    [
      "PUT",
      "/api/v1/incidents/:id/tags",
      ({ params, body }) => {
        const i = find(params.id!);
        if (!i) return notFound();
        const tags = [...new Set((body.tags as string[]).map((t) => t.toLowerCase()))].sort();
        if (tags.some((t) => !/^[a-z0-9][a-z0-9-]{0,39}$/.test(t)))
          return invalid("tags", "1 to 40 lower-case letters, digits and hyphens");
        i.tags = tags;
        log(i, "tags_changed", { data: { tags } });
        return { body: i };
      },
    ],
    [
      "GET",
      "/api/v1/incidents/:id/followups",
      ({ params }) =>
        find(params.id!)
          ? { body: { items: followups.filter((f) => f.incidentId === params.id) } }
          : notFound(),
    ],
    [
      "POST",
      "/api/v1/incidents/:id/followups",
      ({ params, body }) => {
        const i = find(params.id!);
        if (!i) return notFound();
        const url = body.externalUrl as string | undefined;
        if (url && !url.startsWith("https://"))
          return invalid("externalUrl", "must be an https URL");
        const f: S["IncidentFollowup"] = {
          id: nextId("fu"),
          incidentId: i.id,
          findingId: null,
          title: String(body.title),
          ownerUserId: (body.ownerUserId as string | undefined) ?? null,
          status: (body.status as S["IncidentFollowupStatus"] | undefined) ?? "outstanding",
          dueOn: (body.dueOn as string | undefined) ?? null,
          externalUrl: url ?? null,
          notes: "",
          createdBy: me(),
          createdAt: new Date().toISOString(),
          updatedAt: new Date().toISOString(),
          completedAt: null,
        };
        followups.push(f);
        log(i, "followup_added", { body: f.title, data: { followupId: f.id } });
        return { status: 201, body: f };
      },
    ],
    [
      "PATCH",
      "/api/v1/incidents/:id/followups/:followupId",
      ({ params, body }) => {
        const f = followups.find((x) => x.id === params.followupId && x.incidentId === params.id);
        if (!f || !find(params.id!)) return notFound();
        const url = body.externalUrl as string | undefined;
        if (url && !url.startsWith("https://"))
          return invalid("externalUrl", "must be an https URL");
        const clear = (body.clear as string[] | undefined) ?? [];
        if (body.title !== undefined) f.title = String(body.title);
        if (body.status !== undefined) f.status = body.status as S["IncidentFollowupStatus"];
        if (body.ownerUserId !== undefined) f.ownerUserId = String(body.ownerUserId);
        if (body.dueOn !== undefined) f.dueOn = String(body.dueOn);
        if (url !== undefined) f.externalUrl = url || null;
        if (clear.includes("ownerUserId")) f.ownerUserId = null;
        if (clear.includes("dueOn")) f.dueOn = null;
        f.completedAt = f.status === "completed" ? new Date().toISOString() : null;
        f.updatedAt = new Date().toISOString();
        return { body: f };
      },
    ],
    [
      "DELETE",
      "/api/v1/incidents/:id/followups/:followupId",
      ({ params }) => {
        const i = find(params.id!);
        const at = followups.findIndex(
          (x) => x.id === params.followupId && x.incidentId === params.id,
        );
        if (!i || at < 0) return notFound();
        const [f] = followups.splice(at, 1);
        log(i, "followup_changed", { body: f!.title, data: { followupId: f!.id, removed: true } });
        return { status: 204 };
      },
    ],
    [
      "GET",
      "/api/v1/postmortem-template",
      () => ({ body: { version: 1, custom: false, bodyMd: TEMPLATE } }),
    ],
    [
      "GET",
      "/api/v1/incidents/:id/postmortem",
      ({ params }) => {
        const pm = find(params.id!) && postmortems.get(params.id!);
        return pm ? { body: pm } : notFound();
      },
    ],
    [
      "PUT",
      "/api/v1/incidents/:id/postmortem",
      ({ params, body }) => {
        const i = find(params.id!);
        if (!i) return notFound();
        const cur = postmortems.get(i.id);
        const text = `${String(body.bodyMd)}\n${String(body.publicBodyMd ?? "")}`;
        if (/\]\(\s*(javascript|data|vbscript):/i.test(text))
          return invalid("bodyMd", "link scheme is not allowed (http, https, mailto)");
        if (/<[a-z!/]/i.test(text)) return invalid("bodyMd", "raw HTML is not allowed");
        if (cur && cur.version !== body.version) return conflict();
        if (cur && cur.status !== "draft" && cur.status !== "in_review")
          return problem(409, "postmortem-rule", "Not editable", {
            detail: "An approved or published postmortem goes back to draft before it is edited.",
          });
        const now = new Date().toISOString();
        const pm: S["Postmortem"] = {
          id: cur?.id ?? nextId("pm"),
          incidentId: i.id,
          status: cur?.status ?? "draft",
          bodyMd: String(body.bodyMd),
          publicBodyMd: String(body.publicBodyMd ?? ""),
          templateVersion: 1,
          publishedAt: cur?.publishedAt ?? null,
          createdBy: cur?.createdBy ?? me(),
          updatedBy: me(),
          createdAt: cur?.createdAt ?? now,
          updatedAt: now,
          version: (cur?.version ?? 0) + 1,
        };
        postmortems.set(i.id, pm);
        return { body: pm };
      },
    ],
    [
      "POST",
      "/api/v1/incidents/:id/postmortem/status",
      ({ params, body }) => {
        const i = find(params.id!);
        const pm = postmortems.get(params.id!);
        if (!i || !pm) return notFound();
        if (pm.version !== body.version) return conflict();
        const to = body.status as S["PostmortemStatus"];
        const rule = (detail: string) =>
          problem(409, "postmortem-rule", "The postmortem cannot move", { detail });
        if ((to === "approved" || to === "published") && i.status !== "resolved")
          return rule("Approve and publish a postmortem after the incident is resolved.");
        if (to === "published" && !pm.publicBodyMd.trim())
          return rule("Publishing needs a public text.");
        if (to === "published" && i.statusPageIds.length === 0)
          return rule("Publish the incident on a status page first.");
        pm.status = to;
        pm.publishedAt = to === "published" ? new Date().toISOString() : pm.publishedAt;
        pm.version++;
        log(i, to === "published" ? "postmortem_published" : "postmortem_status_changed", {
          data: { to },
        });
        return { body: pm };
      },
    ],
    [
      "GET",
      "/api/v1/incidents/:id/deadlines",
      ({ params }) =>
        find(params.id!)
          ? {
              body: {
                items: deadlines
                  .filter((d) => d.incidentId === params.id)
                  .sort((a, b) => a.dueAt.localeCompare(b.dueAt)),
              },
            }
          : notFound(),
    ],
    [
      "POST",
      "/api/v1/incidents/:id/deadlines",
      ({ params, body }) => {
        const i = find(params.id!);
        if (!i) return notFound();
        const preset = String(body.preset);
        let due: number;
        if (preset === "custom") {
          if (!body.dueAt) return invalid("dueAt", "is required for custom");
          due = Date.parse(String(body.dueAt));
        } else if (preset === "cra_final_14d") {
          if (!i.mitigatedAt)
            return invalid(
              "preset",
              "the final CRA report counts from the fix: mark it mitigated first",
            );
          due = Date.parse(i.mitigatedAt) + 14 * 86_400_000;
        } else {
          if (!i.awareAt) return invalid("preset", "the incident has no awareness time (awareAt)");
          due = Date.parse(i.awareAt) + PRESET_HOURS[preset]! * 3_600_000;
        }
        const d: S["IncidentDeadline"] = {
          id: nextId("dl"),
          incidentId: i.id,
          label: String(body.label ?? "") || PRESET_NAMES[preset] || "Deadline",
          preset: preset as S["IncidentDeadlinePreset"],
          dueAt: new Date(due).toISOString(),
          doneAt: null,
          doneBy: null,
          createdBy: me(),
          createdAt: new Date().toISOString(),
        };
        deadlines.push(d);
        log(i, "deadline_added", { body: d.label, data: { deadlineId: d.id } });
        return { status: 201, body: d };
      },
    ],
    [
      "POST",
      "/api/v1/incidents/:id/deadlines/:deadlineId/complete",
      ({ params }) => {
        const d = deadlines.find((x) => x.id === params.deadlineId && x.incidentId === params.id);
        const i = find(params.id!);
        if (!d || !i) return notFound();
        if (d.doneAt) return problem(409, "invalid-transition", "Already done");
        d.doneAt = new Date().toISOString();
        d.doneBy = me();
        log(i, "deadline_done", { data: { deadlineId: d.id } });
        return { body: d };
      },
    ],
    [
      "GET",
      "/api/v1/incidents/:id/access",
      ({ params }) =>
        find(params.id!)
          ? {
              body: {
                items: (access.get(params.id!) ?? []).map((userId) => ({
                  userId,
                  grantedBy: "u-me",
                })),
              },
            }
          : notFound(),
    ],
    [
      "PUT",
      "/api/v1/incidents/:id/access/:userId",
      ({ params }) => {
        const i = find(params.id!);
        if (!i) return notFound();
        const list = access.get(i.id) ?? [];
        if (!list.includes(params.userId!)) list.push(params.userId!);
        access.set(i.id, list);
        log(i, "access_granted", { data: { userId: params.userId } });
        return { status: 204 };
      },
    ],
    [
      "DELETE",
      "/api/v1/incidents/:id/access/:userId",
      ({ params }) => {
        const i = find(params.id!);
        const list = access.get(params.id!) ?? [];
        if (!i || !list.includes(params.userId!)) return notFound();
        access.set(
          i.id,
          list.filter((u) => u !== params.userId),
        );
        log(i, "access_revoked", { data: { userId: params.userId } });
        return { status: 204 };
      },
    ],
    [
      "GET",
      "/api/v1/incident-stats",
      ({ query }) => {
        const pid = query.get("projectId");
        const seen = incidents.filter(
          (i) =>
            visible(i) &&
            (!pid ||
              (i.projectId ?? (i.monitorId ? ctx.monitorProject(i.monitorId) : null)) === pid),
        );
        const count = (key: (i: Incident) => string) =>
          seen.reduce<Record<string, number>>((acc, i) => {
            acc[key(i)] = (acc[key(i)] ?? 0) + 1;
            return acc;
          }, {});
        return {
          body: {
            from: query.get("from"),
            to: query.get("to"),
            total: seen.length,
            open: seen.filter((i) => i.status !== "resolved").length,
            bySeverity: count((i) => i.severity ?? "none"),
            bySource: count((i) => i.source),
            acknowledge: { p50Seconds: 240, p90Seconds: 1260 },
            mitigate: { p50Seconds: 2700, p90Seconds: 9000 },
            resolve: { p50Seconds: 5400, p90Seconds: 86_400 },
            recurrence: [{ monitorId: "m-3", incidents: 3 }],
          },
        };
      },
    ],
    [
      "GET",
      "/api/v1/security-findings/:id",
      ({ params }) => {
        const f = findings.find((x) => x.id === params.id);
        return f ? { body: f } : notFound();
      },
    ],
    [
      "GET",
      "/api/v1/security-finding-stats",
      ({ query }) => {
        const pid = query.get("projectId");
        const mine = findings.filter((f) => !pid || f.projectId === pid);
        const open = mine.filter((f) => ["open", "triaged", "in_progress"].includes(f.status));
        const today = new Date().toISOString().slice(0, 10);
        const count = (sev: string) => open.filter((f) => f.severity === sev).length;
        return {
          body: {
            total: mine.length,
            open: open.length,
            overdue: open.filter((f) => f.dueOn && f.dueOn < today).length,
            unassigned: open.filter((f) => !f.assigneeUserId).length,
            fixedLast30Days: mine.filter((f) => f.status === "fixed").length,
            openBySeverity: {
              critical: count("critical"),
              high: count("high"),
              medium: count("medium"),
              low: count("low"),
              info: count("info"),
            },
            oldestOpenSeconds: open.length ? 86400 : null,
          },
        };
      },
    ],
    [
      "GET",
      "/api/v1/security-findings",
      ({ query }) => {
        const pid = query.get("projectId");
        const status = query.get("status");
        const items = findings.filter(
          (f) =>
            (f.projectId === null || ctx.projectIds().includes(f.projectId)) &&
            (!pid || f.projectId === pid) &&
            (!status || f.status === status),
        );
        return { body: pageOf(items, query) };
      },
    ],
    [
      "POST",
      "/api/v1/security-findings",
      ({ body }) => {
        if (!String(body.title ?? "").trim()) return invalid("title", "is required");
        const projectId = body.projectId ? String(body.projectId) : null;
        const number =
          Math.max(0, ...findings.filter((f) => f.projectId === projectId).map((f) => f.number)) +
          1;
        const f: S["SecurityFinding"] = {
          openFollowups: 0,
          overdueFollowups: 0,
          id: nextId("sf"),
          projectId,
          number,
          title: String(body.title),
          description: String(body.description ?? ""),
          severity: body.severity as S["SecurityFindingSeverity"],
          cvssVector: (body.cvssVector as string | undefined) ?? null,
          cvssScore: (body.cvssScore as number | undefined) ?? null,
          status: (body.status as S["SecurityFindingStatus"] | undefined) ?? "open",
          component: (body.component as string | undefined) ?? null,
          incidentId: (body.incidentId as string | undefined) ?? null,
          dueOn: (body.dueOn as string | undefined) ?? null,
          reportedBy: String(body.reportedBy ?? ""),
          createdBy: me(),
          assigneeUserId: (body.assigneeUserId as string | undefined) ?? null,
          createdAt: new Date().toISOString(),
          updatedAt: new Date().toISOString(),
          version: 1,
        };
        findings.unshift(f);
        return { status: 201, body: f };
      },
    ],
    [
      "GET",
      "/api/v1/security-findings/:id",
      ({ params }) => {
        const f = findings.find((x) => x.id === params.id);
        return f ? { body: f } : notFound();
      },
    ],
    [
      "POST",
      "/api/v1/security-findings/:id/move",
      ({ params, body }) => {
        const f = findings.find((x) => x.id === params.id);
        if (!f) return notFound();
        if (body.version !== f.version) return conflict();
        const to = body.organization === true ? null : String(body.projectId);
        if (to === f.projectId || (to !== null && !ctx.projectIds().includes(to)))
          return invalid(to ? "projectId" : "organization", "it is already there");
        f.projectId = to;
        f.number = nextNumber(to, "finding");
        f.version++;
        f.updatedAt = new Date().toISOString();
        return { body: f };
      },
    ],
    [
      "PATCH",
      "/api/v1/security-findings/:id",
      ({ params, body }) => {
        const f = findings.find((x) => x.id === params.id);
        if (!f) return notFound();
        if (body.version !== f.version) return conflict();
        const { version: _v, clear, ...changes } = body;
        Object.assign(f, changes);
        for (const key of (clear as string[] | undefined) ?? []) {
          (f as Record<string, unknown>)[key] = null;
        }
        f.version++;
        f.updatedAt = new Date().toISOString();
        return { body: f };
      },
    ],
  ];
}
