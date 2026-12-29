import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError } from "../../api/client";
import {
  createIncidentFollowup,
  deleteIncidentFollowup,
  incidentKeys,
  listIncidentFollowups,
  updateIncidentFollowup,
  type IncidentFollowupCreate,
  type IncidentFollowupList,
  type IncidentFollowup,
  type IncidentFollowupStatus,
  type IncidentFollowupUpdate,
} from "../../api/endpoints";
import { useToast } from "../../components/Toasts";
import {
  Button,
  ConfirmDialog,
  EmptyNote,
  ErrorState,
  Field,
  Input,
  Loading,
  Select,
} from "../../components/ui";
import { useAuth } from "../../auth/AuthProvider";
import {
  FOLLOWUP_STATUS_LABELS,
  incidentErrorMessage,
  validateHttpsUrl,
} from "../../lib/incidents";
import { safeHref } from "../../lib/markdown";
import type { IncidentContext } from "./IncidentDetails";

interface Values {
  title: string;
  owner: string;
  dueOn: string;
  link: string;
}

type Errors = Partial<Record<keyof Values | "general", string>>;

function check(v: Values): Errors {
  const errors: Errors = {};
  if (!v.title.trim()) errors.title = "Enter what needs doing.";
  else if ([...v.title.trim()].length > 200) errors.title = "Use 200 characters or fewer.";
  if (v.link.trim()) errors.link = validateHttpsUrl(v.link.trim());
  return Object.fromEntries(Object.entries(errors).filter(([, m]) => m));
}

function serverErrors(err: unknown): Errors | null {
  if (!(err instanceof ApiError) || err.status !== 422 || err.fieldErrors.length === 0) return null;
  const map = err.fieldErrorMap();
  return {
    title: map.title,
    owner: map.ownerUserId,
    dueOn: map.dueOn,
    link: map.externalUrl,
    general: map.notes ?? map.status,
  };
}

/** What a follow-ups panel needs of its owner: an incident or a security finding. */
export interface FollowupScope {
  /** Query key of the list. */
  key: readonly unknown[];
  /** Also refreshed after a change (the incident's timeline). */
  alsoRefresh?: readonly unknown[];
  list: () => Promise<IncidentFollowupList>;
  create: (body: IncidentFollowupCreate) => Promise<IncidentFollowup>;
  update: (id: string, body: IncidentFollowupUpdate) => Promise<IncidentFollowup>;
  remove: (id: string) => Promise<void>;
  /** Whether the person may delete this follow-up (the server decides in the end). */
  canDelete: (followup: IncidentFollowup) => boolean;
  canUpdate: boolean;
  nameOf: (userId: string | null | undefined) => string;
  people: { userId: string; name: string }[];
  fail: (err: unknown, what: string) => void;
}

/** Follow-up actions of an incident. */
export default function IncidentFollowups({ ctx }: { ctx: IncidentContext }) {
  const i = ctx.incident.id;
  const userId = useAuth().session?.user.id;
  return (
    <FollowupsPanel
      scope={{
        key: incidentKeys.followups(i),
        alsoRefresh: incidentKeys.events(i),
        list: () => listIncidentFollowups(i),
        create: (body) => createIncidentFollowup(i, body),
        update: (id, body) => updateIncidentFollowup(i, id, body),
        remove: (id) => deleteIncidentFollowup(i, id),
        // Whoever added it, or a manager of the incident.
        canDelete: (f) => ctx.canManage || (!!userId && f.createdBy === userId),
        ...ctx,
      }}
    />
  );
}

export function FollowupsPanel({ scope }: { scope: FollowupScope }) {
  const { canUpdate, nameOf } = scope;
  const [adding, setAdding] = useState(false);
  const [editing, setEditing] = useState<string | null>(null);
  const followups = useQuery({ queryKey: scope.key, queryFn: scope.list });
  const items = followups.data?.items ?? [];

  return (
    <section aria-labelledby="followups-heading" className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="followups-heading" className="text-lead font-semibold">
          Follow-ups
        </h2>
        {canUpdate && !adding && (
          <Button variant="secondary" size="small" onClick={() => setAdding(true)}>
            Add follow-up
          </Button>
        )}
      </div>
      {followups.isPending ? (
        <Loading label="Loading follow-ups…" />
      ) : followups.isError ? (
        <ErrorState
          variant="section"
          title="Cannot load the follow-ups"
          detail={incidentErrorMessage(followups.error)}
          onRetry={() => void followups.refetch()}
        />
      ) : items.length === 0 && !adding ? (
        <EmptyNote>No follow-ups.</EmptyNote>
      ) : (
        <ul className="flex flex-col divide-y divide-border-faint border-y border-border-faint">
          {items.map((f) =>
            editing === f.id ? (
              <li key={f.id} className="py-3">
                <FollowupForm scope={scope} followup={f} onDone={() => setEditing(null)} />
              </li>
            ) : (
              <FollowupRow
                key={f.id}
                scope={scope}
                followup={f}
                ownerName={f.ownerUserId ? nameOf(f.ownerUserId) : null}
                onEdit={canUpdate ? () => setEditing(f.id) : undefined}
              />
            ),
          )}
        </ul>
      )}
      {adding && <FollowupForm scope={scope} onDone={() => setAdding(false)} />}
    </section>
  );
}

