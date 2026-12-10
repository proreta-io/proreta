import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { Link, NavLink, useParams } from "react-router-dom";
import { ApiError, errorMeta } from "../../api/client";
import {
  acknowledgeIncident,
  getManagedIncident,
  incidentKeys,
  POLL_MS,
  setIncidentArchived,
  setIncidentCommander,
  setIncidentStatus,
  updateManagedIncident,
  type IncidentAudience,
  type IncidentSeverity,
  type ManagedIncident,
} from "../../api/endpoints";
import { useAuth } from "../../auth/AuthProvider";
import { useToast } from "../../components/Toasts";
import {
  Alert,
  Badge,
  Button,
  ConfirmDialog,
  cx,
  ErrorState,
  Field,
  Input,
  Loading,
  Segmented,
  Select,
  Skeleton,
  Textarea,
} from "../../components/ui";
import { formatAgo, formatDateTime } from "../../lib/format";
import {
  fromLocalInput,
  incidentErrorMessage,
  incidentCan,
  incidentRef,
  incidentTitle,
  isAutomatic,
  isConflict,
  isFeatureUnavailable,
  isNotFound,
  mayResolve,
  nextStatuses,
  type ManualStatus,
  SEVERITIES,
  SEVERITY_LABELS,
  SOURCE_LABELS,
  STATUS_LABELS,
  toLocalInput,
  isOrganizationIncident,
} from "../../lib/incidents";
import { usePermissions } from "../../lib/permissions";
import { useNow } from "../../lib/useNow";
import IncidentFollowups from "./IncidentFollowups";
import {
  AccessPanel,
  FindingsPanel,
  MonitorsPanel,
  ProjectsPanel,
  PublishPanel,
  TagsPanel,
} from "./IncidentPanels";
import IncidentTimeline from "./IncidentTimeline";
import PostmortemPanel from "./PostmortemPanel";
import SecurityPanel from "./SecurityPanel";
import {
  FeatureUnavailable,
  IncidentStatusBadge,
  SeverityBadge,
  useIncidentFeature,
  usePeople,
  VisibilityBadge,
} from "./shared";

export type Section = "overview" | "postmortem" | "security";

/** What every part of the page needs to change the incident and report the outcome. */
export interface IncidentContext {
  incident: ManagedIncident;
  /** Holds incident.update in the incident's project. */
  canUpdate: boolean;
  /** Holds incident.manage there. */
  canManage: boolean;
  nameOf: (userId: string | null | undefined) => string;
  people: { userId: string; name: string }[];
  /** Reports a failed change: a stale version asks for a reload, anything else is a toast. */
  fail: (err: unknown, what: string) => void;
  /** Refreshes the incident and its timeline after a change. */
  refresh: () => void;
}

export default function IncidentDetails({ section }: { section: Section }) {
  return useIncidentFeature() ? <Details section={section} /> : <FeatureUnavailable />;
}

