import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useId, useMemo, useRef, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { ApiError, errorMessage, errorMeta } from "../../api/client";
import {
  createOnCallSchedule,
  getOnCallSchedule,
  queryKeys,
  updateOnCallSchedule,
  type OnCallPerson,
  type OnCallSchedule,
} from "../../api/endpoints";
import { useToast } from "../../components/Toasts";
import {
  Alert,
  Badge,
  Button,
  buttonClass,
  Checkbox,
  ErrorState,
  Field,
  Input,
  Loading,
  Segmented,
  Select,
  Skeleton,
} from "../../components/ui";
import {
  browserZone,
  DAY_NAMES,
  emptyOnCallForm,
  formatInZone,
  fromZoneInput,
  knownZone,
  nextShift,
  shiftsChanged,
  SHIFT_PEOPLE_MAX,
  SHIFTS_MAX,
  timeZones,
  toOnCallUpdate,
  toRotation,
  toZoneInput,
  validateOnCall,
  valuesFromSchedule,
  type OnCallErrors,
  type OnCallFormValues,
  type ShiftValues,
} from "../../lib/onCall";
import NotFound from "../NotFound";
import { ContactsWarning, TelegramBadge } from "./contacts";
import MorePeople from "./MorePeople";
import { useOnCallPeople } from "./people";
import { useFocusFirstError } from "./useFocusFirstError";

const CHANGED =
  "The shifts changed since you opened this form. Reload the page to see them, then make your change again.";