function FollowupRow({
  scope,
  followup: f,
  ownerName,
  onEdit,
}: {
  scope: FollowupScope;
  followup: IncidentFollowup;
  ownerName: string | null;
  onEdit?: () => void;
}) {
  const queryClient = useQueryClient();
  const toast = useToast();
  const setStatus = useMutation({
    mutationFn: (status: IncidentFollowupStatus) => scope.update(f.id, { status }),
    onSuccess: (saved) => {
      void queryClient.invalidateQueries({ queryKey: scope.key });
      if (scope.alsoRefresh) void queryClient.invalidateQueries({ queryKey: scope.alsoRefresh });
      toast(`“${saved.title}” is ${FOLLOWUP_STATUS_LABELS[saved.status].toLowerCase()}`);
    },
    onError: (err) => scope.fail(err, "Could not change the follow-up."),
  });
  const [confirming, setConfirming] = useState(false);
  const remove = useMutation({
    mutationFn: () => scope.remove(f.id),
    onSuccess: () => {
      setConfirming(false);
      void queryClient.invalidateQueries({ queryKey: scope.key });
      if (scope.alsoRefresh) void queryClient.invalidateQueries({ queryKey: scope.alsoRefresh });
      toast(`“${f.title}” deleted`);
    },
    onError: (err) => {
      setConfirming(false);
      scope.fail(err, "Could not delete the follow-up.");
    },
  });
  const href = f.externalUrl ? safeHref(f.externalUrl) : null;
  const done = f.status !== "outstanding";
  return (
    <li className="flex flex-wrap items-start justify-between gap-x-4 gap-y-2 py-3">
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <span
          className={
            done
              ? "text-muted-foreground line-through [overflow-wrap:anywhere]"
              : "font-medium [overflow-wrap:anywhere]"
          }
        >
          {f.title}
        </span>
        <span className="text-caption text-muted-foreground">
          {[ownerName ? `Owner ${ownerName}` : "No owner", f.dueOn ? `due ${f.dueOn}` : null]
            .filter(Boolean)
            .join(" · ")}
          {href && (
            <>
              {" · "}
              <a
                href={href}
                target="_blank"
                rel="noopener noreferrer"
                aria-label={`Ticket of ${f.title}`}
                className="underline"
              >
                Ticket
              </a>
            </>
          )}
        </span>
      </div>
      <div className="flex items-center gap-2">
        {onEdit ? (
          <>
            <Select
              aria-label={`Status of ${f.title}`}
              value={f.status}
              disabled={setStatus.isPending}
              onChange={(e) => setStatus.mutate(e.target.value as IncidentFollowupStatus)}
              className="w-36"
            >
              {(Object.keys(FOLLOWUP_STATUS_LABELS) as IncidentFollowupStatus[]).map((s) => (
                <option key={s} value={s}>
                  {FOLLOWUP_STATUS_LABELS[s]}
                </option>
              ))}
            </Select>
            <Button variant="ghost" size="small" aria-label={`Edit ${f.title}`} onClick={onEdit}>
              Edit
            </Button>
          </>
        ) : (
          <span className="text-caption">{FOLLOWUP_STATUS_LABELS[f.status]}</span>
        )}
        {scope.canDelete(f) && (
          <Button
            variant="ghost-destructive"
            size="small"
            aria-label={`Delete ${f.title}`}
            onClick={() => setConfirming(true)}
          >
            Delete
          </Button>
        )}
      </div>
      {confirming && (
        <ConfirmDialog
          title="Delete this follow-up?"
          confirmLabel="Delete"
          busy={remove.isPending}
          onConfirm={() => remove.mutate()}
          onCancel={() => setConfirming(false)}
        >
          <p>“{f.title}” is removed for good. It cannot be undone.</p>
        </ConfirmDialog>
      )}
    </li>
  );
}

