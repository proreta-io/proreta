import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError } from "../../api/client";
import {
  getPostmortem,
  getPostmortemTemplate,
  incidentKeys,
  putPostmortem,
  setPostmortemStatus,
  type Postmortem,
  type PostmortemStatus,
} from "../../api/endpoints";
import { useToast } from "../../components/Toasts";
import {
  Alert,
  Badge,
  Button,
  ConfirmDialog,
  ErrorState,
  Field,
  Loading,
  Segmented,
  Textarea,
} from "../../components/ui";
import { formatDateTime } from "../../lib/format";
import {
  incidentErrorMessage,
  isNotFound,
  POSTMORTEM_STATUS_LABELS,
  postmortemEditable,
  postmortemMoves,
} from "../../lib/incidents";
import { Markdown } from "../../lib/markdown";
import { usePermissions } from "../../lib/permissions";
import type { IncidentContext } from "./IncidentDetails";

const BODY_MAX = 204_800;

/** The postmortem: an internal text, a public text written on purpose, and its review flow. */
export default function PostmortemPanel({ ctx }: { ctx: IncidentContext }) {
  const { incident: i } = ctx;
  const can = usePermissions();
  const has = (p: string) => (i.projectId ? can.inProject(i.projectId, p) : can.org(p));
  const canWrite = has("postmortem.write");
  const postmortem = useQuery({
    queryKey: incidentKeys.postmortem(i.id),
    queryFn: () => getPostmortem(i.id),
  });
  const [starting, setStarting] = useState(false);

  if (postmortem.isPending) return <Loading label="Loading the postmortem…" />;
  if (postmortem.isError && !isNotFound(postmortem.error)) {
    return (
      <ErrorState
        variant="section"
        title="Cannot load the postmortem"
        detail={incidentErrorMessage(postmortem.error)}
        onRetry={() => void postmortem.refetch()}
      />
    );
  }
  const pm = postmortem.data;
  if (!pm && !starting) {
    return (
      <section aria-labelledby="pm-heading" className="flex flex-col items-start gap-3">
        <h2 id="pm-heading" className="text-lead font-semibold">
          Postmortem
        </h2>
        <p className="max-w-[640px] text-muted-foreground">
          No postmortem yet. A blameless postmortem records what happened, why, and what changes so
          it does not happen again.
        </p>
        {canWrite ? (
          <Button onClick={() => setStarting(true)}>Write the postmortem</Button>
        ) : (
          <p className="text-caption text-muted-foreground">
            Members, maintainers and owners can write postmortems.
          </p>
        )}
      </section>
    );
  }
  return (
    <Editor
      ctx={ctx}
      postmortem={pm}
      canWrite={canWrite}
      canPublish={has("postmortem.publish")}
      onCancelNew={() => setStarting(false)}
    />
  );
}

