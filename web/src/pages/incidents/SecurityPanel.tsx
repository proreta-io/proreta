import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Link } from "react-router-dom";
import { ApiError } from "../../api/client";
import {
  addIncidentDeadline,
  completeIncidentDeadline,
  incidentKeys,
  listIncidentDeadlines,
  type IncidentDeadline,
  type IncidentDeadlinePreset,
} from "../../api/endpoints";
import { useToast } from "../../components/Toasts";
import {
  Alert,
  Badge,
  Button,
  DiamondShape,
  DotShape,
  EmptyNote,
  ErrorState,
  Field,
  Input,
  Loading,
  Select,
  TriangleShape,
} from "../../components/ui";
import { formatDateTime } from "../../lib/format";
import {
  deadlineCountdown,
  fromLocalInput,
  incidentErrorMessage,
  PRESET_LABELS,
} from "../../lib/incidents";
import { usePermissions } from "../../lib/permissions";
import { useNow } from "../../lib/useNow";
import type { IncidentContext } from "./IncidentDetails";

/** The plain statement of what the deadlines are, shown wherever they are. */
export const DEADLINE_DISCLAIMER =
  "Proreta records these deadlines and reminds you of them. It does not decide whether a law applies or what must be reported, and it files nothing with any authority.";

/** Reporting deadlines of a security incident with a countdown. */
export default function SecurityPanel({ ctx }: { ctx: IncidentContext }) {
  const { incident: i, canUpdate } = ctx;
  const now = useNow(60_000);
  const can = usePermissions();
  const deadlines = useQuery({
    queryKey: incidentKeys.deadlines(i.id),
    queryFn: () => listIncidentDeadlines(i.id),
  });
  const items = deadlines.data?.items ?? [];

  return (
    <section aria-labelledby="deadlines-heading" className="flex flex-col gap-4">
      <h2 id="deadlines-heading" className="text-lead font-semibold">
        Reporting deadlines
      </h2>
      <Alert tone="neutral">{DEADLINE_DISCLAIMER}</Alert>
      <p className="text-caption text-muted-foreground">
        {i.awareAt
          ? `Presets count from the time your organization became aware: ${formatDateTime(i.awareAt)}.`
          : "Set when your organization became aware (Edit details) to use the presets."}
        {i.mitigatedAt
          ? ""
          : " The final CRA report counts from the fix: mark the incident mitigated first."}
      </p>
      {deadlines.isPending ? (
        <Loading label="Loading the deadlines…" />
      ) : deadlines.isError ? (
        <ErrorState
          variant="section"
          title="Cannot load the deadlines"
          detail={incidentErrorMessage(deadlines.error)}
          onRetry={() => void deadlines.refetch()}
        />
      ) : items.length === 0 ? (
        <EmptyNote>No deadlines recorded.</EmptyNote>
      ) : (
        <ul className="flex flex-col divide-y divide-border-faint border-y border-border-faint">
          {items.map((d) => (
            <DeadlineRow key={d.id} ctx={ctx} deadline={d} now={now} />
          ))}
        </ul>
      )}
      {canUpdate && <AddDeadline ctx={ctx} />}
      {can.anywhere("security.read") && (
        <Link to="/security-findings" className="self-start underline">
          Security findings register
        </Link>
      )}
    </section>
  );
}

function DeadlineRow({
  ctx,
  deadline: d,
  now,
}: {
  ctx: IncidentContext;
  deadline: IncidentDeadline;
  now: number;
}) {
  const queryClient = useQueryClient();
  const toast = useToast();
  const complete = useMutation({
    mutationFn: () => completeIncidentDeadline(ctx.incident.id, d.id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: incidentKeys.deadlines(ctx.incident.id) });
      void queryClient.invalidateQueries({ queryKey: incidentKeys.events(ctx.incident.id) });
      toast(`${d.label} done`);
    },
    onError: (err) => ctx.fail(err, "Could not mark it done."),
  });
  const countdown = deadlineCountdown(d.dueAt, d.doneAt, now);
  return (
    <li className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 py-3">
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <span className="font-medium [overflow-wrap:anywhere]">{d.label}</span>
        <span className="text-caption text-muted-foreground">
          Due {formatDateTime(d.dueAt)}
          {d.doneAt && ` · done ${formatDateTime(d.doneAt)} by ${ctx.nameOf(d.doneBy)}`}
        </span>
      </div>
      <div className="flex items-center gap-2">
        {countdown.tone === "overdue" ? (
          <Badge tone="danger" icon={<TriangleShape size="small" />}>
            {countdown.text}
          </Badge>
        ) : countdown.tone === "soon" ? (
          <Badge tone="warning" icon={<DiamondShape />}>
            {countdown.text}
          </Badge>
        ) : countdown.tone === "done" ? (
          <Badge icon={<DotShape className="text-success" />}>{countdown.text}</Badge>
        ) : (
          <Badge>{countdown.text}</Badge>
        )}
        {ctx.canUpdate && !d.doneAt && (
          <Button
            variant="secondary"
            size="small"
            aria-label={`Mark ${d.label} done`}
            busy={complete.isPending}
            onClick={() => complete.mutate()}
          >
            Mark done
          </Button>
        )}
      </div>
    </li>
  );
}

