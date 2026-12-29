import { canManageChannelOf, usePermissions } from "../lib/permissions";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useId, useState, type SubmitEvent, type ReactNode } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { ApiError, errorMessage, errorMeta, planLimitMessage } from "../api/client";
import {
  createMonitor,
  getMonitor,
  listChannels,
  listSpecula,
  queryKeys,
  updateMonitor,
  type Channel,
  type MonitorDetail,
  type Specula,
} from "../api/endpoints";
import HeartbeatUrlPanel from "../components/HeartbeatUrlPanel";
import MonitorNotFound from "../components/MonitorNotFound";
import { useToast } from "../components/Toasts";
import {
  Alert,
  Badge,
  Button,
  buttonClass,
  Checkbox,
  cx,
  DiamondShape,
  ErrorState,
  Field,
  Input,
  ReadOnlyValue,
  Segmented,
  Select,
  Skeleton,
  Loading,
  Textarea,
  WriteOnlyValue,
} from "../components/ui";
import { formatDuration } from "../lib/format";
import { GRACE_MAX, INTERVAL_MAX, INTERVAL_MIN, INTERVAL_PRESETS } from "../lib/heartbeat";
import {
  BODY_MAX_BYTES,
  BODY_METHODS,
  CONTENT_FIELD_MAX,
  CONTENT_MAX,
  type ContentMode,
  channelsForProject,
  describeSetup,
  emptyMonitorForm,
  isSafeMethod,
  keepLiveChannels,
  mapServerErrors,
  MAX_HEADERS,
  METHODS,
  EXPECT_MAX,
  HOST_MAX,
  SEND_MAX_BYTES,
  type SendEncoding,
  hasProbe,
  NAME_MAX,
  toCreateRequest,
  toMonitorChanges,
  URL_MAX,
  validateMonitorForm,
  valuesFromMonitor,
  withHttps,
  withoutHttps,
  type FormField,
  type HeaderRow,
  type Method,
  type MonitorFormErrors,
  type MonitorFormValues,
} from "../lib/monitorForm";
import { atHeartbeatLimit, atMonitorLimit, useUsage } from "../lib/usage";
import { ROLE_HINTS } from "../lib/roles";
import { canEditIn, channelScopeLabel, defaultProjectFor, editableProjects } from "../lib/projects";
import { useProjectScope } from "../lib/useProjectScope";
import type { Project } from "../api/endpoints";

const title = "text-headline leading-[1.1] font-semibold tracking-[-0.02em] sm:text-display";

export default function MonitorForm({ mode }: { mode: "create" | "edit" }) {
  const { id = "" } = useParams();
  const can = usePermissions();
  const canEdit = can.anywhere(mode === "create" ? "monitor.create" : "monitor.update");
  const scope = useProjectScope();
  const monitor = useQuery({
    queryKey: queryKeys.monitor(id),
    queryFn: () => getMonitor(id),
    enabled: mode === "edit" && canEdit,
  });

  if (!can.ready) {
    return (
      <Loading label="Loading…" className="pt-10">
        <Skeleton className="h-8 w-64" />
      </Loading>
    );
  }
  if (!canEdit) {
    // Viewers read only; the API would refuse the save.
    return (
      <Page
        back={<Link to="/">← Monitors</Link>}
        title={mode === "create" ? "Add monitor" : "Edit monitor"}
      >
        <Alert tone="neutral" title="Read only.">
          {ROLE_HINTS.editMonitors}
        </Alert>
      </Page>
    );
  }

  if (mode === "create") {
    if (scope.projects.isPending) {
      return (
        <Loading label="Loading projects…" className="pt-10">
          <Skeleton className="h-8 w-64" />
        </Loading>
      );
    }
    const projects = scope.projects.data?.items;
    return (
      <Page back={<Link to="/">← Monitors</Link>} title="Add monitor">
        <MonitorFormBody
          mode="create"
          projects={projects}
          initial={{
            ...emptyMonitorForm,
            projectId: defaultProjectFor(can, scope.choice, projects),
          }}
        />
      </Page>
    );
  }
  if (monitor.isPending) {
    return (
      <Loading label="Loading the monitor…" className="pt-10">
        <Skeleton className="h-8 w-64" />
        <Skeleton className="w-80 max-w-full" />
      </Loading>
    );
  }
  // A failed refetch keeps the form and its text.
  const gone = monitor.error instanceof ApiError && monitor.error.status === 404;
  if (monitor.isError && (gone || !monitor.data)) {
    return gone ? (
      <MonitorNotFound />
    ) : (
      <div className="pt-10">
        <ErrorState
          title="Cannot load the monitor"
          detail={errorMessage(monitor.error)}
          meta={errorMeta(monitor.error)}
          onRetry={() => void monitor.refetch()}
        />
      </div>
    );
  }
  const m = monitor.data;
  const ownProject = scope.projects.data?.items.find((p) => p.id === m.projectId);
  if (scope.projects.data && !canEditIn(can, ownProject)) {
    // A viewer in this project: the API would refuse the save.
    return (
      <Page back={<Link to={`/monitors/${m.id}`}>← {m.name}</Link>} title={`Edit ${m.name}`}>
        <Alert tone="neutral" title="Read only.">
          Your role in the project {ownProject?.name ?? ""} is {ownProject?.role ?? "viewer"}: you
          can see this monitor but not change it. Ask a maintainer to change your role in the
          project.
        </Alert>
      </Page>
    );
  }
  return (
    <Page
      back={<Link to={`/monitors/${m.id}`}>← {m.name}</Link>}
      title={`Edit ${m.name}`}
      note={
        <span className="flex flex-wrap items-center gap-2.5 text-caption text-muted-foreground">
          <Badge tone="strong">
            {m.type === "heartbeat" ? "Watchdog" : m.type === "tcp" ? "TCP" : "HTTP"}
          </Badge>
          The type cannot change after a monitor is created.
        </span>
      }
    >
      <MonitorFormBody
        key={m.id}
        mode="edit"
        id={m.id}
        projects={scope.projects.data?.items}
        initial={valuesFromMonitor(m)}
      />
    </Page>
  );
}