function FollowupForm({
  scope,
  followup: current,
  onDone,
}: {
  scope: FollowupScope;
  followup?: IncidentFollowup;
  onDone: () => void;
}) {
  const { people } = scope;
  const queryClient = useQueryClient();
  const toast = useToast();
  // The follow-up the form opened with: only what differs from it is sent, so a save does not undo
  // what a colleague changed since.
  const [followup] = useState(current);
  const [values, setValues] = useState<Values>({
    title: followup?.title ?? "",
    owner: followup?.ownerUserId ?? "",
    dueOn: followup?.dueOn ?? "",
    link: followup?.externalUrl ?? "",
  });
  const [errors, setErrors] = useState<Errors>({});
  const set = (key: keyof Values, value: string) => {
    setValues((v) => ({ ...v, [key]: value }));
    setErrors((e) => ({ ...e, [key]: undefined }));
  };

  const save = useMutation({
    mutationFn: async () => {
      if (!followup) {
        return scope.create({
          title: values.title.trim(),
          ...(values.owner ? { ownerUserId: values.owner } : {}),
          ...(values.dueOn ? { dueOn: values.dueOn } : {}),
          ...(values.link.trim() ? { externalUrl: values.link.trim() } : {}),
        });
      }
      const clear: NonNullable<IncidentFollowupUpdate["clear"]> = [];
      if (!values.owner && followup.ownerUserId) clear.push("ownerUserId");
      if (!values.dueOn && followup.dueOn) clear.push("dueOn");
      const title = values.title.trim();
      const link = values.link.trim();
      return scope.update(followup.id, {
        ...(title !== followup.title ? { title } : {}),
        ...(values.owner && values.owner !== followup.ownerUserId
          ? { ownerUserId: values.owner }
          : {}),
        ...(values.dueOn && values.dueOn !== followup.dueOn ? { dueOn: values.dueOn } : {}),
        // An empty link removes the stored one.
        ...(link !== (followup.externalUrl ?? "") ? { externalUrl: link } : {}),
        ...(clear.length ? { clear } : {}),
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: scope.key });
      if (scope.alsoRefresh) void queryClient.invalidateQueries({ queryKey: scope.alsoRefresh });
      toast(followup ? "Follow-up saved" : "Follow-up added");
      onDone();
    },
    onError: (err) => {
      const mapped = serverErrors(err);
      if (mapped) setErrors(mapped);
      else setErrors({ general: incidentErrorMessage(err) });
    },
  });

  return (
    <form
      aria-label={followup ? `Edit ${followup.title}` : "Add a follow-up"}
      noValidate
      className="flex flex-col gap-3 surface p-4"
      onSubmit={(e) => {
        e.preventDefault();
        const found = check(values);
        setErrors(found);
        if (Object.keys(found).length === 0) save.mutate();
      }}
    >
      {errors.general && (
        <p role="alert" className="text-caption text-down">
          {errors.general}
        </p>
      )}
      <fieldset disabled={save.isPending} className="flex min-w-0 flex-col gap-3">
        <Field label="What needs doing" error={errors.title}>
          {(c) => (
            <Input
              {...c}
              // eslint-disable-next-line jsx-a11y/no-autofocus -- the form was opened by the button just pressed.
              autoFocus
              maxLength={400}
              value={values.title}
              onChange={(e) => set("title", e.target.value)}
            />
          )}
        </Field>
        <div className="grid gap-3 sm:grid-cols-2">
          <Field label="Owner" error={errors.owner}>
            {(c) => (
              <Select {...c} value={values.owner} onChange={(e) => set("owner", e.target.value)}>
                <option value="">No owner</option>
                {people.map((p) => (
                  <option key={p.userId} value={p.userId}>
                    {p.name}
                  </option>
                ))}
              </Select>
            )}
          </Field>
          <Field label="Due" error={errors.dueOn}>
            {(c) => (
              <Input
                {...c}
                type="date"
                value={values.dueOn}
                onChange={(e) => set("dueOn", e.target.value)}
              />
            )}
          </Field>
        </div>
        <Field
          label="Ticket link (optional)"
          hint="An https:// address of the ticket elsewhere."
          error={errors.link}
        >
          {(c) => (
            <Input
              {...c}
              mono
              type="url"
              autoComplete="off"
              spellCheck={false}
              value={values.link}
              onChange={(e) => set("link", e.target.value)}
            />
          )}
        </Field>
      </fieldset>
      <div className="flex gap-2">
        <Button type="submit" busy={save.isPending}>
          {followup ? "Save follow-up" : "Add follow-up"}
        </Button>
        <Button variant="ghost" onClick={onDone}>
          Cancel
        </Button>
      </div>
    </form>
  );
}
