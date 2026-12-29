# Runbook: webhook alert channels

A webhook channel sends every alert of its events to an `https` endpoint you choose, as the body of a `POST` that you write yourself with a small template. Use it for tools that accept a generic JSON or plain text call. Slack and [Telegram](alerts-telegram.md) have their own channel types with a fixed message.

Owners and maintainers of a project (or of the organization, for an organization-wide channel) create channels under **Settings → Notification channels → Add channel → Webhook**. The permission is the same as for Slack channels (`channel.manage`, see [Roles and permissions](../roles.md)).

## Which channels get an alert
This applies to Slack, Telegram and webhook channels alike.
- A monitor can select up to 10 channels (`channelIds`), each a channel of the monitor's own project or an organization-wide one. Selected channels get the monitor's incidents.
- With no channel selected, the monitor notifies the **active channels of its own project only**; organization-wide channels are not included unless selected.
- With `notificationsEnabled: false` (the "notify" switch of the monitor) no channel is notified.
- A channel then only sends the events it subscribes to (`events`), and reminders only when it has `reminderMinutes` set and subscribes to `down`. A channel that is not `active` (for example after a `410`) is skipped.
- Specula offline and online alerts do not depend on a monitor. They go to every active organization-wide channel that subscribes to `agent_offline` or `agent_online`, and to every active project channel of a project the Specula serves (every project when the Specula is shared with all of them).
- Only channels that were sent the `down` message of an incident get its reminders, its `acknowledged` message and its `recovered` message (see Delivery below).