function Page({
  back,
  title: heading,
  note,
  children,
}: {
  back: ReactNode;
  title: string;
  note?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section className="flex max-w-[640px] flex-col gap-7 pt-4">
      <div className="flex flex-col gap-2.5">
        <span className="self-start py-2.5 text-[13px] text-muted-foreground hover:text-foreground sm:py-0 [&_a]:hover:text-foreground">
          {back}
        </span>
        <h1 className={cx(title, "break-words")}>{heading}</h1>
        {note}
      </div>
      {children}
    </section>
  );
}

function MonitorFormBody({
  mode,
  id,
  initial,
  projects,
}: {
  mode: "create" | "edit";
  id?: string;
  initial: MonitorFormValues;
  projects: Project[] | undefined;
}) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const toast = useToast();
  // What the form opened with: `initial` follows a refetch, the typed values do not.
  const [opened] = useState(initial);
  const [values, setValues] = useState(initial);
  const [errors, setErrors] = useState<MonitorFormErrors>({});
  const [general, setGeneral] = useState<string | undefined>();
  // A new heartbeat: its URL is shown once, here, before moving on.
  const [created, setCreated] = useState<MonitorDetail | undefined>();
  const usage = useUsage();
  // Shared with the channel picker (same query key). A selected channel that was deleted since
  // the monitor was loaded is dropped before saving, instead of failing with 422.
  // The channels a monitor of the chosen project may select (its own and organization-wide).
  const pickerProject = values.projectId || undefined;
  const channels = useQuery({
    queryKey: queryKeys.channelsFor(pickerProject),
    queryFn: () => listChannels(pickerProject),
  });

  // The Specula executors a monitor of the chosen project may run at.
  const speculaList = useQuery({
    queryKey: queryKeys.speculaFor(pickerProject),
    queryFn: () => listSpecula(pickerProject),
  });
  // After the project changes, a Specula the new project may not use is dropped (derived, not
  // stored, so it comes back if the project is changed back).
  const speculaId =
    speculaList.data &&
    values.speculaId &&
    values.projectId !== opened.projectId &&
    !speculaList.data.items.some((x) => x.id === values.speculaId)
      ? ""
      : values.speculaId;

  const save = useMutation({
    mutationFn: (v: MonitorFormValues) => {
      const live = channels.data?.items;
      const saved = keepLiveChannels(v, live);
      if (mode === "create") return createMonitor(toCreateRequest(saved));
      return updateMonitor(id!, toMonitorChanges(keepLiveChannels(opened, live), saved));
    },
    onSuccess: async (saved) => {
      if (mode === "create") void queryClient.invalidateQueries({ queryKey: queryKeys.usage });
      await queryClient.invalidateQueries({ queryKey: queryKeys.monitors });
      void queryClient.invalidateQueries({ queryKey: queryKeys.projects });
      toast(mode === "create" ? "Monitor created" : "Changes saved");
      if (saved.heartbeat?.pingUrl) {
        setCreated(saved);
        return;
      }
      void navigate(`/monitors/${saved.id}`);
    },
    onError: (err) => {
      // A plan-limit refusal means the cached usage is stale.
      if (planLimitMessage(err)) void queryClient.invalidateQueries({ queryKey: queryKeys.usage });
      const mapped = mapServerErrors(err);
      setErrors(mapped.fields);
      setGeneral(mapped.general);
    },
  });

  function update<K extends keyof MonitorFormValues>(key: K, value: MonitorFormValues[K]) {
    setValues((v) => ({ ...v, [key]: value }));
    const field: FormField =
      key === "expectedMode" || key === "expectedCode" ? "expectedStatus" : (key as FormField);
    // The URL is checked with the rules of where the monitor runs, so a new location voids its error.
    // Both also decide whether the stored header values and body must be entered again.
    const stale: FormField[] =
      key === "speculaId" || key === "url"
        ? [field, "url", "headers", "body"]
        : key.startsWith("content") || key === "method"
          ? [field, "content", "contentField"]
          : [field];
    setErrors((e) =>
      stale.some((f) => e[f])
        ? { ...e, ...Object.fromEntries(stale.map((f) => [f, undefined])) }
        : e,
    );
  }

  function onSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    const current = { ...values, speculaId };
    const found = validateMonitorForm(current, mode === "edit" ? opened : undefined);
    setErrors(found);
    setGeneral(undefined);
    if (Object.keys(found).length > 0) {
      // Focus the first field that needs a change, in the order the form shows them.
      const first = (
        [
          "name",
          "speculaId",
          "url",
          "method",
          "headers",
          "body",
          "expectedStatus",
          "contentField",
          "content",
          "maxResponseMs",
          "expectedIntervalSeconds",
          "graceSeconds",
          "projectId",
          "notificationsEnabled",
          "incidentsOnStatusPage",
          "incidentsEnabled",
          "pageOnCall",
          "channelIds",
        ] as const
      ).find((f) => found[f]);
      if (first) document.querySelector<HTMLElement>(`[data-field="${first}"]`)?.focus();
      return;
    }
    save.mutate(current);
  }

  if (created?.heartbeat?.pingUrl) {
    return (
      <HeartbeatUrlPanel
        url={created.heartbeat.pingUrl}
        expectedIntervalSeconds={created.heartbeat.expectedIntervalSeconds}
      >
        <Link to={`/monitors/${created.id}`} className={buttonClass()}>
          I saved the URL, open the monitor
        </Link>
      </HeartbeatUrlPanel>
    );
  }

  const heartbeat = values.type === "heartbeat";
  const tcp = values.type === "tcp";
  const hasErrors = Object.values(errors).some(Boolean);
  const cancelTo = mode === "edit" && id ? `/monitors/${id}` : "/";
  const scheme = /^[a-z][a-z0-9+.-]*:\/\//i.test(withoutHttps(values.url));

  return (
    <form onSubmit={onSubmit} noValidate className="flex flex-col gap-7">
      {(general || hasErrors) && (
        <Alert title={mode === "create" ? "Could not create the monitor." : "Could not save."}>
          {general ?? "Check the highlighted fields."}
        </Alert>
      )}

      <fieldset disabled={save.isPending} className="flex min-w-0 flex-col gap-6">
        {mode === "create" && (
          <TypeChoice
            value={values.type}
            onChange={(type) => update("type", type)}
            httpFull={atMonitorLimit(usage.data)}
            heartbeatFull={atHeartbeatLimit(usage.data)}
          />
        )}

        <Field label="Name" error={errors.name}>
          {(c) => (
            <Input
              {...c}
              data-field="name"
              name="name"
              autoComplete="off"
              maxLength={NAME_MAX * 2}
              placeholder={heartbeat ? "Nightly backup" : tcp ? "Postgres" : "Checkout API"}
              value={values.name}
              onChange={(e) => update("name", e.target.value)}
            />
          )}
        </Field>

        {heartbeat ? (
          <HeartbeatFields values={values} update={update} errors={errors} />
        ) : (
          <>
            <RunFrom
              value={speculaId}
              specula={speculaList.data?.items}
              loading={speculaList.isPending}
              error={errors.speculaId}
              onChange={(id) => update("speculaId", id)}
            />

            {tcp ? (
              <TcpFields
                values={values}
                update={update}
                errors={errors}
                specula={speculaId !== ""}
                needsUpgrade={
                  speculaId !== "" &&
                  !(speculaList.data?.items ?? []).every(
                    (x) => x.id !== speculaId || x.capabilities.includes("tcp/probe"),
                  )
                }
              />
            ) : (
              <>
                <Field
                  label="URL"
                  hint={
                    speculaId
                      ? "http or https, any port. Addresses inside your network are fine: the Specula checks from there."
                      : "HTTPS only. Private and internal addresses are not allowed."
                  }
                  error={errors.url}
                >
                  {(c) => (
                    <Input
                      {...c}
                      data-field="url"
                      name="url"
                      mono
                      inputMode="url"
                      spellCheck={false}
                      autoCapitalize="off"
                      autoComplete="off"
                      maxLength={URL_MAX}
                      placeholder="api.example.com/health"
                      start={<span className={scheme ? "hidden" : undefined}>https://</span>}
                      value={withoutHttps(values.url)}
                      onChange={(e) => update("url", withHttps(e.target.value))}
                    />
                  )}
                </Field>

                <RequestFields values={values} update={update} errors={errors} />
              </>
            )}

            <div className="flex flex-col gap-1.5">
              <div className="grid grid-cols-2 gap-3">
                <Field label="Check every">{() => <ReadOnlyValue>60 s</ReadOnlyValue>}</Field>
                <Field label="Timeout">{() => <ReadOnlyValue>10 s</ReadOnlyValue>}</Field>
              </div>
              <span className="text-caption text-muted-foreground">Fixed for now.</span>
            </div>

            {!tcp && (
              <>
                <ExpectedStatus values={values} update={update} error={errors.expectedStatus} />
                <AnswerFields
                  values={values}
                  update={update}
                  errors={errors}
                  needsUpgrade={(speculaList.data?.items ?? []).some(
                    (x) =>
                      x.id === speculaId &&
                      x.status !== "pending" &&
                      !x.capabilities.includes("http/content"),
                  )}
                />
              </>
            )}

            <div className="flex flex-col gap-1.5">
              <span className="text-caption font-medium">Alert after</span>
              <div className="flex flex-wrap items-center gap-3">
                <Segmented
                  label="Alert after"
                  name="failureThreshold"
                  value={String(values.failureThreshold)}
                  onChange={(n) => update("failureThreshold", Number(n))}
                  options={["1", "2", "3"].map((n) => ({ value: n, label: n }))}
                />
                <span>
                  {values.failureThreshold === 1 ? "failed check" : "failed checks in a row"}
                </span>
              </div>
              <span className="text-caption text-muted-foreground">
                {errors.failureThreshold ??
                  (values.failureThreshold === 1
                    ? "One failed check is enough, so a single network blip alerts."
                    : `With a check every minute, that is about ${values.failureThreshold} minutes of failures before anyone hears.`)}
              </span>
            </div>
          </>
        )}

        <ProjectField
          projects={projects}
          value={values.projectId}
          error={errors.projectId}
          onChange={(pid) => {
            setValues((v) => ({
              ...v,
              projectId: pid,
              channelIds: channelsForProject(v.channelIds, pid, channels.data?.items),
            }));
            setErrors((e) => ({ ...e, projectId: undefined, channelIds: undefined }));
          }}
        />

        <Checkbox
          name="incidentsEnabled"
          label="Open incidents"
          description="Off: a failing monitor opens no incident, so nobody is notified and no incident is listed. The status and the checks still work, and an incident that is already open is resolved when it recovers."
          data-field="incidentsEnabled"
          error={errors.incidentsEnabled}
          checked={values.incidentsEnabled}
          onChange={(e) => update("incidentsEnabled", e.target.checked)}
        />

        <Checkbox
          name="notificationsEnabled"
          label="Send alerts"
          description={
            heartbeat
              ? "The notification channels get a message when no ping arrives in time and when pings resume."
              : tcp
                ? "The notification channels get a message when it goes down and when it recovers."
                : "The notification channels get a message when it goes down and when it recovers, and a warning when the TLS certificate expires in 14 days or less."
          }
          data-field="notificationsEnabled"
          error={errors.notificationsEnabled}
          checked={values.notificationsEnabled}
          onChange={(e) => update("notificationsEnabled", e.target.checked)}
        />

        {values.incidentsEnabled && values.notificationsEnabled && (
          <Checkbox
            name="pageOnCall"
            label="Page the person on call"
            description="When it goes down, the person on call gets a message, if the on-call schedule has this turned on. Off: nobody is paged for this monitor."
            data-field="pageOnCall"
            error={errors.pageOnCall}
            checked={values.pageOnCall}
            onChange={(e) => update("pageOnCall", e.target.checked)}
          />
        )}

        {values.incidentsEnabled && (
          <Checkbox
            name="incidentsOnStatusPage"
            label="Show its incidents on status pages"
            description="Off: incidents are still opened, notified and resolved, but a status page that shows this monitor lists none for it. The component and its bars still follow the checks. You can publish an incident by hand instead."
            data-field="incidentsOnStatusPage"
            error={errors.incidentsOnStatusPage}
            checked={values.incidentsOnStatusPage}
            onChange={(e) => update("incidentsOnStatusPage", e.target.checked)}
          />
        )}

        {values.notificationsEnabled && (
          <ChannelPicker
            projectId={values.projectId}
            projects={projects}
            channels={channels}
            selected={values.channelIds}
            onChange={(ids) => update("channelIds", ids)}
            error={errors.channelIds}
          />
        )}
      </fieldset>

      <div className="flex flex-col gap-4 border-t border-border pt-5">
        <div className="flex flex-col gap-1.5">
          <span className="eyebrow">In plain English</span>
          <p aria-live="polite" className="text-[17px] leading-[1.5] max-sm:text-[16px]">
            {describeSetup(values).map((part, i) => (
              <span
                key={i}
                className={cx(
                  part.blank &&
                    "text-subtle-foreground underline decoration-dashed underline-offset-[5px]",
                )}
              >
                {part.text}
              </span>
            ))}
          </p>
        </div>
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
          <Button type="submit" busy={save.isPending}>
            {mode === "create"
              ? save.isPending
                ? "Creating…"
                : "Create monitor"
              : save.isPending
                ? "Saving…"
                : "Save changes"}
          </Button>
          <Link to={cancelTo} className={buttonClass("ghost")}>
            Cancel
          </Link>
        </div>
      </div>
    </form>
  );
}

