import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState, type SubmitEvent } from "react";
import { Link, useLocation } from "react-router-dom";
import { ApiError, errorMessage } from "../api/client";
import {
  createChannel,
  deleteChannel,
  getTelegramAccount,
  listChannels,
  queryKeys,
  testChannel,
  updateChannel,
  type Channel,
  type Usage,
} from "../api/endpoints";
import { useAuth } from "../auth/AuthProvider";
import SettingsSection from "../components/SettingsSection";
import SignInDomains from "../components/SignInDomains";
import SettingsAreas from "./SettingsAreas";
import { canManageChannelOf, usePermissions } from "../lib/permissions";
import { ROLE_HINTS } from "../lib/roles";
import { useToast } from "../components/Toasts";
import {
  Alert,
  Badge,
  Button,
  Checkbox,
  ConfirmDialog,
  DotShape,
  EmptyNote,
  ErrorState,
  Field,
  Input,
  Meter,
  Skeleton,
  Table,
  Td,
  Th,
  Tr,
  TriangleShape,
  WriteOnlyValue,
  Loading,
  Segmented,
} from "../components/ui";
import ChannelProjectField, { useChannelProjects } from "./ChannelProjectField";
import TelegramGroupPanel from "./TelegramGroupPanel";
import WebhookFields from "./WebhookFields";
import {
  CHANNEL_NAME_MAX,
  channelEvents,
  channelTypeLabel,
  emptyChannelForm,
  eventsLabel,
  REMINDER_MAX,
  reminderLabel,
  toChannelCreate,
  toChannelUpdate,
  validateChannelForm,
  valuesFromChannel,
  type ChannelFormErrors,
  type ChannelFormValues,
} from "../lib/channels";
import { formatClock } from "../lib/format";
import { useTheme } from "../lib/theme";
import { channelScopeLabel } from "../lib/projects";
import { useProjectScope } from "../lib/useProjectScope";
import { countOf, useUsage } from "../lib/usage";
import ReopenSettings from "./ReopenSettings";
import TemplateSettings from "./TemplateSettings";

export default function Settings() {
  const auth = useAuth();
  const can = usePermissions();
  const { hash } = useLocation();
  // Links such as /settings#sign-in-domains-heading land on that section: scroll to its heading and
  // move the focus there, on the first render and on every hash change.
  useEffect(() => {
    if (!hash) return;
    const target = document.getElementById(decodeURIComponent(hash.slice(1)));
    if (!target) return;
    // eslint-disable-next-line @typescript-eslint/no-unnecessary-condition -- jsdom has no scrollIntoView
    target.scrollIntoView?.({ block: "start" });
    target.focus({ preventScroll: true });
  }, [hash, can.ready]);
  return (
    <section className="flex max-w-[960px] flex-col">
      <h1 className="pt-6 pb-6 text-headline leading-[1.1] font-semibold tracking-[-0.02em] sm:pt-10 sm:pb-9 sm:text-display">
        Settings
      </h1>
      <SettingsAreas />
      {can.org("usage.read") && (
        <SettingsSection id="plan" title="Plan">
          <PlanUsage />
        </SettingsSection>
      )}
      {can.org("organization.domains.manage") && (
        <SettingsSection
          id="sign-in-domains"
          title="Sign-in domains"
          description="People with a Google Workspace account of a claimed domain join this organization on their first sign-in with Google. Only the owner manages this."
        >
          <SignInDomains />
        </SettingsSection>
      )}
      {can.org("incident.settings") && (
        <SettingsSection
          id="reopen-window"
          title="Reopening incidents"
          description="When a monitor recovers and fails again within this many minutes, its incident is reopened and the channels get a new down message instead of a new incident being opened. 0 always opens a new one."
        >
          <ReopenSettings />
        </SettingsSection>
      )}
      {can.org("incident.settings") && (
        <SettingsSection
          id="postmortem-template"
          title="Postmortem template"
          description="New postmortems start from this text. Existing ones are not changed."
        >
          <TemplateSettings kind="postmortem" />
        </SettingsSection>
      )}
      {can.org("incident.settings") && (
        <SettingsSection
          id="incident-template"
          title="Incident template"
          description="A new incident's summary starts from this text (Markdown). Clear it to go back to the built-in template."
        >
          <TemplateSettings kind="incident" />
        </SettingsSection>
      )}
      {can.org("incident.settings") && (
        <SettingsSection
          id="finding-template"
          title="Finding template"
          description="A new security finding's description starts from this text (Markdown). Clear it to go back to the built-in template."
        >
          <TemplateSettings kind="finding" />
        </SettingsSection>
      )}
      <SettingsSection id="appearance" title="Appearance" description="Saved in this browser only.">
        <Appearance />
      </SettingsSection>
      <SettingsSection id="account" title="Account">
        <div className="flex flex-col gap-1">
          <p>
            Signed in as{" "}
            <strong className="font-mono text-[14px] font-normal break-all">
              {auth.session?.user.login}
            </strong>
            . The password is managed outside the app.{" "}
            <Link to="/profile" className="underline underline-offset-3">
              Sign-in methods
            </Link>{" "}
            lists the providers you sign in with.
          </p>
          <p>
            <Link to="/members" className="underline underline-offset-3">
              Leave this organization
            </Link>
            .
          </p>
        </div>
      </SettingsSection>
    </section>
  );
}

