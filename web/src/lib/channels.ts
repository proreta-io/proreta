import type { Channel, ChannelCreate, ChannelEvent, ChannelUpdate } from "../api/endpoints";
import { validateSlackUrl } from "./slack";
import {
  defaultTemplates,
  validateTemplate,
  validateWebhookUrl,
  type WebhookContentType,
} from "./webhookTemplate";

export const CHANNEL_NAME_MAX = 60;
export const MENTIONS_MAX = 3;
export const REMINDER_MIN = 5;
export const REMINDER_MAX = 1440;

export const channelEvents: { value: ChannelEvent; label: string }[] = [
  { value: "down", label: "Down" },
  { value: "recovered", label: "Recovered" },
  { value: "tls_expiring", label: "TLS certificate expiring" },
  { value: "agent_offline", label: "Specula unreachable" },
  { value: "agent_online", label: "Specula back online" },
  { value: "incident_opened", label: "Incident opened" },
  { value: "incident_updated", label: "Incident updated" },
  { value: "incident_resolved", label: "Incident resolved" },
];

/** The events about manual and security incidents, which only a project's channels get. */
export const INCIDENT_EVENTS: ChannelEvent[] = [
  "incident_opened",
  "incident_updated",
  "incident_resolved",
];

/** Mirrors the server rule: @here, @channel, a user group or a user. */
export const MENTION_PATTERN =
  /^(@here|@channel|<!subteam\^[A-Z0-9]{2,20}>|<@[UW][A-Z0-9]{2,20}>)$/;

export type ChannelType = Channel["type"];

export const channelTypeLabel: Record<ChannelType, string> = {
  slack_webhook: "Slack",
  webhook: "Webhook",
};

export interface ChannelFormValues {
  /** Fixed once the channel exists. */
  type: ChannelType;
  contentType: WebhookContentType;
  bodyTemplate: string;
  name: string;
  /** Empty when editing: the stored webhook is kept. */
  webhookUrl: string;
  events: ChannelEvent[];
  /** Space-separated mentions, as typed. */
  mention: string;
  /** Minutes as typed; empty or 0 turns reminders off. */
  reminderMinutes: string;
  /** A project id, ORGANIZATION_WIDE, or empty for the Default project. */
  project: string;
  /** Also gets restricted (security) incidents of its project. */
  allowRestricted: boolean;
}

/** The project choice of an organization-wide channel (no project, every project may use it). */
export const ORGANIZATION_WIDE = "organization";

export type ChannelFormErrors = Partial<Record<keyof ChannelFormValues, string>>;

export const emptyChannelForm: ChannelFormValues = {
  type: "slack_webhook",
  contentType: "json",
  bodyTemplate: defaultTemplates.json,
  name: "",
  webhookUrl: "",
  events: ["down", "recovered", "tls_expiring"],
  mention: "",
  reminderMinutes: "0",
  project: "",
  allowRestricted: false,
};

export function valuesFromChannel(c: Channel): ChannelFormValues {
  const contentType = c.contentType ?? "json";
  return {
    type: c.type,
    contentType,
    bodyTemplate: c.bodyTemplate ?? defaultTemplates[contentType],
    name: c.name,
    webhookUrl: "",
    events: c.events,
    mention: c.mention.join(" "),
    reminderMinutes: String(c.reminderMinutes),
    project: c.projectId ?? ORGANIZATION_WIDE,
    allowRestricted: c.allowRestricted,
  };
}

export function parseMention(raw: string): string[] {
  return raw.split(/\s+/).filter(Boolean);
}

function reminderOf(raw: string): number | undefined {
  const value = raw.trim();
  if (value === "") return 0;
  if (!/^[0-9]+$/.test(value)) return undefined;
  const n = Number(value);
  return n === 0 || (n >= REMINDER_MIN && n <= REMINDER_MAX) ? n : undefined;
}

/** Client-side checks; the server repeats them. requireWebhook is true when creating. */
export function validateChannelForm(
  v: ChannelFormValues,
  requireWebhook: boolean,
): ChannelFormErrors {
  const errors: ChannelFormErrors = {};
  const webhook = v.type === "webhook";
  const name = v.name.trim();
  if (!name) errors.name = "Enter a name.";
  else if ([...name].length > CHANNEL_NAME_MAX)
    errors.name = `Use ${CHANNEL_NAME_MAX} characters or fewer.`;
  if (requireWebhook || v.webhookUrl.trim() !== "") {
    const urlError = webhook ? validateWebhookUrl(v.webhookUrl) : validateSlackUrl(v.webhookUrl);
    if (urlError) errors.webhookUrl = urlError;
  }
  if (v.events.length === 0) errors.events = "Choose at least one event.";
  if (webhook) {
    const templateError = validateTemplate(v.bodyTemplate);
    if (templateError) errors.bodyTemplate = templateError;
  } else {
    const mentions = parseMention(v.mention);
    if (mentions.some((m) => !MENTION_PATTERN.test(m))) {
      errors.mention = "Use @here, @channel, <!subteam^ID> or <@UID>, separated by spaces.";
    } else if (new Set(mentions).size > MENTIONS_MAX) {
      errors.mention = `Use at most ${MENTIONS_MAX} mentions.`;
    }
  }
  if (reminderOf(v.reminderMinutes) === undefined) {
    errors.reminderMinutes = `Enter 0 (off) or whole minutes from ${REMINDER_MIN} to ${REMINDER_MAX}.`;
  }
  return errors;
}

export function toChannelCreate(v: ChannelFormValues): ChannelCreate {
  const scope =
    v.project === ORGANIZATION_WIDE
      ? { organizationWide: true }
      : v.project
        ? { projectId: v.project }
        : {};
  const common = {
    name: v.name.trim(),
    webhookUrl: v.webhookUrl.trim(),
    events: v.events,
    reminderMinutes: reminderOf(v.reminderMinutes) ?? 0,
    allowRestricted: v.allowRestricted,
    ...scope,
  };
  if (v.type === "webhook") {
    return {
      type: "webhook",
      ...common,
      contentType: v.contentType,
      bodyTemplate: v.bodyTemplate,
    };
  }
  return { ...common, mention: [...new Set(parseMention(v.mention))] };
}

/** The PATCH body; the webhook is sent only when a new one was typed. */
export function toChannelUpdate(v: ChannelFormValues): ChannelUpdate {
  // The type cannot change after creation.
  const { webhookUrl, ...rest } = toChannelCreate(v);
  delete rest.type;
  return webhookUrl ? { ...rest, webhookUrl } : rest;
}

/** "Down, Recovered" */
export function eventsLabel(events: ChannelEvent[]): string {
  return channelEvents
    .filter((e) => events.includes(e.value))
    .map((e) => e.label)
    .join(", ");
}

export function reminderLabel(minutes: number): string {
  if (minutes === 0) return "Off";
  if (minutes % 60 === 0) return `Every ${minutes / 60} h`;
  return `Every ${minutes} min`;
}