/**
 * The project of the monitor: only projects where the user may change monitors. Hidden while
 * there is only one choice.
 */
function ProjectField({
  projects,
  value,
  error,
  onChange,
}: {
  projects: Project[] | undefined;
  value: string;
  error?: string;
  onChange: (projectId: string) => void;
}) {
  const choices = editableProjects(usePermissions(), projects);
  if (choices.length < 2) return null;
  return (
    <Field
      label="Project"
      hint="Who sees the monitor and which channels it can notify. Moving it drops selected channels of the old project."
      error={error}
    >
      {(control) => (
        <Select
          {...control}
          data-field="projectId"
          value={value}
          onChange={(e) => onChange(e.target.value)}
        >
          {choices.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          ))}
        </Select>
      )}
    </Field>
  );
}

/**
 * Which notification channels get the monitor's alerts: its project's and organization-wide
 * ones; none selected means the active channels of its project.
 */
function ChannelPicker({
  projects,
  channels,
  selected,
  onChange,
  error,
  projectId,
}: {
  /** The monitor's project: a channel added for it appears in this list. */
  projectId: string;
  projects: Project[] | undefined;
  channels: {
    isPending: boolean;
    isError: boolean;
    data?: { items: Channel[] };
    refetch: () => unknown;
  };
  selected: string[];
  onChange: (ids: string[]) => void;
  error?: string;
}) {
  const can = usePermissions();
  // A channel added in another window shows up when the user comes back; the query library only
  // reloads on a tab switch.
  const { refetch } = channels;
  useEffect(() => {
    const reload = () => void refetch();
    window.addEventListener("focus", reload);
    return () => window.removeEventListener("focus", reload);
  }, [refetch]);
  if (channels.isPending) {
    return (
      <Loading label="Loading notification channels…">
        <Skeleton className="w-1/3" />
      </Loading>
    );
  }
  if (channels.isError || !channels.data) {
    // Quiet on purpose: the monitor can still be saved, and the server decides about the ids.
    return (
      <p className="text-caption text-muted-foreground">
        Cannot load the notification channels; the current selection is kept.{" "}
        <Button variant="link" onClick={() => void channels.refetch()}>
          Retry
        </Button>
      </p>
    );
  }
  const items = channels.data.items;
  if (items.length === 0) {
    return (
      <p className="text-caption text-muted-foreground">
        No notification channels yet
        {/* An organization-wide channel is offered to every project too. */}
        {(projectId && canManageChannelOf(can, projectId)) || canManageChannelOf(can, null) ? (
          <>
            : add one in{" "}
            {/* A new tab keeps this form; the list reloads when the user comes back to it. */}
            <Link
              to={`/channels${projectId ? `?project=${encodeURIComponent(projectId)}` : ""}`}
              target="_blank"
              rel="noopener"
              className="underline underline-offset-3"
            >
              Channels (opens in a new tab)
            </Link>
            .
          </>
        ) : (
          ". A maintainer of the project can add one."
        )}
      </p>
    );
  }
  return (
    <fieldset
      data-field="channelIds"
      aria-describedby="channels-hint"
      className="flex flex-col gap-1"
    >
      <legend className="pb-1.5 text-caption font-medium">Notification channels</legend>
      {items.map((c) => (
        <Checkbox
          key={c.id}
          name="channelIds"
          value={c.id}
          label={c.name}
          description={
            [
              (projects?.length ?? 0) > 1 || c.projectId === null
                ? channelScopeLabel(c.projectId, projects)
                : "",
              c.status === "failed" ? "Webhook failed: nothing is sent until it is replaced." : "",
            ]
              .filter(Boolean)
              .join(" · ") || undefined
          }
          checked={selected.includes(c.id)}
          onChange={(e) =>
            onChange(e.target.checked ? [...selected, c.id] : selected.filter((id) => id !== c.id))
          }
        />
      ))}
      {error && (
        <span role="alert" className="text-caption text-down">
          {error}
        </span>
      )}
      <span id="channels-hint" className="text-caption text-muted-foreground">
        None selected: the active channels of this project get the alerts (organization-wide
        channels only when selected).
      </span>
    </fieldset>
  );
}