const usageRows: { key: keyof Usage["limits"]; label: string }[] = [
  { key: "monitors", label: "Monitors" },
  { key: "heartbeats", label: "Heartbeat monitors" },
  { key: "channels", label: "Notification channels" },
  { key: "members", label: "Members and open invitations" },
  { key: "projects", label: "Projects" },
  { key: "statusPages", label: "Status pages in the fullest project" },
  { key: "specula", label: "Specula" },
  { key: "statusPageDomains", label: "Status page domains" },
];

function PlanUsage() {
  const usage = useUsage();
  if (usage.isPending) {
    return (
      <Loading label="Loading plan and usage…" className="gap-5 pt-1">
        <Skeleton className="h-5 w-28" />
        {usageRows.map((r) => (
          <Skeleton key={r.key} className="w-full" />
        ))}
      </Loading>
    );
  }
  if (usage.isError && !usage.data) {
    return (
      <ErrorState
        variant="section"
        title="Cannot load plan and usage"
        onRetry={() => void usage.refetch()}
      />
    );
  }
  return (
    <>
      <p className="pb-2 text-muted-foreground">
        Your organization is on the{" "}
        <strong className="text-[22px] font-semibold tracking-[-0.015em] text-foreground">
          {usage.data.plan.name}
        </strong>{" "}
        plan.
      </p>
      <div className="divide-y divide-border-faint border-t border-border-faint">
        {usageRows.map(({ key, label }) => (
          <Meter
            key={key}
            label={label}
            used={usage.data.usage[key]}
            limit={usage.data.limits[key]}
          />
        ))}
      </div>
    </>
  );
}

/** Which form is open below the list. */
type Editing =
  | { mode: "none" }
  | { mode: "create" }
  | { mode: "edit"; channel: Channel }
  /** Linking a Telegram group: a new channel, or another group for an existing one. */
  | { mode: "group"; channel?: Channel };

type TestResult = { channel: Channel } & (
  { ok: true; at: number } | { ok: false; message: string }
);

