import { ApiError, errorMessage } from "../api/client";
import type { Permissions } from "./permissions";
import type {
  IncidentDeadlinePreset,
  IncidentEvent,
  IncidentFollowupStatus,
  IncidentSeverity,
  IncidentSource,
  IncidentStatus,
  ManagedIncident,
  PostmortemStatus,
  SecurityFinding,
  SecurityFindingSeverity,
  SecurityFindingStatus,
  StatusPageImpact,
} from "../api/endpoints";

/** The plan feature every incident operation needs (403 feature-unavailable without it). */
export const INCIDENT_FEATURE = "incident_management";

const PROBLEM = "urn:proreta:problem:";
export const INCIDENT_PROBLEMS = {
  conflict: `${PROBLEM}incident-conflict`,
  automatic: `${PROBLEM}incident-automatic`,
  resolved: `${PROBLEM}incident-resolved`,
  invalidTransition: `${PROBLEM}invalid-transition`,
  limit: `${PROBLEM}incident-limit`,
  restricted: `${PROBLEM}incident-restricted`,
  postmortemRule: `${PROBLEM}postmortem-rule`,
  featureUnavailable: `${PROBLEM}feature-unavailable`,
} as const;

export const STATUS_LABELS: Record<IncidentStatus, string> = {
  open: "Open",
  investigating: "Investigating",
  identified: "Identified",
  mitigated: "Mitigated",
  resolved: "Resolved",
};

export const SEVERITIES: IncidentSeverity[] = ["sev1", "sev2", "sev3", "sev4"];

export const SEVERITY_LABELS: Record<IncidentSeverity, string> = {
  sev1: "SEV1 critical",
  sev2: "SEV2 major",
  sev3: "SEV3 minor",
  sev4: "SEV4 low",
};

export const SOURCE_LABELS: Record<IncidentSource, string> = {
  monitor: "Monitor",
  specula: "Specula",
  manual: "Manual",
  security: "Security",
};

export const isAutomatic = (i: Pick<ManagedIncident, "source">) =>
  i.source === "monitor" || i.source === "specula";

/** How long before an incident started a monitor may have gone down and still be suggested for it. */
export const RELATED_MONITOR_MINUTES = 30;

/**
 * The monitors worth linking to an open incident: down, not linked yet, and down since shortly
 * before the incident started or at any time after.
 */
export function relatedMonitors<M extends { id: string; status: string; statusSince: string }>(
  i: Pick<ManagedIncident, "startedAt" | "resolvedAt" | "monitorId" | "monitorIds">,
  monitors: M[],
): M[] {
  if (i.resolvedAt !== null) return [];
  const from = Date.parse(i.startedAt) - RELATED_MONITOR_MINUTES * 60_000;
  return monitors.filter(
    (m) =>
      m.status === "down" &&
      m.id !== i.monitorId &&
      !(i.monitorIds ?? []).includes(m.id) &&
      Date.parse(m.statusSince) >= from,
  );
}

/** A manual incident of the whole organization: it has no project. */
export const isOrganizationIncident = (i: Pick<ManagedIncident, "source" | "projectId">) =>
  (i.source === "manual" || i.source === "security") && i.projectId === null;

/**
 * "INC-12" for manual incidents, "SEC-3" for restricted ones (they are numbered apart, so hidden
 * incidents leave no gaps), "ORG-2" for those of the whole organization; automatic incidents have
 * no number.
 */
export function incidentRef(
  i: Pick<ManagedIncident, "number" | "numberKind" | "source" | "projectId">,
): string | null {
  if (i.number === null) return null;
  if (isOrganizationIncident(i))
    return `ORG-${i.numberKind === "restricted" ? "SEC-" : ""}${i.number}`;
  return `${i.numberKind === "restricted" ? "SEC" : "INC"}-${i.number}`;
}

/** Where an incident lives, for a list: its project, "Whole organization" or "Organization" (Specula). */
export function scopeLabel(
  i: Pick<ManagedIncident, "source" | "projectId">,
  projects: { id: string; name: string }[] | undefined,
): string {
  if (i.projectId) return projects?.find((p) => p.id === i.projectId)?.name ?? "";
  return isOrganizationIncident(i) ? "Whole organization" : "Organization";
}

