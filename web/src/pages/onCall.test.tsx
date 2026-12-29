import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { MembershipRole, OnCallSchedule, Project } from "../api/endpoints";
import { json, mockApi, problem, renderApp, session } from "../test/utils";

const web: Project = {
  id: "w",
  name: "Web",
  slug: "web",
  isDefault: false,
  allMembers: false,
  role: "owner",
  monitorCount: 0,
  channelCount: 0,
  createdAt: "2026-11-01T00:00:00Z",
  updatedAt: "2026-11-01T00:00:00Z",
};
const api: Project = { ...web, id: "a", name: "Api", slug: "api" };

const anna = { userId: "ua", displayName: "Anna", available: true };
const olena = { userId: "uo", displayName: "Olena", available: false };

/** A January of a later year, also on 31 December in Kyiv, so that the year is always in the text. */
const YEAR = new Date().getUTCFullYear() + 2;

const schedule: OnCallSchedule = {
  id: "s1",
  name: "Operations",
  main: false,
  automaticPage: { enabled: false, delayMinutes: 5 },
  current: {
    timeZone: "Europe/Kyiv",
    startsAt: "2026-01-05T00:00:00Z",
    gaps: [{ from: `${YEAR}-01-05T19:00:00Z`, to: `${YEAR}-01-06T07:00:00Z` }],
    shifts: [
      {
        name: "Day",
        start: "09:00",
        end: "21:00",
        days: [1, 2, 3, 4, 5],
        userIds: ["ua", "uo"],
        turnDays: 7,
        firstDay: "2026-01-05",
      },
    ],
  },
  planned: null,
  overrides: [],
  projectIds: ["w"],
  people: [anna, olena],
  now: { person: anna, shift: "Day", override: false, until: `${YEAR}-01-05T07:00:00Z` },
};

const planned = {
  ...schedule.current,
  startsAt: `${YEAR}-01-12T07:00:00Z`,
  shifts: [{ ...schedule.current.shifts[0]!, name: "New day", userIds: ["ub"] }],
};

const member = (userId: string, login: string, displayName: string) => ({
  userId,
  login,
  displayName,
  role: "member",
  joinedAt: "2026-11-01T00:00:00Z",
  isPlatformAdmin: false,
  isSystemAdmin: false,
});

const as = (role: MembershipRole | null, projects: Project[] = [web, api]) => ({
  "GET /api/v1/auth/me": () => json({ ...session, role }),
  "GET /api/v1/projects": () => json({ items: projects }),
  "GET /api/v1/members": () =>
    json({
      items: [
        member("ua", "anna@example.com", "Anna"),
        member("ub", "bohdan@example.com", "Bohdan"),
      ],
      nextCursor: null,
    }),
  "GET /api/v1/monitors": () =>
    json({ items: [], summary: { up: 0, down: 0, paused: 0, unknown: 0 }, nextCursor: null }),
});
const withSchedule = (s: OnCallSchedule = schedule) => ({
  "GET /api/v1/on-call/schedules": () => json({ items: [s] }),
  "GET /api/v1/on-call/schedules/s1": () => json(s),
});

const requests = (mock: ReturnType<typeof mockApi>, method: string, path: string) =>
  mock.mock.calls
    .map(([r]) => r as Request)
    .filter((r) => r.method === method && new URL(r.url).pathname === path);
const lastBody = async (mock: ReturnType<typeof mockApi>, method: string, path: string) =>
  (await requests(mock, method, path).at(-1)!.clone().json()) as unknown;

const UNTIL = new RegExp(`until \\w{3}, Jan 5, ${YEAR}, 09:00 Europe/Kyiv`);
const S1 = "/api/v1/on-call/schedules/s1";

afterEach(() => localStorage.clear());