function TypeChoice({
  value,
  onChange,
  httpFull,
  heartbeatFull,
}: {
  value: MonitorFormValues["type"];
  onChange: (type: MonitorFormValues["type"]) => void;
  httpFull: boolean;
  heartbeatFull: boolean;
}) {
  const options = [
    {
      type: "http" as const,
      title: "HTTP check",
      text: "Proreta calls your HTTPS endpoint every minute and checks the answer.",
      full: httpFull ? "Your plan's HTTP monitor limit is reached." : undefined,
    },
    {
      type: "tcp" as const,
      title: "TCP port",
      text: "Proreta connects to a host and a port every minute: a database, a mail server, any service that is not a web page.",
      full: httpFull ? "Your plan's monitor limit is reached." : undefined,
    },
    {
      type: "heartbeat" as const,
      title: "Watchdog (heartbeat)",
      text: "Your job or Alertmanager's always-firing Watchdog alert pings a secret URL; Proreta alerts when the pings stop.",
      full: heartbeatFull ? "Your plan's watchdog limit is reached." : undefined,
    },
  ];
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="pb-2 text-caption font-medium">What to monitor</legend>
      <div className="grid gap-2 sm:grid-cols-3">
        {options.map((o) => (
          <TypeCard
            key={o.type}
            {...o}
            checked={value === o.type}
            onPick={() => onChange(o.type)}
          />
        ))}
      </div>
    </fieldset>
  );
}

