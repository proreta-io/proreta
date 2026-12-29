import type {
  OnCallPerson,
  OnCallRotation,
  OnCallRotationInput,
  OnCallSchedule,
  OnCallScheduleUpdate,
  OnCallShift,
} from "../api/endpoints";
import { memberLabel } from "./members";

// On-call schedules: names, times in the time zone of a schedule, and the rules of the form.

export const ON_CALL_NAME_MAX = 80;
export const SHIFT_NAME_MAX = 60;
export const SHIFTS_MAX = 10;
export const SHIFT_PEOPLE_MAX = 50;
export const TURN_DAYS_MAX = 365;

const DAY_MS = 86_400_000;
export const DAY_NAMES = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];

/** The name of a person; a stable label when none is set (the API gives no login here). */
export const personName = (p: Pick<OnCallPerson, "userId" | "displayName">) =>
  memberLabel({ ...p, login: null });

/** "Mon–Fri", "Every day" or "Mon, Wed". */
export function daysText(days: number[]): string {
  const sorted = [...days].sort((a, b) => a - b);
  if (sorted.length === 7) return "Every day";
  const first = sorted[0]!;
  const last = sorted.at(-1)!;
  if (sorted.length > 2 && last - first === sorted.length - 1)
    return `${DAY_NAMES[first - 1]}–${DAY_NAMES[last - 1]}`;
  return sorted.map((d) => DAY_NAMES[d - 1]).join(", ");
}

/** "21:00–09:00 the next day" */
export const hoursText = (s: Pick<OnCallShift, "start" | "end">) =>
  `${s.start}–${s.end}${s.end <= s.start ? " the next day" : ""}`;

/** "7 days each, from Jan 5, 2026" */
export function turnText(s: Pick<OnCallShift, "turnDays" | "firstDay">): string {
  const from = new Intl.DateTimeFormat("en-US", {
    timeZone: "UTC",
    year: "numeric",
    month: "short",
    day: "numeric",
  }).format(new Date(`${s.firstDay}T00:00:00Z`));
  return `${s.turnDays} ${s.turnDays === 1 ? "day" : "days"} each, from ${from}`;
}

/** The zone, or UTC when this browser does not know it: the text then names the zone it really uses. */
export function knownZone(zone: string): string {
  try {
    new Intl.DateTimeFormat("en-US", { timeZone: zone });
    return zone;
  } catch {
    return "UTC";
  }
}

const yearIn = (ms: number, timeZone: string) =>
  new Intl.DateTimeFormat("en-US", { timeZone, year: "numeric" }).format(ms);

/** "Thu, Dec 24, 09:00" in the zone of the schedule, with the year when it is not this one. */
export function formatInZone(iso: string, zone: string, now: number): string {
  const timeZone = knownZone(zone);
  const ms = Date.parse(iso);
  return new Intl.DateTimeFormat("en-US", {
    timeZone,
    weekday: "short",
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
    ...(yearIn(ms, timeZone) === yearIn(now, timeZone) ? {} : { year: "numeric" }),
  }).format(ms);
}

/** The local wall-clock time of a moment, as if it were UTC, in epoch ms (whole minutes). */
function wallClock(ms: number, zone: string): number {
  const parts = new Intl.DateTimeFormat("en-US", {
    timeZone: knownZone(zone),
    year: "numeric",
    month: "numeric",
    day: "numeric",
    hour: "numeric",
    minute: "numeric",
    hourCycle: "h23",
  }).formatToParts(ms);
  const get = (type: string) => Number(parts.find((p) => p.type === type)!.value);
  return Date.UTC(get("year"), get("month") - 1, get("day"), get("hour"), get("minute"));
}

/** A moment as the value of a datetime-local field, in the zone of the schedule. */
export const toZoneInput = (moment: string | number, zone: string) =>
  new Date(wallClock(typeof moment === "number" ? moment : Date.parse(moment), zone))
    .toISOString()
    .slice(0, 16);

/**
 * The moment of a datetime-local value in the zone of the schedule. A time that occurs twice is the
 * first one, as on the server; null for a time that the clock skips or a value that is no time.
 */
export function fromZoneInput(value: string, zone: string): string | null {
  const wall = Date.parse(`${value}Z`);
  if (Number.isNaN(wall)) return null;
  // The offsets a day before and after cover a clock change near the time.
  const moments = [wall - DAY_MS, wall + DAY_MS]
    .map((near) => wall - (wallClock(near, zone) - near))
    .filter((ms) => wallClock(ms, zone) === wall);
  return moments.length > 0 ? new Date(Math.min(...moments)).toISOString() : null;
}

/** The zones of this browser, with UTC and the ones given (a stored one may be missing here). */
export function timeZones(...also: string[]): string[] {
  return [...new Set([...Intl.supportedValuesOf("timeZone"), "UTC", ...also])].sort();
}

export const browserZone = () => new Intl.DateTimeFormat().resolvedOptions().timeZone;

/** The Monday of the week of a moment in a zone, as a date. */
export function mondayOf(now: number, zone: string): string {
  const today = new Date(wallClock(now, zone));
  return new Date(today.getTime() - ((today.getUTCDay() + 6) % 7) * DAY_MS)
    .toISOString()
    .slice(0, 10);
}

export interface ShiftValues extends Omit<OnCallShift, "turnDays"> {
  /** Identity of the row in the form. */
  key: number;
  turnDays: string;
}