/** Whether the person holds a permission for this incident: in its project, or for an organization incident through the organization role or the matching access. */
export function incidentCan(
  can: Pick<Permissions, "org" | "inProject" | "orgIncident" | "orgSecurity">,
  i: Pick<ManagedIncident, "source" | "projectId">,
  permission: string,
): boolean {
  if (i.projectId) return can.inProject(i.projectId, permission);
  if (!isOrganizationIncident(i)) return can.org(permission);
  return i.source === "security" ? can.orgSecurity(permission) : can.orgIncident(permission);
}

/** Whether the person changes a finding: in its project, or for the organization's own through the organization role or security access. */
export function canManageFinding(
  can: Pick<Permissions, "inProject" | "orgSecurity">,
  f: Pick<SecurityFinding, "projectId">,
): boolean {
  return f.projectId
    ? can.inProject(f.projectId, "security.manage")
    : can.orgSecurity("security.manage");
}

/** The internal title, or a stand-in for an automatic incident nobody named. */
export function incidentTitle(i: Pick<ManagedIncident, "title" | "source" | "reason">): string {
  if (i.title.trim()) return i.title;
  if (i.source === "specula") return "Specula unreachable";
  return i.reason ? `Monitor failing (${i.reason.replaceAll("_", " ")})` : "Monitor failing";
}

/** The statuses a person can set (open belongs to automatic incidents). */
export type ManualStatus = Exclude<IncidentStatus, "open">;

const MANUAL_STATUSES: ManualStatus[] = ["investigating", "identified", "mitigated", "resolved"];

/**
 * The statuses a person may move the incident to, mirroring the server: any unresolved status of a
 * manual or security incident to any other, resolving from each; resolved is final, and automatic
 * incidents follow their checks.
 */
export function nextStatuses(i: Pick<ManagedIncident, "source" | "status">): ManualStatus[] {
  if (isAutomatic(i) || i.status === "resolved") return [];
  return MANUAL_STATUSES.filter((s) => s !== i.status);
}

/** Resolving needs the creator, the commander or incident.manage. */
export function mayResolve(
  i: Pick<ManagedIncident, "createdBy" | "commanderUserId">,
  userId: string | undefined,
  manages: boolean,
): boolean {
  return manages || (!!userId && (i.createdBy === userId || i.commanderUserId === userId));
}

const has = (err: unknown, type: string) => err instanceof ApiError && err.type === type;

/** The incident changed since it was read (stale `version`): reload, then try again. */
export const isConflict = (err: unknown) => has(err, INCIDENT_PROBLEMS.conflict);

/** The organization's plan has no incident management. */
export const isFeatureUnavailable = (err: unknown) =>
  has(err, INCIDENT_PROBLEMS.featureUnavailable);

export const isNotFound = (err: unknown) => err instanceof ApiError && err.status === 404;

/** Short UI copy for an error of an incident operation, the rule problems in plain words. */
export function incidentErrorMessage(err: unknown): string {
  if (!(err instanceof ApiError)) return errorMessage(err);
  switch (err.type) {
    case INCIDENT_PROBLEMS.conflict:
      return "Someone changed this incident since you opened it. Reload to see the latest version, then try again.";
    case INCIDENT_PROBLEMS.automatic:
      return "This incident was opened by a check and closes when the check recovers. You can annotate it, but not change its status or monitors.";
    case INCIDENT_PROBLEMS.resolved:
      return "This incident is resolved and cannot be reopened. Open a new incident for a recurrence.";
    case INCIDENT_PROBLEMS.invalidTransition:
      return err.detail ?? "That change is not possible in the current state.";
    case INCIDENT_PROBLEMS.limit:
      return err.detail ?? "This incident has reached a limit (entries, follow-ups or deadlines).";
    case INCIDENT_PROBLEMS.restricted:
      return "Restricted incidents are never shown on status pages. For a public statement, open a separate incident visible to the project and publish that one.";
    case INCIDENT_PROBLEMS.postmortemRule:
      return err.detail ?? "The postmortem cannot move to that status now.";
    case INCIDENT_PROBLEMS.featureUnavailable:
      return "Incident management is not part of your organization's plan.";
  }
  if (err.status === 404) return "This incident does not exist or you cannot see it.";
  if (err.status === 422 && err.fieldErrors.length > 0) {
    return err.fieldErrors.map((f) => `${f.field}: ${f.message}`).join(" ");
  }
  return errorMessage(err);
}