describe("on call now on the dashboard", () => {
  it("names the person, the end in the zone of the schedule and the projects", async () => {
    mockApi({ ...as("viewer"), ...withSchedule() });
    renderApp("/");
    const block = await screen.findByRole("region", { name: "On call now" });
    expect(block).toHaveTextContent(UNTIL);
    expect(within(block).getByText("Anna")).toBeInTheDocument();
    expect(block).toHaveTextContent("Operations · Web");
    expect(within(block).getByRole("link", { name: "Operations" })).toHaveAttribute(
      "href",
      "/on-call/s1",
    );
  });

  it("says that nobody is on call and marks a person who is not available", async () => {
    const until = schedule.now.until;
    mockApi({
      ...as("viewer"),
      "GET /api/v1/on-call/schedules": () =>
        json({
          items: [
            { ...schedule, now: { person: null, shift: null, override: false, until } },
            {
              ...schedule,
              id: "s2",
              name: "Second",
              projectIds: ["a"],
              now: { person: olena, shift: null, override: true, until: null },
            },
          ],
        }),
    });
    renderApp("/");
    const [first, second] = within(
      await screen.findByRole("region", { name: "On call now" }),
    ).getAllByRole("listitem");
    expect(first).toHaveTextContent("Nobody is on call until");
    expect(second).toHaveTextContent("Olena · override");
    expect(second).toHaveTextContent("Not available");
  });

  it("shows no block when no project on screen has a schedule", async () => {
    localStorage.setItem("proreta-project:u1:t1", "a");
    const mock = mockApi({ ...as("owner"), ...withSchedule() });
    renderApp("/");
    await waitFor(() =>
      expect(requests(mock, "GET", "/api/v1/on-call/schedules")).not.toHaveLength(0),
    );
    await screen.findByText("Project Api");
    expect(screen.queryByText("On call now")).not.toBeInTheDocument();
  });

  it("asks per project for a person with project roles only and links nowhere", async () => {
    const mock = mockApi({
      ...as(null, [
        { ...web, role: "viewer" },
        { ...api, role: "viewer" },
      ]),
      "GET /api/v1/projects/w/on-call": () =>
        json({
          schedule: { id: "s1", name: "Operations", timeZone: "Europe/Kyiv" },
          now: schedule.now,
        }),
    });
    renderApp("/");
    const block = await screen.findByRole("region", { name: "On call now" });
    expect(block).toHaveTextContent(UNTIL);
    expect(within(block).queryByRole("link")).not.toBeInTheDocument();
    expect(requests(mock, "GET", "/api/v1/on-call/schedules")).toHaveLength(0);
  });

  it("keeps the monitors when it fails", async () => {
    mockApi({
      ...as("owner"),
      "GET /api/v1/on-call/schedules": () => problem(500, "x"),
    });
    renderApp("/");
    expect(await screen.findByText("Cannot load who is on call")).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Monitors" })).toBeInTheDocument();
    expect(screen.queryByText("Cannot load monitors")).not.toBeInTheDocument();
  });
});

it("goes from a project to the dashboard with a project role only", async () => {
  mockApi({
    ...as(null, [{ ...web, role: "viewer" }]),
    "GET /api/v1/projects/w/members": () => json({ items: [] }),
    "GET /api/v1/projects/w/on-call": () =>
      json({
        schedule: { id: "s1", name: "Operations", timeZone: "Europe/Kyiv" },
        now: schedule.now,
      }),
  });
  renderApp("/projects?project=w");
  await screen.findByRole("region", { name: "On-call schedule of Web" });
  await userEvent.click(screen.getByRole("link", { name: "Monitors" }));
  expect(await screen.findByRole("region", { name: "On call now" })).toHaveTextContent("Anna");
});

it("says when the shown data is from before a failed refresh", async () => {
  let fail = false;
  mockApi({
    ...as("owner"),
    "GET /api/v1/on-call/schedules": () => (fail ? problem(500, "x") : json({ items: [schedule] })),
  });
  const { queryClient } = renderApp("/");
  await screen.findByRole("region", { name: "On call now" });
  fail = true;
  await queryClient.invalidateQueries({ queryKey: ["on-call"] });
  expect(await screen.findByText(/This may be out of date/)).toBeInTheDocument();
  expect(screen.getByText("Anna")).toBeInTheDocument();
});

