# Runbook: incident management

Besides the incidents that failing checks open and close by themselves, Proreta lets people open and run incidents: a title, a severity, a commander, a timeline with public and internal updates, follow-ups, a postmortem, publication on status pages, notifications to Slack and webhook channels, and a restricted kind for security incidents with a findings register and reporting deadlines.

The API operations of this feature (tag `incidents`) are experimental: they may change in any release (see [API compatibility](../api.md)). The web app is the supported way in; the API is described in [api/openapi.yaml](../../api/openapi.yaml).

## Kinds of incident
| Source | Opened by | Status | Notified through |
|---|---|---|---|
| `monitor` | A monitor that keeps failing (see the alert rules of the monitor) | `open`, then `resolved` by recovery | The monitor's channels: `down` and `recovered` |
| `specula` | A Specula executor that went silent | `open`, then `resolved` when it is back | `agent_offline` and `agent_online` |
| `manual` | A person, for anything that checks do not see | `open`, `investigating`, `identified`, `mitigated`, `resolved`, moved by people | The channels of the incident's project that subscribe to `incident_opened`, `incident_updated` and `incident_resolved` |
| `security` | A person; restricted by default | Same as manual | Same as manual, only to channels marked `allowRestricted` while the incident is restricted |

An **automatic** incident (`monitor` or `specula`) keeps its behaviour: its status follows the checks and a person cannot change or resolve it. People can still acknowledge it, set its title, severity and summary, name a commander, add public updates and internal notes, evidence, follow-ups, tags, deadlines and a postmortem. Linking monitors and publishing on a status page are for manual and security incidents only (409 `incident-automatic`). A public update on an automatic incident stays in Proreta: it is not sent to channels and not shown on a status page. Automatic incidents get no number. Manual and security incidents are numbered per project by two counters: tenant-wide incidents are `INC-1`, `INC-2`, ..., restricted ones (a security incident, or one opened with visibility `restricted`) `SEC-1`, `SEC-2`, ..., so a gap in the numbers a person sees never reveals a hidden incident. The API returns `number` and `numberKind` (`incident` or `restricted`); the kind stays when the visibility changes later. Slack and Telegram messages name a restricted incident `SEC-3` and other incidents `#12`.

## Lifecycle of a manual or security incident
Statuses: `open`, `investigating`, `identified`, `mitigated`, `resolved`.