export const PRESET_LABELS: Record<IncidentDeadlinePreset, string> = {
  gdpr_72h: "GDPR notification (72 h from awareness)",
  nis2_early_24h: "NIS2 early warning (24 h from awareness)",
  nis2_notification_72h: "NIS2 incident notification (72 h from awareness)",
  nis2_final_1m: "NIS2 final report (1 month from awareness)",
  cra_early_24h: "CRA early warning (24 h from awareness)",
  cra_final_14d: "CRA final report (14 days after the fix)",
  custom: "Custom deadline",
};

export type CountdownTone = "done" | "overdue" | "soon" | "ok";

/**
 * A deadline as words: "Due in 2 d 4 h", "Overdue by 3 h", "Done". Soon is the last 24 hours;
 * minutes are shown only within the last hour, so the text changes at most once a minute.
 */
export function deadlineCountdown(
  dueAt: string,
  doneAt: string | null,
  now: number,
): { text: string; tone: CountdownTone } {
  if (doneAt) return { text: "Done", tone: "done" };
  const ms = new Date(dueAt).getTime() - now;
  const span = spanText(Math.abs(ms));
  if (ms <= 0) return { text: `Overdue by ${span}`, tone: "overdue" };
  return { text: `Due in ${span}`, tone: ms <= 86_400_000 ? "soon" : "ok" };
}

function spanText(ms: number): string {
  const minutes = Math.floor(ms / 60_000);
  const days = Math.floor(minutes / 1440);
  const hours = Math.floor((minutes % 1440) / 60);
  if (days > 0) return hours > 0 ? `${days} d ${hours} h` : `${days} d`;
  if (hours > 0) return `${hours} h ${minutes % 60} min`;
  return minutes > 0 ? `${minutes} min` : "less than a minute";
}

export const FOLLOWUP_STATUS_LABELS: Record<IncidentFollowupStatus, string> = {
  outstanding: "Outstanding",
  completed: "Completed",
  not_doing: "Not doing",
};

export const POSTMORTEM_STATUS_LABELS: Record<PostmortemStatus, string> = {
  draft: "Draft",
  in_review: "In review",
  approved: "Approved",
  published: "Published",
};

/** The postmortem moves of the server and whether each needs postmortem.publish. */
const POSTMORTEM_MOVES: {
  from: PostmortemStatus;
  to: PostmortemStatus;
  label: string;
  publish: boolean;
}[] = [
  { from: "draft", to: "in_review", label: "Send to review", publish: false },
  { from: "in_review", to: "draft", label: "Back to draft", publish: false },
  { from: "in_review", to: "approved", label: "Approve", publish: true },
  { from: "approved", to: "published", label: "Publish", publish: true },
  { from: "approved", to: "draft", label: "Back to draft", publish: true },
  { from: "published", to: "draft", label: "Unpublish and edit", publish: true },
];

export function postmortemMoves(status: PostmortemStatus, canPublish: boolean) {
  return POSTMORTEM_MOVES.filter((m) => m.from === status && (canPublish || !m.publish));
}

/** Only a draft or a postmortem in review can be edited. */
export const postmortemEditable = (status: PostmortemStatus) =>
  status === "draft" || status === "in_review";

export const FINDING_SEVERITIES: SecurityFindingSeverity[] = [
  "critical",
  "high",
  "medium",
  "low",
  "info",
];

/** A finding is open until it is fixed, accepted or dismissed as a false positive. */
export const isFindingOpen = (status: SecurityFindingStatus) =>
  status === "open" || status === "triaged" || status === "in_progress";

/** An open finding whose due day (a date, no time) has passed. */
export const isFindingOverdue = (
  f: { status: SecurityFindingStatus; dueOn: string | null },
  now: number,
) =>
  isFindingOpen(f.status) && f.dueOn !== null && f.dueOn < new Date(now).toISOString().slice(0, 10);