function TypeCard({
  type,
  title: heading,
  text,
  full,
  checked,
  onPick,
}: {
  type: string;
  title: string;
  text: string;
  full?: string;
  checked: boolean;
  onPick: () => void;
}) {
  const id = useId();
  return (
    <div
      className={cx(
        "relative flex items-start gap-2.5 border px-3.5 py-3 has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-ring",
        checked
          ? "border-foreground bg-field shadow-[inset_0_0_0_1px_var(--foreground)]"
          : "border-input",
        full && !checked && "bg-muted",
      )}
    >
      {/* eslint-disable-next-line no-restricted-syntax -- the native radio of a one-off radio card; the card is the control. */}
      <input
        id={id}
        type="radio"
        name="type"
        value={type}
        checked={checked}
        onChange={onPick}
        aria-describedby={`${id}-text${full ? ` ${id}-full` : ""}`}
        className="mt-0.5 size-3.5 flex-none accent-foreground outline-none"
      />
      <span className="flex min-w-0 flex-col gap-1">
        {/* The label stretches over the card, so the whole card picks the type. */}
        <label
          htmlFor={id}
          className="cursor-pointer text-[14px] font-semibold after:absolute after:inset-0"
        >
          {heading}
        </label>
        <span id={`${id}-text`} className="text-caption text-muted-foreground">
          {text}
        </span>
        {full && (
          <span
            id={`${id}-full`}
            className="mt-1 flex items-center gap-1.5 border-t border-border-faint pt-2 text-caption text-warning"
          >
            <DiamondShape />
            {full}
          </span>
        )}
      </span>
    </div>
  );
}

type Update = <K extends keyof MonitorFormValues>(key: K, value: MonitorFormValues[K]) => void;

/** Method, custom headers and body of the request. Header values and the body are write-only. */
function RequestFields({
  values,
  update,
  errors,
}: {
  values: MonitorFormValues;
  update: Update;
  errors: MonitorFormErrors;
}) {
  const canHaveBody = BODY_METHODS.includes(values.method);
  return (
    <>
      <Field
        label="Method"
        hint="GET is enough for most health checks."
        error={errors.method}
        className="sm:max-w-48"
      >
        {(c) => (
          <Select
            {...c}
            data-field="method"
            name="method"
            value={values.method}
            onChange={(e) => update("method", e.target.value as Method)}
          >
            {METHODS.map((m) => (
              <option key={m} value={m}>
                {m}
              </option>
            ))}
          </Select>
        )}
      </Field>
      {!isSafeMethod(values.method) && (
        <Alert tone="neutral" title={`This check sends ${values.method} every minute.`}>
          It acts on your system each time. Use it only against an endpoint that is safe to call
          that often.
        </Alert>
      )}
      <HeadersEditor
        rows={values.headers}
        error={errors.headers}
        onChange={(rows) => update("headers", rows)}
      />
      {canHaveBody && <BodyField values={values} update={update} error={errors.body} />}
      {!canHaveBody && errors.body && (
        <span role="alert" data-field="body" tabIndex={-1} className="text-caption text-down">
          {errors.body}
        </span>
      )}
    </>
  );
}

