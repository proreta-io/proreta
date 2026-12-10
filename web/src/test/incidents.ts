import type {
  IncidentDeadline,
  IncidentEvent,
  IncidentFollowup,
  IncidentStats,
  ManagedIncident,
  Postmortem,
  SecurityFinding,
} from "../api/endpoints";
import { json, problem, session } from "./utils";

/** Fixtures for the incident pages: one project "Payments" (p1) and three people. */

export const featured = { ...session, features: ["incident_management"] };

export const meAs = (role: string, features = featured.features) => ({
  "GET /api/v1/auth/me": () => json({ ...featured, role, features }),
});

export const projectOf = (role: string | null = "owner") => ({
  id: "p1",
  name: "Payments",
  slug: "payments",
  isDefault: true,
  allMembers: true,
  role,
  monitorCount: 1,
  channelCount: 0,
  createdAt: "2026-11-01T00:00:00Z",
  updatedAt: "2026-11-01T00:00:00Z",
});

const member = (userId: string, displayName: string) => ({
  userId,
  login: `${displayName.toLowerCase()}@example.com`,
  displayName,
  organizationRole: "member",
  projectRole: null,
  effectiveRole: "member",
  explicit: false,
  allProjects: true,
});

/** The session, the project and what the detail panels read, for a person with `role`. */
export const base = (role = "owner") => ({
  ...meAs(role),
  "GET /api/v1/projects": () => json({ items: [projectOf(role)] }),
  "GET /api/v1/projects/p1/members": () =>
    json({ items: [member("u1", "Admin"), member("u2", "Bob"), member("u3", "Carol")] }),
  "GET /api/v1/monitors": () =>
    json({
      items: [
        { id: "m1", name: "Checkout API" },
        { id: "m2", name: "Website" },
      ],
    }),
  "GET /api/v1/status-pages": () =>
    json({ items: [{ id: "sp1", projectId: null, title: "Acme status", published: true }] }),
});

export const incident = (over: Partial<ManagedIncident> = {}): ManagedIncident => ({
  id: "i1",
  source: "manual",
  status: "investigating",
  projectId: "p1",
  number: 12,
  numberKind: "incident",
  title: "Card payments slow in Europe",
  publicTitle: null,
  severity: "sev2",
  summary: "Authorisations take 8 s at p95.",
  commanderUserId: null,
  createdBy: "u1",
  startedAt: "2026-12-04T10:00:00Z",
  detectedAt: "2026-12-04T09:58:00Z",
  acknowledgedAt: null,
  mitigatedAt: null,
  resolvedAt: null,
  resolveReason: null,
  awareAt: null,
  visibility: "tenant",
  reason: null,
  monitorId: null,
  speculaId: null,
  createdAt: "2026-12-04T10:00:00Z",
  updatedAt: "2026-12-04T10:05:00Z",
  version: 3,
  monitorIds: ["m1"],
  statusPageIds: [],
  tags: ["db"],
  ...over,
});

export const event = (over: Partial<IncidentEvent> = {}): IncidentEvent => ({
  id: "e1",
  incidentId: "i1",
  at: "2026-12-04T10:00:00Z",
  kind: "created",
  audience: "internal",
  actorUserId: "u1",
  actorLabel: "Admin",
  body: "",
  data: {},
  redactedAt: null,
  redactedBy: null,
  ...over,
});

export const followup = (over: Partial<IncidentFollowup> = {}): IncidentFollowup => ({
  id: "f1",
  incidentId: "i1",
  findingId: null,
  title: "Alert on the p95",
  ownerUserId: "u2",
  status: "outstanding",
  dueOn: "2026-12-20",
  externalUrl: "https://tickets.example.com/PAY-1",
  notes: "",
  createdBy: "u1",
  createdAt: "2026-12-04T11:00:00Z",
  updatedAt: "2026-12-04T11:00:00Z",
  completedAt: null,
  ...over,
});

export const postmortem = (over: Partial<Postmortem> = {}): Postmortem => ({
  id: "pm1",
  incidentId: "i1",
  status: "draft",
  bodyMd: "# Summary\n\nThe pool was too small.",
  publicBodyMd: "",
  templateVersion: 1,
  publishedAt: null,
  createdBy: "u1",
  updatedBy: "u1",
  createdAt: "2026-12-04T12:00:00Z",
  updatedAt: "2026-12-04T12:00:00Z",
  version: 2,
  ...over,
});

export const deadline = (over: Partial<IncidentDeadline> = {}): IncidentDeadline => ({
  id: "d1",
  incidentId: "i1",
  label: "NIS2 early warning (24 h)",
  preset: "nis2_early_24h",
  dueAt: new Date(Date.now() + 4 * 3_600_000).toISOString(),
  doneAt: null,
  doneBy: null,
  createdBy: "u1",
  createdAt: "2026-12-04T10:00:00Z",
  ...over,
});

export const finding = (over: Partial<SecurityFinding> = {}): SecurityFinding => ({
  openFollowups: 0,
  overdueFollowups: 0,
  id: "sf1",
  projectId: "p1",
  number: 6,
  title: "TLS 1.0 still accepted",
  description: "",
  severity: "medium",
  cvssVector: "CVSS:3.1/AV:N/AC:H/PR:N/UI:N/S:U/C:L/I:N/A:N",
  cvssScore: 3.7,
  status: "triaged",
  component: "webhooks-legacy",
  incidentId: null,
  dueOn: null,
  reportedBy: "Scanner",
  createdBy: "u1",
  assigneeUserId: null,
  createdAt: "2026-12-01T00:00:00Z",
  updatedAt: "2026-12-01T00:00:00Z",
  version: 2,
  ...over,
});

export const stats = (over: Partial<IncidentStats> = {}): IncidentStats => ({
  from: "2026-11-05T00:00:00Z",
  to: "2026-12-05T00:00:00Z",
  total: 4,
  open: 2,
  bySeverity: { sev1: 1, sev2: 3 },
  bySource: { manual: 3, monitor: 1 },
  acknowledge: { p50Seconds: 240, p90Seconds: 1260 },
  mitigate: { p50Seconds: null, p90Seconds: null },
  resolve: { p50Seconds: 5400, p90Seconds: null },
  recurrence: [],
  ...over,
});

const PROBLEM = "urn:proreta:problem:";
export const incidentProblem = (status: number, kind: string, detail?: string) =>
  problem(status, kind, { type: `${PROBLEM}${kind}`, ...(detail ? { detail } : {}) });

/** The requests the mock received for one method and path, with their parsed JSON bodies. */
export async function sent(mock: { mock: { calls: unknown[][] } }, method: string, path: string) {
  const matching = mock.mock.calls
    .map(([r]) => r as Request)
    .filter((r) => r.method === method && new URL(r.url).pathname === path);
  return Promise.all(
    matching.map(async (r) => {
      const text = await r.clone().text();
      return { url: new URL(r.url), body: text ? (JSON.parse(text) as unknown) : undefined };
    }),
  );
}