export const FINDING_STATUS_LABELS: Record<SecurityFindingStatus, string> = {
  open: "Open",
  triaged: "Triaged",
  in_progress: "In progress",
  fixed: "Fixed",
  accepted: "Accepted risk",
  false_positive: "False positive",
};

const TAG = /^[a-z0-9][a-z0-9-]{0,39}$/;

/** Tags typed as "db, eu-west" become the list the server stores; an error names the bad one. */
export function parseTags(raw: string): { tags: string[]; error?: string } {
  const tags = [
    ...new Set(
      raw
        .split(/[\s,]+/)
        .map((t) => t.toLowerCase())
        .filter(Boolean),
    ),
  ].sort();
  const bad = tags.find((t) => !TAG.test(t));
  if (bad) {
    return {
      tags,
      error: `“${bad}” is not a tag: use 1 to 40 lower-case letters, digits and hyphens, starting with a letter or digit.`,
    };
  }
  if (tags.length > 20) return { tags, error: "Use at most 20 tags." };
  return { tags };
}

/** An absolute https link without credentials, as the server accepts for follow-ups. */
export function validateHttpsUrl(raw: string): string | undefined {
  let url: URL;
  try {
    url = new URL(raw);
  } catch {
    return "Enter a full https:// address.";
  }
  if (url.protocol !== "https:" || !url.hostname) return "Use an https:// address.";
  if (url.username || url.password) return "Leave the user name and password out of the address.";
  if (raw.length > 2000) return "Use at most 2000 characters.";
  return undefined;
}

export const SHA256 = /^[0-9a-fA-F]{64}$/;

const CVSS_VECTOR = /^CVSS:[34]\.[0-9]\/[A-Za-z:/]{1,200}$/;

/** Checks a CVSS vector and score as reference data (the server validates, never computes). */
export function validateCvss(
  vector: string,
  score: string,
): { cvssVector?: string; cvssScore?: string } {
  const errors: { cvssVector?: string; cvssScore?: string } = {};
  if (vector.trim() && !CVSS_VECTOR.test(vector.trim())) {
    errors.cvssVector = "Use the form CVSS:3.1/AV:N/AC:L/…";
  }
  if (score.trim()) {
    const ok = /^(10(\.0)?|[0-9](\.[0-9])?)$/.test(score.trim());
    if (!ok) errors.cvssScore = "Enter 0.0 to 10.0 with at most one decimal.";
  }
  return errors;
}

