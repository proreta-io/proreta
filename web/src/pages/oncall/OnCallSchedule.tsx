import { useMutation, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { ApiError, errorMessage, errorMeta } from "../../api/client";
import {
  createOnCallOverride,
  deleteOnCallOverride,
  deleteOnCallSchedule,
  getOnCallSchedule,
  listProjects,
  POLL_MS,
  queryKeys,
  updateOnCallSchedule,
  type OnCallRotation,
  type OnCallSchedule as Schedule,
} from "../../api/endpoints";
import { OnCallNowText, StaleNote } from "../../components/OnCallNow";
import SettingsSection from "../../components/SettingsSection";
import { useToast } from "../../components/Toasts";
import {
  Alert,
  Badge,
  Button,
  buttonClass,
  ConfirmDialog,
  EmptyNote,
  ErrorState,
  Field,
  Input,
  Loading,
  Select,
  Skeleton,
} from "../../components/ui";
import {
  cancelPlannedBody,
  daysText,
  formatInZone,
  fromZoneInput,
  hoursText,
  knownZone,
  SKIPPED_TIME,
  toZoneInput,
  turnText,
} from "../../lib/onCall";
import { usePermissions } from "../../lib/permissions";
import { useNow } from "../../lib/useNow";
import NotFound from "../NotFound";
import AutomaticPage from "./AutomaticPage";
import { ContactsWarning, TelegramBadge, type HasTelegram } from "./contacts";
import MorePeople from "./MorePeople";
import { useOnCallPeople } from "./people";
import { useRefreshOnCall } from "./useRefreshOnCall";
import { useFocusFirstError } from "./useFocusFirstError";

const link = "underline underline-offset-3";

/** One schedule: who is on call, the shifts, a planned change, the overrides and the projects. */
export default function OnCallSchedule() {
  const { id = "" } = useParams();
  const schedule = useQuery({
    queryKey: queryKeys.onCallSchedule(id),
    queryFn: () => getOnCallSchedule(id),
    refetchInterval: POLL_MS,
  });
  if (schedule.isPending)
    return (
      <Loading label="Loading the schedule…" className="pt-10">
        <Skeleton className="h-8 w-64" />
        <Skeleton className="w-1/2" />
      </Loading>
    );
  if (schedule.error instanceof ApiError && [400, 404].includes(schedule.error.status))
    return <NotFound />;
  if (!schedule.data)
    return (
      <div className="pt-10">
        <ErrorState
          title="Cannot load the schedule"
          detail={errorMessage(schedule.error)}
          meta={errorMeta(schedule.error)}
          onRetry={() => void schedule.refetch()}
        />
      </div>
    );
  return <Details key={schedule.data.id} schedule={schedule.data} stale={schedule.isError} />;
}

type NameOf = (userId: string) => string;

function Details({ schedule: s, stale }: { schedule: Schedule; stale: boolean }) {
  const manage = usePermissions().org("organization.oncall.manage");
  const now = useNow();
  const people = useOnCallPeople(s.people, manage);
  const projects = useQuery({ queryKey: queryKeys.projects, queryFn: listProjects });
  const zone = s.current.timeZone;
  const gone = s.people.filter((p) => !p.available);
  const goneIds = new Set(gone.map((p) => p.userId));

  return (
    <div className="flex max-w-[960px] flex-col">
      <div className="flex flex-wrap items-end justify-between gap-x-6 gap-y-3.5 pt-6 pb-6 sm:pt-10">
        <div className="flex min-w-0 flex-col gap-2">
          <Link to="/on-call" className={`${link} w-fit text-caption`}>
            On-call schedules
          </Link>
          <h1 className="text-headline leading-[1.1] font-semibold tracking-[-0.02em] break-words sm:text-display">
            {s.name}
          </h1>
          <p className="text-caption text-muted-foreground">
            All times on this page are in {knownZone(zone)}.
          </p>
          <StaleNote show={stale} />
        </div>
        {manage && (
          <Link to={`/on-call/${s.id}/edit`} className={buttonClass("secondary")}>
            Edit
          </Link>
        )}
      </div>

      {gone.length > 0 && (
        <div className="pb-6">
          <Alert tone="warning" title="Not available:">
            {gone.map(people.name).join(", ")}. A person who left the organization or whose account
            is not active keeps the place in the shifts, and nobody replaces them automatically. Add
            an override for the running shift, then change the list.
          </Alert>
        </div>
      )}

      <div className="pb-6 empty:hidden">
        <ContactsWarning
          contacts={people.contacts}
          userIds={s.people.filter((p) => p.available).map((p) => p.userId)}
          nameOf={people.nameOf}
        />
      </div>

      <SettingsSection id="now" title="On call now">
        <p>
          <OnCallNowText value={s.now} zone={zone} now={now} nameOf={people.name} />
        </p>
      </SettingsSection>

      <AutomaticPage schedule={s} manage={manage} />

      <SettingsSection id="shifts" title="Shifts">
        <Rotation
          rotation={s.current}
          zone={zone}
          now={now}
          nameOf={people.nameOf}
          gone={goneIds}
          hasTelegram={people.contacts.hasTelegram}
        />
      </SettingsSection>

      {s.planned && (
        <SettingsSection
          id="planned"
          title="Planned change"
          description={`These shifts replace the current ones on ${formatInZone(s.planned.startsAt, zone, now)}.`}
        >
          <Rotation
            rotation={s.planned}
            zone={zone}
            now={now}
            nameOf={people.nameOf}
            gone={goneIds}
            hasTelegram={people.contacts.hasTelegram}
          />
          {manage && <CancelPlanned schedule={s} />}
        </SettingsSection>
      )}

      <SettingsSection
        id="overrides"
        title="Overrides"
        description="An override puts one person on call for a time, whatever the shifts say."
      >
        <Overrides schedule={s} now={now} manage={manage} people={people} />
      </SettingsSection>

      <SettingsSection
        id="projects"
        title="Projects"
        description="The projects that use this schedule."
      >
        {s.projectIds.length === 0 ? (
          <p>
            None. Select this schedule for a project on{" "}
            <Link to="/projects" className={link}>
              Projects
            </Link>
            .
          </p>
        ) : (
          <ul className="flex flex-col gap-1">
            {s.projectIds.map((p) => (
              <li key={p}>
                <Link to={`/projects?project=${p}`} className={link}>
                  {projects.data?.items.find((x) => x.id === p)?.name ?? "Project"}
                </Link>
              </li>
            ))}
          </ul>
        )}
      </SettingsSection>

      {manage && <DeleteSchedule schedule={s} />}
    </div>
  );
}

function Rotation({
  rotation,
  zone,
  now,
  nameOf,
  gone,
  hasTelegram,
}: {
  rotation: OnCallRotation;
  /** The zone of the page; a planned change may bring another one. */
  zone: string;
  now: number;
  nameOf: NameOf;
  gone: Set<string>;
  hasTelegram: HasTelegram;
}) {
  return (
    <div className="flex flex-col gap-4">
      {rotation.timeZone !== zone && <p>The hours of these shifts are in {rotation.timeZone}.</p>}
      <ul className="surface divide-y divide-border-faint">
        {rotation.shifts.map((shift, i) => (
          <li key={i} className="flex flex-col gap-1.5 px-4 py-3">
            <span className="flex flex-wrap items-baseline gap-x-3">
              <strong className="font-semibold break-words">{shift.name}</strong>
              <span className="font-mono text-caption">{hoursText(shift)}</span>
            </span>
            <span className="text-caption text-muted-foreground">
              {daysText(shift.days)} · {turnText(shift)}
            </span>
            <ol aria-label={`People in ${shift.name}`} className="flex flex-col gap-0.5">
              {shift.userIds.map((u, j) => (
                <li key={j} className="flex flex-wrap items-center gap-2">
                  <span className="font-mono text-caption text-subtle-foreground">{j + 1}.</span>
                  <span className="min-w-0 break-words">{nameOf(u)}</span>
                  {gone.has(u) ? (
                    <Badge tone="warning">Not available</Badge>
                  ) : (
                    <TelegramBadge connected={hasTelegram(u)} />
                  )}
                </li>
              ))}
            </ol>
          </li>
        ))}
      </ul>
      <Gaps gaps={rotation.gaps} zone={zone} now={now} />
    </div>
  );
}

const GAPS_SHOWN = 7;

/** The times without a shift in the next two weeks. */
function Gaps({ gaps, zone, now }: { gaps: OnCallRotation["gaps"]; zone: string; now: number }) {
  const [all, setAll] = useState(false);
  if (gaps.length === 0) return null;
  return (
    <Alert tone="warning" title="No shift covers these times in the two weeks shown.">
      Overrides are not counted.
      <ul className="mt-1 flex flex-col text-caption">
        {(all ? gaps : gaps.slice(0, GAPS_SHOWN)).map((g) => (
          <li key={g.from}>
            {formatInZone(g.from, zone, now)} – {formatInZone(g.to, zone, now)}
          </li>
        ))}
      </ul>
      {!all && gaps.length > GAPS_SHOWN && (
        <Button variant="link" onClick={() => setAll(true)}>
          Show all {gaps.length}
        </Button>
      )}
    </Alert>
  );
}

function CancelPlanned({ schedule }: { schedule: Schedule }) {
  const refresh = useRefreshOnCall();
  const toast = useToast();
  const [asking, setAsking] = useState(false);
  const cancel = useMutation({
    mutationFn: async () => {
      // Read again: the change may have started since the last refresh, and must not be undone.
      const fresh = await getOnCallSchedule(schedule.id);
      if (!fresh.planned) return false;
      await updateOnCallSchedule(schedule.id, cancelPlannedBody(fresh.current, Date.now()));
      return true;
    },
    onSuccess: (cancelled) => {
      setAsking(false);
      if (cancelled) toast("Planned change cancelled");
      else toast("There is no planned change any more: it has started or was cancelled.", "error");
      return refresh();
    },
    onError: (err) => {
      setAsking(false);
      const fields = err instanceof ApiError ? err.fieldErrors.map((f) => f.field) : [];
      toast(
        `Not cancelled. ${
          fields.some((f) => f.includes("userIds"))
            ? "The current shifts name a person who is not available: edit the schedule instead."
            : fields.includes("rotation.startsAt")
              ? "The clock of this computer is wrong: correct it and try again."
              : errorMessage(err)
        }`,
        "error",
      );
    },
  });
  return (
    <div className="pt-4">
      <Button variant="secondary" size="small" onClick={() => setAsking(true)}>
        Cancel the planned change
      </Button>
      {asking && (
        <ConfirmDialog
          title="Cancel the planned change?"
          confirmLabel="Cancel the change"
          cancelLabel="Keep it"
          busy={cancel.isPending}
          onConfirm={() => cancel.mutate()}
          onCancel={() => setAsking(false)}
        >
          The current shifts stay in force. The planned ones are not kept.
        </ConfirmDialog>
      )}
    </div>
  );
}

function Overrides({
  schedule: s,
  now,
  manage,
  people,
}: {
  schedule: Schedule;
  now: number;
  manage: boolean;
  people: ReturnType<typeof useOnCallPeople>;
}) {
  const refresh = useRefreshOnCall();
  const toast = useToast();
  const zone = s.current.timeZone;
  const [removing, setRemoving] = useState<Schedule["overrides"][number] | null>(null);
  const remove = useMutation({
    mutationFn: (overrideId: string) => deleteOnCallOverride(s.id, overrideId),
    onSuccess: () => {
      setRemoving(null);
      toast("Override removed");
      return refresh();
    },
    onError: (err) => {
      setRemoving(null);
      toast(`Not removed. ${errorMessage(err)}`, "error");
      void refresh();
    },
  });
  return (
    <div className="flex flex-col gap-5">
      {s.overrides.length === 0 ? (
        <EmptyNote>No overrides now or planned.</EmptyNote>
      ) : (
        <ul className="surface divide-y divide-border-faint">
          {s.overrides.map((o) => {
            const name = people.nameOf(o.userId);
            return (
              <li key={o.id} className="flex items-center justify-between gap-3 px-4 py-2.5">
                <span className="flex min-w-0 flex-col gap-0.5">
                  <span className="flex flex-wrap items-center gap-2">
                    <span className="font-medium break-words">{name}</span>
                    {s.people.some((p) => p.userId === o.userId && p.available) && (
                      <TelegramBadge connected={people.contacts.hasTelegram(o.userId)} />
                    )}
                  </span>
                  <span className="text-caption text-muted-foreground">
                    {formatInZone(o.startsAt, zone, now)} – {formatInZone(o.endsAt, zone, now)}
                  </span>
                </span>
                {manage && (
                  <Button
                    variant="ghost-destructive"
                    size="small"
                    aria-label={`Remove the override of ${name} from ${formatInZone(o.startsAt, zone, now)}`}
                    onClick={() => setRemoving(o)}
                  >
                    Remove
                  </Button>
                )}
              </li>
            );
          })}
        </ul>
      )}
      {manage && <AddOverride schedule={s} people={people} />}
      {removing && (
        <ConfirmDialog
          title={`Remove the override of ${people.nameOf(removing.userId)}?`}
          confirmLabel="Remove override"
          busy={remove.isPending}
          onConfirm={() => remove.mutate(removing.id)}
          onCancel={() => setRemoving(null)}
        >
          {Date.parse(removing.startsAt) <= now
            ? "It is running now: the shifts decide again at once who is on call."
            : "The shifts decide who is on call at that time."}
        </ConfirmDialog>
      )}
    </div>
  );
}

function AddOverride({
  schedule: s,
  people,
}: {
  schedule: Schedule;
  people: ReturnType<typeof useOnCallPeople>;
}) {
  const refresh = useRefreshOnCall();
  const toast = useToast();
  // The typed times keep their zone when a planned change brings another one.
  const [zone] = useState(s.current.timeZone);
  const [userId, setUserId] = useState("");
  const [from, setFrom] = useState(() => toZoneInput(Date.now(), zone));
  const [to, setTo] = useState("");
  const [errors, setErrors] = useState<Record<string, string>>({});
  const { members, choices } = people;
  const { form } = useFocusFirstError(errors);
  const add = useMutation({
    mutationFn: (body: { userId: string; startsAt: string; endsAt: string }) =>
      createOnCallOverride(s.id, body),
    onSuccess: () => {
      setUserId("");
      setTo("");
      toast("Override added");
      return refresh();
    },
    onError: (err) => {
      const fields = err instanceof ApiError ? err.fieldErrorMap() : {};
      setErrors(Object.keys(fields).length > 0 ? fields : { form: errorMessage(err) });
    },
  });

  function submit() {
    const startsAt = fromZoneInput(from, zone);
    const endsAt = fromZoneInput(to, zone);
    const found: Record<string, string> = {};
    if (!userId) found.userId = "Choose a person.";
    if (!startsAt) found.startsAt = from ? SKIPPED_TIME : "Choose a date and time.";
    if (!endsAt) found.endsAt = to ? SKIPPED_TIME : "Choose a date and time.";
    else if (startsAt && endsAt <= startsAt) found.endsAt = "The end must be after the start.";
    setErrors(found);
    if (startsAt && endsAt && Object.keys(found).length === 0)
      add.mutate({ userId, startsAt, endsAt });
  }

  return (
    <form
      ref={form}
      noValidate
      aria-label="Add an override"
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        submit();
      }}
    >
      <Field
        label="Person"
        error={
          errors.userId ??
          (members.isError ? "Cannot load the people. Reload the page to try again." : undefined)
        }
      >
        {(c) => (
          <Select {...c} value={userId} onChange={(e) => setUserId(e.target.value)}>
            <option value="">{members.isPending ? "Loading people…" : "Choose a person"}</option>
            {choices.map((m) => (
              <option key={m.userId} value={m.userId}>
                {m.label}
              </option>
            ))}
          </Select>
        )}
      </Field>
      {members.hasNextPage && <MorePeople people={people} />}
      <div className="grid gap-4 sm:grid-cols-2">
        <Field label="From" hint={knownZone(zone)} error={errors.startsAt}>
          {(c) => (
            <Input
              {...c}
              type="datetime-local"
              value={from}
              onChange={(e) => setFrom(e.target.value)}
            />
          )}
        </Field>
        <Field label="To" hint={knownZone(zone)} error={errors.endsAt}>
          {(c) => (
            <Input
              {...c}
              type="datetime-local"
              value={to}
              onChange={(e) => setTo(e.target.value)}
            />
          )}
        </Field>
      </div>
      {errors.form && (
        <div data-form-error tabIndex={-1}>
          <Alert title="Not added.">{errors.form}</Alert>
        </div>
      )}
      <div>
        <Button type="submit" variant="secondary" busy={add.isPending}>
          Add override
        </Button>
      </div>
    </form>
  );
}