export function NotificationChannels() {
  const can = usePermissions();
  const canManage = can.anywhere("channel.manage");
  const queryClient = useQueryClient();
  const toast = useToast();
  const usage = useUsage();
  const channels = useQuery({ queryKey: queryKeys.channels, queryFn: () => listChannels() });
  const telegram = useQuery({
    queryKey: queryKeys.telegramAccount,
    queryFn: getTelegramAccount,
    enabled: canManage,
  });
  const projects = useProjectScope().projects.data?.items;
  const multiProject = (projects?.length ?? 0) > 1;
  const [editing, setEditing] = useState<Editing>({ mode: "none" });
  const [deleting, setDeleting] = useState<Channel | undefined>();
  const [result, setResult] = useState<TestResult | undefined>();

  const refresh = () => {
    void queryClient.invalidateQueries({ queryKey: queryKeys.channels });
    // Channels count against the plan, and deleting one changes monitors' selections.
    void queryClient.invalidateQueries({ queryKey: queryKeys.usage });
    void queryClient.invalidateQueries({ queryKey: queryKeys.monitors });
    // Project rows count channels.
    void queryClient.invalidateQueries({ queryKey: queryKeys.projects });
  };

  const test = useMutation({
    mutationFn: (c: Channel) => testChannel(c.id),
    onSuccess: (_, c) => setResult({ channel: c, ok: true, at: Date.now() }),
    onError: (err, c) => {
      setResult({ channel: c, ok: false, message: errorMessage(err) });
      // A revoked webhook marks the channel failed.
      void queryClient.invalidateQueries({ queryKey: queryKeys.channels });
    },
  });

  const remove = useMutation({
    mutationFn: (c: Channel) => deleteChannel(c.id),
    onSuccess: (_, c) => {
      setDeleting(undefined);
      if (editing.mode === "edit" && editing.channel.id === c.id) setEditing({ mode: "none" });
      if (result?.channel.id === c.id) setResult(undefined);
      refresh();
      toast(`Channel ${c.name} deleted`);
    },
    onError: (err) => toast(`Delete failed. ${errorMessage(err)}`, "error"),
  });

  if (channels.isPending) {
    return (
      <Loading label="Loading notification channels…" className="gap-4">
        <Skeleton className="w-3/4" />
        <Skeleton className="h-9 w-full" />
      </Loading>
    );
  }
  if (channels.isError) {
    return (
      <ErrorState
        variant="section"
        title="Cannot load notification channels"
        onRetry={() => void channels.refetch()}
      />
    );
  }

  const items = channels.data.items;
  const limit = usage.data?.limits.channels;
  const full = limit !== undefined && (usage.data?.usage.channels ?? items.length) >= limit;

  return (
    <div className="flex flex-col gap-6">
      {items.length === 0 ? (
        <EmptyNote>No notification channels yet. Notifications are off.</EmptyNote>
      ) : (
        <Table>
          <thead>
            <tr>
              <Th>Name</Th>
              <Th>Type</Th>
              {multiProject && <Th>Project</Th>}
              <Th>Events</Th>
              <Th>Mention</Th>
              <Th>Reminder</Th>
              <Th>Status</Th>
              {canManage && (
                <Th>
                  <span className="sr-only">Actions</span>
                </Th>
              )}
            </tr>
          </thead>
          <tbody>
            {items.map((c) => (
              <Tr key={c.id} tone={c.status === "failed" ? "down" : "default"}>
                <Td>
                  <span className="block min-w-[160px] font-medium break-words">{c.name}</span>
                </Td>
                <Td className="text-caption">{channelTypeLabel[c.type]}</Td>
                {multiProject && (
                  <Td className="text-caption">{channelScopeLabel(c.projectId, projects)}</Td>
                )}
                {c.configHidden ? (
                  <Td colSpan={3} className="text-caption text-muted-foreground">
                    Settings are managed by the organization.
                  </Td>
                ) : (
                  <>
                    <Td className="min-w-[160px] text-caption">{eventsLabel(c.events)}</Td>
                    <Td className="font-mono text-caption">
                      {c.mention.length > 0
                        ? c.mention.join(" ")
                        : c.type === "slack_webhook"
                          ? "None"
                          : "n/a"}
                    </Td>
                    <Td className="text-caption whitespace-nowrap">
                      {reminderLabel(c.reminderMinutes)}
                    </Td>
                  </>
                )}
                <Td>
                  {c.status === "active" ? (
                    <Badge tone="success">Active</Badge>
                  ) : (
                    <Badge tone="danger" icon={<TriangleShape size="small" />}>
                      Failed
                    </Badge>
                  )}
                </Td>
                {canManage && (
                  <Td>
                    <div className="flex justify-end gap-1">
                      {canManageChannelOf(can, c.projectId) && (
                        <>
                          <Button
                            variant="ghost"
                            size="small"
                            aria-label={`Edit ${c.name}`}
                            onClick={() => setEditing({ mode: "edit", channel: c })}
                          >
                            Edit
                          </Button>
                          <Button
                            variant="ghost"
                            size="small"
                            aria-label={`Send a test message to ${c.name}`}
                            busy={test.isPending && test.variables.id === c.id}
                            disabled={test.isPending}
                            onClick={() => test.mutate(c)}
                          >
                            Test
                          </Button>
                          <Button
                            variant="ghost-destructive"
                            size="small"
                            aria-label={`Delete ${c.name}`}
                            onClick={() => setDeleting(c)}
                          >
                            Delete
                          </Button>
                        </>
                      )}
                    </div>
                  </Td>
                )}
              </Tr>
            ))}
          </tbody>
        </Table>
      )}

      {items.some((c) => c.status === "failed") && (
        <p className="text-caption text-down">
          A failed channel was refused by the service behind it: its webhook or bot token was
          probably removed there, or the Telegram bot cannot write to the chat. Nothing is sent to
          it until you edit it: store a new webhook URL or bot token, or, once the bot can write to
          the chat, save the Telegram channel again. Link a failed Telegram group again.
        </p>
      )}

      {result?.ok && (
        <span role="status" className="flex items-center gap-2 text-[13px]">
          <DotShape size="large" className="text-success" />
          Test message sent to {result.channel.name} at {formatClock(result.at)}.{" "}
          {testHint[result.channel.type]}
        </span>
      )}
      {result && !result.ok && (
        <Alert title={`Test message to ${result.channel.name} failed.`}>{result.message}</Alert>
      )}

      {!canManage ? (
        <p className="text-caption text-muted-foreground">{ROLE_HINTS.manageChannels}</p>
      ) : editing.mode === "none" ? (
        <div className="flex flex-col items-start gap-2">
          <div className="flex flex-wrap gap-2">
            <Button
              variant={items.length === 0 ? "primary" : "secondary"}
              disabled={full}
              onClick={() => setEditing({ mode: "create" })}
            >
              Add channel
            </Button>
            {telegram.data?.botUsername && (
              <Button
                variant="secondary"
                disabled={full}
                onClick={() => setEditing({ mode: "group" })}
              >
                Link a Telegram group
              </Button>
            )}
          </div>
          {limit !== undefined && (
            <span className="text-caption text-muted-foreground">
              {full
                ? `Your plan allows ${countOf(limit, "notification channel", "notification channels")}, and the limit is reached. Delete a channel to add another.`
                : `${countOf(usage.data?.usage.channels ?? items.length, "channel", "channels")} of ${limit} on your plan.`}
            </span>
          )}
        </div>
      ) : editing.mode === "group" ? (
        <div className="max-w-[560px]">
          <TelegramGroupPanel
            channel={editing.channel}
            onClose={() => {
              setEditing({ mode: "none" });
              refresh();
            }}
          />
        </div>
      ) : (
        <div className="max-w-[560px]">
          <ChannelForm
            key={editing.mode === "edit" ? editing.channel.id : "new"}
            channel={editing.mode === "edit" ? editing.channel : undefined}
            onDone={() => {
              setEditing({ mode: "none" });
              refresh();
            }}
            onCancel={() => setEditing({ mode: "none" })}
            onLinkGroup={(channel) => setEditing({ mode: "group", channel })}
          />
        </div>
      )}

      {deleting && (
        <ConfirmDialog
          title={`Delete ${deleting.name}?`}
          confirmLabel="Delete channel"
          busy={remove.isPending}
          onConfirm={() => remove.mutate(deleting)}
          onCancel={() => setDeleting(undefined)}
        >
          <p>
            Its webhook URL or bot token is removed and alerts still queued for it are not sent.
            Monitors that selected only this channel then notify every active channel.
          </p>
        </ConfirmDialog>
      )}
    </div>
  );
}