describe("schedule page", () => {
  it("shows a viewer everything and no way to change it", async () => {
    mockApi({
      ...as("viewer"),
      ...withSchedule({
        ...schedule,
        planned: { ...schedule.current, startsAt: `${YEAR}-01-12T07:00:00Z`, gaps: [] },
        overrides: [
          {
            id: "o1",
            userId: "ua",
            startsAt: `${YEAR}-01-07T07:00:00Z`,
            endsAt: `${YEAR}-01-07T19:00:00Z`,
          },
        ],
      }),
    });
    renderApp("/on-call/s1");
    expect(await screen.findByRole("heading", { name: "Operations" })).toBeInTheDocument();
    expect(screen.getByText("All times on this page are in Europe/Kyiv.")).toBeInTheDocument();
    expect(screen.getByText(/Olena\. A person who left/)).toBeInTheDocument();
    expect(screen.getByRole("region", { name: "Shifts" })).toHaveTextContent(
      new RegExp(`Jan 5, ${YEAR}, 21:00 – \\w{3}, Jan 6, ${YEAR}, 09:00`),
    );
    expect(screen.getByRole("region", { name: "Planned change" })).toHaveTextContent(
      `Jan 12, ${YEAR}, 09:00`,
    );
    expect(screen.getByRole("region", { name: "Overrides" })).toHaveTextContent(
      `Jan 7, ${YEAR}, 09:00`,
    );
    expect(await screen.findByRole("link", { name: "Web" })).toBeInTheDocument();
    for (const name of [/Edit/, /Remove/, /Add override/, /Cancel the planned/, /Delete/]) {
      expect(screen.queryByRole("button", { name })).not.toBeInTheDocument();
      expect(screen.queryByRole("link", { name })).not.toBeInTheDocument();
    }
  });

  it("is not found for a person with project roles only", async () => {
    mockApi({ ...as(null), ...withSchedule() });
    renderApp("/on-call/s1");
    expect(await screen.findByText(/not found/i)).toBeInTheDocument();
  });

  it("adds an override in the zone of the schedule and shows the answer of the server", async () => {
    let answer = () =>
      problem(422, "Not valid", {
        fieldErrors: [{ field: "startsAt", message: "overlaps another override of this schedule" }],
      });
    const mock = mockApi({
      ...as("maintainer"),
      ...withSchedule(),
      [`POST ${S1}/overrides`]: () => answer(),
    });
    renderApp("/on-call/s1");
    const form = await screen.findByRole("form", { name: "Add an override" });
    await userEvent.click(within(form).getByRole("button", { name: "Add override" }));
    expect(within(form).getByText("Choose a person.")).toBeInTheDocument();
    await within(form).findByRole("option", { name: "Bohdan (bohdan@example.com)" });
    await userEvent.selectOptions(within(form).getByLabelText("Person"), "ub");
    const from = within(form).getByLabelText("From");
    await userEvent.clear(from);
    await userEvent.type(from, "2027-07-01T09:00");
    const to = within(form).getByLabelText("To");
    await userEvent.type(to, "2027-07-01T09:00");
    await userEvent.click(within(form).getByRole("button", { name: "Add override" }));
    expect(within(form).getByText("The end must be after the start.")).toBeInTheDocument();
    expect(to).toHaveFocus();
    expect(requests(mock, "POST", `${S1}/overrides`)).toHaveLength(0);
    await userEvent.clear(to);
    await userEvent.type(to, "2027-07-01T21:00");
    await userEvent.click(within(form).getByRole("button", { name: "Add override" }));
    expect(await within(form).findByText(/overlaps another override/)).toBeInTheDocument();
    expect(await lastBody(mock, "POST", `${S1}/overrides`)).toEqual({
      userId: "ub",
      startsAt: "2027-07-01T06:00:00.000Z",
      endsAt: "2027-07-01T18:00:00.000Z",
    });
    answer = () => json(schedule, 201);
    const reads = requests(mock, "GET", S1).length;
    await userEvent.click(within(form).getByRole("button", { name: "Add override" }));
    expect(await screen.findByText("Override added")).toBeInTheDocument();
    await waitFor(() => expect(requests(mock, "GET", S1).length).toBeGreaterThan(reads));
  });

  it("removes an override after a confirmation", async () => {
    const mock = mockApi({
      ...as("owner"),
      ...withSchedule({
        ...schedule,
        overrides: [
          {
            id: "o1",
            userId: "ua",
            startsAt: "2026-01-07T07:00:00Z",
            endsAt: `${YEAR}-01-07T19:00:00Z`,
          },
        ],
      }),
      [`DELETE ${S1}/overrides/o1`]: () => new Response(null, { status: 204 }),
    });
    renderApp("/on-call/s1");
    await userEvent.click(
      await screen.findByRole("button", { name: /Remove the override of Anna/ }),
    );
    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent("It is running now");
    expect(requests(mock, "DELETE", `${S1}/overrides/o1`)).toHaveLength(0);
    await userEvent.click(within(dialog).getByRole("button", { name: "Remove override" }));
    expect(await screen.findByText("Override removed")).toBeInTheDocument();
  });

  it("deletes only a schedule that no project uses", async () => {
    let current = schedule;
    const mock = mockApi({
      ...as("owner"),
      "GET /api/v1/on-call/schedules": () => json({ items: [] }),
      [`GET ${S1}`]: () => json(current),
      [`DELETE ${S1}`]: () => new Response(null, { status: 204 }),
    });
    const view = renderApp("/on-call/s1");
    expect(await screen.findByRole("button", { name: "Delete schedule" })).toBeDisabled();
    view.unmount();
    current = { ...schedule, projectIds: [] };
    renderApp("/on-call/s1");
    await userEvent.click(await screen.findByRole("button", { name: "Delete schedule" }));
    await userEvent.click(
      within(screen.getByRole("dialog")).getByRole("button", { name: "Delete schedule" }),
    );
    expect(await screen.findByText("No on-call schedules.")).toBeInTheDocument();
    expect(requests(mock, "DELETE", S1)).toHaveLength(1);
  });

  it("cancels a planned change by sending the current shifts from now", async () => {
    const mock = mockApi({
      ...as("owner"),
      ...withSchedule({ ...schedule, planned }),
      [`PATCH ${S1}`]: () => json(schedule),
    });
    renderApp("/on-call/s1");
    await userEvent.click(await screen.findByRole("button", { name: "Cancel the planned change" }));
    await userEvent.click(
      within(screen.getByRole("dialog")).getByRole("button", { name: "Cancel the change" }),
    );
    expect(await screen.findByText("Planned change cancelled")).toBeInTheDocument();
    const { rotation } = (await lastBody(mock, "PATCH", S1)) as {
      rotation: { shifts: unknown; startsAt: string };
    };
    expect(rotation.shifts).toEqual(schedule.current.shifts);
    expect(Math.abs(Date.parse(rotation.startsAt) - Date.now())).toBeLessThan(10_000);
  });
});

