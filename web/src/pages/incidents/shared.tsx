import { useMutation, useQuery } from "@tanstack/react-query";
import { useMemo, useState, type ReactNode } from "react";
import { ApiError } from "../../api/client";
import {
  listIncidentPeople,
  listProjectMembers,
  queryKeys,
  type IncidentSeverity,
  type IncidentStatus,
  type ManagedIncident,
  type ProjectMember,
  type ProjectPermissions,
} from "../../api/endpoints";
import { useAuth } from "../../auth/AuthProvider";
import {
  Badge,
  ConfirmDialog,
  DiamondShape,
  DotShape,
  Field,
  Select,
  TriangleShape,
} from "../../components/ui";
import { INCIDENT_FEATURE, SEVERITY_LABELS, STATUS_LABELS } from "../../lib/incidents";

/** Whether the organization's plan has incident management (the server checks it again). */
export function useIncidentFeature(): boolean {
  return useAuth().session?.features.includes(INCIDENT_FEATURE) ?? false;
}

/** What the page shows when the plan has no incident management. */
export function FeatureUnavailable() {
  return (
    <section className="flex flex-col items-start gap-3 py-10">
      <h1 className="text-headline font-semibold tracking-[-0.02em] sm:text-display">Incidents</h1>
      <div className="flex max-w-[560px] flex-col gap-2 surface px-5 py-5">
        <h2 className="text-lead font-semibold">Incident management is not available</h2>
        <p className="text-muted-foreground">
          Your organization&apos;s plan does not include incident management. Incidents opened by
          monitors still appear on each monitor&apos;s page, and alerts keep working. Ask the person
          who runs this Proreta installation to enable the feature for your plan.
        </p>
      </div>
    </section>
  );
}

/** Severity is a word; the two highest also get a shape and a tint. */
export function SeverityBadge({ severity }: { severity: IncidentSeverity | null }) {
  if (!severity) return <Badge tone="deleted">No severity</Badge>;
  const label = SEVERITY_LABELS[severity];
  if (severity === "sev1")
    return (
      <Badge tone="danger" icon={<TriangleShape size="small" />}>
        {label}
      </Badge>
    );
  if (severity === "sev2")
    return (
      <Badge tone="warning" icon={<DiamondShape />}>
        {label}
      </Badge>
    );
  return <Badge>{label}</Badge>;
}

/** Unresolved is amber with a diamond; resolved is a quiet dot. */
export function IncidentStatusBadge({ status }: { status: IncidentStatus }) {
  return status === "resolved" ? (
    <Badge icon={<DotShape className="text-success" />}>Resolved</Badge>
  ) : (
    <Badge tone="warning" icon={<DiamondShape />}>
      {STATUS_LABELS[status]}
    </Badge>
  );
}

export function VisibilityBadge({ incident }: { incident: Pick<ManagedIncident, "visibility"> }) {
  return incident.visibility === "restricted" ? <Badge tone="inverse">Restricted</Badge> : null;
}

export interface Person {
  userId: string;
  name: string;
  /** The effective project role; unset for the organization's people, whom the server already filters. */
  role?: string;
}

type IncidentPerson = Awaited<ReturnType<typeof listIncidentPeople>>["items"][number];

const toPeople = (answer: { items: (ProjectMember | IncidentPerson)[] }): Person[] =>
  answer.items.map((m) =>
    "effectiveRole" in m
      ? { userId: m.userId, name: m.displayName || m.login || "Unnamed", role: m.effectiveRole }
      : { userId: m.userId, name: m.name },
  );

/**
 * The people who may be named on an incident (commander, follow-up owner, access list): the
 * project's members, or the organization's for a Specula incident, which has no project.
 */
export function usePeople(projectId: string | null, kind: "manual" | "security" = "manual") {
  const query = useQuery({
    queryKey: projectId
      ? queryKeys.projectMembers(projectId)
      : [...queryKeys.members, "incident", kind],
    // The answer is cached as it came: the member pages keep it under the same key.
    queryFn: (): Promise<{ items: (ProjectMember | IncidentPerson)[] }> =>
      projectId ? listProjectMembers(projectId) : listIncidentPeople(kind),
    select: toPeople,
    staleTime: 60_000,
  });
  return useMemo(() => {
    const people = query.data ?? [];
    const byId = new Map(people.map((p) => [p.userId, p.name]));
    return {
      people,
      isError: query.isError,
      /** A name for an id; a person who left keeps a neutral label. */
      nameOf: (userId: string | null | undefined) =>
        userId ? (byId.get(userId) ?? "a former member") : "nobody",
    };
  }, [query.data, query.isError]);
}

