import type { components } from "../src/api/generated/schema";
import type { Route } from "./api";

type S = components["schemas"];
type Schedule = S["OnCallSchedule"];

const HOUR = 3_600_000;
const at = (hours: number) => new Date(Date.now() + hours * HOUR).toISOString();
const ALL = [1, 2, 3, 4, 5, 6, 7];

/**
 * On-call schedules in memory. The mock does not calculate shifts: the first person of the first
 * shift is on call unless a running override says otherwise, and the gaps are fixed.
 */
export function onCallRoutes(deps: {
  person: (userId: string) => { displayName: string; member: boolean };
  /** The live projects the person sees. */
  projectIds: () => string[];
  contacts: () => S["OnCallContacts"];
}): Route[] {
  let seq = 0;
  const schedules: Schedule[] = [];
  const selected = new Map<string, string>();

  const shift = (over: Partial<S["OnCallShift"]>): S["OnCallShift"] => ({
    name: "Day",
    start: "09:00",
    end: "21:00",
    days: ALL,
    userIds: ["u-max", "u-vy"],
    turnDays: 7,
    firstDay: "2026-01-05",
    ...over,
  });
  const add = (name: string, timeZone: string, shifts: S["OnCallShift"][]) => {
    const s: Schedule = {
      id: `oc-${++seq}`,
      name,
      main: false,
      automaticPage: { enabled: false, delayMinutes: 5 },
      current: { timeZone, shifts, startsAt: at(-24), gaps: [] },
      planned: null,
      overrides: [],
      projectIds: [],
      people: [],
      now: { person: null, shift: null, override: false, until: null },
    };
    schedules.push(s);
    return s;
  };

  const operations = add("Operations", "Europe/Kyiv", [
    shift({}),
    // u-gone left the organization.
    shift({ name: "Night", start: "21:00", end: "09:00", userIds: ["u-long", "u-gone", "u-ira"] }),
  ]);
  operations.planned = {
    timeZone: "Europe/Kyiv",
    shifts: [shift({ name: "All day", end: "09:00", turnDays: 1, userIds: ["u-ira", "u-yk"] })],
    startsAt: at(50),
    gaps: [],
  };
  operations.overrides = [{ id: "ov-1", userId: "u-yk", startsAt: at(30), endsAt: at(38) }];
  const office = add("Office hours of the infrastructure team in New York", "America/New_York", [
    shift({ name: "Weekdays", end: "17:00", days: [1, 2, 3, 4, 5], userIds: ["u-long"] }),
  ]);
  office.current.gaps = Array.from({ length: 10 }, (_, i) => ({
    from: at(8 + i * 24),
    to: at(24 + i * 24),
  }));

  const personOf = (userId: string): S["OnCallPerson"] => {
    const p = deps.person(userId);
    return { userId, displayName: p.displayName, available: p.member };
  };
  const view = (s: Schedule): Schedule => {
    const running = s.overrides.find(
      (o) => Date.parse(o.startsAt) <= Date.now() && Date.parse(o.endsAt) > Date.now(),
    );
    const first = s.current.shifts[0]!;
    const nobody = !running && s === office;
    const ids = [
      ...[s.current, ...(s.planned ? [s.planned] : [])].flatMap((r) =>
        r.shifts.flatMap((x) => x.userIds),
      ),
      ...s.overrides.map((o) => o.userId),
    ];
    return {
      ...s,
      projectIds: deps.projectIds().filter((p) => selected.get(p) === s.id),
      people: [...new Set(ids)].map(personOf),
      now: {
        person: nobody ? null : personOf(running?.userId ?? first.userIds[0]!),
        shift: running || nobody ? null : first.name,
        override: running !== undefined,
        until: running?.endsAt ?? at(6),
      },
    };
  };
  const ok = (body: unknown, status = 200): ReturnType<Route[2]> => ({ status, body });
  const notFound = {
    status: 404,
    body: { type: "about:blank", title: "Not found", status: 404 },
  };
  const find = (id: string | undefined) => schedules.find((s) => s.id === id);
  const forProject = (projectId: string): ReturnType<Route[2]> => {
    if (!deps.projectIds().includes(projectId)) return notFound;
    const s = find(selected.get(projectId));
    if (!s) return ok({ schedule: null, now: null });
    return ok({
      schedule: { id: s.id, name: s.name, timeZone: s.current.timeZone },
      now: view(s).now,
    });
  };

  return [
    ["GET", "/api/v1/on-call/contacts", () => ok(deps.contacts())],
    [
      "GET",
      "/api/v1/on-call/schedules",
      () => {
        // The seeded projects start with a schedule, so that the dashboard shows one.
        if (selected.size === 0)
          deps.projectIds().forEach((p, i) => selected.set(p, i % 2 ? office.id : operations.id));
        return ok({ items: schedules.map(view) });
      },
    ],
    [
      "GET",
      "/api/v1/on-call/schedules/:id",
      ({ params }) => {
        const s = find(params.id);
        return s ? ok(view(s)) : notFound;
      },
    ],
    [
      "POST",
      "/api/v1/on-call/schedules",
      ({ body }) => {
        const input = body as unknown as S["OnCallScheduleCreate"];
        return ok(view(add(input.name, input.rotation.timeZone, input.rotation.shifts)), 201);
      },
    ],
    [
      "PATCH",
      "/api/v1/on-call/schedules/:id",
      ({ params, body }) => {
        const s = find(params.id);
        const input = body as S["OnCallScheduleUpdate"];
        if (!s) return notFound;
        if (input.name) s.name = input.name;
        if (input.main) schedules.forEach((x) => (x.main = false));
        if (input.main !== undefined) s.main = input.main;
        if (input.automaticPage) s.automaticPage = input.automaticPage;
        if (input.rotation) {
          const { startsAt = at(6), ...settings } = input.rotation;
          const next = { ...settings, startsAt, gaps: [] };
          const now = Date.parse(startsAt) <= Date.now();
          s.planned = now ? null : next;
          if (now) s.current = next;
        }
        return ok(view(s));
      },
    ],
    [
      "DELETE",
      "/api/v1/on-call/schedules/:id",
      ({ params }) => {
        schedules.splice(
          schedules.findIndex((s) => s.id === params.id),
          1,
        );
        return { status: 204 };
      },
    ],
    [
      "POST",
      "/api/v1/on-call/schedules/:id/overrides",
      ({ params, body }) => {
        const s = find(params.id);
        const input = body as unknown as S["OnCallOverrideCreate"];
        if (!s) return notFound;
        if (s.overrides.some((o) => o.startsAt < input.endsAt && o.endsAt > input.startsAt))
          return ok(
            {
              type: "urn:proreta:problem:validation",
              title: "Validation failed",
              status: 422,
              fieldErrors: [
                { field: "startsAt", message: "overlaps another override of this schedule" },
              ],
            },
            422,
          );
        s.overrides = [...s.overrides, { id: `ov-${++seq}`, ...input }].sort((a, b) =>
          a.startsAt.localeCompare(b.startsAt),
        );
        return ok(view(s), 201);
      },
    ],
    [
      "DELETE",
      "/api/v1/on-call/schedules/:id/overrides/:overrideId",
      ({ params }) => {
        const s = find(params.id);
        if (!s) return notFound;
        s.overrides = s.overrides.filter((o) => o.id !== params.overrideId);
        return { status: 204 };
      },
    ],
    ["GET", "/api/v1/projects/:id/on-call", ({ params }) => forProject(params.id!)],
    [
      "PUT",
      "/api/v1/projects/:id/on-call",
      ({ params, body }) => {
        if (typeof body.scheduleId === "string") selected.set(params.id!, body.scheduleId);
        else selected.delete(params.id!);
        return forProject(params.id!);
      },
    ],
  ];
}
