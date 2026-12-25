import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Link, useParams } from "react-router-dom";
import { errorMeta } from "../../api/client";
import {
  createFindingFollowup,
  deleteFindingFollowup,
  getManagedIncident,
  getSecurityFinding,
  incidentKeys,
  listFindingFollowups,
  moveSecurityFinding,
  updateFindingFollowup,
} from "../../api/endpoints";
import { useToast } from "../../components/Toasts";
import { Badge, Button, ErrorState, Loading, Skeleton } from "../../components/ui";
import { formatAgo, formatDateTime } from "../../lib/format";
import {
  canManageFinding,
  FINDING_STATUS_LABELS,
  incidentErrorMessage,
  incidentRef,
  incidentTitle,
  isFeatureUnavailable,
  isFindingOverdue,
  isNotFound,
} from "../../lib/incidents";
import { usePermissions } from "../../lib/permissions";
import { useProjectScope } from "../../lib/useProjectScope";
import { Markdown } from "../../lib/markdown";
import { useNow } from "../../lib/useNow";
import { FollowupsPanel } from "./IncidentFollowups";
import { FindingForm, FindingSeverity } from "./SecurityFindings";
import { FeatureUnavailable, MoveDialog, useIncidentFeature, usePeople } from "./shared";

/** One finding in full: everything the register row only hints at, and the way to edit it. */
export default function FindingDetails() {
  return useIncidentFeature() ? <Details /> : <FeatureUnavailable />;
}