/** An ISO time as the value of a datetime-local input, in the browser's time zone. */
export function toLocalInput(iso: string | null | undefined): string {
  if (!iso) return "";
  const d = new Date(iso);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/** A datetime-local value back to ISO (UTC); undefined when empty or invalid. */
export function fromLocalInput(value: string): string | undefined {
  if (!value) return undefined;
  const d = new Date(value);
  return Number.isNaN(d.getTime()) ? undefined : d.toISOString();
}

const str = (v: unknown) => (typeof v === "string" ? v : "");
/** The label of a value read from untyped event data, or the value itself. */
const labelOf = (labels: Record<string, string>, v: unknown) =>
  Object.hasOwn(labels, str(v)) ? labels[str(v)]! : str(v);

/** One line saying what a timeline entry records; the body, when there is one, is shown below it. */
export function eventSummary(
  e: IncidentEvent,
  nameOf: (userId: string) => string,
  projectName: (projectId: string) => string | undefined = () => undefined,
): string {
  const d = e.data;
  const status = (v: unknown) => labelOf(STATUS_LABELS, v);
  switch (e.kind) {
    case "created":
      return d.reason !== undefined ? "Opened by a failing check" : "Opened the incident";
    case "status_changed":
      return `Status ${status(d.from)} → ${status(d.to)}`;
    case "severity_changed":
      return `Severity ${str(d.from).toUpperCase() || "none"} → ${str(d.to).toUpperCase()}`;
    case "details_changed": {
      if (!Array.isArray(d.fields) || !d.fields.includes("projectId")) return "Edited the details";
      const from =
        typeof d.fromNumber === "number"
          ? ` (was ${incidentRef({
              number: d.fromNumber,
              numberKind: d.numberKind === "restricted" ? "restricted" : "incident",
              source: "manual",
              projectId: d.fromProjectId === null ? null : str(d.fromProjectId),
            })})`
          : "";
      if (d.toProjectId === null) return `Moved to the whole organization${from}`;
      const name = projectName(str(d.toProjectId));
      return `${name ? `Moved to project ${name}` : "Moved to another project"}${from}`;
    }
    case "update_posted":
      return "Posted a public update";
    case "note_added":
      return "Added an internal note";
    case "evidence_added":
      return "Recorded evidence";
    case "acknowledged":
      return "Acknowledged";
    case "paged":
      return `Paged ${nameOf(str(d.userId))}`;
    case "page_ended": {
      if (d.reason === "nobody_on_call") return "Nobody was on call, so nobody was paged";
      const who = nameOf(str(d.userId));
      if (d.state === "acknowledged")
        return d.reason
          ? `The page to ${who} ended: the incident is acknowledged`
          : `${who} acknowledged the page`;
      if (d.state === "no_answer") return `No answer to the page from ${who}`;
      if (d.state === "cancelled")
        return `The page to ${who} ended: the incident is ${d.reason === "incident_restricted" ? "restricted" : "resolved"}`;
      return `The page did not reach ${who}`;
    }
    case "commander_changed":
      return d.userId ? `Commander set to ${nameOf(str(d.userId))}` : "Commander cleared";
    case "monitor_linked":
      return "Linked a monitor";
    case "monitor_unlinked":
      return "Unlinked a monitor";
    case "project_linked":
      return "Listed a project as affected";
    case "project_unlinked":
      return "Took a project off the affected projects";
    case "page_published":
      return "Published on a status page";
    case "page_unpublished":
      return "Taken off a status page";
    case "tags_changed":
      return "Changed the tags";
    case "followup_added":
      return "Added a follow-up";
    case "followup_changed":
      return d.removed === true ? `Follow-up removed: ${e.body}` : "Changed a follow-up";
    case "deadline_added":
      return "Recorded a deadline";
    case "deadline_done":
      return "Marked a deadline done";
    case "postmortem_status_changed":
      return `Postmortem ${labelOf(POSTMORTEM_STATUS_LABELS, d.to)}`;
    case "postmortem_published":
      return "Published the postmortem";
    case "access_granted":
      return `Gave ${nameOf(str(d.userId))} access`;
    case "access_revoked":
      return `Removed ${nameOf(str(d.userId))} from the access list`;
    case "redacted":
      return "Redacted an entry";
    case "resolved":
      return d.reason === "recovered" ? "Resolved: the check recovered" : "Resolved";
    case "reopened":
      return "Reopened: the check failed again";
    case "merged":
      return d.intoId ? "Merged into" : "Merged in";
    default:
      return e.kind.replaceAll("_", " ");
  }
}

/** A manager may redact an entry that has text and is not redacted yet. */
export const redactable = (e: IncidentEvent) =>
  e.redactedAt === null && e.kind !== "redacted" && e.body.trim() !== "";

export const IMPACTS: StatusPageImpact[] = ["none", "degraded", "outage"];

export const IMPACT_LABELS: Record<StatusPageImpact, string> = {
  none: "List it only",
  degraded: "Degraded (orange)",
  outage: "Outage (red)",
};

/** The server's default for a first publication, so the form offers the same choice. */
export const defaultImpact = (severity: IncidentSeverity | null | undefined): StatusPageImpact =>
  severity === "sev1" ? "outage" : severity === "sev2" || severity === "sev3" ? "degraded" : "none";

/** The other incident of a "merged" entry: where to link and how to name it. */
export function mergedIncident(e: IncidentEvent): { id: string; label: string } | null {
  const d = e.data;
  const id = str(d.intoId) || str(d.incidentId);
  if (!id) return null;
  const ref =
    typeof d.number === "number"
      ? incidentRef({
          number: d.number,
          numberKind: d.numberKind === "restricted" ? "restricted" : "incident",
          source: "manual",
          projectId: "x",
        })
      : null;
  const title =
    str(d.title).trim() ||
    (d.reason ? `Monitor failing (${str(d.reason).replaceAll("_", " ")})` : "Monitor failing");
  return { id, label: [ref, title].filter(Boolean).join(" ") };
}