function Details({ section }: { section: Section }) {
  const { id = "" } = useParams();
  const queryClient = useQueryClient();
  const toast = useToast();
  const can = usePermissions();
  const [conflict, setConflict] = useState(false);
  const incident = useQuery({
    queryKey: incidentKeys.one(id),
    queryFn: () => getManagedIncident(id),
    refetchInterval: POLL_MS,
  });
  const people = usePeople(incident.data?.projectId ?? null);

  if (incident.isPending) {
    return (
      <Loading label="Loading the incident…" className="pt-10">
        <Skeleton className="h-8 w-64" />
        <Skeleton className="w-1/2" />
      </Loading>
    );
  }
  if (incident.isError) {
    if (isFeatureUnavailable(incident.error)) return <FeatureUnavailable />;
    // A restricted incident is a 404 for anyone not allowed to see it, like one that never existed.
    if (isNotFound(incident.error)) {
      return (
        <section className="flex flex-col items-start gap-4 py-10">
          <h1 className="text-headline font-semibold tracking-[-0.02em] sm:text-display">
            Incident not found
          </h1>
          <p className="text-muted-foreground">
            It does not exist, or you are not allowed to see it.
          </p>
          <Link to="/incidents" className="underline">
            All incidents
          </Link>
        </section>
      );
    }
    return (
      <div className="pt-10">
        <ErrorState
          title="Cannot load the incident"
          detail={incidentErrorMessage(incident.error)}
          meta={errorMeta(incident.error)}
          onRetry={() => void incident.refetch()}
        />
      </div>
    );
  }

  const i = incident.data;
  const has = (permission: string) => incidentCan(can, i, permission);
  const ctx: IncidentContext = {
    incident: i,
    canUpdate: has("incident.update"),
    canManage: has("incident.manage"),
    nameOf: people.nameOf,
    // An organization incident can name only people who work on it (the server refuses others).
    people: isOrganizationIncident(i)
      ? people.people.filter((p) => (i.source === "security" ? p.worksSecurity : p.worksIncidents))
      : people.people,
    fail: (err, what) => {
      if (isConflict(err)) setConflict(true);
      else toast(`${what} ${incidentErrorMessage(err)}`, "error");
    },
    refresh: () => void queryClient.invalidateQueries({ queryKey: incidentKeys.one(id) }),
  };
  const security = i.source === "security";

  return (
    <article className="flex flex-col gap-6 pt-6 sm:pt-10">
      <Link to="/incidents" className="self-start text-caption text-muted-foreground underline">
        ← Incidents
      </Link>
      {conflict && (
        <Alert
          tone="warning"
          title="This incident changed."
          action={
            <Button
              variant="secondary"
              size="small"
              onClick={() => {
                setConflict(false);
                void queryClient.invalidateQueries({ queryKey: incidentKeys.one(id) });
                void queryClient.invalidateQueries({ queryKey: incidentKeys.events(id) });
              }}
            >
              Reload
            </Button>
          }
        >
          Someone else saved a change since you opened it, so yours was not stored. Reload to see
          the latest version, then make your change again.
        </Alert>
      )}
      <Header ctx={ctx} />
      <nav aria-label="Incident sections" className="flex gap-5 border-b border-border">
        <SectionLink to={`/incidents/${id}`} end>
          Overview
        </SectionLink>
        {has("postmortem.read") && (
          <SectionLink to={`/incidents/${id}/postmortem`}>Postmortem</SectionLink>
        )}
        {security && <SectionLink to={`/incidents/${id}/security`}>Security</SectionLink>}
      </nav>
      {section === "overview" && <Overview ctx={ctx} />}
      {section === "postmortem" && <PostmortemPanel ctx={ctx} />}
      {section === "security" &&
        (security ? (
          <SecurityPanel ctx={ctx} />
        ) : (
          <p className="text-muted-foreground">Only security incidents have reporting deadlines.</p>
        ))}
    </article>
  );
}

function SectionLink({ to, end, children }: { to: string; end?: boolean; children: string }) {
  return (
    <NavLink
      to={to}
      end={end}
      className={({ isActive }) =>
        cx(
          "flex h-10 items-center",
          isActive
            ? "font-medium shadow-[inset_0_-2px_0_var(--primary)]"
            : "text-muted-foreground hover:text-foreground",
        )
      }
    >
      {children}
    </NavLink>
  );
}

function Header({ ctx }: { ctx: IncidentContext }) {
  const { incident: i, canUpdate, nameOf } = ctx;
  const now = useNow(30_000);
  const [editing, setEditing] = useState(false);
  const automatic = isAutomatic(i);
  return (
    <header className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-2">
        {incidentRef(i) && (
          <span className="font-mono text-mono text-muted-foreground">{incidentRef(i)}</span>
        )}
        <Badge>{SOURCE_LABELS[i.source]}</Badge>
        {automatic && <Badge tone="strong">Automatic</Badge>}
        <VisibilityBadge incident={i} />
      </div>
      <h1 className="text-headline leading-[1.15] font-semibold tracking-[-0.02em] [overflow-wrap:anywhere] sm:text-display">
        {incidentTitle(i)}
      </h1>
      <div className="flex flex-wrap items-center gap-2">
        <SeverityBadge severity={i.severity} />
        <IncidentStatusBadge status={i.status} />
        {i.archivedAt && <Badge>Archived</Badge>}
      </div>
      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-caption sm:grid-cols-[auto_1fr_auto_1fr]">
        <dt className="text-muted-foreground">Started</dt>
        <dd>
          <time dateTime={i.startedAt}>{formatDateTime(i.startedAt)}</time> (
          {formatAgo(i.startedAt, now)})
        </dd>
        <dt className="text-muted-foreground">Acknowledged</dt>
        <dd>{i.acknowledgedAt ? formatDateTime(i.acknowledgedAt) : "Not yet"}</dd>
        <dt className="text-muted-foreground">Commander</dt>
        <dd>{i.commanderUserId ? nameOf(i.commanderUserId) : "None"}</dd>
        {i.resolvedAt && (
          <>
            <dt className="text-muted-foreground">Resolved</dt>
            <dd>{formatDateTime(i.resolvedAt)}</dd>
          </>
        )}
        {i.awareAt && (
          <>
            <dt className="text-muted-foreground">Aware since</dt>
            <dd>{formatDateTime(i.awareAt)}</dd>
          </>
        )}
        {i.publicTitle && (
          <>
            <dt className="text-muted-foreground">Public title</dt>
            <dd className="[overflow-wrap:anywhere]">{i.publicTitle}</dd>
          </>
        )}
      </dl>
      {automatic && (
        <p className="max-w-[640px] text-caption text-muted-foreground">
          Opened by a failing check, it resolves when the check recovers. You can acknowledge it,
          post notes and updates, set its severity and commander, and add follow-ups and a
          postmortem.
        </p>
      )}
      {canUpdate ? (
        <Actions ctx={ctx} onEdit={() => setEditing(true)} />
      ) : (
        <p className="text-caption text-muted-foreground">
          Viewers can read incidents. Ask a maintainer for the member role to work on one.
        </p>
      )}
      {editing && <EditDetails ctx={ctx} onDone={() => setEditing(false)} />}
    </header>
  );
}