/** Said next to a select whose list firstMatches did not read to the end. */
export const INCOMPLETE_LIST = "Older entries may be missing from this list.";

/**
 * The newest records that fit a select, read page by page until there are 100 of them or 10 pages
 * were read. `more` says that older ones may exist.
 */
export async function firstMatches<T>(
  page: (cursor?: string) => Promise<{ items: T[]; nextCursor: string | null }>,
  match: (item: T) => boolean,
): Promise<{ items: T[]; more: boolean }> {
  const items: T[] = [];
  let cursor: string | undefined;
  for (let n = 0; n < 10 && items.length < 100; n++) {
    const next = await page(cursor);
    items.push(...next.items.filter(match));
    if (!next.nextCursor) return { items, more: false };
    cursor = next.nextCursor;
  }
  return { items, more: true };
}

/** Badges for an incident that waits for an approval or whose postmortem waits for review (lists and the header). */
export function ApprovalBadge({ incident }: { incident: ManagedIncident }) {
  return (
    <>
      {(incident.pendingApprovals ?? []).length > 0 && <Badge tone="warning">Needs approval</Badge>}
      {incident.postmortemStatus === "in_review" && (
        <Badge tone="warning">Postmortem in review</Badge>
      )}
    </>
  );
}

const ORGANIZATION = "organization";
/** What the server names in a refused move, besides the target itself. */
const MOVE_BLOCKERS: Record<string, string> = {
  commanderUserId: "Commander",
  followupOwnerUserId: "Follow-up owner",
  assigneeUserId: "Responsible",
  incidentId: "Linked incident",
};

/**
 * Moves an incident or a finding to another project or to the whole organization. The caller
 * offers only the places the person may move to; a refusal on a person or a link stays in the
 * dialog, anything else closes it and goes to `fail`.
 */
export function MoveDialog<T>({
  title,
  projects,
  organization,
  describe,
  move,
  onClose,
  onDone,
  fail,
}: {
  title: string;
  projects: ProjectPermissions[];
  organization: boolean;
  /** What happens when moving to the project (null: the organization). */
  describe: (projectId: string | null) => ReactNode;
  move: (projectId: string | null) => Promise<T>;
  onClose: () => void;
  onDone: (moved: T) => void;
  fail: (err: unknown, what: string) => void;
}) {
  const [target, setTarget] = useState("");
  const [errors, setErrors] = useState<Record<string, string>>({});
  const to = target === ORGANIZATION ? null : target;
  const mutation = useMutation({
    mutationFn: () => move(to),
    onSuccess: onDone,
    onError: (err) => {
      if (err instanceof ApiError && err.status === 422 && err.fieldErrors.length > 0) {
        setErrors(err.fieldErrorMap());
        return;
      }
      onClose();
      fail(err, "Could not move it.");
    },
  });
  const blockers = Object.entries(MOVE_BLOCKERS).filter(([field]) => errors[field]);
  return (
    <ConfirmDialog
      title={title}
      confirmLabel="Move"
      confirmVariant="primary"
      busy={mutation.isPending}
      onConfirm={() => {
        if (!target) setErrors({ projectId: "Choose where to move it." });
        else mutation.mutate();
      }}
      onCancel={onClose}
    >
      <Field label="Move to" error={errors.projectId ?? errors.organization}>
        {(c) => (
          <Select
            {...c}
            value={target}
            onChange={(e) => {
              setTarget(e.target.value);
              setErrors({});
            }}
          >
            <option value="">Choose a place</option>
            {organization && <option value={ORGANIZATION}>Whole organization</option>}
            {projects.map((p) => (
              <option key={p.projectId} value={p.projectId}>
                {p.name}
              </option>
            ))}
          </Select>
        )}
      </Field>
      {target && <p>{describe(to)}</p>}
      {blockers.map(([field, label]) => (
        <p key={field} role="alert" className="text-down">
          {label}: {errors[field]}
        </p>
      ))}
    </ConfirmDialog>
  );
}
