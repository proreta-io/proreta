import {
  keepPreviousData,
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { errorMeta } from "../../api/client";
import {
  archiveResolvedIncidents,
  deleteArchivedIncidents,
  getIncidentStats,
  incidentKeys,
  listManagedIncidents,
  POLL_MS,
  type IncidentFilter,
  type IncidentSeverity,
  type IncidentSource,
  type IncidentStats,
  type IncidentStatus,
  type ManagedIncidentList,
} from "../../api/endpoints";
import {
  Badge,
  Button,
  Checkbox,
  ConfirmDialog,
  ErrorState,
  Metric,
  MetricStrip,
  Select,
  Skeleton,
  Table,
  Td,
  Th,
  Tr,
} from "../../components/ui";
import { useToast } from "../../components/Toasts";
import { formatAgo, formatDuration } from "../../lib/format";
import {
  incidentErrorMessage,
  incidentRef,
  incidentTitle,
  isOrganizationIncident,
  scopeLabel,
  isFeatureUnavailable,
  isNotFound,
  SEVERITIES,
  SEVERITY_LABELS,
  SOURCE_LABELS,
  STATUS_LABELS,
} from "../../lib/incidents";
import { usePermissions } from "../../lib/permissions";
import { useNow } from "../../lib/useNow";
import { useProjectScope } from "../../lib/useProjectScope";
import CreateIncidentForm from "./CreateIncidentForm";
import {
  FeatureUnavailable,
  IncidentStatusBadge,
  SeverityBadge,
  useIncidentFeature,
  usePeople,
  ApprovalBadge,
  VisibilityBadge,
} from "./shared";

const HOUR = 3_600_000;
const STATS_DAYS = 30;

/**
 * The incidents list. `/incidents` follows the shell's project filter (every project the user sees
 * when it is "all"); `/projects/:projectId/incidents` is one project's list.
 */
export default function Incidents() {
  const featured = useIncidentFeature();
  return featured ? <IncidentList /> : <FeatureUnavailable />;
}

function IncidentList() {
  const params = useParams();
  const scope = useProjectScope();
  const projectId = params.projectId ?? scope.projectId;
  const projectName = scope.projects.data?.items.find((p) => p.id === projectId)?.name;
  const can = usePermissions();
  const now = useNow(60_000);
  const navigate = useNavigate();
  const [filter, setFilter] = useState<IncidentFilter>({});
  const [creating, setCreating] = useState(false);
  const [clearing, setClearing] = useState(false);
  const [purging, setPurging] = useState(false);
  const toast = useToast();
  const queryClient = useQueryClient();
  const clear = useMutation({
    mutationFn: () => archiveResolvedIncidents(projectId ? { projectId } : {}),
    onSuccess: ({ archived }) => {
      setClearing(false);
      void queryClient.invalidateQueries({ queryKey: incidentKeys.all });
      toast(archived === 1 ? "1 incident archived" : `${archived} incidents archived`);
    },
    onError: (err) => {
      setClearing(false);
      toast(incidentErrorMessage(err), "error");
    },
  });
  const purge = useMutation({
    mutationFn: () => deleteArchivedIncidents(projectId ? { projectId } : {}),
    onSuccess: ({ deleted }) => {
      setPurging(false);
      void queryClient.invalidateQueries({ queryKey: incidentKeys.all });
      toast(deleted === 1 ? "Deleted 1 incident" : `Deleted ${deleted} incidents`);
    },
    onError: (err) => {
      setPurging(false);
      toast(incidentErrorMessage(err), "error");
    },
  });
  const people = usePeople(projectId ?? null);

  const list = useInfiniteQuery({
    queryKey: incidentKeys.list(projectId, filter),
    queryFn: ({ pageParam }) => listManagedIncidents(projectId, filter, pageParam),
    placeholderData: keepPreviousData,
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.nextCursor ?? undefined,
    select: (data): ManagedIncidentList => ({
      items: data.pages.flatMap((p) => p.items),
      nextCursor: data.pages.at(-1)!.nextCursor,
    }),
    refetchInterval: POLL_MS,
  });

  if (isFeatureUnavailable(list.error)) return <FeatureUnavailable />;
  if (params.projectId && isNotFound(list.error)) {
    return (
      <ErrorState
        title="Project not found"
        detail="It does not exist, or you are not a member of it."
      />
    );
  }

  const canCreate = projectId
    ? can.inProject(projectId, "incident.create")
    : can.anywhere("incident.create");
  const filtering = Object.values(filter).some(Boolean);
  const data = list.data;
  const showProject =
    !projectId &&
    ((scope.projects.data?.items.length ?? 0) > 1 || !!data?.items.some(isOrganizationIncident));

  return (
    <section className="flex flex-col gap-5">
      <div className="flex flex-wrap items-end justify-between gap-x-6 gap-y-3.5 pt-6 sm:pt-10">
        <div className="flex min-w-0 flex-col gap-2">
          <h1 className="text-headline leading-[1.1] font-semibold tracking-[-0.02em] sm:text-display">
            Incidents
          </h1>
          <p className="max-w-[640px] text-caption text-muted-foreground">
            Outages found by your checks and incidents your team opens by hand, with their timeline,
            follow-ups and postmortems.{" "}
            {projectName ? `Project ${projectName}.` : "Every project you can see."}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-3">
          {canCreate && !creating && (
            <Button onClick={() => setCreating(true)}>Open incident</Button>
          )}
        </div>
      </div>
      {can.ready && !canCreate && (
        <p className="text-caption text-muted-foreground">
          Viewers can read incidents. Ask a maintainer for the member role to open one.
        </p>
      )}

      {creating && (
        <CreateIncidentForm
          projectId={projectId}
          onClose={() => setCreating(false)}
          onCreated={(i) => void navigate(`/incidents/${i.id}`)}
        />
      )}

      <Stats projectId={projectId} now={now} />

      <div
        className="flex flex-wrap items-center gap-x-3 gap-y-2"
        role="group"
        aria-label="Filters"
      >
        <Select
          aria-label="Status"
          value={filter.status ?? ""}
          onChange={(e) =>
            setFilter((f) => ({ ...f, status: (e.target.value || undefined) as IncidentStatus }))
          }
          className="max-sm:w-full sm:w-40"
        >
          <option value="">All statuses</option>
          {(Object.keys(STATUS_LABELS) as IncidentStatus[]).map((s) => (
            <option key={s} value={s}>
              {STATUS_LABELS[s]}
            </option>
          ))}
        </Select>
        <Select
          aria-label="Severity"
          value={filter.severity ?? ""}
          onChange={(e) =>
            setFilter((f) => ({
              ...f,
              severity: (e.target.value || undefined) as IncidentSeverity,
            }))
          }
          className="max-sm:w-full sm:w-40"
        >
          <option value="">All severities</option>
          {SEVERITIES.map((s) => (
            <option key={s} value={s}>
              {SEVERITY_LABELS[s]}
            </option>
          ))}
        </Select>
        <Select
          aria-label="Source"
          value={filter.source ?? ""}
          onChange={(e) =>
            setFilter((f) => ({ ...f, source: (e.target.value || undefined) as IncidentSource }))
          }
          className="max-sm:w-full sm:w-40"
        >
          <option value="">All sources</option>
          {(Object.keys(SOURCE_LABELS) as IncidentSource[]).map((s) => (
            <option key={s} value={s}>
              {SOURCE_LABELS[s]}
            </option>
          ))}
        </Select>
        {!projectId && (
          <Select
            aria-label="Scope"
            value={filter.organization ? "organization" : ""}
            onChange={(e) =>
              setFilter((f) => ({
                ...f,
                organization: e.target.value === "organization" || undefined,
              }))
            }
            className="max-sm:w-full sm:w-40"
          >
            <option value="">Every scope</option>
            <option value="organization">Organization</option>
          </Select>
        )}
        <Select
          aria-label="View"
          value={filter.archived ? "archive" : "live"}
          onChange={(e) =>
            setFilter((f) => ({ ...f, archived: e.target.value === "archive" || undefined }))
          }
          className="max-sm:w-full sm:w-40"
        >
          <option value="live">Live incidents</option>
          <option value="archive">Archive</option>
        </Select>
        {!filter.archived &&
          (projectId
            ? can.inProject(projectId, "incident.update")
            : can.anywhere("incident.update")) && (
            <Button variant="ghost" size="small" onClick={() => setClearing(true)}>
              Archive resolved
            </Button>
          )}
        {filter.archived && can.org("incident.delete") && (
          <Button variant="ghost-destructive" size="small" onClick={() => setPurging(true)}>
            Delete archived incidents
          </Button>
        )}
        <Checkbox
          label="Mine"
          description="Opened or led by me"
          checked={filter.mine ?? false}
          onChange={(e) => setFilter((f) => ({ ...f, mine: e.target.checked || undefined }))}
        />
      </div>

      {clearing && (
        <ConfirmDialog
          title="Archive every resolved incident?"
          confirmLabel="Archive"
          confirmVariant="primary"
          busy={clear.isPending}
          onConfirm={() => clear.mutate()}
          onCancel={() => setClearing(false)}
        >
          <p>
            Every resolved incident {projectName ? `of ${projectName}` : "you may update"} moves to
            the archive. Nothing is deleted: open the archive to read them, and take one out of it
            from its page. Status pages are not changed.
          </p>
        </ConfirmDialog>
      )}

      {purging && (
        <ConfirmDialog
          title="Delete the archived incidents?"
          confirmLabel="Delete incidents"
          busy={purge.isPending}
          onConfirm={() => purge.mutate()}
          onCancel={() => setPurging(false)}
        >
          <p>
            This deletes every archived incident {projectName ? `of ${projectName}` : "you may see"}{" "}
            for good, with its timeline, follow-ups and postmortem and the incidents merged into it.
            It cannot be undone. Security findings that point at them stay, no longer linked. One
            run deletes about 1000 incidents; run it again if you want more removed.
          </p>
        </ConfirmDialog>
      )}

      {list.isPending ? (
        <div aria-busy="true" className="flex flex-col gap-2">
          <Skeleton className="w-2/3" />
          <Skeleton className="w-1/2" />
          <span className="sr-only">Loading incidents…</span>
        </div>
      ) : list.isError && !data ? (
        <ErrorState
          title="Cannot load incidents"
          detail={incidentErrorMessage(list.error)}
          meta={errorMeta(list.error)}
          onRetry={() => void list.refetch()}
        />
      ) : data && data.items.length === 0 ? (
        <div className="flex flex-col items-start gap-2.5 surface px-6 pt-9 pb-10">
          <h2 className="text-[17px] font-semibold">
            {filtering ? "No incidents match these filters." : "No incidents yet."}
          </h2>
          <p className="max-w-[560px] text-muted-foreground">
            {filtering
              ? "Change or clear the filters to see more."
              : "Incidents opened by failing monitors appear here, and so do the ones people open by hand for anything else that goes wrong."}
          </p>
          {filtering && (
            <Button variant="secondary" size="small" onClick={() => setFilter({})}>
              Clear filters
            </Button>
          )}
        </div>
      ) : data ? (
        <div className="flex flex-col gap-3" aria-busy={list.isPlaceholderData}>
          <Table>
            <thead>
              <tr>
                <Th>Incident</Th>
                <Th className="max-sm:hidden">Severity</Th>
                <Th>Status</Th>
                <Th className="max-md:hidden">Responsible</Th>
                {showProject && <Th className="max-lg:hidden">Project</Th>}
                <Th numeric className="max-sm:hidden">
                  Started
                </Th>
              </tr>
            </thead>
            <tbody>
              {data.items.map((i) => (
                <Tr key={i.id} interactive onClick={() => void navigate(`/incidents/${i.id}`)}>
                  <Td className="w-full max-w-0 min-w-48">
                    <div className="flex min-w-0 flex-col gap-1">
                      <span className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
                        {incidentRef(i) && (
                          <span className="font-mono text-mono text-muted-foreground">
                            {incidentRef(i)}
                          </span>
                        )}
                        <Link
                          to={`/incidents/${i.id}`}
                          className="font-medium [overflow-wrap:anywhere] hover:underline"
                          onClick={(e) => e.stopPropagation()}
                        >
                          {incidentTitle(i)}
                        </Link>
                        <Badge>{SOURCE_LABELS[i.source]}</Badge>
                        {i.mergedIntoId && <Badge>Merged</Badge>}
                        <VisibilityBadge incident={i} />
                        <ApprovalBadge incident={i} />
                      </span>
                      <span className="flex flex-wrap gap-2 sm:hidden">
                        <SeverityBadge severity={i.severity} />
                        <span className="font-mono text-mono text-muted-foreground">
                          {formatAgo(i.startedAt, now)}
                        </span>
                      </span>
                      {showProject && (
                        <span className="text-caption text-muted-foreground lg:hidden">
                          {scopeLabel(i, scope.projects.data?.items)}
                        </span>
                      )}
                    </div>
                  </Td>
                  <Td className="max-sm:hidden">
                    <SeverityBadge severity={i.severity} />
                  </Td>
                  <Td>
                    <IncidentStatusBadge status={i.status} />
                  </Td>
                  <Td className="text-caption max-md:hidden">
                    {i.commanderUserId ? (
                      people.people.length > 0 ? (
                        people.nameOf(i.commanderUserId)
                      ) : (
                        "Assigned"
                      )
                    ) : (
                      <span className="text-subtle-foreground">—</span>
                    )}
                  </Td>
                  {showProject && (
                    <Td className="text-caption text-muted-foreground max-lg:hidden">
                      {scopeLabel(i, scope.projects.data?.items)}
                    </Td>
                  )}
                  <Td numeric className="text-subtle-foreground max-sm:hidden">
                    {formatAgo(i.startedAt, now)}
                  </Td>
                </Tr>
              ))}
            </tbody>
          </Table>
          {data.nextCursor && (
            <div>
              <Button
                variant="secondary"
                size="small"
                disabled={list.isFetchingNextPage}
                onClick={() => void list.fetchNextPage()}
              >
                {list.isFetchingNextPage ? "Loading…" : "Load more"}
              </Button>
            </div>
          )}
        </div>
      ) : null}
    </section>
  );
}

/** The period's figures, computed by the server from the incidents the user may see. */
function Stats({ projectId, now }: { projectId: string | undefined; now: number }) {
  // Whole hours, so the query key (and the cache) stays the same within an hour.
  const to = Math.ceil(now / HOUR) * HOUR;
  const from = new Date(to - STATS_DAYS * 24 * HOUR).toISOString();
  const stats = useQuery({
    queryKey: incidentKeys.stats(projectId, from),
    queryFn: () => getIncidentStats(projectId, from, new Date(to).toISOString()),
    refetchInterval: POLL_MS * 4,
  });
  if (stats.isPending) {
    return (
      <div aria-busy="true">
        <Skeleton className="h-16" />
        <span className="sr-only">Loading the incident figures…</span>
      </div>
    );
  }
  if (stats.isError) {
    if (isFeatureUnavailable(stats.error)) return null;
    return (
      <ErrorState
        variant="section"
        title="Cannot load the incident figures"
        detail={incidentErrorMessage(stats.error)}
        onRetry={() => void stats.refetch()}
      />
    );
  }
  return <StatsStrip stats={stats.data} />;
}

const median = (s: number | null) => (s === null ? "—" : formatDuration(s));

function StatsStrip({ stats }: { stats: IncidentStats }) {
  const bySeverity = SEVERITIES.map((s) => `${s.toUpperCase()} ${stats.bySeverity[s] ?? 0}`).join(
    " · ",
  );
  return (
    <section aria-label={`The last ${STATS_DAYS} days`}>
      <MetricStrip>
        <Metric
          label="Open now"
          value={stats.open}
          note={`${stats.total} in ${STATS_DAYS} days`}
          tone={stats.open > 0 ? "warning" : "default"}
        />
        <Metric
          label="To acknowledge"
          value={median(stats.acknowledge.p50Seconds)}
          note={`Median · p90 ${median(stats.acknowledge.p90Seconds)}`}
        />
        <Metric
          label="To resolve"
          value={median(stats.resolve.p50Seconds)}
          note={`Median · p90 ${median(stats.resolve.p90Seconds)}`}
        />
        <Metric label="By severity" value={stats.total} note={bySeverity} />
      </MetricStrip>
    </section>
  );
}