function Editor({
  ctx,
  postmortem: pm,
  canWrite,
  canPublish,
  onCancelNew,
}: {
  ctx: IncidentContext;
  postmortem: Postmortem | undefined;
  canWrite: boolean;
  canPublish: boolean;
  onCancelNew: () => void;
}) {
  const { incident: i, fail } = ctx;
  const queryClient = useQueryClient();
  const toast = useToast();
  const [body, setBody] = useState(pm?.bodyMd ?? "");
  const [publicBody, setPublicBody] = useState(pm?.publicBodyMd ?? "");
  const [errors, setErrors] = useState<{ bodyMd?: string; publicBodyMd?: string }>({});
  const [publishing, setPublishing] = useState(false);
  const template = useQuery({
    queryKey: incidentKeys.template,
    queryFn: getPostmortemTemplate,
    staleTime: Infinity,
    enabled: canWrite,
  });
  // A new postmortem starts from the template once it has loaded.
  const [seeded, setSeeded] = useState(pm !== undefined);
  if (!seeded && template.data) {
    setSeeded(true);
    setBody(template.data.bodyMd);
  }

  const status: PostmortemStatus = pm?.status ?? "draft";
  const editable = canWrite && postmortemEditable(status);
  const dirty = body !== (pm?.bodyMd ?? "") || publicBody !== (pm?.publicBodyMd ?? "");
  const stored = (saved: Postmortem) => {
    queryClient.setQueryData(incidentKeys.postmortem(i.id), saved);
    void queryClient.invalidateQueries({ queryKey: incidentKeys.events(i.id) });
  };

  const save = useMutation({
    mutationFn: () =>
      putPostmortem(i.id, {
        version: pm?.version ?? 0,
        bodyMd: body,
        publicBodyMd: publicBody,
      }),
    onSuccess: (saved) => {
      stored(saved);
      toast("Postmortem saved");
    },
    onError: (err) => {
      if (err instanceof ApiError && err.status === 422 && err.fieldErrors.length > 0) {
        setErrors(err.fieldErrorMap());
      } else fail(err, "Could not save the postmortem.");
    },
  });
  const move = useMutation({
    mutationFn: (to: PostmortemStatus) => setPostmortemStatus(i.id, to, pm!.version),
    onSuccess: (saved) => {
      setPublishing(false);
      stored(saved);
      setBody(saved.bodyMd);
      setPublicBody(saved.publicBodyMd);
      toast(`Postmortem ${POSTMORTEM_STATUS_LABELS[saved.status].toLowerCase()}`);
    },
    onError: (err) => {
      setPublishing(false);
      fail(err, "Could not change the postmortem.");
    },
  });

  const moves = pm && !dirty ? postmortemMoves(status, canPublish) : [];
  const resolved = i.status === "resolved";
  const onPage = (i.statusPageIds ?? []).length > 0;
  // The server refuses these steps; saying why up front saves a round trip.
  const blockedReason = (to: PostmortemStatus) =>
    (to === "approved" || to === "published") && !resolved
      ? "The incident must be resolved first."
      : to === "published" && !pm?.publicBodyMd.trim()
        ? "Write and save a public text first."
        : to === "published" && !onPage
          ? "Publish the incident on a status page first."
          : null;

  return (
    <section aria-labelledby="pm-heading" className="flex flex-col gap-5">
      <div className="flex flex-wrap items-center gap-3">
        <h2 id="pm-heading" className="text-lead font-semibold">
          Postmortem
        </h2>
        <Badge tone={status === "published" ? "plan" : "neutral"}>
          {POSTMORTEM_STATUS_LABELS[status]}
        </Badge>
        {pm?.publishedAt && (
          <span className="text-caption text-muted-foreground">
            Published {formatDateTime(pm.publishedAt)}
          </span>
        )}
      </div>
      {!editable && canWrite && pm && (
        <Alert tone="neutral">
          This postmortem is {POSTMORTEM_STATUS_LABELS[status].toLowerCase()} and cannot be edited.
          {canPublish
            ? " Take it back to draft to change it."
            : " A maintainer can take it back to draft."}
        </Alert>
      )}

      <MarkdownField
        label="Internal postmortem"
        hint="Seen only in Proreta by the people who can see this incident."
        value={body}
        onChange={setBody}
        editable={editable}
        error={errors.bodyMd}
        onInsertTemplate={
          editable && template.data
            ? () =>
                setBody((b) =>
                  b.trim() ? `${b}\n\n${template.data.bodyMd}` : template.data.bodyMd,
                )
            : undefined
        }
      />
      <MarkdownField
        label="Public text"
        hint="Written for your customers on purpose, never copied from the internal text. Status pages that show this incident show it as plain text once the postmortem is published."
        value={publicBody}
        onChange={setPublicBody}
        editable={editable}
        error={errors.publicBodyMd}
        public
      />

      {editable && (
        <div className="flex flex-wrap gap-2">
          <Button
            busy={save.isPending}
            disabled={!dirty && pm !== undefined}
            onClick={() => save.mutate()}
          >
            {pm ? "Save postmortem" : "Create postmortem"}
          </Button>
          {!pm && (
            <Button variant="ghost" onClick={onCancelNew}>
              Cancel
            </Button>
          )}
        </div>
      )}
      {pm && dirty && editable && (
        <p className="text-caption text-muted-foreground">Save your changes before moving it on.</p>
      )}

      {moves.length > 0 && (
        <div className="flex flex-col gap-2">
          <h3 className="text-body font-semibold">Review and publication</h3>
          <div className="flex flex-wrap gap-2">
            {moves.map((m) => {
              const reason = blockedReason(m.to);
              return (
                <Button
                  key={m.to}
                  variant={m.to === "published" ? "primary" : "secondary"}
                  aria-disabled={reason ? "true" : undefined}
                  aria-describedby={reason ? `pm-block-${m.to}` : undefined}
                  disabled={move.isPending}
                  onClick={() => {
                    if (reason) return;
                    if (m.to === "published") setPublishing(true);
                    else move.mutate(m.to);
                  }}
                >
                  {m.label}
                </Button>
              );
            })}
          </div>
          {moves.map((m) => {
            const reason = blockedReason(m.to);
            return reason ? (
              <p key={m.to} id={`pm-block-${m.to}`} className="text-caption text-muted-foreground">
                {m.label}: {reason}
              </p>
            ) : null;
          })}
        </div>
      )}
      {pm && !canPublish && (status === "in_review" || status === "approved") && (
        <p className="text-caption text-muted-foreground">
          Maintainers and owners approve and publish postmortems.
        </p>
      )}

      {publishing && (
        <ConfirmDialog
          title="Publish the postmortem?"
          confirmLabel="Publish"
          confirmVariant="primary"
          busy={move.isPending}
          onConfirm={() => move.mutate("published")}
          onCancel={() => setPublishing(false)}
        >
          <p>
            The public text becomes public at once on every status page this incident is published
            on, for anyone who can open them. The internal postmortem stays in Proreta.
          </p>
        </ConfirmDialog>
      )}
    </section>
  );
}