## What is sent
A channel subscribes to events: `down`, `recovered`, `tls_expiring`, `agent_offline` and `agent_online` (a new channel gets the first three), and the incident management events `incident_opened`, `incident_updated` and `incident_resolved` (see [Incident management](incidents.md)). The `{{event}}` placeholder uses another vocabulary: `down` is sent as `opened`, `recovered` as `resolved`, and the Specula events keep their names. Reminders are not an event: a channel with `reminderMinutes` of 5 to 1440 that subscribes to `down` gets an `event` of `reminder` every that many minutes while the incident stays open and nobody acknowledged it. An acknowledge is not an event either: when a person acknowledges an automatic incident, the channels that got its `down` or `agent_offline` message get one message with the `event` `acknowledged` ([Acknowledging](incidents.md#acknowledging)). A `tls_expiring` message is sent once for a certificate that expires within 14 days, and at most once in 24 hours for each monitor, also when several servers behind one address show different certificates. For each such message Proreta renders the template and sends:

- `POST <your URL>`
- `Content-Type: application/json` for the content type **JSON**, `text/plain; charset=utf-8` for **Plain text**
- `User-Agent: Proreta/1 (+notifications)`
- the rendered template as the body, at most 16 KB

Any `2xx` answer is a success. The answer body is never stored or shown; only a short result such as `http_status 500` or `timeout` is recorded.

## Placeholders
Write a placeholder as `{{name}}` (spaces inside the braces are ignored). A name that does not exist is refused when the channel is saved, and the error names it. A value that does not exist for the event is an empty string.

| Name | Value |
|---|---|
| `event` | `opened`, `resolved`, `reminder`, `acknowledged`, `tls_expiring`, `agent_offline`, `agent_online`, `incident_opened`, `incident_updated`, `incident_resolved` or `test` |
| `status` | `down` (opened, reminder, acknowledged, test), `up` (resolved, tls_expiring), `offline` or `online` (the Specula events; `offline` when an incident of a Specula is acknowledged), the incident status for the incident management events |
| `monitor.id`, `monitor.name`, `monitor.type` | The monitor's id, name and type (`http`, `tcp` or `heartbeat`) |
| `monitor.url` | The monitor URL without query string or fragment (they often carry tokens) |
| `project.name`, `organization.name` | Names of the monitor's project and of the organization |
| `incident.id` | The incident id (not for `tls_expiring`) |
| `incident.startedAt`, `incident.resolvedAt` | RFC 3339, UTC; `resolvedAt` only when the incident is resolved |
| `incident.duration` | Human readable, for example `5m` or `2h 5m`; `resolved`, `reminder` and `agent_online` only |
| `incident.acknowledgedBy` | The display name of the person who acknowledged the incident, or their email address when they have no display name; `acknowledged`, and the `incident_updated` that an acknowledge of a manual or security incident sends. The default templates do not contain it: add it to your template to see who it was |
| `specula.id`, `specula.name` | The Specula; `agent_offline`, `agent_online` and `acknowledged` of a Specula incident only (`monitor.*` is empty for them and `link` opens the Specula page) |
| `error.kind` | Why the monitor went down, for example `timeout` or `heartbeat_missed` |
| `tls.expiresAt`, `tls.daysLeft` | `tls_expiring` only |
| `late` | `true` when the alert is for a result that reached Proreta long after it was checked (a Specula replaying after an outage), else `false` |
| `reopened` | `true` when the `opened` message is for an incident that recovered within the reopen window and failed again (the same incident is reopened), else `false` |
| `observedAt` | RFC 3339, UTC; when Proreta received that late result. Empty unless `late` is `true` |
| `link` | The monitor in the dashboard, built from the public URL of the installation (the incident for the incident management events) |
| `incident.title`, `incident.severity`, `incident.status`, `incident.url`, `update.body` | Incident management events only: the title, severity (`sev1` to `sev4`) and status of a manual or security incident, its link in the dashboard, and the public update text (empty for internal changes). `monitor.*` is empty for these events |

A late alert is one raised by a result that a Specula reported long after its slot (see [Specula](specula.md)); its text says "reported late", `incident.startedAt` and `incident.resolvedAt` are the real times, and `observedAt` is when Proreta heard about it. For other alerts `late` is `false`.

The default JSON template is:

```json
{
  "event": "{{event}}",
  "status": "{{status}}",
  "monitor": {
    "name": "{{monitor.name}}",
    "url": "{{monitor.url}}"
  },
  "error": "{{error.kind}}",
  "link": "{{link}}"
}
```

The default text template is `[{{event}}] {{monitor.name}} is {{status}} {{monitor.url}} {{link}}`.

## Escaping
- **JSON:** every substituted value is escaped as the inside of a JSON string (`"` becomes `\"`, a backslash `\\`, a newline `\n`, control characters `\u00XX`), so a monitor called `My "API"` cannot break the document. Put placeholders inside string quotes: `"name": "{{monitor.name}}"`. A placeholder outside a string, such as `"count": {{tls.daysLeft}}`, is refused when the channel is saved if it names a value that only some events carry (`monitor.id`, `specula.id`, `specula.name`, `error.kind`, `incident.*`, `tls.*`, `observedAt`): for the other events it renders empty and breaks the JSON. Always-present values such as `{{late}}` are accepted outside quotes. A delivery whose rendered body is not valid JSON fails with `bad_template` instead of sending a malformed request.
- **Plain text:** values are inserted as they are.

The template is checked when the channel is saved: it must be at most 8 KB, use only known placeholders and, for JSON, render with sample data to one valid JSON document (the error names the position of the problem). The template is not a secret: it is stored as plain text and shown to everybody who can manage the channel. People who only use an organization-wide channel do not see its settings.

## Preview and test
The form shows a live preview: the template rendered with sample data (a monitor called `Example "API" monitor`). The preview makes no network call (`POST /api/v1/channels/preview-template`). **Test** on a saved channel sends the template rendered with the same sample data and `event` set to `test`; the result is reported like a Slack test (limited to one test per 5 seconds per organization).

## The URL
- It must be an `https` URL on port 443 with a public host name or address, without user name or password. Hosts such as `localhost`, `*.internal`, `*.local`, `*.svc`, private, loopback, link-local and other internal addresses are refused when the channel is saved.
- It is stored encrypted with the installation's keys, like a Slack webhook URL, and is never shown again; replace it by typing a new one. Treat the URL as the secret if your endpoint authenticates by its path or query string. It is not written to logs, audit entries or error messages.

## SSRF limits
The same guard as for monitors applies on every delivery, not only at save time. The address is checked when the connection is made, whatever the name resolved to (so DNS rebinding does not help), including the operator's `config.blockedCIDRs`. No proxy from the environment is used, and **redirects are not followed**: a `3xx` answer is a failure. Responses are not read beyond a few KB. A request takes at most 10 seconds. An endpoint that must be reached on a private network cannot be used.

## Delivery, retries and failures
Webhook deliveries use the same queue as Slack (`notification_deliveries`), written in the same transaction as the incident change.

- A network error, timeout, `5xx` or other non-2xx status is retried up to 5 attempts, waiting 1 s, 5 s, 30 s and 2 minutes between them, then the delivery is `failed` (the last reason is in `last_error`). The whole retry window is about 2.6 minutes: an endpoint that is down for longer loses the message, and a later `recovered` may arrive for an outage the endpoint never saw.
- `429` does not use up an attempt. It is retried after the `Retry-After` delay, kept between 1 second and 10 minutes (30 seconds without the header) plus up to 25% jitter. The other messages of the channel wait for the same time. A throttled delivery ends `failed` when it is older than 24 hours (a reminder: one hour). The limit is the age of the delivery, not the delay. No new reminder is made while a message of the same incident waits for the channel. A new URL or token does not end the wait, which is at most about 12 minutes.
- `410` marks the channel `failed`: nothing more is sent until you store a new URL (which makes it `active` again). Every queued message to that channel ends `failed` with `channel_failed`. A `404` is retried like any other non-2xx status and does not change the channel, because an endpoint can return it for a short time during a deploy. The last reason of such a delivery is `webhook_not_found`. For a Slack channel a `404` means that the webhook was removed, so it has the same effect as `410`.
- A delivery is not sent, and ends `failed`, with one of these reasons in `last_error`: `channel_deleted`; `channel_missing`; `channel_undecryptable` (the encryption key no longer opens the stored URL); `channel_failed` (see above); `route_changed` (the monitor or the channel moved to another project so that the channel no longer serves the monitor); `incident_resolved` (the incident was over before a reminder or an `acknowledged` message was sent); `incident_acknowledged` (a person acknowledged the incident before a queued reminder was sent); `late_incident_resolved` (a late "down" for an incident that was already over); or `bad_template` (the template no longer renders). Alerts of a suspended organization wait as described in the [admin panel runbook](admin-panel.md).
- Only channels that were sent the `down` message of an incident get its reminders, its `acknowledged` message and its `recovered` message: a channel created, selected or moved into the monitor's route while the incident is open gets none of them, and a channel that moved out of the route still gets the `recovered`.
- During the rollout of the first version with `acknowledged` messages, a `jobs` process of the previous version does not know this message. One that such a process claims ends `failed` with `bad_payload` and is not sent again. The channel stays `active`. Such a process can also still send a reminder that was queued before the acknowledge. An incident that was acknowledged and then reopened by the previous version keeps its acknowledge and gets no reminders until it resolves.
- Delivery is at least once: after a crash an alert can arrive twice. Use `incident.id` and `event` to deduplicate.
- The metric `proreta_jobs_deliveries_total` has `channel_type="webhook"` for these channels ([Observability](observability.md)).

## Troubleshooting
| Symptom | Check |
|---|---|
| Saving says `unknown placeholder {{x}}` | The name is not in the table above; names are case-sensitive |
| Saving says the template is not valid JSON | Put placeholders inside quotes and check commas; the message gives the byte position in the sample rendering |
| Test fails with `blocked_address` or `dns` | The host resolves to a private address, or does not resolve from the jobs process |
| Test fails with `tls` | The endpoint needs a certificate chain that public CAs sign; self-signed endpoints are not supported |
| Channel shows `failed` | The endpoint answered 410; fix the URL and store it again |
| Deliveries stay `pending` | `jobs` is not running or the endpoint answers 5xx; see `proreta_jobs_outbox_pending` |