function AddDeadline({ ctx }: { ctx: IncidentContext }) {
  const { incident: i } = ctx;
  const queryClient = useQueryClient();
  const toast = useToast();
  const [preset, setPreset] = useState<IncidentDeadlinePreset>("gdpr_72h");
  const [label, setLabel] = useState("");
  const [dueAt, setDueAt] = useState("");
  const [errors, setErrors] = useState<{ label?: string; dueAt?: string; general?: string }>({});
  const custom = preset === "custom";

  const add = useMutation({
    mutationFn: () =>
      addIncidentDeadline(i.id, {
        preset,
        ...(label.trim() ? { label: label.trim() } : {}),
        ...(custom ? { dueAt: fromLocalInput(dueAt) } : {}),
      }),
    onSuccess: (d) => {
      setLabel("");
      setDueAt("");
      setErrors({});
      void queryClient.invalidateQueries({ queryKey: incidentKeys.deadlines(i.id) });
      void queryClient.invalidateQueries({ queryKey: incidentKeys.events(i.id) });
      toast(`${d.label} recorded`);
    },
    onError: (err) => {
      if (err instanceof ApiError && err.status === 422) {
        const map = err.fieldErrorMap();
        setErrors({
          label: map.label,
          dueAt: map.dueAt,
          general: map.preset ?? (Object.keys(map).length ? undefined : incidentErrorMessage(err)),
        });
      } else setErrors({ general: incidentErrorMessage(err) });
    },
  });

  return (
    <form
      aria-label="Record a deadline"
      noValidate
      className="flex flex-col gap-3 surface p-4"
      onSubmit={(e) => {
        e.preventDefault();
        const found: typeof errors = {};
        if (custom && !label.trim()) found.label = "Name the deadline.";
        if (custom && !fromLocalInput(dueAt)) found.dueAt = "Enter the date and time it is due.";
        setErrors(found);
        if (Object.keys(found).length === 0) add.mutate();
      }}
    >
      <h3 className="text-body font-semibold">Record a deadline</h3>
      {errors.general && (
        <p role="alert" className="text-caption text-down">
          {errors.general}
        </p>
      )}
      <Field label="Deadline">
        {(c) => (
          <Select
            {...c}
            value={preset}
            onChange={(e) => setPreset(e.target.value as IncidentDeadlinePreset)}
          >
            {(Object.keys(PRESET_LABELS) as IncidentDeadlinePreset[]).map((p) => (
              <option key={p} value={p}>
                {PRESET_LABELS[p]}
              </option>
            ))}
          </Select>
        )}
      </Field>
      <Field
        label={custom ? "Name" : "Name (optional)"}
        hint={custom ? undefined : "The preset's name when left empty."}
        error={errors.label}
      >
        {(c) => (
          <Input {...c} maxLength={120} value={label} onChange={(e) => setLabel(e.target.value)} />
        )}
      </Field>
      {custom && (
        <Field label="Due" error={errors.dueAt}>
          {(c) => (
            <Input
              {...c}
              type="datetime-local"
              value={dueAt}
              onChange={(e) => setDueAt(e.target.value)}
            />
          )}
        </Field>
      )}
      <div>
        <Button type="submit" variant="secondary" busy={add.isPending}>
          Record deadline
        </Button>
      </div>
    </form>
  );
}