- An incident is created `investigating` unless the request says `open`, `identified` or `mitigated` (never `resolved`), and is acknowledged at once (`acknowledgedAt` is set) unless `startedAt` is in the past: an incident entered afterwards leaves `acknowledgedAt` and `mitigatedAt` empty (or takes the `acknowledgedAt` and `mitigatedAt` of the request, the latter only with the status `mitigated`) instead of showing the moment it was written.
- Any move between the unresolved statuses is allowed, in both directions (an outage can get worse again). Moving to the status it already has is refused (409 `invalid-transition`).
- Leaving `open` records `acknowledgedAt` the first time; reaching `mitigated`, or resolving without a mitigation, records `mitigatedAt` the first time. Recorded times are kept.
- **Resolved is final.** A recurrence is a new incident (409 `incident-resolved` on any further status change). A resolved incident can be [deleted](#deleting-incidents) by an owner or maintainer, and nothing else is ever deleted by the lifecycle: incidents resolve, findings close.
- Resolving needs the creator of the incident, its commander or `incident.manage`. `resolveReason` is `manual`.
- **Recording after the fact.** A status change takes an optional `at`, when it really happened (not in the future, not before `startedAt`; 422 on `at`). It sets `acknowledgedAt`, `mitigatedAt` and `resolvedAt`; when you mitigate or resolve at an earlier time, a recorded milestone that would end up after it is pulled back to it. The timeline entry keeps the moment it was written and shows `at` as `data.effectiveAt`. `startedAt` can be given when the incident is created. Afterwards an owner or maintainer (`incident.manage`) can correct `startedAt`, `acknowledgedAt`, `mitigatedAt` (on a mitigated or resolved incident) and, on a resolved incident, `resolvedAt` with `PATCH` (422 when a time is in the future or out of order: `startedAt` <= `acknowledgedAt` <= `mitigatedAt` <= `resolvedAt`; the change is a `details_changed` entry and an audit row). In the web app the same times are fields of **Edit details**. Automatic incidents follow their checks and refuse every one of these corrections (422 on `startedAt`).
- `detectedAt` (when it was noticed) and `awareAt` (when the organization became aware, the start of reporting deadlines) can be set; `startedAt` defaults to now. For a security incident `awareAt` defaults to `startedAt`.
- Changes use optimistic concurrency: send the `version` you read; if the incident changed since, nothing is stored and the answer is 409 `incident-conflict` with the current version in `currentVersion`. Check what changed and retry with that version.

## Who can do what
Permissions of the project level, held through the role on the project or the organization. The full list is generated in [Roles and permissions](../roles.md).

| Action | Permission | Roles |
|---|---|---|
| Read incidents, timelines, follow-ups, deadlines, stats | `incident.read` | owner, maintainer, member, viewer |
| Open manual and security incidents | `incident.create` | owner, maintainer, member |
| Update details, post updates and notes, change status, set commander, link monitors, tags, follow-ups, deadlines, acknowledge | `incident.update` | owner, maintainer, member |
| Publish on status pages, manage the access list, redact timeline entries, change visibility, resolve any incident, correct the recorded times (start, acknowledgement, mitigation, end), move an incident to another project or between a project and the organization | `incident.manage` | owner, maintainer |
| Delete resolved incidents for good | `incident.delete` | owner, maintainer (organization role only) |
| Read postmortems | `postmortem.read` | owner, maintainer, member, viewer |
| Write postmortems and send them to review | `postmortem.write` | owner, maintainer, member |
| Approve and publish postmortems | `postmortem.publish` | owner, maintainer |
| Read the security findings register | `security.read` | owner, maintainer |
| Add and change security findings | `security.manage` | owner, maintainer |

Publishing also needs the right to manage the status page: `statuspage.manage` in the incident's project for a page of that project, or `organization.statuspages.manage` for an organization-level page. A page of another project is answered 404. A Specula incident belongs to no project, so its permissions come from the organization role.

Every operation first checks the plan feature (see [Plan feature](#plan-feature-limits-and-caps)). A person who holds `incident.read` in no project gets 403; a person who may not see an incident, or its project, gets 404, so that a restricted incident does not reveal itself.

## Creating and updating an incident
In the web app: **Incidents** in the navigation (all projects, or one project at `/projects/<id>/incidents`), then **Create incident**. The list can be filtered by status, severity and source, and by "mine" (created or commanded by you).

Through the API: `POST /api/v1/projects/{projectId}/incidents` with `title` (at most 200 characters) and `severity` (`sev1` to `sev4`) required; optional `source` (`manual` by default, or `security`), `summary` (at most 10 000), `publicTitle` (at most 200), `status`, `startedAt`, `detectedAt`, `awareAt`, `commanderUserId` (a person who may change incidents there: member or higher; for an organization incident one who works on organization incidents, for an organization security incident one who works on organization security; 422 otherwise, and the same for the owner of a follow-up), `visibility` (`tenant` or `restricted`), `monitorIds` (monitors of the same project) and `tags`.

- `PATCH /api/v1/incidents/{incidentId}` changes title, public title, severity, summary, `detectedAt`, `awareAt` and `visibility` (`version` required; changing `visibility` needs `incident.manage`).
- `POST .../status` changes the status; an optional `body` is written to the timeline with `audience` `internal` (default) or `public`.
- `POST .../acknowledge` records that a person took the incident (also for automatic ones), see [Acknowledging](#acknowledging); `PUT .../commander` names or, with a null `userId`, clears the commander. A commander can read a restricted incident, so on a restricted incident naming someone who cannot already see it (not its creator, on its access list or an organization owner) needs `incident.manage` (403 otherwise).
- `PUT`/`DELETE .../monitors/{monitorId}` link or unlink a monitor of the incident's project. Linking lets the monitors' public component names appear with a published incident.
- `PUT .../tags` replaces the tags: at most 20, each 1 to 40 lower-case letters, digits and hyphens, starting with a letter or digit.

### Acknowledging
An acknowledge says that a person is on it. It does two things:

- **The reminders stop.** An incident that a person acknowledged gets no more reminders, on any channel. The `recovered` message still comes.
- **The channels learn who it is.** They get one message with the display name of the person, or the email address when the person has no display name. A second acknowledge sends nothing. A manual incident is usually acknowledged when it is created (see [Lifecycle](#lifecycle-of-a-manual-or-security-incident)), so this applies to one created as `open` or entered afterwards.

| Incident | Who gets the message |
|---|---|
| `monitor`, `specula` | The channels that got the `down` or `agent_offline` message, while they still subscribe to that event. Nothing for a merged incident or a monitor with notifications off |
| `manual`, `security` | The channels that get its updates (`incident_updated`), with the rules of [Notifications](#notifications). A restricted incident tells only channels marked `allowRestricted` |

Only the acknowledge itself sends this message. A status change that leaves `open` also records `acknowledgedAt`, but it sends the usual status message, and a corrected `acknowledgedAt` sends nothing. A [reopened](#publishing-on-a-status-page) incident is a new outage: it loses its acknowledge, so the reminders start again until a person acknowledges it. The timeline keeps the first acknowledge, but the time to acknowledge in the figures then counts to the last one. There is no undo for an acknowledge.

Slack message (Telegram has the same text):

```
:eyes: *API* is down, acknowledged by Olena
<https://proreta.example.org/incidents/0190a8d0-0000-7000-8000-000000000002|Open in Proreta>
```

## The timeline
Every incident has a timeline, oldest first. Entries have an **audience**:

- `public`: an update. It is what status pages show and what channels receive.
- `internal` (the default): a note seen only inside Proreta.

Status changes, severity and detail changes, acknowledgement, commander, linked monitors, tags, follow-ups, deadlines, access changes, publication and postmortem steps are recorded automatically as internal entries. Automatic monitor incidents also get entries for opening and resolving; Specula incidents get none.

- **Updates and notes:** `POST /api/v1/incidents/{incidentId}/events` with `body` (at most 20 000 characters) and `audience`.
- **Evidence:** the same call with `sha256` (64 hexadecimal characters) records a piece of evidence by its hash, internal only. Proreta stores no file.
- **Append-only:** entries are never changed or deleted. The database refuses an update or delete, whoever asks.
- **Redaction:** a maintainer or owner (`incident.manage`) can redact a status message, update, note or evidence entry that should not have been written (`POST .../events/{eventId}/redact` with a `reason` of 1 to 500 characters). The text and data are replaced for good and the original is kept nowhere; the entry stays in place with an empty body and `redactedAt`, and a new internal `redacted` entry records who did it and why. Status pages are rebuilt. Redacting an entry twice, or an entry without text, is 409 `invalid-transition`.
- **Erasure of a deleted user:** when a user account is deleted, the name stored with their timeline entries is removed and the link to the account cleared, in every organization. The text of their entries stays: it belongs to the incident record. If an entry contains personal data, redact it.
- **Caps:** updates, notes and evidence stop when the timeline has 1 000 entries; status changes and the other recorded entries go on to 2 000 (409 `incident-limit`). The entries that the monitor makes (opened, recovered, reopened) do not count. Acknowledging, resolving, taking the incident off a status page and redacting always work, so a full timeline never keeps an incident open or public.

## Organization incidents

A failure that spans teams (a shared database, a network outage) belongs to the whole organization, not to one project. Open it with **Whole organization** as the project (`POST /api/v1/incidents`). It has no project, is numbered `ORG-1`, `ORG-2`, ... per organization, and is always a manual incident: a security incident belongs to a project.

| | Who |
|---|---|
| Read | Every organization role that reads incidents, and anyone with the incident access `read` or `work`. A person with only a project role reads just the organization incidents that list their project (affected projects) or link one of its monitors |
| Open, change status, post updates, set the commander, tag, archive | An organization `member`, `maintainer` or `owner`, and anyone with the incident access `work`. A project-only person never changes it |
| Publish on a status page, edit the access list, change visibility | An organization `maintainer` or `owner`; an organization-level status page only |

### Affected projects

Besides monitors, an organization incident can list the projects it affects by hand (`affectedProjectIds`; `projectIds` when opening it, `PUT`/`DELETE /api/v1/incidents/{incidentId}/projects/{projectId}` later; `incident.update`, and the person must see the project). A listed project shows the incident in its list, a status page of that project may publish it (with `incident.manage` and `statuspage.manage` there), and the notification channels of that project get `incident_opened` together with the organization-wide ones. A project listed later is told at that moment, only its own channels; a channel that is already notified is not notified twice. Taking a project off stops the listing, not the messages already queued.

Monitors of any project the person sees can be linked; the incident list shows an organization incident under a project too while one of its monitors is in that project. The commander needs an organization role of `member` or higher, or `work`. Notifications go to the organization-wide channels subscribed to the event (a project channel is never used). A security finding of any project may link to an organization incident.

A status page that is members only or protected by a password is not named to a reader outside its project (for an organization page, outside the organization): its title and id are left out of `references` and `statusPages`. The people of the project, and anyone who manages the page, still see it.

### Who can be named

Naming a person never opens anything for them. A commander, a follow-up owner and a finding's responsible person must each be able to change that kind of item: a member or higher for the commander and follow-up owner of a project incident, a maintainer or higher for the responsible person of a project finding, and for organization incidents and findings the people who work on them (organization member or `work` incident access; owner, maintainer or `work` security access for security). The access list takes anybody who may read. Others get 422 on the field.

### Markdown in an incident

The summary (up to 100 000 characters) and the internal notes and evidence of the timeline are Markdown, written with a Write / Preview switch like the postmortem: headings, lists, tables of code, fenced code and links. Raw HTML is shown as text, and a link scheme other than http, https and mailto is refused with 422. Public updates and the public title stay plain text, because a status page shows them.

### Approval

Anybody who may change an incident can mark it as waiting for an approval (`POST /api/v1/incidents/{id}/approvals`), saying who or what the request came from and what needs approving. The incident shows a "Needs approval" badge in the list and on its page until somebody who manages the incident approves or rejects the request. One request per kind may be pending at a time. The only kind today is `incident`; the kind is open text in the database, so a new kind is a name in the code, not a migration. The request and the decision are timeline entries and audit rows (`incident.approval_requested`, `incident.approval_decided`).

An incident whose postmortem was sent to review (`postmortemStatus` `in_review`) shows a "Postmortem in review" badge in the list and on its page, so the review is found without opening every incident. A reader who cannot list status pages is not asked to: the page names come with the incident (`references`).

The description of a security finding is Markdown too (up to 100 000 characters, same link rule), so a full write-up with headings, code and tables can be kept on the finding.

### Incident template

An owner or maintainer may replace the text a new incident's summary starts from under Settings, Incident template (`PUT /api/v1/incident-template`, Markdown, empty goes back to the built-in one). The Open incident form fills the empty summary with it, and the person edits it from there. The built-in template has sections for what happened, impact, detection, timeline, mitigation, root cause, action items and a closing checklist.

### Follow-ups of a finding

A security finding has follow-ups like an incident does: a title, an owner, a due day, an optional ticket link and a status (`outstanding`, `completed`, `not_doing`); one added by mistake can be deleted by whoever may change the finding (`/api/v1/security-findings/{id}/followups`). Whoever may read the finding sees them; whoever may change the finding (maintainer or owner of its project, or organization security work for an organization finding) adds and edits them, and the owner of a follow-up must be such a person. The register shows the number of outstanding follow-ups of each finding and how many of them are past their due day. Changes are written to the audit log as `security.finding_followup_added` and `security.finding_followup_changed` (and `security.finding_followup_removed`).

### Finding template

A new security finding's description starts from a built-in template (summary, root cause, impact, reproduction, severity, recommended fix, status and next steps). An owner or maintainer may replace it under Settings, Finding template (`PUT /api/v1/finding-template`, Markdown, empty goes back to the built-in one). It is only a starting text of the add-finding form.

### Postmortem template

The built-in blameless template is what a new postmortem starts from, unless the owner or a maintainer replaced it under Settings, Postmortem template (`PUT /api/v1/postmortem-template`; an empty text goes back to the built-in one). One template per organization; postmortems that already exist are not changed.

### What a reader without a project sees

An incident carries `references`: the names of its linked monitors (with their project), its affected projects and the **published** status pages it is on. A person who reads an organization incident through an organization role or access, with no role in those projects, therefore sees what it is about by name (not the monitors, projects or pages themselves). `GET /api/v1/incident-people` (`source=security` for organization security) lists the people who work on organization incidents, so the commander's name is shown and a person with `work` access can name a commander without being allowed to list the members.

### Incident access for people without a project

A person who is a manager or QA and has no project can still follow the organization's incidents. An organization `maintainer` or `owner` sets **Organization incidents** for a person without an organization role in Settings, Members (`PUT /api/v1/members/{userId}/incident-access`, audited as `member.incident_access_changed`): `read` reads every organization incident, `work` also opens and changes them. The access never reaches projects, monitors, security findings or other incidents; a monitor linked to an organization incident shows only its name and status inside the incident. A person with an organization role needs no such setting, and a viewer role reads everything in every project, so use the access instead when only the incidents are meant to be visible.

## Merging incidents
Two open incidents of the same project that are one outage can be merged (`POST /api/v1/incidents/{incidentId}/merge` with `intoId`; `incident.manage` on both; **Merge into…** on the incident page). Both must be open, visible to the whole project, not published on a status page, and manual or opened by a monitor; otherwise the call answers 409, and 422 for another project. The monitors of the merged incident are linked to the other one and the merged incident leaves the live list, the figures and the reminders, and is listed in the **Archive** view with a Merged badge (`mergedIntoId` says where it went; its page shows a banner). When the target is merged on, what was merged into it follows to the end of the chain.

A manual incident is resolved with the reason `merged`. An automatic incident cannot be closed by hand, so it stays open until its monitor recovers and then closes without a notification; while it is open the monitor does not open another one. When the target is an automatic incident, a manual incident "Merged incidents" is opened first and both are merged into it, so the result is closed by hand rather than with one monitor. Follow-ups, the postmortem, tags and approvals stay with the merged incident. A merge cannot be undone. While a merged automatic incident is still open (its monitor is down) status pages keep showing it; once it is resolved it leaves their incident history and bars. The monitor's own incident history still lists it, and the monitor's "Show its incidents on status pages" switch hides the incidents of that monitor from a page altogether. The monitor's page says that the incident of its current failure was merged and links to it, so a down monitor without a new incident is explained.

## Archive
A resolved incident can be archived (`PUT /api/v1/incidents/{incidentId}/archive`, `DELETE` takes it out; `incident.update`, for manual and automatic incidents alike; **Archive resolved** archives both). The default list leaves archived incidents out and `archived=true` lists only them; the web app has a **View** switch (Live incidents / Archive) and an **Archive resolved** button that archives every resolved incident of the project in view (`POST /api/v1/incident-archive`, optionally with a `monitorId`), which is how to clear the history of a flapping monitor. Archiving only hides the incident from the default list: status pages are not affected (to take an automatic incident off a page see [Publishing on a status page](#publishing-on-a-status-page)), and a manual incident published on a page stays there until it is unpublished. An automatic incident archived before 1.1.0 was unpublished from its pages by the upgrade, and unarchiving it does not bring it back: use **Publish** next to the page on the incident. Numbers and timelines are unchanged, an open incident cannot be archived (409), and a monitor that fails again after a recovery opens a **new** incident, as it always did (an incident resolves when the monitor recovers, and the next failure is a new one).

## Deleting incidents
An owner or maintainer (`incident.delete`, an organization role: a project role never has it) can delete a **resolved** incident for good: `DELETE /api/v1/incidents/{incidentId}` (409 `invalid-transition` while it is open). Its timeline, follow-ups, postmortem, deadlines, approvals, links (also the pages it was unpublished from), queued notifications and the incidents merged into it go with it; security findings that pointed at it stay, unlinked. An automatic incident also leaves the history and bars of the monitor's status pages. It cannot be undone; the audit log keeps `incident.deleted` with the source, project and number.

`POST /api/v1/incident-archive/purge` (optionally with a `projectId` and/or `monitorId`) deletes the **archived** incidents the caller may see, about 1 000 incidents are deleted per call; repeat while it returns a non-zero `deleted`. The usual way to clear a flapping monitor is to archive its resolved incidents and then purge the archive. An API token (and so the MCP server) can delete too, with the rights of its user.

## Moving an incident to another project
`POST /api/v1/incidents/{incidentId}/move` with the `version` you read and either `projectId` or `organization: true` (exactly one, 422 otherwise) moves a manual or security incident to another project, from a project to the whole organization, or from the organization into a project. It needs `incident.manage` on the incident and, at the target, `incident.manage` in the project, or for the organization the right to open an organization incident (`incident.create`, or for a security incident `security.manage` at organization level: owner, maintainer or `work` security access). The incident gets the next number of the target: numbers are not reused, and the old one stays in the timeline entry (`data.fromNumber`) and in the audit row `incident.moved` (`fromProjectId` and `toProjectId`, null for the organization).

- **Into a project:** monitors that are not in it are unlinked and the status pages of other projects are left; organization-level pages stay. An organization incident also loses its list of affected projects. The timeline entry lists what was unlinked. A restricted security incident of the organization is then no longer read through organization security access: only by the organization owners, its creator, its commander and its access list. The person who moves it is added to the access list in the same step when they could not read it otherwise, and the timeline entry names them (`data.accessGrantedUserId`).
- **Into the organization:** the old project becomes the one affected project, monitors stay linked and pages stay published. A restricted security incident is then read by the people with organization security access instead of the project's people, and **its access list no longer applies**: someone who could read it in the project, through the project or the access list, may lose access. The timeline entry names the people on the access list who lose it (`data.accessLostUserIds`); the list itself is kept and counts again if the incident moves back into a project.

The move is refused (422) while the commander or a follow-up owner may not work in the new place (change them first), while a linked security finding of a project could no longer link it (a project finding links only an incident of its project or of the organization: unlink it or move the finding first), and for an incident that was merged or has merged incidents (a merge cannot be undone). An automatic incident is never moved (409 `incident-automatic`). Channels the incident no longer reaches stop receiving its queued notifications; the new place's channels are not told about an incident that is already running. An API token with `write` scope can move too, with the rights of its user.

## Follow-ups
Action items of an incident (`/api/v1/incidents/{incidentId}/followups`): `title` (at most 200 characters), an owner who sees the project, a due day, an https `externalUrl` such as a ticket (at most 2 000 characters) and notes (at most 4 000). Status is `outstanding`, `completed` or `not_doing`. One that will not be done can be set to `not_doing`, and one added by mistake can be deleted (`DELETE`, by whoever added it or with `incident.manage`; for a finding `security.manage`): the timeline keeps an entry that it was removed, and the audit log keeps the row. An API token can delete too, with the rights of its user. At most 100 per incident. `PATCH` changes only the fields sent; `clear` (`ownerUserId`, `dueOn`) removes a value.

## Postmortems
One postmortem per incident, for any source and any status of the incident. `GET /api/v1/postmortem-template` returns the built-in blameless template (version 1): Summary, Impact, Timeline, Detection, Root cause and contributing factors, What went well, What went badly, Where we got lucky, Action items. The template names systems and decisions, not people.

A postmortem has two Markdown texts, each at most 200 KB:

- `bodyMd` is **internal**.
- `publicBodyMd` is **public**. It is written on purpose and is never a filtered copy of the internal text.

Links in them may use only `http`, `https` or `mailto` (422 otherwise).

Statuses and who may move them:

| From | To | Permission |
|---|---|---|
| `draft` | `in_review` | `postmortem.write` |
| `in_review` | `draft` | `postmortem.write` |
| `in_review` | `approved` | `postmortem.publish` |
| `approved` | `published` | `postmortem.publish` |
| `approved` or `published` | `draft` | `postmortem.publish` |

Rules (all 409 `postmortem-rule`): the texts can be edited only in `draft` and `in_review`, so take an approved or published one back to `draft` first; approving and publishing need the incident to be `resolved`; publishing needs a non-empty public text **and** the incident published on at least one status page, because published means public. Any other move is refused the same way. `PUT /api/v1/incidents/{incidentId}/postmortem` creates it (`version` 0 or omitted) or replaces the texts (`version` as read); `POST .../postmortem/status` moves it.

**What publishing does:** the public text appears with the incident on every status page the incident is published on, as text (the Markdown source is shown, not rendered into HTML). Taking the postmortem back to `draft`, or unpublishing the incident from a page, removes it from that page. The internal text never leaves Proreta.

## Publishing on a status page
A maintainer or owner publishes a manual or security incident on a status page with `PUT /api/v1/incidents/{incidentId}/status-pages/{statusPageId}` (and removes it with `DELETE`). The incident needs a **public title** (422 without one). The page is rebuilt in the same step. A **restricted** incident is never published (409 `incident-restricted`), whatever client asks.

**What becomes public**, and only this:

- the public title;
- the status (`investigating`, `identified`, `mitigated`, `resolved`), the start and resolve times and the duration;
- the names the page gives to the components of the monitors linked to the incident;
- the public updates: entries with audience `public` and a text that are not redacted, newest first, at most 50 per incident, each with its time and the status it moved the incident to, if any. A status change without text changes the shown status but adds no update;
- the public text of the postmortem, once it is published.

The internal title, summary, severity, notes, evidence, follow-ups, deadlines, tags, people's names, commander and access list stay in Proreta. The page reads incidents only through database functions that return those fields. Incidents appear while open and for as long as the page shows its history after they resolve (at most the newest 100 resolved incidents of the page). The RSS feed carries the same public updates and, once the incident is resolved, the published postmortem, as plain text: HTML characters are escaped, so a reader that renders the description as HTML shows the text and runs no markup.

**Effect on the page.** Each publication has an `impact`: `none` only lists the incident, `degraded` or `outage` also mark the components of the monitors linked to the incident. While the incident is open the component is at least degraded (or down), the headline status follows, and every day the incident covered is coloured orange or red in the component's bars, with the public title in the tooltip, even a day the monitor has no data for. A resolved incident leaves its days marked and the component follows its checks again. Without an `impact` the first publication takes the default of the severity (`sev1` outage, `sev2` and `sev3` degraded, `sev4` or no severity none) and a repeated one keeps the value; `PUT` again with an `impact` changes it. An incident with no linked monitor marks nothing, so link the monitor first. Unpublishing removes the marks. Incidents published before this option exist keep `none`.

Restricted incidents never reach a status page. Publishing one is refused by the API (409 `incident-restricted`) and not offered in the web app, and an incident that becomes restricted after it was published leaves its pages at the next rebuild (the change rebuilds them at once); it can still be unpublished. For a public statement about a security incident, open a **separate** incident visible to the project, with only the public title and updates you want to give, and publish that one; the security incident and its details stay restricted.

Automatic incidents keep appearing on pages with their generated titles, as described in the [status page runbook](status-page.md). A monitor can opt out: with **Show its incidents on status pages** off (`incidentsOnStatusPage: false` on the monitor) its automatic incidents are still opened, notified and resolved, but no page lists them. The component and the daily bars still follow the checks, and a maintainer can publish a manual incident for it instead. The default is on.

An automatic incident can also be taken off **one** page: **Unpublish** next to the page on the incident, or `DELETE /api/v1/incidents/{incidentId}/status-pages/{statusPageId}` (`incident.manage` and the right to manage that page; a resolved incident only, 409 `invalid-transition` while it is open; 422 on `statusPageId` for a page that does not list its monitor). The incident reports the pages in `shownStatusPageIds` and `excludedStatusPageIds`, and `PUT` on the same path shows it there again (it takes no `impact`, which belongs to manual incidents). The other pages keep the incident; on the page it was taken off, the list and the bars of a heartbeat component follow, and the percentage of an HTTP monitor follows its checks as before. This is the way to keep an incident on an internal page and off a public one; archiving does not do it.

A monitor can also open no incidents at all: with **Open incidents** off (`incidentsEnabled: false` on the monitor, default on) a failing monitor opens no incident, so nothing is notified and nothing is listed, while the checks, the status, the component of a status page and its daily bars still follow the results. An incident that is already open when the switch is turned off is still resolved when the monitor recovers. The warning about a TLS certificate that is about to expire is not an incident and is still sent when notifications are on.

**Reopening.** When a monitor recovers and fails again within the reopen window (10 minutes by default, **Settings → Reopening incidents**, `GET`/`PUT /api/v1/incident-reopen-window`, owner and maintainer; 0 turns it off), its automatic incident is reopened instead of a new one being opened: the incident becomes open again, the timeline gets a `reopened` event, and the channels receive a new down message ("is down again"; the `reopened` placeholder is `true` in webhook templates). An acknowledge of the earlier outage does not count for the new one, and reminders start counting again from that message. Only an incident that recovered by itself is reopened: one a person closed, one closed by a pause or a delete, and an archived one are not. The incident keeps its original start, so its duration includes the time the monitor was up in between; the timeline shows it. A status page lists the reopened incident again at its next rebuild, also a page it was unpublished from: the new outage is shown everywhere, and stays shown after it resolves unless it is unpublished again.

**Suggested monitors.** While a manual or security incident is open, its **Monitors** panel lists the other monitors that are down and went down within 30 minutes before the incident started or at any time after, with a **Link** button. Nothing is linked on its own. An automatic incident shows the same list without the button (a monitor cannot be linked to it), so you can open the failing monitors from there.

## Notifications
Channels subscribe to three more events besides `down`, `recovered`, `tls_expiring`, `agent_offline` and `agent_online`:

| Event | Sent when |
|---|---|
| `incident_opened` | A manual or security incident is created |
| `incident_updated` | A **public** update is posted, the status changes to something other than `resolved`, or a person acknowledges the incident |
| `incident_resolved` | The incident is resolved |

Rules:

- Only manual and security incidents send these events. Automatic incidents notify through their monitor's channels as before, also when a person [acknowledges](#acknowledging) them.
- Only the **public** text is ever sent, and the name of a person only for an acknowledge. Internal notes and evidence never notify. A status change with an internal message is sent without the message.
- Only channels of the incident's project are used; organization-wide channels are not. Channels created before this feature subscribe to nothing new: add the events to a channel to receive them (**Settings → Notification channels**, or `events` through the API).
- The text is cut at 3 000 characters; the message links to `/incidents/<id>` on the public URL of the installation.
- There are no reminders for manual incidents.
- Delivery uses the same queue, retries and failure handling as the other alerts, with the state change and the queued message written in one transaction (see the [webhook runbook](alerts-webhook.md#delivery-retries-and-failures)). Before sending, the jobs process checks that the channel still belongs to the incident's project.
- A Slack channel's mention list is used for `incident_opened` only.

**The `allowRestricted` flag.** A channel has a flag `allowRestricted`, off by default. A restricted incident (a security incident by default) is sent only to channels where it is on; every other channel receives nothing at all, not even a redacted message, so it does not learn the incident exists. Turn it on only for a channel whose audience may read security incidents. Set it in the channel form or with `allowRestricted` on create or update (`channel.manage`).

Slack message for `incident_opened`:

```
:rotating_light: Incident *#12 Checkout errors for some customers* opened
Severity: sev2 · Status: investigating
<https://proreta.example.org/incidents/0190a8d0-0000-7000-8000-000000000002|Open in Proreta>
```

`incident_updated` reads `:memo: Incident *#12 ...* updated` (`:eyes: Incident *#12 ...* acknowledged by Olena` for an acknowledge) and `incident_resolved` reads `:large_green_circle: Incident *#12 ...* resolved`; both add the text of the public update when there is one. A Telegram channel gets the same text with a character in place of the emoji name.

A webhook channel gets the same events through its template. The placeholders for incident events are `event` (`incident_opened`, `incident_updated` or `incident_resolved`), `status` (the incident status), `incident.id`, `incident.title`, `incident.severity`, `incident.status`, `incident.url`, `update.body`, `incident.acknowledgedBy` (only for an acknowledge), `incident.startedAt`, `incident.resolvedAt`, `incident.duration` (resolved only), `project.name`, `organization.name` and `link` (the incident); `monitor.*` is empty. Example JSON template:

```json
{
  "event": "{{event}}",
  "incident": {
    "title": "{{incident.title}}",
    "severity": "{{incident.severity}}",
    "status": "{{incident.status}}",
    "url": "{{incident.url}}"
  },
  "update": "{{update.body}}",
  "project": "{{project.name}}"
}
```

Put placeholders inside string quotes: values that an event leaves empty would otherwise break the JSON, and the template is refused when it is saved. `update.body` is cut, with an ellipsis, so that it takes at most 4 096 bytes once escaped for JSON: a body of the largest template still fits the 16 KiB limit of a webhook body. See the [webhook runbook](alerts-webhook.md) for escaping and limits.

## Security incidents
A `security` incident is **restricted** by default. A restricted incident is visible only to its creator, its commander, the people on its access list and the organization owners, and only if they hold `incident.read` in its project. To everybody else it does not exist (404), in the list, the details, the timeline, the stats, the findings linked to it and the notifications. The incidents module applies this rule to every query; the dashboard's monitor incident list and the status pages read automatic incidents and published public fields only.

- **Numbers:** restricted incidents are numbered `SEC-n` by their own counter (see [Kinds of incident](#kinds-of-incident)), apart from the `INC-n` of tenant-wide incidents.
- **Access list:** `incident.manage` adds (`PUT /api/v1/incidents/{incidentId}/access/{userId}`), lists and removes (`DELETE`) people; each must see the incident's project; at most 100 per incident. Changes are recorded in the timeline. A commander who hands over or clears the command, and a maintainer who makes an incident `restricted`, are added in the same step when they could not read it otherwise. The timeline entry names them (`data.accessGrantedUserId`). Remove them from the list if they must not read it any more.
- **Visibility:** a maintainer or owner can set `visibility` to `tenant` (everybody who sees the project) or `restricted` on any manual or security incident.
- **Evidence:** an internal note with a SHA-256; no file storage.

**Security findings register** (`/api/v1/security-findings`): per project, numbered `#1`, `#2`, ... A finding has `title`, `description`, `severity` (`critical`, `high`, `medium`, `low`, `info`), `status` (`open`, `triaged`, `in_progress`, `fixed`, `accepted`, `false_positive`), an optional `cvssVector` (for example `CVSS:3.1/AV:N/...`) and `cvssScore` (0.0 to 10.0, one decimal), `component`, a linked incident that you may see (an incident of the finding's project or of the organization; an organization finding may also link an incident of a project where you may change it, `incident.manage`, or a restricted one with organization security work), a `dueOn` day, `reportedBy` and an `assigneeUserId`, the person responsible, who must be able to change the finding: a maintainer or owner of its project, or for an organization finding someone who works on organization security (422 on `assigneeUserId` otherwise; naming a person never gives them access; a person already named stays when they later leave the project, and `clear: ["assigneeUserId"]` removes them). The CVSS values are reference data you copy from an advisory; Proreta validates their form and never computes or interprets them. Adding and changing findings needs `security.manage` (maintainer and up); reading needs `security.read`, or being the person who created the finding, or being allowed to see its linked incident. The link (`incidentId`) is shown only to people who may see that incident; to others it is null. An update by someone who does not see the linked incident keeps the link when it leaves `incidentId` out, and naming an incident they cannot see is refused like an incident that does not exist (422 on `incidentId`). `GET /api/v1/security-finding-stats` counts what the caller can read (open, open by severity, overdue, without a responsible person, fixed in the last 30 days) and feeds the strip above the register; each finding has a page of its own in the web app (`/security-findings/{id}`). The list can be narrowed with `incidentId` (the incident page uses it for its linked findings); an incident the caller cannot see answers 404.

### Organization security
A security finding and a security incident may belong to the whole organization instead of a project: omit `projectId` when adding a finding (`POST /api/v1/security-findings`), or open a `security` incident with `POST /api/v1/incidents`. This is for a security person who finds something no project owns. Organization findings are numbered `FND-n` by their own counter and organization security incidents `ORG-SEC-n`; the incident is restricted by default like any security incident, and its status page, affected projects and notifications behave as for an organization incident.

Who may do what is decided by the organization role and by the **security access** of a member (`PUT /api/v1/members/{userId}/security-access`, `read` or `work`, null takes it away; audited as `member.security_access_changed`), which works without any project role:

| | Read all organization findings and security incidents | Add and change them, open security incidents |
|---|---|---|
| owner, maintainer | yes (also restricted ones) | yes |
| security access `read` | yes (also restricted ones) | no |
| security access `work` | yes (also restricted ones) | yes |
| member, viewer, project roles, incident access | no | no |

The security access never opens ordinary organization incidents, projects, monitors or the findings of a project, and incident access never opens organization security. Publishing, the access list and the visibility of an incident stay with the organization role. A finding's assignee must work on organization security too (422 on `assigneeUserId`), and an organization finding links to an organization incident, or to a project incident the person may change (`incident.manage` in its project, or organization security `work` for a restricted one).

**Moving a finding.** `POST /api/v1/security-findings/{findingId}/move` with the `version` you read and either `projectId` or `organization: true` (exactly one, 422 otherwise) moves a finding to another project, to the organization or back. It needs `security.manage` where the finding is and at the target. The finding gets the next number of the target (numbers are not reused) and the audit row `security.finding_moved` keeps the old number with `fromProjectId` and `toProjectId` (null for the organization); findings have no timeline. Nothing is dropped: the move is refused with 422 on `incidentId` when the linked incident may not be linked from the target, and on `assigneeUserId` or `followupOwnerUserId` when that person may not change findings there. Unlink or change them first. An API token with `write` scope can move too.

**Reporting deadlines** (`/api/v1/incidents/{incidentId}/deadlines`, `incident.update`): a deadline has a label, a due time and a done time. Presets compute the due time:

| Preset | Due |
|---|---|
| `gdpr_72h` | 72 hours after `awareAt` |
| `nis2_early_24h` | 24 hours after `awareAt` |
| `nis2_notification_72h` | 72 hours after `awareAt` |
| `nis2_final_1m` | one month after `awareAt`; the last day of the next month when that month has no such date (31 January gives 28 or 29 February) |
| `cra_early_24h` | 24 hours after `awareAt` |
| `cra_final_14d` | 14 days after `mitigatedAt` (the fix); refused (422) until the incident is `mitigated` |
| `custom` | the `dueAt` and `label` you give |

A preset needs `awareAt` (422 otherwise). At most 50 per incident. Marking one done records who and when; the incident page shows what is due and what is overdue.

> **Proreta records and reminds. It does not decide what is reportable, it files nothing with any authority, and it gives no legal advice.** The presets are a recording aid: whether a duty such as GDPR, NIS2 or the CRA applies to an incident, what it requires, when the clock really starts and what a report must say is for you and your advisers to decide. Check every deadline before relying on it.

## Metrics
`GET /api/v1/incident-stats?from=...&to=...` (optionally `projectId`) summarises the incidents that **started** in `[from, to)`, at most 366 days (422 otherwise), among those the caller may see (restricted incidents count only for people who may see them). The web app shows the last 30 days on the incident list.

- `total` and `open` (not resolved).
- Counts by severity (`sev1` to `sev4`, and `none` for incidents without one) and by source.
- Median (`p50`) and 90th percentile (`p90`) of the time to **acknowledge**, to **mitigate** and to **resolve**, each measured from `detectedAt` or, when it is not set, from `startedAt`. A figure is absent when no incident of the period reached that milestone.
- **Recurrence:** the ten monitors with the most incidents in the period.

## Limits and caps
| What | Cap |
|---|---|
| Title, public title | 200 characters |
| Summary | 10 000 characters |
| Timeline | 20 000 characters per entry; updates, notes and evidence up to 1 000 entries, other entries up to 2 000, without the entries of the monitor; acknowledging, resolving, unpublishing and redacting are never refused |
| Redaction reason | 500 characters |
| Follow-ups | 100 per incident |
| Deadlines | 50 per incident |
| Tags | 20 per incident |
| Access list | 100 people per incident |
| Postmortem texts | 200 KB each |
| Page size of lists | 100 |
| Stats period | 366 days |
| Notification text | 3 000 characters; in a webhook body at most 4 096 bytes once escaped for JSON |

A reached cap is 409 `incident-limit`.

## Plan feature, limits and caps
Incident management is the plan feature `incident_management`. Every plan has it, and so does every plan created later, until an operator removes it from `plans.features` (paid features are not edited in the admin panel, see the [admin panel runbook](admin-panel.md)). For an organization on a plan without it, every operation of the `incidents` tag answers 403 `feature-unavailable`.

**Self-hosted:** the single plan `internal` has every feature, so nothing needs to be turned on. No outgoing email is needed: people are told through Slack, Telegram and webhook channels and the dashboard. Sign-in with Google or a password works the same as elsewhere.

**Hosted:** the plan of the organization decides; the feature is part of the default plans.

## Upgrade note
This feature ships in the 1.1.0 migration, `20261214180000_release_1_1_0.sql`. It adds columns and tables to the incident and channel schema and backfills the status and source of existing incident rows once; the baseline migration is not changed, and the previous application version keeps working on the new schema during a rollout. As the [migrations runbook](migrations.md) says, take a backup or snapshot of the database before the rollout that applies it: the schema is forward-only and the backup is the only way back.

## Troubleshooting
| Symptom | Cause and what to do |
|---|---|
| 403 `feature-unavailable` | The organization's plan lacks `incident_management` |
| 403 on an operation | The caller lacks the permission in any project; see the table above |
| 404 on an incident that exists | The incident is restricted and the caller is not its creator, commander, on the access list or an organization owner; or the caller does not see its project. Ask a maintainer to add the person to the access list |
| 409 `incident-conflict` | The incident, postmortem or finding changed since it was read. `currentVersion` is its version now; read it again and resend with that `version` |
| 409 `incident-automatic` | A status change, monitor link or publication on an incident opened by checks. It closes by recovery, pause, deletion or move of its monitor |
| 409 `incident-resolved` | A status change on a resolved incident. Open a new incident |
| 409 `invalid-transition` | Same status as now; redacting an entry that is redacted or has no text; completing a deadline that is done |
| 409 `incident-limit` | A cap above is reached. Resolve and start a new incident, or add a follow-up instead of a note |
| 409 `incident-restricted` | Publishing a restricted incident on a status page. Open a separate incident visible to the project for the public statement |
| 409 `postmortem-rule` | Editing an approved or published postmortem (take it back to draft first); approving or publishing before the incident is resolved; publishing with an empty public text or with the incident on no status page; a move not in the table |
| 422 on `publicTitle` | Publishing needs a public title: set it first |
| 422 on a deadline preset | The incident has no `awareAt`, or for `cra_final_14d` no `mitigatedAt` yet |
| 422 on `monitorId`, `userId`, `commanderUserId` | The monitor is not in the incident's project, or the person does not see the project |
| A channel gets no incident messages | It does not subscribe to the incident events, it belongs to another project, the incident is restricted and the channel is not `allowRestricted`, or the update was internal |
| A status page does not show an incident | It is not published on that page, has no public title, or is restricted |
| 403 when naming a commander | The incident is restricted and the person cannot see it yet; a maintainer or owner names them, or adds them to the access list first |
