# On-call schedule

An on-call schedule says who is on call at each moment. It belongs to the organization, and each project selects one schedule or none. Proreta calculates the person from the schedule each time it is asked. No job switches the shifts.

With the [Telegram bot](runbooks/telegram-bot.md) of the installation, `/oncall` shows who is on call and `/page` sends that person a message. The page of a schedule and its form show who connected Telegram, and warn about the people that a page cannot reach. In the API this is `listOnCallContacts`. Proreta can also page the person by itself [when a monitor goes down](#when-a-monitor-goes-down). It does not call by phone.

## Where to find it
- **Settings → On-call schedules** lists the schedules. Open one to see its shifts, the times without a shift, a planned change and the overrides.
- **Projects → People** of a project has the choice of its schedule.
- **Monitors** shows who is on call now, for the projects that have a schedule.

The pages show times in the time zone of the schedule, not of the reader.

The API is the tag `on-call` in [`api/openapi.yaml`](../api/openapi.yaml). Its operations are [experimental](api.md#experimental-operations): they can change in any release. The field names below are those of the API.

## Shifts
A schedule has a time zone and 1 to 10 shifts. Each shift has:

| Field | Meaning |
|---|---|
| `name` | For example `Day` or `Night` |
| `start`, `end` | Local time, `HH:MM`. If `end` is not later than `start`, the shift ends on the next day. Equal times make a shift of 24 hours |
| `days` | The days of the week on which the shift **starts**, 1 (Monday) to 7 (Sunday) |
| `userIds` | The people, in order, 1 to 50. After the last person the list starts again |
| `turnDays` | How many days one person keeps the shift, 1 to 365: `1` for daily turns, `7` for weekly turns |
| `firstDay` | The date on which the first person starts. The shift does not exist before this date |

A person starts to be on call at `start` and stops at `end`. At the moment of a handover only the new person is on call.

Turns count calendar days, not the days in `days`. With `turnDays: 1` and shifts from Monday to Friday, Saturday and Sunday also use up a turn. If one person must keep the shift for a full week, set `turnDays` to 7 and `firstDay` to a Monday.

Two shifts of one schedule must not overlap. Times without a shift are allowed: nobody is on call then, and `gaps` lists these times for the next two weeks.

**Example.** Two people share the days and three share the nights, a week each:

```json
{
  "name": "Operations",
  "rotation": {
    "timeZone": "Europe/Kyiv",
    "shifts": [
      { "name": "Day", "start": "09:00", "end": "21:00", "days": [1, 2, 3, 4, 5, 6, 7],
        "userIds": ["<anna>", "<bohdan>"], "turnDays": 7, "firstDay": "2027-01-04" },
      { "name": "Night", "start": "21:00", "end": "09:00", "days": [1, 2, 3, 4, 5, 6, 7],
        "userIds": ["<olena>", "<petro>", "<iryna>"], "turnDays": 7, "firstDay": "2027-01-04" }
    ]
  }
}
```

### When the clock changes
Shifts follow the local time, so a night shift is one hour shorter or longer on these dates. If a shift starts or ends at a time that the clock skips, the handover is at the moment of the change. If the time occurs twice, the handover is at the first one.

## Overrides
An override puts one person on call from `startsAt` to `endsAt`, whatever the shifts say. Use it for a swap, a holiday or a gap. When it ends, the shifts apply again and the turns have not moved. Overrides of one schedule must not overlap. A schedule can have 100 overrides that have not ended.

## Change a schedule
A change of the shifts does not take the running shift from the person who has it. Without `startsAt` the change starts when the running shift ends, or at once if nobody has a shift. With `startsAt` it starts exactly then, also in the middle of a shift. A schedule has one planned change at most: a new change replaces it. `planned` shows the change until it starts. To cancel a planned change, use the button on the page of the schedule, or send the current shifts again with `startsAt` set to now. If a person in them is no longer available, replace that person first.

## Who is on call
`GET /api/v1/projects/{projectId}/on-call` returns the schedule of the project and `now`: the person, the shift and `until`, the moment at which the person changes. If `now.person` is `null`, nobody is on call, and `until` is when somebody will be. `until` is `null` if nothing changes within a year.

## When a monitor goes down
Proreta can send the person on call the same message as `/page`, without a command. This is off for a new schedule and after an upgrade. It needs the Telegram bot, a linked account of the person, and incident management in the plan.

The settings are on the page of a schedule, under **When a monitor goes down**:

| Setting | API field | Meaning |
|---|---|---|
| Main schedule | `main` | Its person on call is paged for the monitors of all projects. An organization has one main schedule at most. A new one takes the place of the old one |
| Page the person on call | `automaticPage.enabled` | Turns the page on or off |
| Wait first | `automaticPage.delayMinutes` | 0 to 1440 minutes. Nobody is paged if the monitor recovers or somebody acknowledges the incident in this time |

- **With a main schedule**, only its settings count. If its page is off, nobody is paged for any project.
- **Without a main schedule**, the schedule of the project counts. A project without a schedule pages nobody.

To leave one monitor out, turn off **Page the person on call** in its form (`pageOnCall`). A monitor that opens no incidents or sends no alerts pages nobody either.

The person must be able to acknowledge the incidents. For the main schedule choose people with the member role or higher in the organization: a viewer cannot acknowledge, and a person with a role in one project cannot acknowledge the incidents of the others.

Proreta sends up to three messages, two minutes apart, until the person acknowledges. A schedule has one running page: monitors that fail meanwhile join its list, and it also takes the monitors whose wait has not ended. The timeline of each incident shows who was paged and how the page ended. **If nobody answers, or nobody is on call, only the timeline shows it.** Proreta does not page a next person.

A change of the settings of a schedule applies to the next monitor that goes down. **A page that already waits is still sent** after you turn the page off or choose another main schedule. The switch of a monitor applies at once.

## When a person leaves
A person who leaves the organization, or whose account is disabled or deleted, stays in the list, so the turns of the others do not move. The answers show this person with `available: false`. Nobody replaces the person automatically. Add an override for the running shift, then change the list. You cannot save new shifts or an override with a person who is not available.

## Who can do what
Owners and maintainers of the organization create, change and delete schedules and overrides. Every role in the organization can read them. To select the schedule of a project, a person needs the maintainer role or higher in the project and a role in the organization. A person with a role only in a project can also be on call. Proreta does not check that the person can open every project that uses the schedule. Everybody who sees the project sees who is on call, also a person with a role only in this project. API tokens cannot use these operations. The full table is in [Roles and permissions](roles.md).

A schedule that a project uses cannot be deleted: first select another schedule, or none, for the project. The main schedule cannot be deleted either. An organization can have 50 schedules. Each change is in the audit log.