function Actions({ ctx, onEdit }: { ctx: IncidentContext; onEdit: () => void }) {
  const { incident: i, canManage, people, fail, refresh } = ctx;
  const toast = useToast();
  const queryClient = useQueryClient();
  const userId = useAuth().session?.user.id;
  const [moving, setMoving] = useState<ManualStatus | null>(null);
  const after = (incident: ManagedIncident) => {
    queryClient.setQueryData(incidentKeys.one(i.id), incident);
    void queryClient.invalidateQueries({ queryKey: incidentKeys.events(i.id) });
    void queryClient.invalidateQueries({ queryKey: ["incidents", "list"] });
  };
  const ack = useMutation({
    mutationFn: () => acknowledgeIncident(i.id),
    onSuccess: (incident) => {
      after(incident);
      toast("Acknowledged");
    },
    onError: (err) => fail(err, "Could not acknowledge."),
  });
  const commander = useMutation({
    mutationFn: (user: string | null) => setIncidentCommander(i.id, user),
    onSuccess: (incident) => {
      after(incident);
      toast(incident.commanderUserId ? "Commander set" : "Commander cleared");
    },
    onError: (err) => {
      fail(err, "Could not change the commander.");
      refresh();
    },
  });
  const archive = useMutation({
    mutationFn: (archived: boolean) => setIncidentArchived(i.id, archived),
    onSuccess: (incident) => {
      after(incident);
      toast(incident.archivedAt ? "Archived" : "Taken out of the archive");
    },
    onError: (err) => fail(err, "Could not change the archive."),
  });
  const statuses = nextStatuses(i).filter(
    (s) => s !== "resolved" || mayResolve(i, userId, canManage),
  );
  const resolved = i.status === "resolved";

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-2">
        {!i.acknowledgedAt && !resolved && (
          <Button busy={ack.isPending} onClick={() => ack.mutate()}>
            Acknowledge
          </Button>
        )}
        {statuses.map((s) => (
          <Button key={s} variant="secondary" onClick={() => setMoving(s)}>
            {s === "resolved" ? "Resolve" : `Mark ${STATUS_LABELS[s].toLowerCase()}`}
          </Button>
        ))}
        <Button variant="ghost" onClick={onEdit}>
          Edit details
        </Button>
        {resolved && (
          <Button
            variant="ghost"
            busy={archive.isPending}
            onClick={() => archive.mutate(!i.archivedAt)}
          >
            {i.archivedAt ? "Take out of archive" : "Archive"}
          </Button>
        )}
      </div>
      {!isAutomatic(i) && !resolved && !statuses.includes("resolved") && (
        <p className="text-caption text-muted-foreground">
          Only the person who opened it, its commander or a maintainer can resolve it.
        </p>
      )}
      <div className="max-w-[320px]">
        <Field label="Commander">
          {(c) => (
            <Select
              {...c}
              value={i.commanderUserId ?? ""}
              disabled={commander.isPending}
              onChange={(e) => commander.mutate(e.target.value || null)}
            >
              <option value="">No commander</option>
              {people.map((p) => (
                <option key={p.userId} value={p.userId}>
                  {p.name}
                </option>
              ))}
            </Select>
          )}
        </Field>
      </div>
      {moving && (
        <StatusDialog
          incident={i}
          to={moving}
          onClose={() => setMoving(null)}
          onDone={(incident) => {
            setMoving(null);
            after(incident);
            toast(`Status ${STATUS_LABELS[incident.status]}`);
          }}
          fail={fail}
        />
      )}
    </div>
  );
}