/** Creates a schedule, or renames one and plans a change of its shifts. */
export default function OnCallForm({ mode }: { mode: "create" | "edit" }) {
  const { id = "" } = useParams();
  const [initial] = useState(() => emptyOnCallForm(Date.now(), browserZone()));
  // Read again for every visit: the form keeps what it started with, so that must not be old.
  const schedule = useQuery({
    queryKey: [...queryKeys.onCallSchedule(id), "edit"],
    queryFn: () => getOnCallSchedule(id),
    enabled: mode === "edit",
    gcTime: 0,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  });
  if (mode === "create") return <ScheduleForm initial={initial} />;
  if (schedule.isPending)
    return (
      <Loading label="Loading the schedule…" className="pt-10">
        <Skeleton className="h-8 w-64" />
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
  return (
    <ScheduleForm
      key={schedule.data.id}
      schedule={schedule.data}
      initial={valuesFromSchedule(schedule.data)}
    />
  );
}

function ScheduleForm({
  schedule,
  initial: given,
}: {
  schedule?: OnCallSchedule;
  initial: OnCallFormValues;
}) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const toast = useToast();
  const [initial] = useState(given);
  const [opened] = useState(schedule);
  const [values, setValues] = useState(initial);
  const [errors, setErrors] = useState<OnCallErrors>({});
  const { form, quiet } = useFocusFirstError(errors);
  const addShift = useRef<HTMLButtonElement>(null);
  const people = useOnCallPeople(schedule?.people ?? [], true);
  const back = schedule ? `/on-call/${schedule.id}` : "/on-call";
  const zones = useMemo(() => timeZones(initial.timeZone), [initial.timeZone]);

  const save = useMutation({
    mutationFn: async () => {
      if (!opened)
        return createOnCallSchedule({ name: values.name.trim(), rotation: toRotation(values) });
      const body = toOnCallUpdate(initial, values);
      // The shifts are sent whole, so an old form would undo what a colleague saved.
      // shortcut: two saves in the same moment still pass, add a version to the API if that happens
      if (body.rotation && shiftsChanged(opened, await getOnCallSchedule(opened.id)))
        throw new Error(CHANGED);
      return updateOnCallSchedule(opened.id, body);
    },
    onSuccess: (saved) => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.onCall });
      toast(
        saved.planned
          ? `Saved. The new shifts start on ${formatInZone(saved.planned.startsAt, saved.current.timeZone, Date.now())} ${knownZone(saved.current.timeZone)}.`
          : schedule
            ? "Schedule saved"
            : `Schedule ${saved.name} created`,
      );
      void navigate(`/on-call/${saved.id}`, { replace: true });
    },
    onError: (err) => {
      const fields = err instanceof ApiError ? err.fieldErrorMap() : {};
      const text = err instanceof Error && err.message === CHANGED ? CHANGED : errorMessage(err);
      setErrors(Object.keys(fields).length > 0 ? fields : { form: text });
    },
  });

  const set = (patch: Partial<OnCallFormValues>) => setValues((v) => ({ ...v, ...patch }));
  const setShift = (key: number, patch: Partial<ShiftValues>) =>
    setValues((v) => ({
      ...v,
      shifts: v.shifts.map((s) => (s.key === key ? { ...s, ...patch } : s)),
    }));

  return (
    <section className="flex max-w-[720px] flex-col gap-6">
      <div className="flex flex-col gap-2 pt-6 sm:pt-10">
        <Link to={back} className="w-fit text-caption underline underline-offset-3">
          {schedule ? schedule.name : "On-call schedules"}
        </Link>
        <h1 className="text-headline leading-[1.1] font-semibold tracking-[-0.02em] sm:text-display">
          {schedule ? "Edit schedule" : "New schedule"}
        </h1>
      </div>
      {schedule?.planned && (
        <Alert tone="neutral" title="A change is already planned.">
          This form shows the planned shifts, not the current ones. If you change them, the new
          shifts replace the planned ones.
        </Alert>
      )}
      <form
        ref={form}
        noValidate
        aria-label={schedule ? "Edit schedule" : "New schedule"}
        className="flex flex-col gap-6"
        onSubmit={(e) => {
          e.preventDefault();
          const found = validateOnCall(values);
          setErrors(found);
          if (Object.keys(found).length > 0) return;
          if (schedule && Object.keys(toOnCallUpdate(initial, values)).length === 0)
            void navigate(back);
          else save.mutate();
        }}
      >
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Name" error={errors.name}>
            {(c) => (
              <Input
                {...c}
                autoComplete="off"
                placeholder="Operations"
                value={values.name}
                onChange={(e) => set({ name: e.target.value })}
              />
            )}
          </Field>
          <Field
            label="Time zone"
            hint="The hours of the shifts are in this zone."
            error={errors["rotation.timeZone"]}
          >
            {(c) => (
              <Select
                {...c}
                value={values.timeZone}
                onChange={(e) => {
                  // The change keeps its moment; only the way to write it follows the zone.
                  const start = fromZoneInput(values.startsAt, values.timeZone);
                  set({
                    timeZone: e.target.value,
                    ...(start ? { startsAt: toZoneInput(start, e.target.value) } : {}),
                  });
                }}
              >
                {zones.map((z) => (
                  <option key={z}>{z}</option>
                ))}
              </Select>
            )}
          </Field>
        </div>

        {values.shifts.map((shift, i) => (
          <ShiftFields
            key={shift.key}
            index={i}
            shift={shift}
            errors={errors}
            people={people}
            known={schedule?.people ?? []}
            onChange={(patch) => {
              setShift(shift.key, patch);
              // These messages name people by position, which has just changed.
              const kept = Object.entries(errors).filter(
                ([field]) => !field.startsWith(`rotation.shifts.${i}.userIds`),
              );
              if (patch.userIds && kept.length < Object.keys(errors).length) {
                quiet.current = true;
                setErrors(Object.fromEntries(kept));
              }
            }}
            onRemove={
              values.shifts.length > 1
                ? () => {
                    set({ shifts: values.shifts.filter((s) => s.key !== shift.key) });
                    // The messages name shifts by position, which has just changed.
                    setErrors({});
                    // After the render: at the maximum the button is not there yet.
                    setTimeout(() => addShift.current?.focus());
                  }
                : undefined
            }
          />
        ))}
        <ContactsWarning
          contacts={people.contacts}
          userIds={values.shifts
            .flatMap((s) => s.userIds)
            .filter((u) => !schedule?.people.some((p) => p.userId === u && !p.available))}
          nameOf={people.nameOf}
        />
        {values.shifts.length < SHIFTS_MAX && (
          <div>
            <Button
              ref={addShift}
              variant="secondary"
              onClick={() => set({ shifts: [...values.shifts, nextShift(values.shifts)] })}
            >
              Add a shift
            </Button>
          </div>
        )}

        {schedule && (
          <div className="flex flex-col gap-4 border-t border-border pt-6">
            <h2 className="text-lead font-semibold">When a change of the shifts starts</h2>
            <div>
              <Segmented
                label="When a change of the shifts starts"
                name="when"
                value={values.when}
                options={[
                  { value: "shift", label: "After the running shift" },
                  { value: "chosen", label: "At a chosen time" },
                ]}
                onChange={(when) => set({ when })}
              />
            </div>
            {values.when === "chosen" ? (
              <Field
                label="Start of the change"
                hint={`${knownZone(values.timeZone)}. This can be in the middle of a shift.`}
                error={errors["rotation.startsAt"]}
                className="sm:w-80"
              >
                {(c) => (
                  <Input
                    {...c}
                    type="datetime-local"
                    value={values.startsAt}
                    onChange={(e) => set({ startsAt: e.target.value })}
                  />
                )}
              </Field>
            ) : (
              <p className="text-caption text-muted-foreground">
                The person of the running shift stays until its end. If no shift is running, the
                change starts at once. A new name applies at once.
              </p>
            )}
          </div>
        )}

        {(errors["rotation.shifts"] ?? errors.form) && (
          <div data-form-error tabIndex={-1}>
            <Alert title="Not saved.">{errors["rotation.shifts"] ?? errors.form}</Alert>
          </div>
        )}
        <div className="flex gap-2">
          <Button type="submit" busy={save.isPending}>
            {schedule ? "Save schedule" : "Create schedule"}
          </Button>
          <Link to={back} className={buttonClass("ghost")}>
            Cancel
          </Link>
        </div>
      </form>
    </section>
  );
}