export interface OnCallFormValues {
  name: string;
  timeZone: string;
  shifts: ShiftValues[];
  /** When a change starts: when the running shift ends, or at `startsAt` (in the zone of the form). */
  when: "shift" | "chosen";
  startsAt: string;
}

export function emptyOnCallForm(now: number, timeZone: string): OnCallFormValues {
  const shift: ShiftValues = {
    key: 0,
    name: "All day",
    start: "09:00",
    end: "09:00",
    days: [1, 2, 3, 4, 5, 6, 7],
    userIds: [],
    turnDays: "7",
    firstDay: mondayOf(now, timeZone),
  };
  return { name: "", timeZone, shifts: [shift], when: "shift", startsAt: "" };
}

/** The form of a schedule: its planned change when there is one, because saving replaces that. */
export function valuesFromSchedule(s: OnCallSchedule): OnCallFormValues {
  const from = s.planned ?? s.current;
  return {
    name: s.name,
    timeZone: from.timeZone,
    shifts: from.shifts.map((shift, key) => ({ ...shift, key, turnDays: String(shift.turnDays) })),
    when: s.planned ? "chosen" : "shift",
    startsAt: s.planned ? toZoneInput(s.planned.startsAt, s.planned.timeZone) : "",
  };
}

/** A new shift that takes over from the last one: a night after a day. */
export function nextShift(shifts: ShiftValues[]): ShiftValues {
  const last = shifts.at(-1)!;
  return {
    ...last,
    key: Math.max(...shifts.map((s) => s.key)) + 1,
    name: "",
    start: last.end,
    end: last.start,
    userIds: [],
  };
}

/** Errors by the field names of the server (`rotation.shifts.0.name`). */
export type OnCallErrors = Record<string, string>;

export function validateOnCall(v: OnCallFormValues): OnCallErrors {
  const e: OnCallErrors = {};
  if (!v.name.trim()) e.name = "Enter a name.";
  else if ([...v.name.trim()].length > ON_CALL_NAME_MAX)
    e.name = `Use ${ON_CALL_NAME_MAX} characters or fewer.`;
  v.shifts.forEach((s, i) => {
    const at = `rotation.shifts.${i}.`;
    if (!s.name.trim()) e[`${at}name`] = "Enter a name.";
    else if ([...s.name.trim()].length > SHIFT_NAME_MAX)
      e[`${at}name`] = `Use ${SHIFT_NAME_MAX} characters or fewer.`;
    if (!s.start) e[`${at}start`] = "Enter a time.";
    if (!s.end) e[`${at}end`] = "Enter a time.";
    if (s.days.length === 0) e[`${at}days`] = "Choose at least one day.";
    if (s.userIds.length === 0) e[`${at}userIds`] = "Add at least one person.";
    const turn = Number(s.turnDays);
    if (!Number.isInteger(turn) || turn < 1 || turn > TURN_DAYS_MAX)
      e[`${at}turnDays`] = `Enter a whole number from 1 to ${TURN_DAYS_MAX}.`;
    if (!s.firstDay) e[`${at}firstDay`] = "Choose a date.";
  });
  if (v.when === "chosen" && !fromZoneInput(v.startsAt, v.timeZone))
    e["rotation.startsAt"] = v.startsAt ? SKIPPED_TIME : "Choose a date and time.";
  return e;
}

export const SKIPPED_TIME = "The clock skips this time on that date. Choose another one.";

export const toRotation = (v: OnCallFormValues): OnCallRotationInput => ({
  timeZone: v.timeZone,
  shifts: v.shifts.map((s) => ({
    name: s.name.trim(),
    start: s.start,
    end: s.end,
    days: [...s.days].sort((a, b) => a - b),
    userIds: s.userIds,
    turnDays: Number(s.turnDays),
    firstDay: s.firstDay,
  })),
});

/**
 * Only what changed: a new name alone must not plan a change of the shifts, which the server would
 * also refuse while somebody in them is not available.
 */
export function toOnCallUpdate(
  initial: OnCallFormValues,
  v: OnCallFormValues,
): OnCallScheduleUpdate {
  const body: OnCallScheduleUpdate = {};
  if (v.name.trim() !== initial.name) body.name = v.name.trim();
  const settings = (x: OnCallFormValues) =>
    JSON.stringify([toRotation(x), x.when, x.when === "chosen" && x.startsAt]);
  if (settings(v) !== settings(initial))
    body.rotation = {
      ...toRotation(v),
      ...(v.when === "chosen" ? { startsAt: fromZoneInput(v.startsAt, v.timeZone)! } : {}),
    };
  return body;
}

/** Whether the shifts in force or the planned ones differ. `gaps` moves with the clock, so it does not count. */
export function shiftsChanged(a: OnCallSchedule, b: OnCallSchedule): boolean {
  const settings = (s: OnCallSchedule) =>
    JSON.stringify([s.current, s.planned].map((r) => r && [r.startsAt, r.timeZone, r.shifts]));
  return settings(a) !== settings(b);
}

/** The settings in force, sent again from now: this replaces a planned change and changes nobody. */
export const cancelPlannedBody = (current: OnCallRotation, now: number): OnCallScheduleUpdate => ({
  rotation: {
    timeZone: current.timeZone,
    shifts: current.shifts,
    startsAt: new Date(now).toISOString(),
  },
});