/** What to look for after a test message. */
const testHint: Record<Channel["type"], string> = {
  slack_webhook: "Look for it in your Slack channel.",
  webhook: "Check what your endpoint received.",
  telegram: "Look for it in your Telegram chat.",
  telegram_bot: "Look for it in the Telegram group.",
};

/** The write-only field of each channel type: the webhook URL, or the bot token of Telegram. */
const secretFields = {
  slack_webhook: {
    field: "webhookUrl",
    label: "Slack webhook URL",
    newLabel: "New Slack webhook URL",
    storedLabel: "Webhook URL",
    hint: "Create an Incoming Webhook in Slack and paste its URL. It is stored encrypted and never shown again after saving.",
    newHint: "Replaces the stored webhook and reactivates a failed channel.",
    placeholder: "https://hooks.slack.com/services/…",
  },
  webhook: {
    field: "webhookUrl",
    label: "Webhook URL",
    newLabel: "New webhook URL",
    storedLabel: "Webhook URL",
    hint: "An https URL on a public host (port 443). It is stored encrypted and never shown again after saving.",
    newHint: "Replaces the stored URL and reactivates a failed channel.",
    placeholder: "https://example.com/hooks/…",
  },
  telegram: {
    field: "botToken",
    label: "Bot token",
    newLabel: "New bot token",
    storedLabel: "Bot token",
    hint: "In Telegram, send /newbot to @BotFather and paste the token it returns. It is stored encrypted and never shown again after saving.",
    newHint: "Replaces the stored token and reactivates a failed channel.",
    placeholder: "123456:ABC-DEF…",
  },
} as const;