function ShiftFields({
  index,
  shift,
  errors,
  people,
  known,
  onChange,
  onRemove,
}: {
  index: number;
  shift: ShiftValues;
  errors: OnCallErrors;
  people: ReturnType<typeof useOnCallPeople>;
  known: OnCallPerson[];
  onChange: (patch: Partial<ShiftValues>) => void;
  onRemove?: () => void;
}) {
  const id = useId();
  const at = `rotation.shifts.${index}.`;
  const label = shift.name.trim() || `shift ${index + 1}`;
  const gone = new Set(known.filter((p) => !p.available).map((p) => p.userId));
  return (
    <fieldset className="surface flex min-w-0 flex-col gap-4 px-4 py-4">
      <legend className="sr-only">Shift {index + 1}</legend>
      <div className="flex items-center justify-between gap-3">
        <h2 className="text-lead font-semibold">Shift {index + 1}</h2>
        {onRemove && (
          <Button
            variant="ghost-destructive"
            size="small"
            aria-label={`Remove shift ${index + 1}`}
            onClick={onRemove}
          >
            Remove
          </Button>
        )}
      </div>
      <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_140px_140px]">
        <Field label="Shift name" error={errors[`${at}name`]}>
          {(c) => (
            <Input
              {...c}
              autoComplete="off"
              placeholder="Night"
              value={shift.name}
              onChange={(e) => onChange({ name: e.target.value })}
            />
          )}
        </Field>
        <Field label="Start" error={errors[`${at}start`]}>
          {(c) => (
            <Input
              {...c}
              type="time"
              value={shift.start}
              onChange={(e) => onChange({ start: e.target.value })}
            />
          )}
        </Field>
        <Field
          label="End"
          hint={shift.end && shift.end <= shift.start ? "The next day" : undefined}
          error={errors[`${at}end`]}
        >
          {(c) => (
            <Input
              {...c}
              type="time"
              value={shift.end}
              onChange={(e) => onChange({ end: e.target.value })}
            />
          )}
        </Field>
      </div>

      <fieldset className="flex flex-col gap-1.5">
        <legend className="pb-1.5 text-caption font-medium">Days on which the shift starts</legend>
        <div className="flex flex-wrap gap-x-5 sm:gap-y-2">
          {DAY_NAMES.map((name, i) => (
            <Checkbox
              key={name}
              label={name}
              aria-invalid={errors[`${at}days`] ? true : undefined}
              aria-describedby={errors[`${at}days`] ? `${id}-days` : undefined}
              checked={shift.days.includes(i + 1)}
              onChange={(e) =>
                onChange({
                  days: e.target.checked
                    ? [...shift.days, i + 1]
                    : shift.days.filter((d) => d !== i + 1),
                })
              }
            />
          ))}
        </div>
        {errors[`${at}days`] && (
          <span id={`${id}-days`} className="text-caption text-down">
            {errors[`${at}days`]}
          </span>
        )}
      </fieldset>

      <PeopleInOrder
        label={label}
        userIds={shift.userIds}
        gone={gone}
        people={people}
        error={errors[`${at}userIds`]}
        errorOf={(i) => errors[`${at}userIds.${i}`]}
        onChange={(userIds) => onChange({ userIds })}
      />

      <div className="grid items-start gap-4 sm:grid-cols-2">
        <Field
          label="Turn length"
          hint="How long one person keeps the shift. All calendar days count, also days without the shift."
          error={errors[`${at}turnDays`]}
        >
          {(c) => (
            <Input
              {...c}
              type="number"
              min={1}
              max={365}
              step={1}
              end="days"
              value={shift.turnDays}
              onChange={(e) => onChange({ turnDays: e.target.value })}
            />
          )}
        </Field>
        <Field
          label="First day"
          hint="The first person starts on this date, and later turns are counted from it."
          error={errors[`${at}firstDay`]}
        >
          {(c) => (
            <Input
              {...c}
              type="date"
              value={shift.firstDay}
              onChange={(e) => onChange({ firstDay: e.target.value })}
            />
          )}
        </Field>
      </div>
    </fieldset>
  );
}