function DeleteSchedule({ schedule: s }: { schedule: Schedule }) {
  const refresh = useRefreshOnCall();
  const navigate = useNavigate();
  const toast = useToast();
  const [asking, setAsking] = useState(false);
  const used = s.projectIds.length > 0 || s.main;
  const remove = useMutation({
    mutationFn: () => deleteOnCallSchedule(s.id),
    onSuccess: () => {
      toast(`Schedule ${s.name} deleted`);
      // Leaves first: this page must not ask again for a schedule that is gone.
      void navigate("/on-call", { replace: true });
      void refresh();
    },
    onError: (err) => {
      setAsking(false);
      toast(`Not deleted. ${errorMessage(err)}`, "error");
      void refresh();
    },
  });
  return (
    <SettingsSection id="delete" title="Delete">
      <div className="flex flex-col items-start gap-2">
        <Button variant="ghost-destructive" disabled={used} onClick={() => setAsking(true)}>
          Delete schedule
        </Button>
        {used && (
          <p className="text-caption text-muted-foreground">
            {s.main
              ? "This is the main schedule. Make another one the main schedule, or turn that off, first."
              : "Projects use this schedule. Select another one, or none, for them first."}
          </p>
        )}
      </div>
      {asking && (
        <ConfirmDialog
          title={`Delete ${s.name}?`}
          confirmLabel="Delete schedule"
          busy={remove.isPending}
          onConfirm={() => remove.mutate()}
          onCancel={() => setAsking(false)}
        >
          The schedule and its overrides are deleted. This cannot be undone.
        </ConfirmDialog>
      )}
    </SettingsSection>
  );
}
