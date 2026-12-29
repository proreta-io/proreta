import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { Link } from "react-router-dom";
import { ApiError, errorMeta } from "../../api/client";
import {
  createSecurityFinding,
  incidentKeys,
  listManagedIncidents,
  getFindingTemplate,
  getSecurityFindingStats,
  listSecurityFindings,
  updateSecurityFinding,
  type SecurityFinding,
  type SecurityFindingList,
  type SecurityFindingSeverity,
  type SecurityFindingStatus,
  type SecurityFindingUpdate,
} from "../../api/endpoints";
import MarkdownField from "../../components/MarkdownField";
import { useToast } from "../../components/Toasts";
import {
  Alert,
  Badge,
  Button,
  DiamondShape,
  ErrorState,
  Field,
  Input,
  Loading,
  Metric,
  MetricStrip,
  Select,
  Skeleton,
  Table,
  Td,
  Th,
  Tr,
  TriangleShape,
} from "../../components/ui";
import {
  canManageFinding,
  FINDING_SEVERITIES,
  FINDING_STATUS_LABELS,
  incidentErrorMessage,
  incidentRef,
  incidentTitle,
  isConflict,
  isFindingOverdue,
  isFeatureUnavailable,
  validateCvss,
} from "../../lib/incidents";
import { usePermissions } from "../../lib/permissions";
import { useProjectScope } from "../../lib/useProjectScope";
import { formatAgo } from "../../lib/format";
import { useNow } from "../../lib/useNow";
import {
  FeatureUnavailable,
  firstMatches,
  INCOMPLETE_LIST,
  useIncidentFeature,
  usePeople,
} from "./shared";

export default function SecurityFindings() {
  return useIncidentFeature() ? <Register /> : <FeatureUnavailable />;
}

const severityLabel = (s: SecurityFindingSeverity) => s[0]!.toUpperCase() + s.slice(1);

export function FindingSeverity({ severity }: { severity: SecurityFindingSeverity }) {
  if (severity === "critical")
    return (
      <Badge tone="danger" icon={<TriangleShape size="small" />}>
        Critical
      </Badge>
    );
  if (severity === "high")
    return (
      <Badge tone="warning" icon={<DiamondShape />}>
        High
      </Badge>
    );
  return <Badge>{severityLabel(severity)}</Badge>;
}