describe("schedule form", () => {
  it("creates a day and a night shift with people in order", async () => {
    const mock = mockApi({
      ...as("maintainer"),
      ...withSchedule(),
      "POST /api/v1/on-call/schedules": () => json(schedule, 201),
    });
    renderApp("/on-call/new");
    await userEvent.click(await screen.findByRole("button", { name: "Create schedule" }));
    expect(screen.getByText("Add at least one person.")).toBeInTheDocument();
    expect(screen.getByLabelText("Name")).toHaveFocus();
    expect(requests(mock, "POST", "/api/v1/on-call/schedules")).toHaveLength(0);

    await userEvent.type(screen.getByLabelText("Name"), "Operations");
    await userEvent.selectOptions(screen.getByLabelText("Time zone"), "Europe/London");
    const first = screen.getByRole("group", { name: "Shift 1" });
    await userEvent.clear(within(first).getByLabelText("End"));
    await userEvent.type(within(first).getByLabelText("End"), "21:00");
    const add = within(first).getByLabelText(/Add a person/);
    await within(add).findByRole("option", { name: /Bohdan/ });
    await userEvent.selectOptions(add, "ua");
    await userEvent.selectOptions(add, "ub");
    await userEvent.click(within(first).getByRole("button", { name: /Move Bohdan up/ }));
    expect(within(first).getByRole("button", { name: /Move Bohdan up/ })).toHaveFocus();

    await userEvent.click(screen.getByRole("button", { name: "Add a shift" }));
    const second = screen.getByRole("group", { name: "Shift 2" });
    await userEvent.type(within(second).getByLabelText("Shift name"), "Night");
    await userEvent.click(within(second).getByRole("checkbox", { name: "Sun" }));
    await userEvent.selectOptions(within(second).getByLabelText(/Add a person/), "ua");
    await userEvent.click(screen.getByRole("button", { name: "Create schedule" }));

    expect(await screen.findByText("Schedule Operations created")).toBeInTheDocument();
    expect(await lastBody(mock, "POST", "/api/v1/on-call/schedules")).toMatchObject({
      name: "Operations",
      rotation: {
        timeZone: "Europe/London",
        shifts: [
          { name: "All day", start: "09:00", end: "21:00", userIds: ["ub", "ua"], turnDays: 7 },
          {
            name: "Night",
            start: "21:00",
            end: "09:00",
            days: [1, 2, 3, 4, 5, 6],
            userIds: ["ua"],
          },
        ],
      },
    });
  });

  it("renames without planning a change of the shifts", async () => {
    const mock = mockApi({
      ...as("owner"),
      ...withSchedule(),
      [`PATCH ${S1}`]: () => json({ ...schedule, name: "Ops" }),
    });
    renderApp("/on-call/s1/edit");
    const name = await screen.findByLabelText("Name");
    await userEvent.clear(name);
    await userEvent.type(name, "Ops");
    await userEvent.click(screen.getByRole("button", { name: "Save schedule" }));
    expect(await screen.findByText("Schedule saved")).toBeInTheDocument();
    expect(await lastBody(mock, "PATCH", S1)).toEqual({ name: "Ops" });
  });

  it("does not undo a change of the shifts that a colleague saved", async () => {
    let stored: OnCallSchedule = schedule;
    const mock = mockApi({
      ...as("owner"),
      ...withSchedule(),
      [`GET ${S1}`]: () => json(stored),
      [`PATCH ${S1}`]: () => json(schedule),
    });
    renderApp("/on-call/s1/edit");
    await userEvent.type(await screen.findByLabelText("Shift name"), " 2");
    stored = { ...schedule, planned };
    await userEvent.click(screen.getByRole("button", { name: "Save schedule" }));
    expect(await screen.findByText(/The shifts changed since you opened/)).toBeInTheDocument();
    expect(requests(mock, "PATCH", S1)).toHaveLength(0);
  });

  it("puts the errors of the server next to the person and keeps an overlap in view", async () => {
    let fieldErrors = [
      {
        field: "rotation.shifts.0.userIds.1",
        message: "is not an active member of the organization",
      },
    ];
    mockApi({
      ...as("owner"),
      ...withSchedule(),
      [`PATCH ${S1}`]: () => problem(422, "Not valid", { fieldErrors }),
    });
    renderApp("/on-call/s1/edit");
    const turn = await screen.findByLabelText("Turn length");
    await userEvent.clear(turn);
    await userEvent.type(turn, "1");
    await userEvent.click(screen.getByRole("button", { name: "Save schedule" }));
    expect(
      await screen.findByText("Olena is not an active member of the organization"),
    ).toBeInTheDocument();
    const remove = screen.getByRole("button", { name: /Remove Olena/ });
    expect(remove).toHaveFocus();
    expect(remove).toHaveAccessibleDescription("Olena is not an active member of the organization");
    expect(screen.getByText("Not available")).toBeInTheDocument();
    // The message goes with the person, not to whoever takes the position.
    await userEvent.click(screen.getByRole("button", { name: /Move Olena up/ }));
    expect(screen.queryByText(/is not an active member/)).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: /Remove Olena/ }));
    await waitFor(() => expect(screen.getByLabelText(/Add a person/)).toHaveFocus());
    fieldErrors = [{ field: "rotation.shifts", message: "shifts 1 and 2 overlap" }];
    await userEvent.click(screen.getByRole("button", { name: "Save schedule" }));
    expect(await screen.findByText("shifts 1 and 2 overlap")).toBeInTheDocument();
  });

  it("edits a planned change and keeps its moment in another time zone", async () => {
    const mock = mockApi({
      ...as("owner"),
      ...withSchedule({ ...schedule, people: [anna, olena], planned }),
      [`PATCH ${S1}`]: () => json({ ...schedule, planned }),
    });
    renderApp("/on-call/s1/edit");
    expect(await screen.findByText("A change is already planned.")).toBeInTheDocument();
    expect(screen.getByLabelText("Shift name")).toHaveValue("New day");
    await userEvent.selectOptions(screen.getByLabelText("Time zone"), "America/New_York");
    expect(screen.getByLabelText("Start of the change")).toHaveValue(`${YEAR}-01-12T02:00`);
    await userEvent.click(screen.getByRole("button", { name: "Save schedule" }));
    expect(await screen.findByText(/The new shifts start on/)).toBeInTheDocument();
    expect(await lastBody(mock, "PATCH", S1)).toMatchObject({
      rotation: { timeZone: "America/New_York", startsAt: `${YEAR}-01-12T07:00:00.000Z` },
    });
  });

  it("is not found for a member, who may only read", async () => {
    mockApi({ ...as("member"), ...withSchedule() });
    renderApp("/on-call/new");
    expect(await screen.findByText(/not found/i)).toBeInTheDocument();
  });
});