function StatusDialog({
  incident: i,
  to,
  onClose,
  onDone,
  fail,
}: {
  incident: ManagedIncident;
  to: ManualStatus;
  onClose: () => void;
  onDone: (incident: ManagedIncident) => void;
  fail: IncidentContext["fail"];
}) {
  const [body, setBody] = useState("");
  const [audience, setAudience] = useState<IncidentAudience>("internal");
  const field = useRef<HTMLTextAreaElement>(null);
  const move = useMutation({
    mutationFn: () =>
      setIncidentStatus(i.id, {
        status: to,
        version: i.version,
        ...(body.trim() ? { body: body.trim(), audience } : {}),
      }),
    onSuccess: onDone,
    onError: (err) => {
      onClose();
      fail(err, "Could not change the status.");
    },
  });
  return (
    <ConfirmDialog
      title={
        to === "resolved" ? "Resolve the incident?" : `Mark it ${STATUS_LABELS[to].toLowerCase()}?`
      }
      confirmLabel={to === "resolved" ? "Resolve" : "Change status"}
      confirmVariant="primary"
      busy={move.isPending}
      initialFocus={field}
      onConfirm={() => move.mutate()}
      onCancel={onClose}
    >
      {to === "resolved" && (
        <p>A resolved incident cannot be reopened; a recurrence is a new incident.</p>
      )}
      <Field label="Note for the timeline (optional)">
        {(c) => (
          <Textarea
            {...c}
            ref={field}
            rows={3}
            maxLength={20_000}
            value={body}
            onChange={(e) => setBody(e.target.value)}
          />
        )}
      </Field>
      {body.trim() && (
        <div className="flex flex-col gap-1.5">
          <Segmented
            label="Who reads the note"
            name="statusAudience"
            value={audience}
            onChange={setAudience}
            options={[
              { value: "internal", label: "Internal" },
              { value: "public", label: "Public" },
            ]}
          />
          <span className="text-caption">
            {audience === "public"
              ? "Shown on the status pages the incident is published on and sent to the project's channels."
              : "Seen only in Proreta."}
          </span>
        </div>
      )}
    </ConfirmDialog>
  );
}

