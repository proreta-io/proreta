import { useQuery } from "@tanstack/react-query";
import { useMemo } from "react";
import {
  listMembersPage,
  listProjectMembers,
  queryKeys,
  type IncidentSeverity,
  type IncidentStatus,
  type ManagedIncident,
} from "../../api/endpoints";
import { useAuth } from "../../auth/AuthProvider";
import { Badge, DiamondShape, DotShape, TriangleShape } from "../../components/ui";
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
  /** Set for the organization's own people: who may work on organization incidents and security. */
  worksIncidents?: boolean;
  worksSecurity?: boolean;
}

/**
 * The people who may be named on an incident (commander, follow-up owner, access list): the
 * project's members, or the organization's for a Specula incident, which has no project.
 */
export function usePeople(projectId: string | null) {
  const query = useQuery({
    queryKey: projectId ? queryKeys.projectMembers(projectId) : [...queryKeys.members, "first"],
    queryFn: async (): Promise<Person[]> =>
      projectId
        ? (await listProjectMembers(projectId)).items.map((m) => ({
            userId: m.userId,
            name: m.displayName || m.login || "Unnamed",
          }))
        : (await listMembersPage()).items.map((m) => {
            const manager = m.role === "owner" || m.role === "maintainer";
            return {
              userId: m.userId,
              name: m.displayName || m.login || "Unnamed",
              // Who may work on organization incidents and on organization security (mirrors the server).
              worksIncidents: manager || m.role === "member" || m.incidentAccess === "work",
              worksSecurity: manager || m.securityAccess === "work",
            };
          }),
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