describe("schedule of a project", () => {
  const members = { "GET /api/v1/projects/w/members": () => json({ items: [] }) };

  it("lets a maintainer select a schedule or none", async () => {
    let chosen: string | null = null;
    const mock = mockApi({
      ...as("maintainer", [{ ...web, role: "maintainer" }]),
      ...withSchedule(),
      ...members,
      "GET /api/v1/projects/w/on-call": () =>
        json(
          chosen
            ? {
                schedule: { id: "s1", name: "Operations", timeZone: "Europe/Kyiv" },
                now: schedule.now,
              }
            : { schedule: null, now: null },
        ),
      "PUT /api/v1/projects/w/on-call": async (r) => {
        chosen = ((await r.clone().json()) as { scheduleId: string | null }).scheduleId;
        return json({
          schedule: chosen ? { id: "s1", name: "Operations", timeZone: "Europe/Kyiv" } : null,
          now: chosen ? schedule.now : null,
        });
      },
    });
    renderApp("/projects?project=w");
    const section = await screen.findByRole("region", { name: "On-call schedule of Web" });
    const select = await within(section).findByLabelText("Schedule");
    await userEvent.selectOptions(select, "Operations");
    await waitFor(() => expect(section).toHaveTextContent(UNTIL));
    await userEvent.selectOptions(within(section).getByLabelText("Schedule"), "None");
    await screen.findByText("Web uses no on-call schedule");
    expect(await lastBody(mock, "PUT", "/api/v1/projects/w/on-call")).toEqual({ scheduleId: null });
  });

  it("says why a selection failed and reads the schedules again", async () => {
    let items = [schedule];
    mockApi({
      ...as("owner", [web]),
      ...members,
      "GET /api/v1/on-call/schedules": () => json({ items }),
      "PUT /api/v1/projects/w/on-call": () =>
        problem(422, "Validation failed", {
          fieldErrors: [{ field: "scheduleId", message: "does not exist" }],
        }),
    });
    renderApp("/projects?project=w");
    const select = await screen.findByLabelText("Schedule");
    items = [{ ...schedule, id: "s2", name: "Second" }];
    await userEvent.selectOptions(select, "Operations");
    expect(
      await screen.findByText("Not changed. The schedule does not exist any more."),
    ).toBeInTheDocument();
    expect(await screen.findByRole("option", { name: "Second" })).toBeInTheDocument();
  });

  it("offers a project owner without an organization role no choice", async () => {
    const mock = mockApi({
      ...as(null, [web]),
      ...members,
      "GET /api/v1/projects/w/on-call": () =>
        json({
          schedule: { id: "s1", name: "Operations", timeZone: "Europe/Kyiv" },
          now: schedule.now,
        }),
    });
    renderApp("/projects?project=w");
    const section = await screen.findByRole("region", { name: "On-call schedule of Web" });
    expect(section).toHaveTextContent("Anna");
    expect(within(section).queryByRole("combobox")).not.toBeInTheDocument();
    expect(within(section).queryByRole("link")).not.toBeInTheDocument();
    expect(requests(mock, "GET", "/api/v1/on-call/schedules")).toHaveLength(0);
  });
});

