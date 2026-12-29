import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import {
  decideIncidentApproval,
  grantIncidentAccess,
  incidentKeys,
  linkIncidentMonitor,
  linkIncidentProject,
  listIncidentAccess,
  listSecurityFindings,
  listMonitorsPage,
  listStatusPages,
  publishIncident,
  queryKeys,
  requestIncidentApproval,
  revokeIncidentAccess,
  setIncidentTags,
  unlinkIncidentMonitor,
  unlinkIncidentProject,
  unpublishIncident,
  updateSecurityFinding,
  type ManagedIncident,
  type SecurityFinding,
  type StatusPage,
  type StatusPageImpact,
} from "../../api/endpoints";
import MonitorPicker, { type PickedMonitor } from "../../components/MonitorPicker";
import { useToast } from "../../components/Toasts";
import {
  Badge,
  Button,
  ConfirmDialog,
  EmptyNote,
  ErrorState,
  Field,
  Input,
  Loading,
  Select,
  Textarea,
} from "../../components/ui";
import {
  defaultImpact,
  FINDING_STATUS_LABELS,
  IMPACT_LABELS,
  IMPACTS,
  canManageFinding,
  incidentErrorMessage,
  isAutomatic,
  parseTags,
  isOrganizationIncident,
  relatedMonitors,
} from "../../lib/incidents";
import { canManageStatusPageOf, usePermissions } from "../../lib/permissions";
import type { IncidentContext } from "./IncidentDetails";
import { firstMatches, INCOMPLETE_LIST } from "./shared";

function Panel({ id, title, children }: { id: string; title: string; children: ReactNode }) {
  return (
    <section aria-labelledby={id} className="flex flex-col gap-2.5">
      <h2 id={id} className="text-lead font-semibold">
        {title}
      </h2>
      {children}
    </section>
  );
}

/** Stores the incident a change returned and refreshes what depends on it. */
function useApply(incidentId: string) {
  const queryClient = useQueryClient();
  return (incident: ManagedIncident) => {
    queryClient.setQueryData(incidentKeys.one(incidentId), incident);
    // The lists carry badges (approval, postmortem), so they follow the change too.
    void queryClient.invalidateQueries({ queryKey: [...incidentKeys.all, "list"] });
    void queryClient.invalidateQueries({ queryKey: incidentKeys.events(incidentId) });
  };
}