function EditDetails({ ctx, onDone }: { ctx: IncidentContext; onDone: () => void }) {
  const { incident: i, canManage, fail } = ctx;
  const queryClient = useQueryClient();
  const toast = useToast();
  const [title, setTitle] = useState(i.title);
  const [publicTitle, setPublicTitle] = useState(i.publicTitle ?? "");
  const [severity, setSeverity] = useState<IncidentSeverity | "">(i.severity ?? "");
  const [summary, setSummary] = useState(i.summary);
  const [visibility, setVisibility] = useState(i.visibility);
  const [awareAt, setAwareAt] = useState(toLocalInput(i.awareAt));
  const [errors, setErrors] = useState<Record<string, string>>({});
  const automatic = isAutomatic(i);
  const titleInput = useRef<HTMLInputElement>(null);
  // The form opens below the header: focus goes to its first field.
  useEffect(() => titleInput.current?.focus(), []);

  const save = useMutation({
    mutationFn: () =>
      updateManagedIncident(i.id, {
        version: i.version,
        ...(title.trim() !== i.title ? { title: title.trim() } : {}),
        ...(publicTitle.trim() !== (i.publicTitle ?? "")
          ? { publicTitle: publicTitle.trim() }
          : {}),
        ...(severity && severity !== i.severity ? { severity } : {}),
        ...(summary !== i.summary ? { summary } : {}),
        ...(visibility !== i.visibility ? { visibility } : {}),
        ...(awareAt &&
        fromLocalInput(awareAt) !== (i.awareAt ? new Date(i.awareAt).toISOString() : undefined)
          ? { awareAt: fromLocalInput(awareAt) }
          : {}),
      }),
    onSuccess: (incident) => {
      queryClient.setQueryData(incidentKeys.one(i.id), incident);
      void queryClient.invalidateQueries({ queryKey: incidentKeys.events(i.id) });
      void queryClient.invalidateQueries({ queryKey: ["incidents", "list"] });
      toast("Details saved");
      onDone();
    },
    onError: (err) => {
      if (err instanceof ApiError && err.status === 422 && err.fieldErrors.length > 0) {
        setErrors(err.fieldErrorMap());
        return;
      }
      fail(err, "Could not save.");
    },
  });

  return (
    <form
      aria-label="Edit the incident"
      noValidate
      className="flex max-w-[640px] flex-col gap-4 surface p-5"
      onSubmit={(e) => {
        e.preventDefault();
        const found: Record<string, string> = {};
        if (!automatic && !title.trim()) found.title = "Enter a title.";
        if ([...title].length > 200) found.title = "Use 200 characters or fewer.";
        if ([...publicTitle].length > 200) found.publicTitle = "Use 200 characters or fewer.";
        setErrors(found);
        if (Object.keys(found).length === 0) save.mutate();
      }}
    >
      <h2 className="text-lead font-semibold">Edit the details</h2>
      <fieldset disabled={save.isPending} className="flex min-w-0 flex-col gap-4">
        <Field label="Title" hint="Internal." error={errors.title}>
          {(c) => (
            <Input
              {...c}
              ref={titleInput}
              value={title}
              onChange={(e) => setTitle(e.target.value)}
            />
          )}
        </Field>
        <Field
          label="Public title"
          hint="Shown on the status pages it is published on. Leave empty to remove it."
          error={errors.publicTitle}
        >
          {(c) => (
            <Input {...c} value={publicTitle} onChange={(e) => setPublicTitle(e.target.value)} />
          )}
        </Field>
        <Field label="Severity" error={errors.severity}>
          {(c) => (
            <Select
              {...c}
              value={severity}
              onChange={(e) => setSeverity(e.target.value as IncidentSeverity)}
            >
              {!i.severity && <option value="">No severity</option>}
              {SEVERITIES.map((s) => (
                <option key={s} value={s}>
                  {SEVERITY_LABELS[s]}
                </option>
              ))}
            </Select>
          )}
        </Field>
        <Field label="Summary" hint="Internal." error={errors.summary}>
          {(c) => (
            <Textarea
              {...c}
              rows={4}
              value={summary}
              onChange={(e) => setSummary(e.target.value)}
            />
          )}
        </Field>
        {i.source === "security" && (
          <Field
            label="Aware since"
            hint="Reporting deadlines added later count from it."
            error={errors.awareAt}
          >
            {(c) => (
              <Input
                {...c}
                type="datetime-local"
                value={awareAt}
                onChange={(e) => setAwareAt(e.target.value)}
              />
            )}
          </Field>
        )}
        {canManage && !automatic && (
          <div className="flex flex-col gap-1.5">
            <span className="text-caption font-medium">Who can see it</span>
            <Segmented
              label="Who can see it"
              name="visibility"
              value={visibility}
              onChange={setVisibility}
              options={[
                { value: "tenant", label: "Everyone in the project" },
                { value: "restricted", label: "Restricted" },
              ]}
            />
            <span className="text-caption text-muted-foreground">
              Restricted: only the person who opened it, its commander, its access list and the
              organization owners.
            </span>
          </div>
        )}
      </fieldset>
      <div className="flex flex-col gap-2 sm:flex-row">
        <Button type="submit" busy={save.isPending}>
          Save details
        </Button>
        <Button variant="ghost" onClick={onDone}>
          Cancel
        </Button>
      </div>
    </form>
  );
}

function Overview({ ctx }: { ctx: IncidentContext }) {
  const i = ctx.incident;
  return (
    <div className="grid gap-8 lg:grid-cols-[minmax(0,1fr)_320px]">
      <div className="flex min-w-0 flex-col gap-8">
        {i.summary && (
          <section aria-labelledby="summary-heading" className="flex flex-col gap-2">
            <h2 id="summary-heading" className="text-lead font-semibold">
              Summary
            </h2>
            <p className="whitespace-pre-wrap [overflow-wrap:anywhere]">{i.summary}</p>
          </section>
        )}
        <IncidentTimeline ctx={ctx} />
        <IncidentFollowups ctx={ctx} />
      </div>
      <aside className="flex min-w-0 flex-col gap-8">
        <MonitorsPanel ctx={ctx} />
        {isOrganizationIncident(i) && <ProjectsPanel ctx={ctx} />}
        <TagsPanel ctx={ctx} />
        <FindingsPanel ctx={ctx} />
        <PublishPanel ctx={ctx} />
        {i.visibility === "restricted" && ctx.canManage && <AccessPanel ctx={ctx} />}
      </aside>
    </div>
  );
}