function HeadersEditor({
  rows,
  error,
  onChange,
}: {
  rows: HeaderRow[];
  error?: string;
  onChange: (rows: HeaderRow[]) => void;
}) {
  const set = (i: number, patch: Partial<HeaderRow>) =>
    // A renamed header is a new one: the stored value belonged to the old name.
    onChange(
      rows.map((r, j) =>
        j === i ? { ...r, ...patch, ...(patch.name !== undefined ? { stored: false } : {}) } : r,
      ),
    );
  return (
    <fieldset className="flex flex-col gap-2" data-field="headers" tabIndex={-1}>
      <legend className="pb-1 text-caption font-medium">Request headers</legend>
      {rows.map((r, i) => (
        <div key={i} className="grid grid-cols-[1fr_auto] gap-2 sm:grid-cols-[1fr_1fr_auto]">
          <Input
            aria-label={`Header ${i + 1} name`}
            mono
            spellCheck={false}
            autoCapitalize="off"
            autoComplete="off"
            placeholder="Authorization"
            value={r.name}
            onChange={(e) => set(i, { name: e.target.value })}
            className="col-span-2 sm:col-span-1"
          />
          <Input
            aria-label={`Header ${i + 1} value`}
            mono
            secret
            autoComplete="off"
            placeholder={r.stored ? "Unchanged" : "Value"}
            value={r.value}
            onChange={(e) => set(i, { value: e.target.value })}
          />
          <Button
            variant="secondary"
            aria-label={`Remove header ${i + 1}`}
            onClick={() => onChange(rows.filter((_, j) => j !== i))}
          >
            Remove
          </Button>
        </div>
      ))}
      <div>
        <Button
          variant="secondary"
          disabled={rows.length >= MAX_HEADERS}
          onClick={() => onChange([...rows, { name: "", value: "", stored: false }])}
        >
          Add header
        </Button>
      </div>
      <span className="text-caption text-muted-foreground">
        {error ??
          "For tokens and content types. Values are stored encrypted and are never shown again; leave a saved value empty to keep it."}
      </span>
    </fieldset>
  );
}

function BodyField({
  values,
  update,
  error,
}: {
  values: MonitorFormValues;
  update: Update;
  error?: string;
}) {
  if (values.bodyStored && !values.bodyDirty) {
    return (
      <div className="flex flex-col gap-1.5">
        <WriteOnlyValue
          label="Request body"
          hint="Stored encrypted; it cannot be shown. It is kept unless you replace it."
          onReplace={() => update("bodyDirty", true)}
        />
        {error && (
          <span role="alert" data-field="body" tabIndex={-1} className="text-caption text-down">
            {error}
          </span>
        )}
      </div>
    );
  }
  return (
    <Field
      label="Request body"
      hint={`Text, up to ${BODY_MAX_BYTES / 1024} KiB, sent as is (JSON unless a Content-Type header says otherwise). Stored encrypted and never shown again.${
        values.bodyStored ? " Leave it empty to remove the stored body." : ""
      }`}
      error={error}
    >
      {(c) => (
        <Textarea
          {...c}
          data-field="body"
          name="body"
          rows={5}
          spellCheck={false}
          autoComplete="off"
          className="font-mono sm:text-caption"
          placeholder='{"check": true}'
          value={values.body}
          onChange={(e) => {
            update("body", e.target.value);
            update("bodyDirty", true);
          }}
        />
      )}
    </Field>
  );
}

/** Where the check runs: Proreta's own worker, or a Specula inside your network. */
/** The target of a tcp monitor: where to connect. */
function TcpFields({
  values,
  update,
  errors,
  specula,
  needsUpgrade,
}: {
  values: MonitorFormValues;
  update: Update;
  errors: MonitorFormErrors;
  specula: boolean;
  /** The chosen Specula runs an executor that cannot send bytes or check a reply yet. */
  needsUpgrade: boolean;
}) {
  return (
    <>
      <div className="grid gap-4 sm:grid-cols-[1fr_8rem]">
        <Field
          label="Host"
          hint={
            specula
              ? "A name or an address in your network, such as postgres.prod.svc or 10.0.4.12."
              : "A public host name or IP address, without http:// or a port."
          }
          error={errors.host}
        >
          {(c) => (
            <Input
              {...c}
              data-field="host"
              name="host"
              mono
              spellCheck={false}
              autoCapitalize="off"
              autoComplete="off"
              maxLength={HOST_MAX}
              placeholder="db.example.com"
              value={values.host}
              onChange={(e) => update("host", e.target.value)}
            />
          )}
        </Field>
        <Field label="Port" error={errors.port}>
          {(c) => (
            <Input
              {...c}
              data-field="port"
              name="port"
              mono
              inputMode="numeric"
              autoComplete="off"
              maxLength={5}
              placeholder="5432"
              value={values.port}
              onChange={(e) => update("port", e.target.value)}
            />
          )}
        </Field>
      </div>
      <ProbeFields values={values} update={update} errors={errors} needsUpgrade={needsUpgrade} />
    </>
  );
}