function MarkdownField({
  label,
  hint,
  value,
  onChange,
  editable,
  error,
  public: isPublic = false,
  onInsertTemplate,
}: {
  label: string;
  hint: string;
  value: string;
  onChange: (value: string) => void;
  editable: boolean;
  error?: string;
  public?: boolean;
  onInsertTemplate?: () => void;
}) {
  const [mode, setMode] = useState<"write" | "preview">(editable ? "write" : "preview");
  const showing = editable ? mode : "preview";
  const name = label.toLowerCase().replaceAll(" ", "-");
  return (
    <div className="flex flex-col gap-2 surface p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="flex items-center gap-2">
          <h3 className="text-body font-semibold">{label}</h3>
          {isPublic ? <Badge tone="plan">Public</Badge> : <Badge>Internal</Badge>}
        </span>
        <span className="flex items-center gap-2">
          {onInsertTemplate && showing === "write" && (
            <Button variant="ghost" size="small" onClick={onInsertTemplate}>
              Insert template
            </Button>
          )}
          {editable && (
            <Segmented
              label={`${label}: write or preview`}
              name={`${name}-mode`}
              size="small"
              value={mode}
              onChange={setMode}
              options={[
                { value: "write", label: "Write" },
                { value: "preview", label: "Preview" },
              ]}
            />
          )}
        </span>
      </div>
      {showing === "write" ? (
        <Field label={label} hint={`${hint} Markdown; raw HTML is not allowed.`} error={error}>
          {(c) => (
            <Textarea
              {...c}
              rows={isPublic ? 6 : 14}
              maxLength={BODY_MAX}
              value={value}
              onChange={(e) => onChange(e.target.value)}
            />
          )}
        </Field>
      ) : value.trim() ? (
        <div aria-label={`${label} preview`} role="region" className="py-1">
          <Markdown source={value} />
        </div>
      ) : (
        <p className="text-muted-foreground">Nothing written yet.</p>
      )}
    </div>
  );
}