function Register() {
  const scope = useProjectScope();
  const can = usePermissions();
  const [status, setStatus] = useState<SecurityFindingStatus | "">("");
  const [editing, setEditing] = useState<SecurityFinding | "new" | null>(null);
  const projectId = scope.projectId;
  const people = usePeople(projectId ?? null, "security");
  const now = useNow(60_000);
  const findings = useInfiniteQuery({
    queryKey: incidentKeys.findings(projectId, status),
    queryFn: ({ pageParam }) => listSecurityFindings(projectId, status || undefined, pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.nextCursor ?? undefined,
    select: (data): SecurityFindingList => ({
      items: data.pages.flatMap((p) => p.items),
      nextCursor: data.pages.at(-1)!.nextCursor,
    }),
  });
  if (isFeatureUnavailable(findings.error)) return <FeatureUnavailable />;

  const canManage = projectId
    ? can.inProject(projectId, "security.manage")
    : can.anywhere("security.manage");
  const projectName = (id: string) => scope.projects.data?.items.find((p) => p.id === id)?.name;
  const data = findings.data;

  return (
    <section className="flex flex-col gap-5 pt-6 sm:pt-10">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div className="flex flex-col gap-2">
          <h1 className="text-headline leading-[1.1] font-semibold tracking-[-0.02em] sm:text-display">
            Security findings
          </h1>
          <p className="max-w-[640px] text-caption text-muted-foreground">
            The register of vulnerabilities and weaknesses found in your services. Seen by
            maintainers and owners, the person who reported a finding and the people who can see its
            linked incident.
          </p>
        </div>
        {canManage && editing === null && (
          <Button onClick={() => setEditing("new")}>Add finding</Button>
        )}
      </div>
      {editing !== null && (
        <FindingForm
          key={editing === "new" ? "new" : editing.id}
          finding={editing === "new" ? undefined : editing}
          projectId={projectId}
          onDone={() => setEditing(null)}
        />
      )}
      <Stats projectId={projectId} />
      <div className="flex flex-wrap items-center gap-3">
        <Select
          aria-label="Status"
          value={status}
          onChange={(e) => setStatus(e.target.value as SecurityFindingStatus | "")}
          className="max-sm:w-full sm:w-44"
        >
          <option value="">All statuses</option>
          {(Object.keys(FINDING_STATUS_LABELS) as SecurityFindingStatus[]).map((s) => (
            <option key={s} value={s}>
              {FINDING_STATUS_LABELS[s]}
            </option>
          ))}
        </Select>
      </div>
      {findings.isPending ? (
        <Loading label="Loading findings…" />
      ) : findings.isError ? (
        <ErrorState
          title="Cannot load the findings"
          detail={incidentErrorMessage(findings.error)}
          meta={errorMeta(findings.error)}
          onRetry={() => void findings.refetch()}
        />
      ) : data && data.items.length === 0 ? (
        <div className="flex flex-col items-start gap-2 surface px-6 py-8">
          <h2 className="text-[17px] font-semibold">
            {status ? "No findings in this status." : "No findings recorded."}
          </h2>
          <p className="text-muted-foreground">
            Record what a scan, a researcher or a review found, with its CVSS data from the
            advisory, and track it until it is fixed or accepted.
          </p>
        </div>
      ) : data ? (
        <>
          <Table>
            <thead>
              <tr>
                <Th>Finding</Th>
                <Th>Severity</Th>
                <Th className="max-sm:hidden">CVSS</Th>
                <Th className="max-md:hidden">Responsible</Th>
                <Th className="max-lg:hidden">Due</Th>
                <Th className="max-xl:hidden">Follow-ups</Th>
                <Th className="max-lg:hidden">Found</Th>
                <Th>Status</Th>
                {canManage && (
                  <Th>
                    <span className="sr-only">Actions</span>
                  </Th>
                )}
              </tr>
            </thead>
            <tbody>
              {data.items.map((f) => (
                <Tr key={f.id}>
                  <Td className="w-full max-w-0 min-w-44">
                    <div className="flex min-w-0 flex-col gap-0.5">
                      <span className="flex flex-wrap items-baseline gap-2">
                        <span className="font-mono text-mono text-muted-foreground">
                          FND-{f.number}
                        </span>
                        <Link
                          to={`/security-findings/${f.id}`}
                          className="font-medium underline-offset-2 [overflow-wrap:anywhere] hover:underline"
                        >
                          {f.title}
                        </Link>
                      </span>
                      <span className="text-caption text-muted-foreground">
                        {[
                          !projectId &&
                            (f.projectId ? projectName(f.projectId) : "Whole organization"),
                          f.component,
                          f.reportedBy && `reported by ${f.reportedBy}`,
                        ]
                          .filter(Boolean)
                          .join(" · ")}
                      </span>
                      {f.incidentId && (
                        <Link to={`/incidents/${f.incidentId}`} className="text-caption underline">
                          Linked incident
                        </Link>
                      )}
                    </div>
                  </Td>
                  <Td>
                    <FindingSeverity severity={f.severity} />
                  </Td>
                  <Td className="font-mono text-mono max-sm:hidden">
                    {f.cvssScore !== null ? f.cvssScore.toFixed(1) : "—"}
                    {f.cvssVector && (
                      <span
                        className="block max-w-48 truncate text-subtle-foreground"
                        title={f.cvssVector}
                      >
                        {f.cvssVector}
                      </span>
                    )}
                  </Td>
                  <Td className="text-caption max-md:hidden">
                    {f.assigneeUserId ? (
                      (people.people.find((p) => p.userId === f.assigneeUserId)?.name ?? "Assigned")
                    ) : (
                      <span className="text-subtle-foreground">—</span>
                    )}
                  </Td>
                  <Td className="text-caption max-lg:hidden">
                    {f.dueOn ? (
                      <span className="flex flex-col items-start gap-1">
                        <time dateTime={f.dueOn}>{f.dueOn}</time>
                        {isFindingOverdue(f, now) && <Badge tone="danger">Overdue</Badge>}
                      </span>
                    ) : (
                      <span className="text-subtle-foreground">—</span>
                    )}
                  </Td>
                  <Td className="text-caption whitespace-nowrap max-xl:hidden">
                    {f.openFollowups > 0 ? (
                      <span className="flex flex-col items-start gap-1">
                        <span>{f.openFollowups} open</span>
                        {f.overdueFollowups > 0 && (
                          <Badge tone="danger">{f.overdueFollowups} overdue</Badge>
                        )}
                      </span>
                    ) : (
                      <span className="text-subtle-foreground">—</span>
                    )}
                  </Td>
                  <Td className="text-caption whitespace-nowrap max-lg:hidden">
                    {formatAgo(f.createdAt, now)}
                  </Td>
                  <Td className="text-caption">{FINDING_STATUS_LABELS[f.status]}</Td>
                  {canManage && (
                    <Td>
                      {canManageFinding(can, f) && (
                        <Button
                          variant="ghost"
                          size="small"
                          aria-label={`Edit FND-${f.number}`}
                          onClick={() => setEditing(f)}
                        >
                          Edit
                        </Button>
                      )}
                    </Td>
                  )}
                </Tr>
              ))}
            </tbody>
          </Table>
          {data.nextCursor && (
            <div>
              <Button
                variant="secondary"
                size="small"
                disabled={findings.isFetchingNextPage}
                onClick={() => void findings.fetchNextPage()}
              >
                {findings.isFetchingNextPage ? "Loading…" : "Load more"}
              </Button>
            </div>
          )}
        </>
      ) : null}
    </section>
  );
}

interface Values {
  project: string;
  title: string;
  description: string;
  severity: SecurityFindingSeverity;
  status: SecurityFindingStatus;
  cvssVector: string;
  cvssScore: string;
  component: string;
  incidentId: string;
  dueOn: string;
  reportedBy: string;
  assigneeUserId: string;
}
type Errors = Partial<Record<keyof Values | "general", string>>;

function valuesOf(f: SecurityFinding | undefined, projectId: string): Values {
  return {
    project: f ? (f.projectId ?? "") : projectId,
    title: f?.title ?? "",
    description: f?.description ?? "",
    severity: f?.severity ?? "medium",
    status: f?.status ?? "open",
    cvssVector: f?.cvssVector ?? "",
    cvssScore: f?.cvssScore !== null && f?.cvssScore !== undefined ? f.cvssScore.toFixed(1) : "",
    component: f?.component ?? "",
    incidentId: f?.incidentId ?? "",
    dueOn: f?.dueOn ?? "",
    reportedBy: f?.reportedBy ?? "",
    assigneeUserId: f?.assigneeUserId ?? "",
  };
}

const OPTIONAL = [
  "cvssVector",
  "cvssScore",
  "component",
  "incidentId",
  "dueOn",
  "assigneeUserId",
] as const;

/** The PATCH body: changed fields, and `clear` for optional values that were emptied. */
export function findingUpdate(f: SecurityFinding, v: Values): SecurityFindingUpdate {
  const before = valuesOf(f, f.projectId ?? "");
  const body: SecurityFindingUpdate = { version: f.version };
  const clear: NonNullable<SecurityFindingUpdate["clear"]> = [];
  if (v.title.trim() !== before.title) body.title = v.title.trim();
  if (v.description !== before.description) body.description = v.description;
  if (v.severity !== before.severity) body.severity = v.severity;
  if (v.status !== before.status) body.status = v.status;
  if (v.reportedBy.trim() !== before.reportedBy) body.reportedBy = v.reportedBy.trim();
  for (const key of OPTIONAL) {
    const now = v[key].trim();
    if (now === before[key]) continue;
    if (!now) clear.push(key);
    else if (key === "cvssScore") body.cvssScore = Number(now);
    else body[key] = now;
  }
  if (clear.length) body.clear = clear;
  return body;
}

export function FindingForm({
  finding: current,
  projectId,
  onDone,
}: {
  finding?: SecurityFinding;
  projectId: string | undefined;
  onDone: () => void;
}) {
  // The finding the form opened with: a refetch must not lend its version to older text.
  const [finding] = useState(current);
  const can = usePermissions();
  const queryClient = useQueryClient();
  const toast = useToast();
  const choices = can.org("security.manage") ? can.projects : can.projectsWith("security.manage");
  // The whole organization is one more place for a finding (maintainer and up, or security access "work").
  const orgChoice = can.orgSecurity("security.manage");
  const [values, setValues] = useState(() =>
    valuesOf(finding, projectId ?? choices[0]?.projectId ?? ""),
  );
  // A new finding's description starts from the organization's template once it has loaded.
  const template = useQuery({
    queryKey: incidentKeys.findingTemplate,
    queryFn: getFindingTemplate,
    staleTime: Infinity,
    enabled: !finding,
  });
  const [seeded, setSeeded] = useState(finding !== undefined);
  if (!seeded && template.data) {
    setSeeded(true);
    if (values.description === "") setValues((v) => ({ ...v, description: template.data.bodyMd }));
  }
  const [errors, setErrors] = useState<Errors>({});
  const [conflict, setConflict] = useState(false);
  const first = useRef<HTMLInputElement>(null);
  useEffect(() => first.current?.focus(), []);
  const set = (key: keyof Values, value: string) => {
    setValues((v) => ({ ...v, [key]: value }));
    setErrors((e) => ({ ...e, [key]: undefined }));
  };
  const people = usePeople(values.project || null, "security");
  // Only somebody who may change findings can be named: a maintainer of the project (the server refuses others).
  const assignable = people.people.filter(
    (p) => !p.role || p.role === "owner" || p.role === "maintainer",
  );
  const incidents = useQuery({
    // Not the list page's key: that cache holds pages of an infinite query.
    queryKey: [...incidentKeys.list(values.project, {}), "finding picker"],
    queryFn: () =>
      firstMatches(
        (cursor) =>
          listManagedIncidents(
            values.project || undefined,
            values.project ? {} : { organization: true },
            cursor,
          ),
        (i) => i.number !== null,
      ),
    enabled: !!values.project || orgChoice,
  });

  const save = useMutation({
    mutationFn: () =>
      finding
        ? updateSecurityFinding(finding.id, findingUpdate(finding, values))
        : createSecurityFinding({
            ...(values.project ? { projectId: values.project } : {}),
            title: values.title.trim(),
            severity: values.severity,
            status: values.status,
            ...(values.description.trim() ? { description: values.description } : {}),
            ...(values.cvssVector.trim() ? { cvssVector: values.cvssVector.trim() } : {}),
            ...(values.cvssScore.trim() ? { cvssScore: Number(values.cvssScore) } : {}),
            ...(values.component.trim() ? { component: values.component.trim() } : {}),
            ...(values.incidentId ? { incidentId: values.incidentId } : {}),
            ...(values.dueOn ? { dueOn: values.dueOn } : {}),
            ...(values.reportedBy.trim() ? { reportedBy: values.reportedBy.trim() } : {}),
            ...(values.assigneeUserId ? { assigneeUserId: values.assigneeUserId } : {}),
          }),
    onSuccess: (saved) => {
      void queryClient.invalidateQueries({ queryKey: incidentKeys.findingsAll });
      toast(finding ? `FND-${saved.number} saved` : `FND-${saved.number} added`);
      onDone();
    },
    onError: (err) => {
      if (isConflict(err)) {
        setConflict(true);
        void queryClient.invalidateQueries({ queryKey: incidentKeys.findingsAll });
      } else if (err instanceof ApiError && err.status === 422 && err.fieldErrors.length > 0) {
        setErrors(err.fieldErrorMap());
      } else setErrors({ general: incidentErrorMessage(err) });
    },
  });

  function submit() {
    const found: Errors = { ...validateCvss(values.cvssVector, values.cvssScore) };
    if (!values.project && !orgChoice) found.project = "Choose a project.";
    if (!values.title.trim()) found.title = "Enter a title.";
    else if ([...values.title.trim()].length > 200) found.title = "Use 200 characters or fewer.";
    setErrors(found);
    setConflict(false);
    if (Object.keys(found).length === 0) save.mutate();
  }

  return (
    <form
      aria-label={finding ? `Edit FND-${finding.number}` : "Add a finding"}
      noValidate
      className="flex max-w-[720px] flex-col gap-4 surface p-5"
      onSubmit={(e) => {
        e.preventDefault();
        submit();
      }}
    >
      <h2 className="text-lead font-semibold">
        {finding ? `Edit FND-${finding.number}` : "Add a finding"}
      </h2>
      {conflict && (
        <Alert tone="warning" title="This finding changed.">
          Someone saved it since you opened it, so your change was not stored. Copy your text, close
          the form and open it again to see the latest version.
        </Alert>
      )}
      {errors.general && <Alert title="Could not save.">{errors.general}</Alert>}
      <fieldset disabled={save.isPending} className="flex min-w-0 flex-col gap-4">
        {!finding && choices.length + (orgChoice ? 1 : 0) > 1 && (
          <Field label="Project" error={errors.project}>
            {(c) => (
              <Select
                {...c}
                value={values.project}
                onChange={(e) => {
                  set("project", e.target.value);
                  set("incidentId", "");
                }}
              >
                {orgChoice && <option value="">Whole organization</option>}
                {choices.map((p) => (
                  <option key={p.projectId} value={p.projectId}>
                    {p.name}
                  </option>
                ))}
              </Select>
            )}
          </Field>
        )}
        <Field label="Title" error={errors.title}>
          {(c) => (
            <Input
              {...c}
              ref={first}
              maxLength={400}
              value={values.title}
              onChange={(e) => set("title", e.target.value)}
            />
          )}
        </Field>
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Severity" error={errors.severity}>
            {(c) => (
              <Select
                {...c}
                value={values.severity}
                onChange={(e) => set("severity", e.target.value)}
              >
                {FINDING_SEVERITIES.map((s) => (
                  <option key={s} value={s}>
                    {severityLabel(s)}
                  </option>
                ))}
              </Select>
            )}
          </Field>
          <Field label="Status" error={errors.status}>
            {(c) => (
              <Select {...c} value={values.status} onChange={(e) => set("status", e.target.value)}>
                {(Object.keys(FINDING_STATUS_LABELS) as SecurityFindingStatus[]).map((s) => (
                  <option key={s} value={s}>
                    {FINDING_STATUS_LABELS[s]}
                  </option>
                ))}
              </Select>
            )}
          </Field>
          <Field
            label="CVSS vector (optional)"
            hint="Copied from the advisory, for reference."
            error={errors.cvssVector}
          >
            {(c) => (
              <Input
                {...c}
                mono
                autoComplete="off"
                spellCheck={false}
                placeholder="CVSS:3.1/AV:N/AC:L/…"
                maxLength={200}
                value={values.cvssVector}
                onChange={(e) => set("cvssVector", e.target.value)}
              />
            )}
          </Field>
          <Field
            label="CVSS score (optional)"
            hint="0.0 to 10.0, as published. Proreta does not compute it."
            error={errors.cvssScore}
          >
            {(c) => (
              <Input
                {...c}
                mono
                inputMode="decimal"
                autoComplete="off"
                value={values.cvssScore}
                onChange={(e) => set("cvssScore", e.target.value)}
              />
            )}
          </Field>
          <Field label="Component (optional)" error={errors.component}>
            {(c) => (
              <Input
                {...c}
                maxLength={200}
                value={values.component}
                onChange={(e) => set("component", e.target.value)}
              />
            )}
          </Field>
          <Field label="Due (optional)" error={errors.dueOn}>
            {(c) => (
              <Input
                {...c}
                type="date"
                value={values.dueOn}
                onChange={(e) => set("dueOn", e.target.value)}
              />
            )}
          </Field>
          <Field label="Reported by (optional)" error={errors.reportedBy}>
            {(c) => (
              <Input
                {...c}
                maxLength={200}
                placeholder="A scanner, a researcher, a person"
                value={values.reportedBy}
                onChange={(e) => set("reportedBy", e.target.value)}
              />
            )}
          </Field>
          <Field label="Responsible (optional)" error={errors.assigneeUserId}>
            {(c) => (
              <Select
                {...c}
                value={values.assigneeUserId}
                onChange={(e) => set("assigneeUserId", e.target.value)}
              >
                <option value="">Nobody</option>
                {values.assigneeUserId &&
                  !assignable.some((p) => p.userId === values.assigneeUserId) && (
                    <option value={values.assigneeUserId}>
                      {people.nameOf(values.assigneeUserId)}
                    </option>
                  )}
                {assignable.map((p) => (
                  <option key={p.userId} value={p.userId}>
                    {p.name}
                  </option>
                ))}
              </Select>
            )}
          </Field>
          <Field
            label="Linked incident (optional)"
            hint={incidents.data?.more ? INCOMPLETE_LIST : undefined}
            error={errors.incidentId}
          >
            {(c) => (
              <Select
                {...c}
                value={values.incidentId}
                onChange={(e) => set("incidentId", e.target.value)}
              >
                <option value="">None</option>
                {values.incidentId &&
                  !incidents.data?.items.some((i) => i.id === values.incidentId) && (
                    <option value={values.incidentId}>The linked incident</option>
                  )}
                {incidents.data?.items.map((i) => (
                  <option key={i.id} value={i.id}>
                    {incidentRef(i)} {incidentTitle(i)}
                  </option>
                ))}
              </Select>
            )}
          </Field>
        </div>
        <MarkdownField
          label="Description (optional)"
          hint="Internal."
          value={values.description}
          onChange={(v) => set("description", v)}
          editable
          error={errors.description}
          rows={12}
          max={100_000}
        />
      </fieldset>
      <div className="flex flex-col gap-2 sm:flex-row">
        <Button type="submit" busy={save.isPending}>
          {finding ? "Save finding" : "Add finding"}
        </Button>
        <Button variant="ghost" onClick={onDone}>
          Cancel
        </Button>
      </div>
    </form>
  );
}

function Stats({ projectId }: { projectId: string | undefined }) {
  const stats = useQuery({
    queryKey: incidentKeys.findingStats(projectId),
    queryFn: () => getSecurityFindingStats(projectId),
  });
  if (stats.isPending) {
    return (
      <div aria-busy="true">
        <Skeleton className="h-16" />
        <span className="sr-only">Loading the finding figures…</span>
      </div>
    );
  }
  if (stats.isError) return null;
  const s = stats.data;
  const bySeverity = FINDING_SEVERITIES.map(
    (v) => `${v[0]!.toUpperCase()}${s.openBySeverity[v]}`,
  ).join(" · ");
  const urgent = s.openBySeverity.critical + s.openBySeverity.high;
  return (
    <section aria-label="Findings at a glance">
      <MetricStrip>
        <Metric label="Open" value={s.open} note={`${s.total} recorded · ${bySeverity}`} />
        <Metric
          label="Critical and high"
          value={urgent}
          note="Open findings"
          tone={urgent > 0 ? "warning" : "default"}
        />
        <Metric
          label="Overdue"
          value={s.overdue}
          note="Past their due day"
          tone={s.overdue > 0 ? "warning" : "default"}
        />
        <Metric label="Nobody responsible" value={s.unassigned} note="Open, not assigned" />
        <Metric label="Fixed" value={s.fixedLast30Days} note="Last 30 days" />
      </MetricStrip>
    </section>
  );
}