/** Optional: what a tcp check sends after it connects and what the reply must contain. */
function ProbeFields({
  values,
  update,
  errors,
  needsUpgrade,
}: {
  values: MonitorFormValues;
  update: Update;
  errors: MonitorFormErrors;
  needsUpgrade: boolean;
}) {
  const probe = hasProbe(values);
  return (
    <fieldset className="flex flex-col gap-4 border-t border-border pt-4">
      <legend className="text-caption font-medium">Check the reply (optional)</legend>
      <span className="text-caption text-muted-foreground">
        By default the check only connects. To confirm the service is ready, send a message and
        expect part of the answer. Leave both empty to keep the plain connection check.
      </span>
      {values.sendStored && !values.sendDirty ? (
        <WriteOnlyValue
          label="Send"
          hint={
            errors.send ??
            "Stored encrypted; it cannot be shown. It is kept unless you replace it. After you change the host or port, send it again."
          }
          onReplace={() => update("sendDirty", true)}
        />
      ) : (
        <div className="grid gap-4 sm:grid-cols-[8rem_1fr]">
          <Field label="Send as" className="sm:max-w-48">
            {(c) => (
              <Select
                {...c}
                name="sendEncoding"
                value={values.sendEncoding}
                onChange={(e) => update("sendEncoding", e.target.value as SendEncoding)}
              >
                <option value="text">Text</option>
                <option value="hex">Hex</option>
                <option value="base64">Base64</option>
              </Select>
            )}
          </Field>
          <Field
            label="Send"
            hint={`Up to ${SEND_MAX_BYTES} bytes written right after the connection. Use hex or base64 for a binary or length-prefixed protocol. Stored encrypted and never shown again.${
              values.sendStored ? " Leave it empty to remove the stored bytes." : ""
            }`}
            error={errors.send}
          >
            {(c) => (
              <Textarea
                {...c}
                data-field="send"
                name="send"
                rows={3}
                spellCheck={false}
                autoComplete="off"
                className="font-mono sm:text-caption"
                placeholder={values.sendEncoding === "text" ? "ping" : "0000001a7b22..."}
                value={values.send}
                onChange={(e) => {
                  update("send", e.target.value);
                  update("sendDirty", true);
                }}
              />
            )}
          </Field>
        </div>
      )}
      <div className="grid gap-4 sm:grid-cols-[8rem_1fr]">
        <Field label="Reply must" className="sm:max-w-48">
          {(c) => (
            <Select
              {...c}
              name="expectMode"
              value={values.expectMode}
              onChange={(e) => update("expectMode", e.target.value as "contains" | "regex")}
            >
              <option value="contains">Contain</option>
              <option value="regex">Match regex</option>
            </Select>
          )}
        </Field>
        <Field
          label="Expected reply"
          hint="A substring, or a Go (RE2) regular expression found anywhere in the reply. The reply is never stored."
          error={errors.expect}
        >
          {(c) => (
            <Input
              {...c}
              data-field="expect"
              name="expect"
              mono
              spellCheck={false}
              autoCapitalize="off"
              autoComplete="off"
              maxLength={EXPECT_MAX}
              placeholder='"status":"ok"'
              value={values.expectValue}
              onChange={(e) => update("expectValue", e.target.value)}
            />
          )}
        </Field>
      </div>
      {probe && (
        <div className="grid gap-4 sm:grid-cols-2">
          <Field
            label="Reply timeout (seconds)"
            hint="How long to wait for the reply after the message."
            error={errors.readTimeoutSeconds}
          >
            {(c) => (
              <Input
                {...c}
                data-field="readTimeoutSeconds"
                name="readTimeoutSeconds"
                mono
                inputMode="numeric"
                autoComplete="off"
                maxLength={2}
                value={values.readTimeoutSeconds}
                onChange={(e) => update("readTimeoutSeconds", e.target.value)}
              />
            )}
          </Field>
          <Field
            label="Reply size limit (bytes)"
            hint="At most this much of the reply is read."
            error={errors.maxResponseBytes}
          >
            {(c) => (
              <Input
                {...c}
                data-field="maxResponseBytes"
                name="maxResponseBytes"
                mono
                inputMode="numeric"
                autoComplete="off"
                maxLength={5}
                value={values.maxResponseBytes}
                onChange={(e) => update("maxResponseBytes", e.target.value)}
              />
            )}
          </Field>
        </div>
      )}
      {probe && needsUpgrade && (
        <Alert tone="neutral" title="This Specula cannot check replies yet.">
          Upgrade its executor first. Until then the monitor shows unknown instead of passing on a
          bare connection.
        </Alert>
      )}
    </fieldset>
  );
}

function RunFrom({
  value,
  specula,
  loading,
  error,
  onChange,
}: {
  value: string;
  specula: Specula[] | undefined;
  loading: boolean;
  error?: string;
  onChange: (speculaId: string) => void;
}) {
  const items = specula ?? [];
  // Nothing to choose: stay quiet, unless the monitor already runs somewhere else.
  if (!loading && items.length === 0 && !value) return null;
  const known = items.some((x) => x.id === value);
  return (
    <Field
      label="Run from"
      hint="Proreta cloud checks public addresses. A Specula checks from inside your own network."
      error={error}
      className="sm:max-w-80"
    >
      {(c) => (
        <Select
          {...c}
          data-field="speculaId"
          name="speculaId"
          value={value}
          onChange={(e) => onChange(e.target.value)}
        >
          <option value="">Proreta cloud</option>
          {value && !known && !loading && <option value={value}>Unavailable Specula</option>}
          {items.map((x) => (
            <option key={x.id} value={x.id}>
              {x.name}
              {x.status === "offline" ? " (offline)" : ""}
            </option>
          ))}
        </Select>
      )}
    </Field>
  );
}

function ExpectedStatus({
  values,
  update,
  error,
}: {
  values: MonitorFormValues;
  update: <K extends keyof MonitorFormValues>(key: K, value: MonitorFormValues[K]) => void;
  error?: string;
}) {
  const exact = values.expectedMode === "exact";
  return (
    <div className="flex flex-col gap-1.5">
      <span className="text-caption font-medium">Expected status</span>
      <div className="flex flex-wrap items-start gap-2">
        <Segmented
          label="Expected status"
          name="expectedMode"
          value={values.expectedMode}
          onChange={(mode) => update("expectedMode", mode)}
          options={[
            { value: "2xx", label: "Any 2xx" },
            { value: "exact", label: "Exact code" },
          ]}
        />
        {exact && (
          <Field
            label={<span className="sr-only">Status code</span>}
            error={error}
            className="w-36"
          >
            {(c) => (
              <Input
                {...c}
                data-field="expectedStatus"
                name="expectedCode"
                mono
                inputMode="numeric"
                maxLength={3}
                placeholder="200"
                value={values.expectedCode}
                onChange={(e) => update("expectedCode", e.target.value)}
              />
            )}
          </Field>
        )}
      </div>
      <span className="text-caption text-muted-foreground">
        {exact
          ? "Only this code counts as up: 200 to 299, or 400 to 599. Anything else is a failure."
          : "Any answer from 200 to 299 counts as up."}
      </span>
    </div>
  );
}