describe("who can be reached", () => {
  const contacts = (telegramUserIds: string[], telegramBot = true) => ({
    "GET /api/v1/on-call/contacts": () => json({ telegramBot, telegramUserIds }),
  });
  const reachable = { ...schedule, people: [anna, { ...olena, available: true }] };

  it("shows who connected Telegram and gives the link for the others", async () => {
    mockApi({ ...as("viewer"), ...withSchedule(reachable), ...contacts(["ua"]) });
    renderApp("/on-call/s1");
    const [first, second] = within(
      await screen.findByRole("list", { name: "People in Day" }),
    ).getAllByRole("listitem");
    expect(await within(first!).findByText("Telegram connected")).toBeInTheDocument();
    expect(within(second!).getByText("No Telegram")).toBeInTheDocument();
    expect(screen.getByText(/^Olena\. The bot cannot write/)).toBeInTheDocument();
    expect(screen.getByLabelText("Link to the profile page")).toHaveValue(
      `${window.location.origin}/profile`,
    );
  });

  it("does not warn twice about a person who is not available", async () => {
    mockApi({ ...as("viewer"), ...withSchedule(), ...contacts(["ua"]) });
    renderApp("/on-call/s1");
    expect(await screen.findByText("Telegram connected")).toBeInTheDocument();
    expect(screen.queryByText("No Telegram")).not.toBeInTheDocument();
    expect(screen.queryByText("A page cannot reach:")).not.toBeInTheDocument();
  });

  it("shows no status without a bot, and says when the check failed", async () => {
    const mock = mockApi({ ...as("viewer"), ...withSchedule(reachable), ...contacts([], false) });
    const { unmount } = renderApp("/on-call/s1");
    await screen.findByRole("list", { name: "People in Day" });
    await waitFor(() => expect(requests(mock, "GET", "/api/v1/on-call/contacts")).toHaveLength(1));
    expect(screen.queryByText(/No Telegram|Telegram connected|cannot reach/)).toBeNull();
    unmount();

    mockApi({
      ...as("viewer"),
      ...withSchedule(reachable),
      "GET /api/v1/on-call/contacts": () => problem(403, "No"),
    });
    renderApp("/on-call/s1");
    expect(await screen.findByText("Cannot check who connected Telegram.")).toBeInTheDocument();
  });

  it("shows it in the form, for the choice and for a person who was just added", async () => {
    mockApi({ ...as("maintainer"), ...withSchedule(reachable), ...contacts(["ua"]) });
    renderApp("/on-call/s1/edit");
    const select = await screen.findByLabelText("Add a person to Day");
    await within(select).findByRole("option", {
      name: "Anna (anna@example.com), Telegram connected",
    });
    await userEvent.selectOptions(select, "ub");
    expect(screen.getByText(/^Olena, Bohdan\. The bot cannot write/)).toBeInTheDocument();
  });
});