/** The people of a shift in the order of their turns. The same person may be there twice. */
function PeopleInOrder({
  label,
  userIds,
  gone,
  people,
  error,
  errorOf,
  onChange,
}: {
  label: string;
  userIds: string[];
  gone: Set<string>;
  people: ReturnType<typeof useOnCallPeople>;
  error?: string;
  errorOf: (index: number) => string | undefined;
  onChange: (userIds: string[]) => void;
}) {
  const id = useId();
  const list = useRef<HTMLDivElement>(null);
  const move = (from: number, to: number) => {
    const next = [...userIds];
    next.splice(to, 0, ...next.splice(from, 1));
    onChange(next);
  };
  return (
    <div ref={list} className="flex flex-col gap-3">
      {userIds.length > 0 && (
        <ol
          aria-label={`People in ${label}`}
          className="flex flex-col divide-y divide-border-faint"
        >
          {userIds.map((u, i) => {
            const name = people.nameOf(u);
            // Keyed by person, so the focus stays on the person who moves.
            const nth = userIds.slice(0, i).filter((x) => x === u).length;
            return (
              <li key={`${u}-${nth}`} className="flex flex-col gap-1 py-1.5">
                <span className="flex flex-wrap items-center justify-between gap-x-3">
                  <span className="flex min-w-0 flex-wrap items-center gap-2">
                    <span className="font-mono text-caption text-subtle-foreground">{i + 1}.</span>
                    <span className="min-w-0 break-words">{name}</span>
                    {gone.has(u) ? (
                      <Badge tone="warning">Not available</Badge>
                    ) : (
                      <TelegramBadge connected={people.contacts.hasTelegram(u)} />
                    )}
                  </span>
                  <span className="flex gap-1">
                    {/* aria-disabled keeps the focus on the button at the end of the list. */}
                    <Button
                      variant="ghost"
                      size="small"
                      aria-label={`Move ${name} up in ${label}`}
                      aria-disabled={i === 0}
                      onClick={() => i > 0 && move(i, i - 1)}
                    >
                      Up
                    </Button>
                    <Button
                      variant="ghost"
                      size="small"
                      aria-label={`Move ${name} down in ${label}`}
                      aria-disabled={i === userIds.length - 1}
                      onClick={() => i < userIds.length - 1 && move(i, i + 1)}
                    >
                      Down
                    </Button>
                    <Button
                      variant="ghost-destructive"
                      size="small"
                      aria-label={`Remove ${name} from ${label}`}
                      aria-describedby={errorOf(i) ? `${id}-${i}` : undefined}
                      data-form-error={errorOf(i) ? "" : undefined}
                      onClick={() => {
                        onChange(userIds.filter((_, j) => j !== i));
                        // The row is gone; the next step is to add somebody.
                        setTimeout(() => list.current?.querySelector("select")?.focus());
                      }}
                    >
                      Remove
                    </Button>
                  </span>
                </span>
                {errorOf(i) && (
                  <span id={`${id}-${i}`} className="text-caption text-down">
                    {name} {errorOf(i)}
                  </span>
                )}
              </li>
            );
          })}
        </ol>
      )}
      <Field
        label={`Add a person to ${label}`}
        hint={
          userIds.length >= SHIFT_PEOPLE_MAX
            ? `A shift can have at most ${SHIFT_PEOPLE_MAX} people.`
            : "People take turns in this order."
        }
        error={
          error ??
          (people.members.isError
            ? "Cannot load the people. Reload the page to try again."
            : undefined)
        }
      >
        {(c) => (
          <Select
            {...c}
            value=""
            disabled={userIds.length >= SHIFT_PEOPLE_MAX}
            onChange={(e) => e.target.value && onChange([...userIds, e.target.value])}
          >
            <option value="">
              {people.members.isPending ? "Loading people…" : "Choose a person"}
            </option>
            {people.choices.map((m) => (
              <option key={m.userId} value={m.userId}>
                {m.label}
              </option>
            ))}
          </Select>
        )}
      </Field>
      {people.members.hasNextPage && <MorePeople people={people} />}
    </div>
  );
}