/** Optional: what the body of the answer must contain and how fast the answer must come. */
function AnswerFields({
  values,
  update,
  errors,
  needsUpgrade,
}: {
  values: MonitorFormValues;
  update: Update;
  errors: MonitorFormErrors;
  /** The chosen Specula runs an executor that cannot check the content yet. */
  needsUpgrade: boolean;
}) {
  const json = values.contentMode === "json_field";
  return (
    <fieldset className="flex flex-col gap-4 border-t border-border pt-4">
      <legend className="text-caption font-medium">Check the answer (optional)</legend>
      <span className="text-caption text-muted-foreground">
        By default only the status counts. Leave these fields empty to keep it so.
      </span>
      <div className="grid gap-4 sm:grid-cols-[11rem_1fr]">
        <Field label="Answer must">
          {(c) => (
            <Select
              {...c}
              name="contentMode"
              value={values.contentMode}
              onChange={(e) => update("contentMode", e.target.value as ContentMode)}
            >
              <option value="contains">Contain</option>
              <option value="not_contains">Not contain</option>
              <option value="json_field">Have a JSON field</option>
            </Select>
          )}
        </Field>
        {json && (
          <Field
            label="JSON field"
            hint="Names separated by dots. A number picks an item of a list, from 0."
            error={errors.contentField}
            className="sm:col-start-2"
          >
            {(c) => (
              <Input
                {...c}
                data-field="contentField"
                name="contentField"
                mono
                spellCheck={false}
                autoCapitalize="off"
                autoComplete="off"
                maxLength={CONTENT_FIELD_MAX}
                placeholder="checks.0.status"
                value={values.contentField}
                onChange={(e) => update("contentField", e.target.value)}
              />
            )}
          </Field>
        )}
        <Field
          label={json ? "Expected value" : "Text"}
          hint={`${json ? "The whole value, without quotes." : "Upper and lower case count."} Everyone who sees the monitor sees this text, so do not enter a secret. Proreta reads the first 256 KiB of the answer and never stores it.`}
          error={errors.content}
          className="sm:col-start-2"
        >
          {(c) => (
            <Input
              {...c}
              data-field="content"
              name="contentValue"
              mono
              spellCheck={false}
              autoCapitalize="off"
              autoComplete="off"
              maxLength={CONTENT_MAX}
              placeholder={json ? "ok" : "All systems operational"}
              value={values.contentValue}
              onChange={(e) => update("contentValue", e.target.value)}
            />
          )}
        </Field>
      </div>
      {values.contentValue !== "" && needsUpgrade && (
        <Alert tone="neutral" title="This Specula cannot check the content yet.">
          Upgrade its executor first. Until then the monitor is not checked and its status is
          unknown.
        </Alert>
      )}
      <Field
        label="Response time limit (ms)"
        hint="A slower answer is a failed check. The time runs until the first byte of the answer. Empty: no limit."
        error={errors.maxResponseMs}
        className="sm:max-w-80"
      >
        {(c) => (
          <Input
            {...c}
            data-field="maxResponseMs"
            name="maxResponseMs"
            mono
            inputMode="numeric"
            autoComplete="off"
            maxLength={5}
            placeholder="2000"
            value={values.maxResponseMs}
            onChange={(e) => update("maxResponseMs", e.target.value)}
          />
        )}
      </Field>
    </fieldset>
  );
}

function HeartbeatFields({
  values,
  update,
  errors,
}: {
  values: MonitorFormValues;
  update: <K extends keyof MonitorFormValues>(key: K, value: MonitorFormValues[K]) => void;
  errors: MonitorFormErrors;
}) {
  const human = (raw: string) =>
    /^[0-9]+$/.test(raw.trim()) ? ` = ${formatDuration(Number(raw))}.` : "";
  return (
    <>
      <Field
        label="Expected interval (seconds)"
        hint={`How often the sender pings: ${INTERVAL_MIN} to ${INTERVAL_MAX} seconds${human(values.expectedIntervalSeconds)} Set Alertmanager's repeat interval below it.`}
        error={errors.expectedIntervalSeconds}
      >
        {(c) => (
          <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
            <Input
              {...c}
              data-field="expectedIntervalSeconds"
              name="expectedIntervalSeconds"
              type="number"
              inputMode="numeric"
              min={INTERVAL_MIN}
              max={INTERVAL_MAX}
              mono
              end="s"
              className="sm:w-40"
              value={values.expectedIntervalSeconds}
              onChange={(e) => update("expectedIntervalSeconds", e.target.value)}
            />
            <div role="group" aria-label="Interval presets" className="flex flex-wrap gap-1.5">
              {INTERVAL_PRESETS.map((p) => {
                const on = values.expectedIntervalSeconds === String(p.seconds);
                return (
                  <Button
                    key={p.seconds}
                    variant={on ? "primary" : "secondary"}
                    aria-pressed={on}
                    mono
                    onClick={() => update("expectedIntervalSeconds", String(p.seconds))}
                  >
                    {p.label}
                  </Button>
                );
              })}
            </div>
          </div>
        )}
      </Field>

      <Field
        label="Grace (seconds)"
        hint={`Extra time after the interval before the watchdog is down: 0 to ${GRACE_MAX} seconds${human(values.graceSeconds)}`}
        error={errors.graceSeconds}
      >
        {(c) => (
          <Input
            {...c}
            data-field="graceSeconds"
            name="graceSeconds"
            type="number"
            inputMode="numeric"
            min={0}
            max={GRACE_MAX}
            mono
            end="s"
            className="sm:w-40"
            value={values.graceSeconds}
            onChange={(e) => update("graceSeconds", e.target.value)}
          />
        )}
      </Field>
    </>
  );
}