export function MonitorsPanel({ ctx }: { ctx: IncidentContext }) {
  const { incident: i, canUpdate, fail } = ctx;
  const apply = useApply(i.id);
  const toast = useToast();
  const can = usePermissions();
  const [choice, setChoice] = useState<PickedMonitor | null>(null);
  // The list starts with the monitors that are down: enough to suggest related ones.
  const monitors = useQuery({
    queryKey: queryKeys.monitorPages(i.projectId ?? undefined, "", "picker"),
    queryFn: () => listMonitorsPage(i.projectId ?? undefined, undefined, {}, 100),
    enabled: i.projectId !== null || isOrganizationIncident(i),
  });
  const link = useMutation({
    mutationFn: (monitorId: string) => linkIncidentMonitor(i.id, monitorId),
    onSuccess: (incident) => {
      apply(incident);
      setChoice(null);
      toast("Monitor linked");
    },
    onError: (err) => fail(err, "Could not link it."),
  });
  const unlink = useMutation({
    mutationFn: (monitorId: string) => unlinkIncidentMonitor(i.id, monitorId),
    onSuccess: (incident) => {
      apply(incident);
      toast("Monitor unlinked");
    },
    onError: (err) => fail(err, "Could not unlink it."),
  });
  // A reader without a role in the monitor's project is still told its name, and its project.
  const ref = (id: string) => i.references?.monitors.find((m) => m.id === id);
  const nameOf = (id: string) =>
    monitors.data?.items.find((m) => m.id === id)?.name ??
    ref(id)?.name ??
    "A monitor you cannot see";
  const projectName = (id: string) => can.projects.find((p) => p.projectId === id)?.name;
  const linked = i.monitorIds ?? [];
  const automatic = isAutomatic(i);
  const related = relatedMonitors(i, monitors.data?.items ?? []);

  return (
    <Panel id="monitors-heading" title="Monitors">
      {automatic && i.monitorId && (
        <p>
          Opened by{" "}
          <Link to={`/monitors/${i.monitorId}`} className="underline">
            {nameOf(i.monitorId)}
          </Link>
          .
        </p>
      )}
      {linked.length === 0 && !automatic && <EmptyNote>No linked monitors.</EmptyNote>}
      {linked.length > 0 && (
        <ul className="flex flex-col gap-1">
          {linked.map((id) => (
            <li key={id} className="flex items-center justify-between gap-2">
              {!ref(id) || projectName(ref(id)!.projectId) !== undefined ? (
                <Link to={`/monitors/${id}`} className="min-w-0 [overflow-wrap:anywhere] underline">
                  {nameOf(id)}
                </Link>
              ) : (
                <span className="min-w-0 [overflow-wrap:anywhere]">
                  {nameOf(id)}
                  <span className="text-caption text-muted-foreground">
                    {" "}
                    · {ref(id)!.projectName}
                  </span>
                </span>
              )}
              {canUpdate && !automatic && (
                <Button
                  variant="ghost"
                  size="small"
                  aria-label={`Unlink ${nameOf(id)}`}
                  disabled={unlink.isPending}
                  onClick={() => unlink.mutate(id)}
                >
                  Unlink
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
      {canUpdate && !automatic && (
        <div className="flex items-end gap-2">
          <MonitorPicker
            label="Link a monitor"
            projectId={i.projectId ?? undefined}
            exclude={new Set(linked)}
            picked={choice}
            onPick={setChoice}
            projectOf={i.projectId ? undefined : (id) => projectName(id) ?? ""}
            className="min-w-0 flex-1"
          />
          <Button
            variant="secondary"
            disabled={!choice}
            busy={link.isPending}
            onClick={() => choice && link.mutate(choice.id)}
          >
            Link
          </Button>
        </div>
      )}
      {related.length > 0 && (
        <div className="flex flex-col gap-1" aria-label="Failing at the same time">
          <p className="text-caption text-muted-foreground">
            {related.length === 1 ? "Another monitor is" : `${related.length} other monitors are`}{" "}
            down at about the same time.
          </p>
          <ul className="flex flex-col gap-1">
            {related.map((m) => (
              <li key={m.id} className="flex items-center justify-between gap-2">
                <Link
                  to={`/monitors/${m.id}`}
                  className="min-w-0 [overflow-wrap:anywhere] underline"
                >
                  {m.name}
                </Link>
                {canUpdate && !automatic && (
                  <Button
                    variant="secondary"
                    size="small"
                    aria-label={`Link ${m.name}`}
                    disabled={link.isPending}
                    onClick={() => link.mutate(m.id)}
                  >
                    Link
                  </Button>
                )}
              </li>
            ))}
          </ul>
        </div>
      )}
    </Panel>
  );
}

/** The projects an organization incident affects: each lists it and gets its channels notified. */
export function ProjectsPanel({ ctx }: { ctx: IncidentContext }) {
  const { incident: i, canUpdate, fail } = ctx;
  const apply = useApply(i.id);
  const toast = useToast();
  const can = usePermissions();
  const [choice, setChoice] = useState("");
  const linked = i.affectedProjectIds ?? [];
  const nameOf = (id: string) =>
    can.projects.find((p) => p.projectId === id)?.name ??
    i.references?.projects.find((p) => p.id === id)?.name ??
    "A project you cannot see";
  const available = can.projects.filter((p) => !linked.includes(p.projectId));
  const link = useMutation({
    mutationFn: (projectId: string) => linkIncidentProject(i.id, projectId),
    onSuccess: (incident) => {
      apply(incident);
      setChoice("");
      toast("Project listed");
    },
    onError: (err) => fail(err, "Could not list it."),
  });
  const unlink = useMutation({
    mutationFn: (projectId: string) => unlinkIncidentProject(i.id, projectId),
    onSuccess: (incident) => {
      apply(incident);
      toast("Project taken off");
    },
    onError: (err) => fail(err, "Could not take it off."),
  });
  return (
    <Panel id="projects-heading" title="Affected projects">
      {linked.length === 0 && <EmptyNote>No project is listed.</EmptyNote>}
      {linked.length > 0 && (
        <ul className="flex flex-col gap-1">
          {linked.map((id) => (
            <li key={id} className="flex items-center justify-between gap-2">
              <span className="min-w-0 [overflow-wrap:anywhere]">{nameOf(id)}</span>
              {canUpdate && (
                <Button
                  variant="ghost"
                  size="small"
                  aria-label={`Take off ${nameOf(id)}`}
                  disabled={unlink.isPending}
                  onClick={() => unlink.mutate(id)}
                >
                  Take off
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
      {canUpdate && available.length > 0 && (
        <div className="flex items-end gap-2">
          <Field label="List a project" className="min-w-0 flex-1">
            {(c) => (
              <Select {...c} value={choice} onChange={(e) => setChoice(e.target.value)}>
                <option value="">Choose a project</option>
                {available.map((p) => (
                  <option key={p.projectId} value={p.projectId}>
                    {p.name}
                  </option>
                ))}
              </Select>
            )}
          </Field>
          <Button
            variant="secondary"
            disabled={!choice}
            busy={link.isPending}
            onClick={() => link.mutate(choice)}
          >
            List
          </Button>
        </div>
      )}
      <p className="text-caption text-muted-foreground">
        A listed project shows this incident and its channels are told when it is listed.
      </p>
    </Panel>
  );
}

export function TagsPanel({ ctx }: { ctx: IncidentContext }) {
  const { incident: i, canUpdate, fail } = ctx;
  const apply = useApply(i.id);
  const toast = useToast();
  const tags = i.tags ?? [];
  const [editing, setEditing] = useState(false);
  const [raw, setRaw] = useState("");
  const [error, setError] = useState<string>();
  const save = useMutation({
    mutationFn: (list: string[]) => setIncidentTags(i.id, list),
    onSuccess: (incident) => {
      apply(incident);
      setEditing(false);
      toast("Tags saved");
    },
    onError: (err) => fail(err, "Could not save the tags."),
  });
  return (
    <Panel id="tags-heading" title="Tags">
      {tags.length > 0 ? (
        <ul className="flex flex-wrap gap-1.5" aria-label="Tags">
          {tags.map((t) => (
            <li key={t}>
              <Badge>{t}</Badge>
            </li>
          ))}
        </ul>
      ) : (
        !editing && <p className="text-muted-foreground">No tags.</p>
      )}
      {canUpdate &&
        (editing ? (
          <form
            aria-label="Edit the tags"
            noValidate
            className="flex flex-col gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              const parsed = parseTags(raw);
              setError(parsed.error);
              if (!parsed.error) save.mutate(parsed.tags);
            }}
          >
            <Field
              label="Tags"
              hint="Separated by spaces or commas: lower-case letters, digits and hyphens."
              error={error}
            >
              {(c) => (
                <Input
                  {...c}
                  mono
                  autoComplete="off"
                  // eslint-disable-next-line jsx-a11y/no-autofocus -- the field replaces the Edit button that was just pressed.
                  autoFocus
                  value={raw}
                  onChange={(e) => setRaw(e.target.value)}
                />
              )}
            </Field>
            <div className="flex gap-2">
              <Button type="submit" size="small" busy={save.isPending}>
                Save tags
              </Button>
              <Button variant="ghost" size="small" onClick={() => setEditing(false)}>
                Cancel
              </Button>
            </div>
          </form>
        ) : (
          <div>
            <Button
              variant="secondary"
              size="small"
              onClick={() => {
                setRaw(tags.join(" "));
                setError(undefined);
                setEditing(true);
              }}
            >
              Edit tags
            </Button>
          </div>
        ))}
    </Panel>
  );
}

/** What a status page shows of an incident, stated once for the explanation and the dialog. */
const PUBLIC_PARTS =
  "the public title, the status, the start and resolve times, the public updates and, once published, the postmortem's public text";

export function PublishPanel({ ctx }: { ctx: IncidentContext }) {
  const { incident: i, canManage, fail } = ctx;
  const can = usePermissions();
  const apply = useApply(i.id);
  const toast = useToast();
  const [confirming, setConfirming] = useState<StatusPage | null>(null);
  const [impact, setImpact] = useState<StatusPageImpact>("none");
  // Only people who publish need the list; the others are told the names of the pages by the incident.
  const pages = useQuery({
    queryKey: queryKeys.statusPages,
    queryFn: listStatusPages,
    enabled: canManage,
  });
  const change = useMutation({
    mutationFn: ({ page, value }: { page: StatusPage; value: StatusPageImpact }) =>
      publishIncident(i.id, page.id, value),
    onSuccess: (incident, { page }) => {
      apply(incident);
      toast(`Effect on ${page.title} changed`);
    },
    onError: (err) => fail(err, "Could not change the effect."),
  });
  const toggle = useMutation({
    mutationFn: ({ page, publish }: { page: StatusPage; publish: boolean }) =>
      publish
        ? publishIncident(i.id, page.id, isAutomatic(i) ? undefined : impact)
        : unpublishIncident(i.id, page.id),
    onSuccess: (incident, { page, publish }) => {
      setConfirming(null);
      apply(incident);
      toast(publish ? `Published on ${page.title}` : `Taken off ${page.title}`);
    },
    onError: (err) => {
      setConfirming(null);
      fail(err, "Could not change the status page.");
    },
  });
  const published = i.statusPageIds ?? [];
  // Pages of the incident's project and the organization's own pages can show it.
  // The pages of its affected projects and every page it is already on are shown too.
  const affected = i.affectedProjectIds ?? [];
  const known = pages.data?.items ?? [];
  const candidates = known.filter(
    (p) =>
      p.projectId === null ||
      p.projectId === i.projectId ||
      affected.includes(p.projectId) ||
      published.includes(p.id),
  );
  const unseenIds = published.filter((id) => !known.some((p) => p.id === id));
  const unseen = unseenIds.length;
  // Public pages are named even for a reader who cannot list the status pages.
  const unseenNames = unseenIds.flatMap(
    (id) => i.references?.statusPages.find((p) => p.id === id)?.name ?? [],
  );
  const manages = (p: StatusPage) => canManage && canManageStatusPageOf(can, p.projectId);
  if (isAutomatic(i)) {
    // An automatic incident is on every page that lists its monitor by itself; a page can be left off one by one.
    const shown = i.shownStatusPageIds ?? [];
    const leftOff = i.excludedStatusPageIds ?? [];
    const rows = known.filter((p) => shown.includes(p.id) || leftOff.includes(p.id));
    if (!canManage || (pages.isSuccess && rows.length === 0)) return null;
    return (
      <Panel id="publish-heading" title="Status pages">
        <p className="text-caption text-muted-foreground">
          This incident is shown by itself on every status page that lists its monitor. Unpublish it
          to take it off one page; archiving it does not change what a page shows.
          {i.status !== "resolved" && " An open incident stays on the pages until it is resolved."}
        </p>
        {pages.isLoading ? (
          <Loading label="Loading status pages…" />
        ) : pages.isError ? (
          <ErrorState
            variant="section"
            title="Cannot load the status pages"
            detail={incidentErrorMessage(pages.error)}
            onRetry={() => void pages.refetch()}
          />
        ) : (
          <ul className="flex flex-col gap-1.5">
            {rows.map((p) => {
              const on = shown.includes(p.id);
              return (
                <li key={p.id} className="flex flex-wrap items-center justify-between gap-2">
                  <span className="flex min-w-0 items-center gap-2">
                    <span className="[overflow-wrap:anywhere]">{p.title}</span>
                    {!on && <Badge>Unpublished</Badge>}
                  </span>
                  {manages(p) && (
                    <Button
                      variant={on ? "ghost" : "secondary"}
                      size="small"
                      aria-label={on ? `Take it off ${p.title}` : `Publish on ${p.title}`}
                      disabled={toggle.isPending || (on && i.status !== "resolved")}
                      onClick={() => toggle.mutate({ page: p, publish: !on })}
                    >
                      {on ? "Unpublish" : "Publish"}
                    </Button>
                  )}
                </li>
              );
            })}
          </ul>
        )}
      </Panel>
    );
  }
  const blocked = !i.publicTitle
    ? "Add a public title (Edit details) before publishing it."
    : i.visibility === "restricted"
      ? "Restricted incidents are never shown on status pages. Make it visible to everyone in the project first."
      : null;

  return (
    <Panel id="publish-heading" title="Status pages">
      <p className="text-caption text-muted-foreground">
        A status page shows {PUBLIC_PARTS}. The internal title, summary, notes, follow-ups and
        everything else stay in Proreta.
      </p>
      {unseen > 0 && (
        <p className="text-caption">
          {candidates.some((c) => published.includes(c.id)) ? "Also published" : "Published"} on{" "}
          {unseenNames.length > 0
            ? unseenNames.join(", ")
            : `${unseen} status ${unseen === 1 ? "page" : "pages"} you cannot see`}
          .
        </p>
      )}
      {pages.isLoading ? (
        <Loading label="Loading status pages…" />
      ) : pages.isError ? (
        <ErrorState
          variant="section"
          title="Cannot load the status pages"
          detail={incidentErrorMessage(pages.error)}
          onRetry={() => void pages.refetch()}
        />
      ) : candidates.length === 0 ? (
        unseen === 0 && <EmptyNote>No status page can show this incident.</EmptyNote>
      ) : (
        <ul className="flex flex-col gap-1.5">
          {candidates.map((p) => {
            const on = published.includes(p.id);
            return (
              <li key={p.id} className="flex flex-wrap items-center justify-between gap-2">
                <span className="flex min-w-0 items-center gap-2">
                  <span className="[overflow-wrap:anywhere]">{p.title}</span>
                  {on && <Badge tone="plan">Published</Badge>}
                </span>
                {on && manages(p) && (
                  <Select
                    aria-label={`Effect on ${p.title}`}
                    value={i.statusPageImpacts?.[p.id] ?? "none"}
                    disabled={change.isPending}
                    onChange={(e) =>
                      change.mutate({ page: p, value: e.target.value as StatusPageImpact })
                    }
                    className="max-sm:w-full sm:w-44"
                  >
                    {IMPACTS.map((v) => (
                      <option key={v} value={v}>
                        {IMPACT_LABELS[v]}
                      </option>
                    ))}
                  </Select>
                )}
                {manages(p) &&
                  (on ? (
                    <Button
                      variant="ghost"
                      size="small"
                      aria-label={`Take it off ${p.title}`}
                      disabled={toggle.isPending}
                      onClick={() => toggle.mutate({ page: p, publish: false })}
                    >
                      Unpublish
                    </Button>
                  ) : (
                    <Button
                      variant="secondary"
                      size="small"
                      aria-label={`Publish on ${p.title}`}
                      disabled={blocked !== null}
                      onClick={() => {
                        setImpact(defaultImpact(i.severity));
                        setConfirming(p);
                      }}
                    >
                      Publish
                    </Button>
                  ))}
              </li>
            );
          })}
        </ul>
      )}
      {canManage && blocked && <p className="text-caption">{blocked}</p>}
      {!canManage && (
        <p className="text-caption text-muted-foreground">
          Only maintainers and owners can publish incidents on status pages.
        </p>
      )}
      {confirming && (
        <ConfirmDialog
          title={`Publish on ${confirming.title}?`}
          confirmLabel="Publish"
          confirmVariant="primary"
          busy={toggle.isPending}
          onConfirm={() => toggle.mutate({ page: confirming, publish: true })}
          onCancel={() => setConfirming(null)}
        >
          <p>
            Anyone who can open this status page
            {confirming.published ? "" : " once it is published"} sees {PUBLIC_PARTS}. Public
            updates you post later appear there too.
          </p>
          <p>Public title: “{i.publicTitle}”</p>
          <Field
            label="Effect on the page"
            hint="Degraded and Outage colour the components of the monitors linked to this incident, and the days it covered in their bars. Link a monitor first."
          >
            {(c) => (
              <Select
                {...c}
                value={impact}
                onChange={(e) => setImpact(e.target.value as StatusPageImpact)}
              >
                {IMPACTS.map((v) => (
                  <option key={v} value={v}>
                    {IMPACT_LABELS[v]}
                  </option>
                ))}
              </Select>
            )}
          </Field>
        </ConfirmDialog>
      )}
    </Panel>
  );
}

export function AccessPanel({ ctx }: { ctx: IncidentContext }) {
  const { incident: i, people, nameOf, fail } = ctx;
  const queryClient = useQueryClient();
  const toast = useToast();
  const [choice, setChoice] = useState("");
  const access = useQuery({
    queryKey: incidentKeys.access(i.id),
    queryFn: () => listIncidentAccess(i.id),
  });
  const done = (message: string) => {
    void queryClient.invalidateQueries({ queryKey: incidentKeys.access(i.id) });
    void queryClient.invalidateQueries({ queryKey: incidentKeys.events(i.id) });
    toast(message);
  };
  const grant = useMutation({
    mutationFn: (userId: string) => grantIncidentAccess(i.id, userId),
    onSuccess: (_, userId) => {
      setChoice("");
      done(`${nameOf(userId)} can see it`);
    },
    onError: (err) => fail(err, "Could not add the person."),
  });
  const revoke = useMutation({
    mutationFn: (userId: string) => revokeIncidentAccess(i.id, userId),
    onSuccess: (_, userId) => done(`${nameOf(userId)} removed`),
    onError: (err) => fail(err, "Could not remove the person."),
  });
  const listed = access.data?.items.map((a) => a.userId) ?? [];
  const available = people.filter(
    (p) => !listed.includes(p.userId) && p.userId !== i.createdBy && p.userId !== i.commanderUserId,
  );
  return (
    <Panel id="access-heading" title="Access list">
      <p className="text-caption text-muted-foreground">
        Besides the people listed here, the person who opened it, its commander and the organization
        owners see this restricted incident.
      </p>
      {access.isPending ? (
        <Loading label="Loading the access list…" />
      ) : access.isError ? (
        <ErrorState
          variant="section"
          title="Cannot load the access list"
          detail={incidentErrorMessage(access.error)}
          onRetry={() => void access.refetch()}
        />
      ) : listed.length === 0 ? (
        <EmptyNote>Nobody else.</EmptyNote>
      ) : (
        <ul className="flex flex-col gap-1">
          {listed.map((userId) => (
            <li key={userId} className="flex items-center justify-between gap-2">
              <span className="min-w-0 [overflow-wrap:anywhere]">{nameOf(userId)}</span>
              <Button
                variant="ghost-destructive"
                size="small"
                aria-label={`Remove ${nameOf(userId)}`}
                disabled={revoke.isPending}
                onClick={() => revoke.mutate(userId)}
              >
                Remove
              </Button>
            </li>
          ))}
        </ul>
      )}
      {available.length > 0 && (
        <div className="flex items-end gap-2">
          <Field label="Add a person" className="min-w-0 flex-1">
            {(c) => (
              <Select {...c} value={choice} onChange={(e) => setChoice(e.target.value)}>
                <option value="">Choose a person</option>
                {available.map((p) => (
                  <option key={p.userId} value={p.userId}>
                    {p.name}
                  </option>
                ))}
              </Select>
            )}
          </Field>
          <Button
            variant="secondary"
            disabled={!choice}
            busy={grant.isPending}
            onClick={() => grant.mutate(choice)}
          >
            Add
          </Button>
        </div>
      )}
    </Panel>
  );
}

/**
 * The findings linked to this incident. People who manage findings in its project link an
 * unlinked finding of the project here, or take one off; the link is the finding's own incident.
 */
export function FindingsPanel({ ctx }: { ctx: IncidentContext }) {
  const { incident: i, fail } = ctx;
  const can = usePermissions();
  const queryClient = useQueryClient();
  const toast = useToast();
  const [choice, setChoice] = useState("");
  // An organization incident links any finding the person manages (its project's or the organization's).
  const canLink = i.projectId
    ? can.inProject(i.projectId, "security.manage")
    : can.anywhere("security.manage");
  const findings = useQuery({
    queryKey: incidentKeys.incidentFindings(i.id),
    queryFn: () => listSecurityFindings(undefined, undefined, undefined, i.id),
  });
  const candidates = useQuery({
    queryKey: [...incidentKeys.incidentFindings(i.id), "picker"],
    queryFn: () =>
      firstMatches(
        (cursor) => listSecurityFindings(i.projectId ?? undefined, undefined, cursor),
        (f) => f.incidentId === null && canManageFinding(can, f),
      ),
    enabled: canLink,
  });
  const save = useMutation({
    mutationFn: ({ f, link }: { f: SecurityFinding; link: boolean }) =>
      updateSecurityFinding(
        f.id,
        link
          ? { version: f.version, incidentId: i.id }
          : { version: f.version, clear: ["incidentId"] },
      ),
    onSuccess: (_, { link }) => {
      setChoice("");
      void queryClient.invalidateQueries({ queryKey: incidentKeys.findingsAll });
      toast(link ? "Finding linked" : "Finding taken off");
    },
    onError: (err) => fail(err, "Could not change the finding."),
  });
  const items = findings.data?.items ?? [];
  // A person who cannot read the register and sees none has nothing to be told about.
  if (findings.isError || (findings.data && items.length === 0 && !can.anywhere("security.read"))) {
    return null;
  }
  const toLink = candidates.data?.items.find((f) => f.id === choice);
  return (
    <Panel id="findings-heading" title="Linked findings">
      {findings.isPending ? (
        <Loading label="Loading the findings…" />
      ) : items.length === 0 ? (
        <EmptyNote>No findings linked.</EmptyNote>
      ) : (
        <ul className="flex flex-col gap-2">
          {items.map((f) => (
            <li key={f.id} className="flex flex-wrap items-center justify-between gap-x-2">
              <span className="flex min-w-0 flex-wrap items-baseline gap-x-2">
                <Badge>{f.severity[0]!.toUpperCase() + f.severity.slice(1)}</Badge>
                <span className="[overflow-wrap:anywhere]">{f.title}</span>
                <span className="text-caption text-muted-foreground">
                  {FINDING_STATUS_LABELS[f.status]}
                </span>
              </span>
              {canLink && (
                <Button
                  variant="ghost"
                  size="small"
                  aria-label={`Take off ${f.title}`}
                  disabled={save.isPending}
                  onClick={() => save.mutate({ f, link: false })}
                >
                  Take off
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
      {canLink && (candidates.data?.items.length ?? 0) > 0 && (
        <div className="flex flex-wrap items-center gap-2">
          <Select
            aria-label="Link a finding"
            value={choice}
            onChange={(e) => setChoice(e.target.value)}
            className="min-w-0 flex-1"
          >
            <option value="">Link a finding…</option>
            {candidates.data?.items.map((f) => (
              <option key={f.id} value={f.id}>
                FND-{f.number} {f.title}
              </option>
            ))}
          </Select>
          <Button
            variant="secondary"
            size="small"
            disabled={!toLink || save.isPending}
            onClick={() => toLink && save.mutate({ f: toLink, link: true })}
          >
            Link
          </Button>
        </div>
      )}
      {canLink && candidates.data?.more && (
        <p className="text-caption text-muted-foreground">{INCOMPLETE_LIST}</p>
      )}
      {can.anywhere("security.read") && (
        <Link to="/security-findings" className="self-start underline">
          Findings register
        </Link>
      )}
    </Panel>
  );
}

/**
 * Approvals asked for on the incident: who the request came from, and its state. Anybody who may
 * change the incident can ask; deciding takes the right to manage it.
 */
export function ApprovalsPanel({ ctx }: { ctx: IncidentContext }) {
  const { incident: i, canUpdate, canManage, fail } = ctx;
  const apply = useApply(i.id);
  const toast = useToast();
  const [from, setFrom] = useState("");
  const [note, setNote] = useState("");
  const approvals = i.approvals ?? [];
  const pending = approvals.some((a) => a.status === "pending");
  const ask = useMutation({
    mutationFn: () => requestIncidentApproval(i.id, from, note),
    onSuccess: (incident) => {
      apply(incident);
      setFrom("");
      setNote("");
      toast("Approval requested");
    },
    onError: (err) => fail(err, "Could not ask for it."),
  });
  const decide = useMutation({
    mutationFn: (v: { id: string; decision: "approved" | "rejected" }) =>
      decideIncidentApproval(i.id, v.id, v.decision, ""),
    onSuccess: (incident) => {
      apply(incident);
      toast("Decision saved");
    },
    onError: (err) => fail(err, "Could not save the decision."),
  });
  if (approvals.length === 0 && !canUpdate) return null;
  return (
    <Panel id="approvals-heading" title="Approval">
      {approvals.length === 0 && <EmptyNote>No approval was asked for.</EmptyNote>}
      {approvals.length > 0 && (
        <ul className="flex flex-col gap-2">
          {approvals.map((a) => (
            <li key={a.id} className="flex flex-col gap-1">
              <span className="flex flex-wrap items-center gap-2">
                <Badge tone={APPROVAL_TONES[a.status]}>{APPROVAL_LABELS[a.status]}</Badge>
                <span className="text-caption text-muted-foreground">
                  Asked by {a.requestedByName ?? "someone"}
                  {a.requestedFrom ? ` for ${a.requestedFrom}` : ""}
                  {a.decidedByName ? ` · decided by ${a.decidedByName}` : ""}
                </span>
              </span>
              {a.note && <span className="[overflow-wrap:anywhere]">{a.note}</span>}
              {a.status === "pending" && canManage && (
                <span className="flex gap-2">
                  <Button
                    variant="secondary"
                    size="small"
                    disabled={decide.isPending}
                    onClick={() => decide.mutate({ id: a.id, decision: "approved" })}
                  >
                    Approve
                  </Button>
                  <Button
                    variant="ghost"
                    size="small"
                    disabled={decide.isPending}
                    onClick={() => decide.mutate({ id: a.id, decision: "rejected" })}
                  >
                    Reject
                  </Button>
                </span>
              )}
            </li>
          ))}
        </ul>
      )}
      {canUpdate && !pending && (
        <div className="flex flex-col gap-2">
          <Field label="Request came from">
            {(c) => (
              <Input
                {...c}
                value={from}
                maxLength={200}
                placeholder="A team, a person or a system"
                onChange={(e) => setFrom(e.target.value)}
              />
            )}
          </Field>
          <Field label="What needs approving">
            {(c) => (
              <Textarea
                {...c}
                rows={2}
                maxLength={2000}
                value={note}
                onChange={(e) => setNote(e.target.value)}
              />
            )}
          </Field>
          <div>
            <Button variant="secondary" busy={ask.isPending} onClick={() => ask.mutate()}>
              Ask for approval
            </Button>
          </div>
        </div>
      )}
    </Panel>
  );
}

const APPROVAL_LABELS = { pending: "Needs approval", approved: "Approved", rejected: "Rejected" };
const APPROVAL_TONES = { pending: "warning", approved: "success", rejected: "danger" } as const;