describe("when a monitor goes down", () => {
  const second: OnCallSchedule = { ...schedule, id: "s2", name: "Team", projectIds: [] };
  const open = async (role: MembershipRole, s: OnCallSchedule, others: OnCallSchedule[] = []) => {
    const mock = mockApi({
      ...as(role),
      "GET /api/v1/on-call/schedules": () => json({ items: [s, ...others] }),
      "GET /api/v1/on-call/schedules/s1": () => json(s),
      "PATCH /api/v1/on-call/schedules/s1": () => json(s),
    });
    renderApp("/on-call/s1");
    const block = within(await screen.findByRole("region", { name: "When a monitor goes down" }));
    return { mock, block };
  };

  it("turns the page on and makes the schedule the main one", async () => {
    const { mock, block } = await open("maintainer", schedule);
    expect(await block.findByRole("button", { name: "Save" })).toBeDisabled();
    await userEvent.click(block.getByRole("checkbox", { name: /Main schedule/ }));
    await userEvent.click(block.getByRole("checkbox", { name: /Page the person on call/ }));
    const wait = block.getByRole("textbox", { name: /Wait first/ });
    await userEvent.clear(wait);
    await userEvent.type(wait, "1441");
    expect(block.getByText("Enter a number from 0 to 1440.")).toBeInTheDocument();
    await userEvent.click(block.getByRole("button", { name: "Save" }));
    expect(requests(mock, "PATCH", S1)).toHaveLength(0);
    await userEvent.clear(wait);
    await userEvent.type(wait, "0");
    await userEvent.click(block.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(requests(mock, "PATCH", S1)).toHaveLength(1));
    expect(await lastBody(mock, "PATCH", S1)).toEqual({
      main: true,
      automaticPage: { enabled: true, delayMinutes: 0 },
    });
  });

  it("says that another schedule is the main one, and hides the switch without effect", async () => {
    const { block } = await open("owner", schedule, [{ ...second, main: true }]);
    expect(await block.findByRole("link", { name: "Team" })).toHaveAttribute("href", "/on-call/s2");
    expect(block.queryByRole("checkbox", { name: /Page the person/ })).not.toBeInTheDocument();
    await userEvent.click(block.getByRole("checkbox", { name: /Main schedule/ }));
    expect(block.getByRole("checkbox", { name: /Page the person/ })).not.toBeChecked();
  });

  it("shows the setting without a form to a person who cannot change it", async () => {
    const { block } = await open("viewer", {
      ...schedule,
      main: true,
      automaticPage: { enabled: true, delayMinutes: 5 },
    });
    expect(
      block.getByText("The person on call is paged after 5 min, for all projects."),
    ).toBeInTheDocument();
    expect(block.queryByRole("checkbox")).not.toBeInTheDocument();
  });

  it("does not say who decides while the other schedules are unknown", async () => {
    mockApi({
      ...as("owner"),
      "GET /api/v1/on-call/schedules": () => json({ title: "Failed" }, 500),
      "GET /api/v1/on-call/schedules/s1": () => json(schedule),
    });
    renderApp("/on-call/s1");
    const block = within(await screen.findByRole("region", { name: "When a monitor goes down" }));
    expect(await block.findByText("Cannot load the schedules")).toBeInTheDocument();
    expect(block.queryByRole("checkbox")).not.toBeInTheDocument();
  });

  it("does not offer to delete the main schedule", async () => {
    await open("owner", { ...schedule, main: true, projectIds: [] });
    expect(screen.getByRole("button", { name: "Delete schedule" })).toBeDisabled();
  });
});