const nameFields: Record<Channel["type"], { hint: string; placeholder: string }> = {
  slack_webhook: {
    hint: "Usually the Slack channel, such as #ops-alerts.",
    placeholder: "#ops-alerts",
  },
  webhook: {
    hint: "A label for this endpoint, such as Incident tool.",
    placeholder: "Incident tool",
  },
  telegram: { hint: "Usually the Telegram chat, such as Ops alerts.", placeholder: "Ops alerts" },
  telegram_bot: { hint: "Usually the Telegram group.", placeholder: "Ops alerts" },
};

/** Creates a channel, or edits one (the stored secret is kept unless a new one is typed). */
function ChannelForm({
  channel,
  onDone,
  onCancel,
  onLinkGroup,
}: {
  channel?: Channel;
  onDone: () => void;
  onCancel: () => void;
  onLinkGroup: (channel: Channel) => void;
}) {
  const toast = useToast();
  const queryClient = useQueryClient();
  const creating = channel === undefined;
  const { defaultProject } = useChannelProjects();
  const [opened] = useState(channel ? valuesFromChannel(channel) : emptyChannelForm);
  const [values, setValues] = useState<ChannelFormValues>(opened);
  const [errors, setErrors] = useState<ChannelFormErrors>({});
  const [general, setGeneral] = useState<string | undefined>();
  // Editing keeps the stored webhook or bot token until the user asks to replace it.
  const [replacing, setReplacing] = useState(creating);
  const secretInput = useRef<HTMLInputElement>(null);
  const nameInput = useRef<HTMLInputElement>(null);
  useEffect(() => {
    nameInput.current?.focus();
  }, []);
  useEffect(() => {
    if (replacing && !creating) secretInput.current?.focus();
  }, [replacing, creating]);

  const save = useMutation({
    mutationFn: (v: ChannelFormValues) => {
      if (creating)
        return createChannel(toChannelCreate({ ...v, project: v.project || defaultProject }));
      return updateChannel(channel.id, {
        ...toChannelUpdate(opened, v),
        // Saving the chat turns a failed channel on again, also when the ID is the same.
        ...(channel.type === "telegram" && channel.status === "failed"
          ? { chatId: v.chatId.trim() }
          : {}),
      });
    },
    onSuccess: (saved) => {
      // The URL and the token are secrets: they are never shown again after saving.
      setValues((v) => ({ ...v, webhookUrl: "", botToken: "" }));
      save.reset();
      toast(creating ? `Channel ${saved.name} added` : "Changes saved");
      onDone();
    },
    onError: (err) => {
      // A plan-limit refusal means the cached usage is stale.
      void queryClient.invalidateQueries({ queryKey: queryKeys.usage });
      const fields: ChannelFormErrors = {};
      if (err instanceof ApiError) {
        for (const [field, message] of Object.entries(err.fieldErrorMap())) {
          const raw = field.split(".")[0]!;
          const key = raw === "projectId" || raw === "organizationWide" ? "project" : raw;
          if (key in values) fields[key as keyof ChannelFormValues] ??= message;
        }
      }
      setErrors(fields);
      setGeneral(Object.keys(fields).length > 0 ? undefined : errorMessage(err));
    },
  });

  function update<K extends keyof ChannelFormValues>(key: K, value: ChannelFormValues[K]) {
    patch({ [key]: value });
  }

  function patch(changes: Partial<ChannelFormValues>) {
    setValues((v) => ({ ...v, ...changes }));
    setErrors((e) => {
      const next = { ...e };
      for (const key of Object.keys(changes) as (keyof ChannelFormValues)[]) delete next[key];
      return next;
    });
  }

  const secret = values.type === "telegram_bot" ? undefined : secretFields[values.type];

  function onSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    const found = validateChannelForm(values, creating);
    setErrors(found);
    setGeneral(undefined);
    if (Object.keys(found).length === 0) save.mutate(values);
  }

  return (
    <form
      onSubmit={onSubmit}
      noValidate
      aria-labelledby="channel-form-heading"
      className="flex flex-col gap-5 surface p-4"
    >
      <h3 id="channel-form-heading" className="text-lead font-semibold">
        {creating ? "Add channel" : `Edit ${channel.name}`}
      </h3>
      {general && <Alert title="Could not save the channel.">{general}</Alert>}
      <fieldset disabled={save.isPending} className="flex min-w-0 flex-col gap-5">
        {creating && (
          <Segmented
            label="Channel type"
            name="type"
            value={values.type}
            onChange={(type) => patch({ type, webhookUrl: "", botToken: "" })}
            options={[
              { value: "slack_webhook", label: "Slack" },
              { value: "telegram", label: "Telegram" },
              { value: "webhook", label: "Webhook" },
            ]}
          />
        )}

        <Field label="Name" hint={nameFields[values.type].hint} error={errors.name}>
          {(c) => (
            <Input
              {...c}
              ref={nameInput}
              name="name"
              autoComplete="off"
              maxLength={CHANNEL_NAME_MAX * 2}
              placeholder={nameFields[values.type].placeholder}
              value={values.name}
              onChange={(e) => update("name", e.target.value)}
            />
          )}
        </Field>

        {!secret ? (
          channel && (
            <div className="flex flex-col items-start gap-1.5">
              <p className="text-caption text-muted-foreground">
                Linked to the Telegram group <span className="font-mono">{channel.chatId}</span>.
                Everybody in the group reads the messages. Restricted and security incidents are
                never sent there.
              </p>
              <Button variant="secondary" size="small" onClick={() => onLinkGroup(channel)}>
                Link again or to another group
              </Button>
            </div>
          )
        ) : replacing ? (
          <Field
            label={creating ? secret.label : secret.newLabel}
            hint={creating ? secret.hint : secret.newHint}
            error={errors[secret.field]}
          >
            {(c) => (
              <Input
                {...c}
                ref={secretInput}
                name={secret.field}
                type="text"
                mono
                secret
                autoComplete="off"
                spellCheck={false}
                autoCapitalize="off"
                placeholder={secret.placeholder}
                value={values[secret.field]}
                onChange={(e) => update(secret.field, e.target.value)}
              />
            )}
          </Field>
        ) : (
          <WriteOnlyValue
            label={secret.storedLabel}
            hint="Stored encrypted. It cannot be shown again, only replaced."
            onReplace={() => setReplacing(true)}
          />
        )}

        {values.type === "telegram" && (
          <Field
            label="Chat ID"
            hint="Add the bot to the group or channel, or press Start in a private chat with it. The chat ID is then the chat.id value in the answer of the Bot API method getUpdates; a group ID starts with a minus sign. A public channel or group also works as @name."
            error={errors.chatId}
          >
            {(c) => (
              <Input
                {...c}
                name="chatId"
                mono
                autoComplete="off"
                spellCheck={false}
                autoCapitalize="off"
                placeholder="-1001234567890"
                value={values.chatId}
                onChange={(e) => update("chatId", e.target.value)}
              />
            )}
          </Field>
        )}

        {values.type === "webhook" && (
          <WebhookFields values={values} errors={errors} onChange={patch} />
        )}

        <fieldset className="flex flex-col gap-1">
          <legend className="pb-1.5 text-caption font-medium">Events</legend>
          {channelEvents.map((e) => (
            <Checkbox
              key={e.value}
              name="events"
              value={e.value}
              label={e.label}
              checked={values.events.includes(e.value)}
              onChange={(ev) =>
                update(
                  "events",
                  ev.target.checked
                    ? [...values.events, e.value]
                    : values.events.filter((x) => x !== e.value),
                )
              }
            />
          ))}
          {errors.events && (
            <span role="alert" className="text-caption text-down">
              {errors.events}
            </span>
          )}
          <span className="pt-1 text-caption text-muted-foreground">
            The incident events are about incidents people open by hand in the channel&apos;s
            project: opened, a public update or a status change, and resolved. Internal notes are
            never sent, and organization-wide channels do not get these events.
          </span>
        </fieldset>

        {values.type !== "telegram_bot" && (
          <Checkbox
            name="allowRestricted"
            label="Also send restricted security incidents"
            description="Off: this channel never hears of a restricted incident, not even its title. On: it gets their events like any other incident's, so choose a channel only the right people read."
            checked={values.allowRestricted}
            onChange={(e) => update("allowRestricted", e.target.checked)}
          />
        )}

        <ChannelProjectField
          value={values.project || defaultProject}
          error={errors.project}
          onChange={(project) => update("project", project)}
        />

        {values.type === "slack_webhook" && (
          <Field
            label="Mention (optional)"
            hint="Up to 3 of @here, @channel, <!subteam^ID> (a user group) or <@UID> (a user), separated by spaces. Used in down alerts and reminders only."
            error={errors.mention}
          >
            {(c) => (
              <Input
                {...c}
                name="mention"
                mono
                autoComplete="off"
                spellCheck={false}
                autoCapitalize="off"
                placeholder="@here"
                value={values.mention}
                onChange={(e) => update("mention", e.target.value)}
              />
            )}
          </Field>
        )}

        <Field
          label="Reminder every (minutes)"
          hint={`0 turns reminders off. Otherwise 5 to ${REMINDER_MAX} minutes between reminders while a monitor stays down and nobody acknowledged the incident.`}
          error={errors.reminderMinutes}
        >
          {(c) => (
            <Input
              {...c}
              name="reminderMinutes"
              type="number"
              inputMode="numeric"
              min={0}
              max={REMINDER_MAX}
              mono
              end="min"
              className="sm:w-40"
              value={values.reminderMinutes}
              onChange={(e) => update("reminderMinutes", e.target.value)}
            />
          )}
        </Field>
      </fieldset>

      <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
        <Button type="submit" busy={save.isPending}>
          {save.isPending ? "Saving…" : creating ? "Add channel" : "Save channel"}
        </Button>
        <Button variant="ghost" onClick={onCancel}>
          Cancel
        </Button>
      </div>
    </form>
  );
}

function Appearance() {
  const [theme, setTheme] = useTheme();
  return (
    <div className="flex flex-col items-start gap-2">
      <Segmented
        label="Theme"
        name="theme"
        value={theme}
        onChange={setTheme}
        options={[
          { value: "system", label: "System" },
          { value: "light", label: "Light" },
          { value: "dark", label: "Dark" },
        ]}
      />
      <span className="text-caption text-muted-foreground">
        System follows your device&apos;s light or dark mode.
      </span>
    </div>
  );
}
