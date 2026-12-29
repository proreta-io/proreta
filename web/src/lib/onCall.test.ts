import type { OnCallSchedule } from "../api/endpoints";
import {
  daysText,
  emptyOnCallForm,
  formatInZone,
  fromZoneInput,
  hoursText,
  mondayOf,
  nextShift,
  timeZones,
  toOnCallUpdate,
  toZoneInput,
  turnText,
  validateOnCall,
  valuesFromSchedule,
} from "./onCall";

const NOW = Date.parse("2026-12-23T22:30:00Z"); // 00:30 on Thursday in Kyiv

it("describes a shift", () => {
  expect(daysText([5, 1, 2, 3, 4])).toBe("Mon–Fri");
  expect(daysText([1, 2, 3, 4, 5, 6, 7])).toBe("Every day");
  expect(daysText([6, 7])).toBe("Sat, Sun");
  expect(daysText([1, 3, 4])).toBe("Mon, Wed, Thu");
  expect(hoursText({ start: "09:00", end: "21:00" })).toBe("09:00–21:00");
  expect(hoursText({ start: "09:00", end: "09:00" })).toBe("09:00–09:00 the next day");
  expect(turnText({ turnDays: 1, firstDay: "2026-01-05" })).toBe("1 day each, from Jan 5, 2026");
});

it("shows moments in the zone of the schedule, not of the reader", () => {
  expect(formatInZone("2026-12-24T07:00:00Z", "Europe/Kyiv", NOW)).toBe("Thu, Dec 24, 09:00");
  // The year turns in the zone of the schedule.
  expect(formatInZone("2026-12-31T22:30:00Z", "Europe/Kyiv", NOW)).toBe("Fri, Jan 1, 2027, 00:30");
  expect(formatInZone("2026-12-24T07:00:00Z", "Mars/Olympus", NOW)).toBe("Thu, Dec 24, 07:00");
});

describe("a time typed in the zone of the schedule", () => {
  it("becomes the right moment and back", () => {
    for (const [value, zone, iso] of [
      ["2026-12-24T09:00", "Europe/Kyiv", "2026-12-24T07:00:00.000Z"],
      ["2026-07-01T09:00", "America/New_York", "2026-07-01T13:00:00.000Z"],
      ["2026-07-01T09:00", "Asia/Kolkata", "2026-07-01T03:30:00.000Z"],
      ["2026-07-01T09:00", "Pacific/Kiritimati", "2026-06-30T19:00:00.000Z"],
    ] as const) {
      expect(fromZoneInput(value, zone)).toBe(iso);
      expect(toZoneInput(iso, zone)).toBe(value);
    }
  });

  it("is the first one when it occurs twice and none when the clock skips it", () => {
    expect(fromZoneInput("2026-10-25T03:30", "Europe/Kyiv")).toBe("2026-10-25T00:30:00.000Z");
    expect(fromZoneInput("2026-03-29T03:30", "Europe/Kyiv")).toBeNull();
    expect(fromZoneInput("2026-03-29T02:59", "Europe/Kyiv")).toBe("2026-03-29T00:59:00.000Z");
    expect(fromZoneInput("2026-03-29T04:00", "Europe/Kyiv")).toBe("2026-03-29T01:00:00.000Z");
    expect(fromZoneInput("", "Europe/Kyiv")).toBeNull();
  });
});

it("starts the week in the zone of the schedule", () => {
  // Sunday evening in UTC is Monday in Kyiv.
  const sunday = Date.parse("2026-12-20T22:30:00Z");
  expect(mondayOf(sunday, "UTC")).toBe("2026-12-14");
  expect(mondayOf(sunday, "Europe/Kyiv")).toBe("2026-12-21");
});

it("offers UTC and a stored zone the browser does not list", () => {
  expect(timeZones("US/Eastern")).toEqual(expect.arrayContaining(["UTC", "US/Eastern"]));
});

const schedule: OnCallSchedule = {
  id: "s1",
  name: "Operations",
  main: false,
  automaticPage: { enabled: false, delayMinutes: 5 },
  current: {
    timeZone: "Europe/Kyiv",
    startsAt: "2026-12-01T00:00:00Z",
    gaps: [],
    shifts: [
      {
        name: "Day",
        start: "09:00",
        end: "21:00",
        days: [1, 2, 3, 4, 5],
        userIds: ["a", "b"],
        turnDays: 7,
        firstDay: "2026-01-05",
      },
    ],
  },
  planned: null,
  overrides: [],
  projectIds: [],
  people: [],
  now: { person: null, shift: null, override: false, until: null },
};

describe("form", () => {
  it("accepts a stored schedule and names every missing field", () => {
    expect(validateOnCall(valuesFromSchedule(schedule))).toEqual({});
    const empty = emptyOnCallForm(NOW, "Europe/Kyiv");
    expect(empty.shifts[0]!.firstDay).toBe("2026-12-21");
    const bad = {
      ...empty,
      when: "chosen" as const,
      shifts: [
        {
          ...empty.shifts[0]!,
          name: " ",
          start: "",
          end: "",
          days: [],
          turnDays: "1.5",
          firstDay: "",
        },
      ],
    };
    expect(Object.keys(validateOnCall(bad)).sort()).toEqual([
      "name",
      "rotation.shifts.0.days",
      "rotation.shifts.0.end",
      "rotation.shifts.0.firstDay",
      "rotation.shifts.0.name",
      "rotation.shifts.0.start",
      "rotation.shifts.0.turnDays",
      "rotation.shifts.0.userIds",
      "rotation.startsAt",
    ]);
  });

  it("adds a night after a day", () => {
    const { shifts } = valuesFromSchedule(schedule);
    expect(nextShift(shifts)).toMatchObject({ key: 1, start: "21:00", end: "09:00", userIds: [] });
  });

  it("sends only what changed", () => {
    const initial = valuesFromSchedule(schedule);
    expect(toOnCallUpdate(initial, initial)).toEqual({});
    expect(toOnCallUpdate(initial, { ...initial, name: "Ops " })).toEqual({ name: "Ops" });
    const swapped = {
      ...initial,
      shifts: [{ ...initial.shifts[0]!, userIds: ["b", "a"] }],
    };
    expect(toOnCallUpdate(initial, swapped)).toEqual({
      rotation: {
        timeZone: "Europe/Kyiv",
        shifts: [{ ...schedule.current.shifts[0], userIds: ["b", "a"] }],
      },
    });
    expect(
      toOnCallUpdate(initial, { ...swapped, when: "chosen", startsAt: "2027-01-04T09:00" }).rotation
        ?.startsAt,
    ).toBe("2027-01-04T07:00:00.000Z");
  });

  it("edits the planned change and moves only its start when asked", () => {
    const planned = { ...schedule.current, startsAt: "2027-01-04T07:00:00Z" };
    const initial = valuesFromSchedule({ ...schedule, planned });
    expect(initial).toMatchObject({ when: "chosen", startsAt: "2027-01-04T09:00" });
    expect(toOnCallUpdate(initial, { ...initial, name: "Ops" })).toEqual({ name: "Ops" });
    expect(toOnCallUpdate(initial, { ...initial, when: "shift" })).toHaveProperty("rotation");
  });
});
