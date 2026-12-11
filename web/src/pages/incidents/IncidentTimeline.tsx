import { useInfiniteQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useRef, useState } from "react";
import { Link } from "react-router-dom";
import { ApiError } from "../../api/client";
import {
  incidentKeys,
  listIncidentEvents,
  POLL_MS,
  postIncidentEvent,
  redactIncidentEvent,
  type IncidentAudience,
  type IncidentEvent,
} from "../../api/endpoints";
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
  Segmented,
  Textarea,
} from "../../components/ui";
import { formatDateTime } from "../../lib/format";
import { usePermissions } from "../../lib/permissions";
import { Markdown } from "../../lib/markdown";
import {
  eventSummary,
  incidentErrorMessage,
  mergedIncident,
  redactable,
  SHA256,
} from "../../lib/incidents";
import type { IncidentContext } from "./IncidentDetails";

const BODY_MAX = 20_000;
const REASON_MAX = 500;

/** The append-only timeline, oldest first, with the composer for updates and notes. */
export default function IncidentTimeline({ ctx }: { ctx: IncidentContext }) {
  const { incident: i } = ctx;
  const [redacting, setRedacting] = useState<IncidentEvent | null>(null);
  const events = useInfiniteQuery({
    queryKey: incidentKeys.events(i.id),
    queryFn: ({ pageParam }) => listIncidentEvents(i.id, pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.nextCursor ?? undefined,
    refetchInterval: POLL_MS,
  });
  const items = events.data?.pages.flatMap((p) => p.items) ?? [];

  return (
    <section aria-labelledby="timeline-heading" className="flex flex-col gap-3">
      <h2 id="timeline-heading" className="text-lead font-semibold">
        Timeline
      </h2>
      {events.isPending ? (
        <Loading label="Loading the timeline…" />
      ) : events.isError ? (
        <ErrorState
          variant="section"
          title="Cannot load the timeline"
          detail={incidentErrorMessage(events.error)}
          onRetry={() => void events.refetch()}
        />
      ) : items.length === 0 ? (
        <EmptyNote>No entries yet.</EmptyNote>
      ) : (
        <ol className="flex flex-col border-l border-border">
          {items.map((e) => (
            <Entry
              key={e.id}
              event={e}
              ctx={ctx}
              onRedact={ctx.canManage && redactable(e) ? () => setRedacting(e) : undefined}
            />
          ))}
        </ol>
      )}
      {events.hasNextPage && (
        <div>
          <Button
            variant="secondary"
            size="small"
            disabled={events.isFetchingNextPage}
            onClick={() => void events.fetchNextPage()}
          >
            {events.isFetchingNextPage ? "Loading…" : "Load later entries"}
          </Button>
        </div>
      )}
      {ctx.canUpdate && <Composer ctx={ctx} />}
      {redacting && <RedactDialog ctx={ctx} event={redacting} onClose={() => setRedacting(null)} />}
    </section>
  );
}

function Entry({
  event: e,
  ctx,
  onRedact,
}: {
  event: IncidentEvent;
  ctx: IncidentContext;
  onRedact?: () => void;
}) {
  const sha = typeof e.data.sha256 === "string" ? e.data.sha256 : null;
  const effectiveAt =
    e.kind === "status_changed" && typeof e.data.effectiveAt === "string"
      ? e.data.effectiveAt
      : null;
  // The body of a removal is the title, which the summary already shows.
  const removedFollowup = e.kind === "followup_changed" && e.data.removed === true;
  const projects = usePermissions().projects;
  const who = e.actorLabel || (e.actorUserId ? ctx.nameOf(e.actorUserId) : "Proreta");
  return (
    <li className="relative flex flex-col gap-1 py-2.5 pl-4">
      <span aria-hidden="true" className="absolute top-4 -left-[3.5px] size-1.5 bg-border" />
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-caption">
        <time dateTime={e.at} className="font-mono text-mono text-muted-foreground">
          {formatDateTime(e.at)}
        </time>
        <span className="font-medium">{who}</span>
        <span>
          {eventSummary(e, ctx.nameOf, (id) => projects.find((p) => p.projectId === id)?.name)}
        </span>
        {mergedIncident(e) && (
          <Link className="underline" to={`/incidents/${mergedIncident(e)?.id}`}>
            {mergedIncident(e)?.label}
          </Link>
        )}
        {e.audience === "public" ? <Badge tone="plan">Public</Badge> : <Badge>Internal</Badge>}
        {e.redactedAt && <Badge tone="deleted">Redacted</Badge>}
        {onRedact && (
          <Button variant="link" onClick={onRedact}>
            Redact
          </Button>
        )}
      </div>
      {effectiveAt && (
        <p className="text-caption text-muted-foreground">
          status effective <time dateTime={effectiveAt}>{formatDateTime(effectiveAt)}</time>
        </p>
      )}
      {e.redactedAt ? (
        <p className="text-caption text-muted-foreground">
          The text of this entry was removed on {formatDateTime(e.redactedAt)}.
        </p>
      ) : (
        e.body &&
        !removedFollowup &&
        (e.audience === "public" ? (
          <p className="whitespace-pre-wrap [overflow-wrap:anywhere]">{e.body}</p>
        ) : (
          <Markdown source={e.body} />
        ))
      )}
      {sha && <p className="font-mono text-mono break-all text-muted-foreground">SHA-256 {sha}</p>}
    </li>
  );
}

function Composer({ ctx }: { ctx: IncidentContext }) {
  const { incident: i } = ctx;
  const queryClient = useQueryClient();
  const toast = useToast();
  const [audience, setAudience] = useState<IncidentAudience>("internal");
  const [body, setBody] = useState("");
  const [sha, setSha] = useState("");
  const [errors, setErrors] = useState<{ body?: string; sha256?: string }>({});
  const security = i.source === "security";
  const evidence = security && audience === "internal" && sha.trim() !== "";

  const post = useMutation({
    mutationFn: () =>
      postIncidentEvent(i.id, {
        body: body.trim(),
        audience,
        ...(evidence ? { sha256: sha.trim().toLowerCase() } : {}),
      }),
    onSuccess: () => {
      setBody("");
      setSha("");
      void queryClient.invalidateQueries({ queryKey: incidentKeys.events(i.id) });
      toast(
        audience === "public" ? "Update posted" : evidence ? "Evidence recorded" : "Note added",
      );
    },
    onError: (err) => {
      if (err instanceof ApiError && err.status === 422 && err.fieldErrors.length > 0) {
        setErrors(err.fieldErrorMap());
      } else {
        ctx.fail(err, "Could not post it.");
      }
    },
  });

  return (
    <form
      aria-label="Add to the timeline"
      noValidate
      className="flex flex-col gap-3 surface p-4"
      onSubmit={(e) => {
        e.preventDefault();
        const found: typeof errors = {};
        if (!body.trim()) found.body = "Write something first.";
        else if (body.length > BODY_MAX) found.body = `Use ${BODY_MAX} characters or fewer.`;
        if (evidence && !SHA256.test(sha.trim())) found.sha256 = "Enter 64 hexadecimal characters.";
        setErrors(found);
        if (Object.keys(found).length === 0) post.mutate();
      }}
    >
      <div className="flex flex-col gap-1.5">
        <Segmented
          label="Audience"
          name="audience"
          value={audience}
          onChange={setAudience}
          options={[
            { value: "internal", label: "Internal note" },
            { value: "public", label: "Public update" },
          ]}
        />
        <span className="text-caption text-muted-foreground">
          {audience === "public"
            ? "Shown on the status pages this incident is published on, and sent to the project's channels that get incident updates. Write it for your customers."
            : "Seen only in Proreta by the people who can see this incident."}
        </span>
      </div>
      <Field label={audience === "public" ? "Update" : "Note"} error={errors.body}>
        {(c) => (
          <Textarea
            {...c}
            rows={3}
            maxLength={BODY_MAX}
            value={body}
            onChange={(e) => setBody(e.target.value)}
          />
        )}
      </Field>
      {security && audience === "internal" && (
        <Field
          label="Evidence SHA-256 (optional)"
          hint="Records the note as evidence by the file's hash. Proreta stores no files."
          error={errors.sha256}
        >
          {(c) => (
            <Input
              {...c}
              mono
              autoComplete="off"
              spellCheck={false}
              maxLength={64}
              value={sha}
              onChange={(e) => setSha(e.target.value)}
            />
          )}
        </Field>
      )}
      <div>
        <Button type="submit" busy={post.isPending}>
          {audience === "public" ? "Post update" : evidence ? "Record evidence" : "Add note"}
        </Button>
      </div>
    </form>
  );
}

function RedactDialog({
  ctx,
  event,
  onClose,
}: {
  ctx: IncidentContext;
  event: IncidentEvent;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const toast = useToast();
  const [reason, setReason] = useState("");
  const [touched, setTouched] = useState(false);
  const field = useRef<HTMLTextAreaElement>(null);
  const invalid = !reason.trim();
  const redact = useMutation({
    mutationFn: () => redactIncidentEvent(ctx.incident.id, event.id, reason.trim()),
    onSuccess: () => {
      onClose();
      void queryClient.invalidateQueries({ queryKey: incidentKeys.events(ctx.incident.id) });
      toast("Entry redacted");
    },
    onError: (err) => {
      onClose();
      ctx.fail(err, "Could not redact it.");
    },
  });
  return (
    <ConfirmDialog
      title="Redact this entry?"
      confirmLabel="Redact"
      busy={redact.isPending}
      initialFocus={field}
      onCancel={onClose}
      onConfirm={() => {
        setTouched(true);
        if (!invalid) redact.mutate();
      }}
    >
      <p>
        The text is removed for good and cannot be restored; the entry keeps its place with a
        redacted mark, and a new entry records who redacted it and why. Status pages are rebuilt.
      </p>
      <Field
        label="Reason"
        hint={`${reason.length} / ${REASON_MAX}. Kept in the timeline.`}
        error={touched && invalid ? "Enter a reason." : undefined}
      >
        {(c) => (
          <Textarea
            {...c}
            ref={field}
            rows={2}
            maxLength={REASON_MAX}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
          />
        )}
      </Field>
    </ConfirmDialog>
  );
}