function Details() {
  const { findingId = "" } = useParams();
  const can = usePermissions();
  const scope = useProjectScope();
  const now = useNow(60_000);
  const [editing, setEditing] = useState(false);
  const [moving, setMoving] = useState(false);
  const queryClient = useQueryClient();
  const finding = useQuery({
    queryKey: incidentKeys.finding(findingId),
    queryFn: () => getSecurityFinding(findingId),
  });
  const f = finding.data;
  const people = usePeople(f?.projectId ?? null, "security");
  const toast = useToast();
  const linked = useQuery({
    queryKey: incidentKeys.one(f?.incidentId ?? ""),
    queryFn: () => getManagedIncident(f!.incidentId!),
    enabled: Boolean(f?.incidentId),
  });

  if (finding.isPending) {
    return (
      <Loading label="Loading the finding…" className="pt-10">
        <Skeleton className="h-8 w-64" />
        <Skeleton className="w-1/2" />
      </Loading>
    );
  }
  if (finding.isError) {
    if (isFeatureUnavailable(finding.error)) return <FeatureUnavailable />;
    if (isNotFound(finding.error)) {
      return (
        <section className="flex flex-col items-start gap-4 py-10">
          <h1 className="text-headline font-semibold tracking-[-0.02em] sm:text-display">
            Finding not found
          </h1>
          <p className="text-muted-foreground">
            It does not exist, or you are not allowed to see it.
          </p>
          <Link to="/security-findings" className="underline">
            All findings
          </Link>
        </section>
      );
    }
    // A failed refetch keeps the page, and with it the text of an open form.
    if (!finding.data)
      return (
        <div className="pt-10">
          <ErrorState
            title="Cannot load the finding"
            detail={incidentErrorMessage(finding.error)}
            meta={errorMeta(finding.error)}
            onRetry={() => void finding.refetch()}
          />
        </div>
      );
  }
  if (!f) return null;
  const moveProjects = can.projects.filter(
    (p) => p.projectId !== f.projectId && can.inProject(p.projectId, "security.manage"),
  );
  const moveOrganization = f.projectId !== null && can.orgSecurity("security.manage");

  const project = f.projectId
    ? scope.projects.data?.items.find((p) => p.id === f.projectId)?.name
    : "Whole organization";
  const canManage = canManageFinding(can, f);
  const overdue = isFindingOverdue(f, now);

  return (
    <article className="flex flex-col gap-6 pt-6 sm:pt-10">
      <Link
        to="/security-findings"
        className="self-start text-caption text-muted-foreground underline"
      >
        ← Security findings
      </Link>
      <header className="flex flex-col gap-3">
        <div className="flex flex-wrap items-center gap-2">
          <span className="font-mono text-mono text-muted-foreground">FND-{f.number}</span>
          {project && <Badge>{project}</Badge>}
        </div>
        <h1 className="text-headline leading-[1.15] font-semibold tracking-[-0.02em] [overflow-wrap:anywhere] sm:text-display">
          {f.title}
        </h1>
        <div className="flex flex-wrap items-center gap-2">
          <FindingSeverity severity={f.severity} />
          <Badge>{FINDING_STATUS_LABELS[f.status]}</Badge>
          {overdue && <Badge tone="danger">Overdue</Badge>}
        </div>
        {canManage && !editing && (
          <div className="flex flex-wrap gap-2">
            <Button variant="secondary" onClick={() => setEditing(true)}>
              Edit finding
            </Button>
            {(moveOrganization || moveProjects.length > 0) && (
              <Button variant="ghost" onClick={() => setMoving(true)}>
                Move…
              </Button>
            )}
          </div>
        )}
      </header>

      {moving && (
        <MoveDialog
          title="Move this finding?"
          projects={moveProjects}
          organization={moveOrganization}
          describe={(to) =>
            `The finding gets the next number of ${to === null ? "the whole organization" : "the new project"}. Its linked incident, responsible person and follow-up owners must be valid there; if one is not, the move is refused and names it, so you can change it first.`
          }
          move={(to) => moveSecurityFinding(f.id, to, f.version)}
          onClose={() => setMoving(false)}
          onDone={(moved) => {
            setMoving(false);
            queryClient.setQueryData(incidentKeys.finding(f.id), moved);
            void queryClient.invalidateQueries({ queryKey: incidentKeys.findingsAll });
            toast(`Finding moved, now FND-${moved.number}`);
          }}
          fail={(err) => toast(`Could not move the finding. ${incidentErrorMessage(err)}`, "error")}
        />
      )}

      {editing && (
        <FindingForm
          finding={f}
          projectId={f.projectId ?? undefined}
          onDone={() => setEditing(false)}
        />
      )}

      <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2 text-caption sm:max-w-[720px]">
        <dt className="text-muted-foreground">Responsible</dt>
        <dd>{f.assigneeUserId ? people.nameOf(f.assigneeUserId) : "Nobody"}</dd>
        <dt className="text-muted-foreground">Due</dt>
        <dd>{f.dueOn ?? "No due day"}</dd>
        <dt className="text-muted-foreground">Component</dt>
        <dd className="[overflow-wrap:anywhere]">{f.component ?? "—"}</dd>
        <dt className="text-muted-foreground">CVSS</dt>
        <dd className="font-mono text-mono [overflow-wrap:anywhere]">
          {f.cvssScore !== null ? f.cvssScore.toFixed(1) : "—"}
          {f.cvssVector && <span className="block text-subtle-foreground">{f.cvssVector}</span>}
        </dd>
        <dt className="text-muted-foreground">Reported by</dt>
        <dd className="[overflow-wrap:anywhere]">{f.reportedBy || "—"}</dd>
        <dt className="text-muted-foreground">Recorded</dt>
        <dd>
          <time dateTime={f.createdAt}>{formatDateTime(f.createdAt)}</time> (
          {formatAgo(f.createdAt, now)}
          {f.createdBy ? `, by ${people.nameOf(f.createdBy)}` : ""})
        </dd>
        <dt className="text-muted-foreground">Last changed</dt>
        <dd>
          <time dateTime={f.updatedAt}>{formatDateTime(f.updatedAt)}</time>
        </dd>
        <dt className="text-muted-foreground">Linked incident</dt>
        <dd>
          {f.incidentId ? (
            <Link to={`/incidents/${f.incidentId}`} className="underline">
              {linked.data
                ? `${incidentRef(linked.data) ?? ""} ${incidentTitle(linked.data)}`.trim()
                : "Open the incident"}
            </Link>
          ) : (
            "None"
          )}
        </dd>
      </dl>

      <section aria-label="Description" className="flex max-w-[720px] flex-col gap-2">
        <h2 className="eyebrow">Description</h2>
        {f.description ? (
          <Markdown source={f.description} />
        ) : (
          <p className="text-muted-foreground">No description.</p>
        )}
      </section>

      <div className="max-w-[720px]">
        <FollowupsPanel
          scope={{
            key: incidentKeys.findingFollowups(f.id),
            list: () => listFindingFollowups(f.id),
            create: (body) => createFindingFollowup(f.id, body),
            update: (id, body) => updateFindingFollowup(f.id, id, body),
            remove: (id) => deleteFindingFollowup(f.id, id),
            canDelete: () => canManage,
            canUpdate: canManage,
            nameOf: people.nameOf,
            // Only somebody who may change findings can own a follow-up (the server refuses others).
            people: people.people.filter(
              (p) => !p.role || p.role === "owner" || p.role === "maintainer",
            ),
            fail: (err, what) => toast(`${what} ${incidentErrorMessage(err)}`),
          }}
        />
      </div>
    </article>
  );
}
