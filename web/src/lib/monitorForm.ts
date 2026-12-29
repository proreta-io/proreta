import { ApiError, errorMessage } from "../api/client";
import type {
  Channel,
  HttpMonitor,
  MonitorCreate,
  MonitorDetail,
  MonitorLocationInput,
  MonitorUpdate,
} from "../api/endpoints";
import { formatDuration } from "./format";
import {
  DEFAULT_GRACE,
  DEFAULT_INTERVAL,
  GRACE_MAX,
  INTERVAL_MAX,
  INTERVAL_MIN,
} from "./heartbeat";

export type MonitorKind = "http" | "tcp" | "heartbeat";

export const METHODS = ["GET", "HEAD", "POST", "PUT", "PATCH", "DELETE"] as const;
export type Method = (typeof METHODS)[number];
/** Methods that may carry a body; the others are read-only by convention. */
export const BODY_METHODS: readonly Method[] = ["POST", "PUT", "PATCH", "DELETE"];
export const isSafeMethod = (m: Method) => m === "GET" || m === "HEAD";
export const MAX_HEADERS = 10;
export const BODY_MAX_BYTES = 64 * 1024;
const HEADER_NAME = /^[!#$%&'*+.^_`|~0-9A-Za-z-]+$/;
const DENIED_HEADER =
  /^(host|content-length|transfer-encoding|connection|upgrade|te|trailer|expect|proxy-.*)$/i;

/**
 * One custom header row. A stored header keeps its secret value on the server: its `value` stays
 * empty unless the user types a new one.
 */
export interface HeaderRow {
  name: string;
  value: string;
  /** The monitor already has a value stored for this header name. */
  stored: boolean;
}

export const SEND_ENCODINGS = ["text", "hex", "base64"] as const;
export type SendEncoding = (typeof SEND_ENCODINGS)[number];
export const SEND_MAX_BYTES = 4096;
export const EXPECT_MAX = 512;
export const READ_TIMEOUT_DEFAULT = "5";
export const MAX_RESPONSE_DEFAULT = "4096";
export const MAX_RESPONSE_LIMIT = 64 * 1024;

export type ContentMode = NonNullable<HttpMonitor["content"]>["mode"];
export const CONTENT_MAX = 512;
export const CONTENT_FIELD_MAX = 256;
export const RESPONSE_MS_MAX = 10_000;

export interface MonitorFormValues {
  type: MonitorKind;
  name: string;
  url: string;
  expectedMode: "2xx" | "exact";
  expectedCode: string;
  method: Method;
  headers: HeaderRow[];
  /** The request body as typed; only sent when `bodyDirty`. */
  body: string;
  /** The monitor stores a body (hidden); it is kept unless `bodyDirty`. */
  bodyStored: boolean;
  bodyDirty: boolean;
  /** What the body of an http answer must (not) contain; an empty value means no rule. */
  contentMode: ContentMode;
  contentField: string;
  contentValue: string;
  /** The monitor has a stored rule, so an emptied value must send the removal. */
  contentStored: boolean;
  /** The response time limit in milliseconds, as typed; empty means none. */
  maxResponseMs: string;
  maxResponseStored: boolean;
  failureThreshold: number;
  notificationsEnabled: boolean;
  /** Whether status pages list the monitor's incidents. */
  incidentsOnStatusPage: boolean;
  incidentsEnabled: boolean;
  /** Whether its incidents can page the person on call. */
  pageOnCall: boolean;
  /** Selected notification channels; none means the active channels of the project. */
  channelIds: string[];
  /** The monitor's project; empty lets the server use the Default project. */
  projectId: string;
  /** The Specula the monitor runs at; empty runs it from Proreta's own worker. */
  speculaId: string;
  /** TCP fields, as typed: the host (no scheme or port) and the port number. */
  host: string;
  port: string;
  /** What a tcp check sends after it connects; only sent when `sendDirty`. */
  sendEncoding: SendEncoding;
  send: string;
  /** The monitor stores bytes to send (hidden); they are kept unless `sendDirty`. */
  sendStored: boolean;
  sendDirty: boolean;
  /** What the reply must contain, and how the limits of the read are set (as typed). */
  expectMode: "contains" | "regex";
  expectValue: string;
  /** The monitor has a stored rule, so an emptied field must send the removal. */
  expectStored: boolean;
  readTimeoutSeconds: string;
  maxResponseBytes: string;
  /** Heartbeat fields, as typed (seconds). */
  expectedIntervalSeconds: string;
  graceSeconds: string;
}

export const formFields = [
  "type",
  "name",
  "url",
  "expectedStatus",
  "method",
  "headers",
  "body",
  "content",
  "contentField",
  "maxResponseMs",
  "failureThreshold",
  "notificationsEnabled",
  "incidentsOnStatusPage",
  "incidentsEnabled",
  "pageOnCall",
  "channelIds",
  "projectId",
  "speculaId",
  "host",
  "port",
  "send",
  "expect",
  "readTimeoutSeconds",
  "maxResponseBytes",
  "expectedIntervalSeconds",
  "graceSeconds",
] as const;
export type FormField = (typeof formFields)[number];
export type MonitorFormErrors = Partial<Record<FormField, string>>;

/** The form field of a server field error; the type's settings are in `http` and `heartbeat`. */
const serverFields: Record<string, FormField> = {
  "http.url": "url",
  "location.speculaId": "speculaId",
  "http.expectedStatus": "expectedStatus",
  "http.method": "method",
  "http.headers": "headers",
  "http.body": "body",
  "http.content": "content",
  "http.maxResponseMs": "maxResponseMs",
  "http.failureThreshold": "failureThreshold",
  "tcp.host": "host",
  "tcp.port": "port",
  "tcp.failureThreshold": "failureThreshold",
  "tcp.send": "send",
  "tcp.expect": "expect",
  "tcp.readTimeoutSeconds": "readTimeoutSeconds",
  "tcp.maxResponseBytes": "maxResponseBytes",
  "heartbeat.expectedIntervalSeconds": "expectedIntervalSeconds",
  "heartbeat.graceSeconds": "graceSeconds",
};

export const NAME_MAX = 80;
export const URL_MAX = 2048;

/** `2xx`, an exact code 200-299, or an exact code 400-599 (1xx and 3xx are rejected). */
export const EXPECTED_STATUS_PATTERN = /^(2xx|2[0-9]{2}|[45][0-9]{2})$/;
export const EXPECTED_STATUS_MESSAGE = "Use 2xx, a code from 200 to 299, or a code from 400 to 599";

export const emptyMonitorForm: MonitorFormValues = {
  type: "http",
  name: "",
  url: "",
  expectedMode: "2xx",
  expectedCode: "200",
  method: "GET",
  headers: [],
  body: "",
  bodyStored: false,
  bodyDirty: false,
  contentMode: "contains",
  contentField: "",
  contentValue: "",
  contentStored: false,
  maxResponseMs: "",
  maxResponseStored: false,
  failureThreshold: 2,
  notificationsEnabled: true,
  incidentsOnStatusPage: true,
  incidentsEnabled: true,
  pageOnCall: true,
  channelIds: [],
  projectId: "",
  speculaId: "",
  host: "",
  port: "",
  sendEncoding: "text",
  send: "",
  sendStored: false,
  sendDirty: false,
  expectMode: "contains",
  expectValue: "",
  expectStored: false,
  readTimeoutSeconds: READ_TIMEOUT_DEFAULT,
  maxResponseBytes: MAX_RESPONSE_DEFAULT,
  expectedIntervalSeconds: String(DEFAULT_INTERVAL),
  graceSeconds: String(DEFAULT_GRACE),
};

export function valuesFromMonitor(m: MonitorDetail): MonitorFormValues {
  const expected = m.http?.expectedStatus ?? "2xx";
  const exact = expected !== "2xx";
  return {
    type: m.type,
    name: m.name,
    url: m.http?.url ?? "",
    expectedMode: exact ? "exact" : "2xx",
    expectedCode: exact ? expected : "200",
    method: m.http?.method ?? "GET",
    headers: (m.http?.headerNames ?? []).map((name) => ({ name, value: "", stored: true })),
    body: "",
    bodyStored: m.http?.bodySet ?? false,
    bodyDirty: false,
    contentMode: m.http?.content?.mode ?? "contains",
    contentField: m.http?.content?.field ?? "",
    contentValue: m.http?.content?.value ?? "",
    contentStored: m.http?.content !== undefined,
    maxResponseMs: m.http?.maxResponseMs === undefined ? "" : String(m.http.maxResponseMs),
    maxResponseStored: m.http?.maxResponseMs !== undefined,
    failureThreshold:
      m.http?.failureThreshold ?? m.tcp?.failureThreshold ?? emptyMonitorForm.failureThreshold,
    notificationsEnabled: m.notificationsEnabled,
    incidentsOnStatusPage: m.incidentsOnStatusPage,
    incidentsEnabled: m.incidentsEnabled,
    pageOnCall: m.pageOnCall,
    channelIds: m.channelIds,
    projectId: m.projectId,
    speculaId: m.location?.speculaId ?? "",
    host: m.tcp?.host ?? "",
    port: m.tcp ? String(m.tcp.port) : "",
    sendEncoding: "text",
    send: "",
    sendStored: m.tcp?.sendSet ?? false,
    sendDirty: false,
    expectMode: m.tcp?.expect?.mode ?? "contains",
    expectValue: m.tcp?.expect?.value ?? "",
    expectStored: m.tcp?.expect !== undefined,
    readTimeoutSeconds: String(m.tcp?.readTimeoutSeconds ?? READ_TIMEOUT_DEFAULT),
    maxResponseBytes: String(m.tcp?.maxResponseBytes ?? MAX_RESPONSE_DEFAULT),
    expectedIntervalSeconds: String(m.heartbeat?.expectedIntervalSeconds ?? DEFAULT_INTERVAL),
    graceSeconds: String(m.heartbeat?.graceSeconds ?? DEFAULT_GRACE),
  };
}

/**
 * Drops selected channels that are not in the live channel list (deleted since the monitor was
 * loaded). Without a loaded list the selection is sent unchanged and the server decides.
 */
export function keepLiveChannels(
  v: MonitorFormValues,
  live: Channel[] | undefined,
): MonitorFormValues {
  if (!live) return v;
  const ids = new Set(live.map((c) => c.id));
  return { ...v, channelIds: v.channelIds.filter((id) => ids.has(id)) };
}

/** A whole number within [min, max], or undefined. */
function seconds(raw: string, min: number, max: number): number | undefined {
  const value = raw.trim();
  if (!/^[0-9]+$/.test(value)) return undefined;
  const n = Number(value);
  return n >= min && n <= max ? n : undefined;
}

/**
 * Mirrors the server's URL policy that can be checked without DNS. From Proreta's own worker:
 * https, no credentials, port 443. At a Specula, inside your network: http or https, any port.
 */
export function validateMonitorUrl(raw: string, specula = false): string | undefined {
  const value = raw.trim();
  if (!value) return "Enter a URL.";
  if (value.length > URL_MAX) return `Use ${URL_MAX} characters or fewer.`;
  let url: URL;
  try {
    url = new URL(value);
  } catch {
    return "Enter a full URL, such as https://example.com/health.";
  }
  if (specula) {
    if (url.protocol !== "https:" && url.protocol !== "http:")
      return "Use an http:// or https:// URL.";
  } else if (url.protocol !== "https:") return "Use an https:// URL.";
  if (!url.hostname) return "Enter a host name.";
  if (url.username || url.password) return "Remove the user name and password from the URL.";
  // URL drops the default port, so any remaining port is not 443.
  if (!specula && url.port !== "") return "Only port 443 is allowed.";
  return undefined;
}

export const HOST_MAX = 255;

/** A host name or IP address on its own; the server applies the rules of the location. */
export function validateHost(raw: string): string | undefined {
  const value = raw.trim();
  if (!value) return "Enter a host name or an IP address.";
  if (value.length > HOST_MAX) return `Use ${HOST_MAX} characters or fewer.`;
  if (/[/?#@\s]/.test(value)) return "Enter only the host: no http://, path, user name or spaces.";
  return undefined;
}

/** A whole port number from 1 to 65535. */
export function validatePort(raw: string): string | undefined {
  const n = /^[0-9]+$/.test(raw.trim()) ? Number(raw.trim()) : 0;
  return n >= 1 && n <= 65535 ? undefined : "Enter a port from 1 to 65535.";
}

/** The bytes `send` stands for in its encoding, or a message saying what is wrong with it. */
export function decodeSend(encoding: SendEncoding, raw: string): Uint8Array | string {
  if (encoding === "text") return new TextEncoder().encode(raw);
  if (encoding === "hex") {
    const hex = raw.replace(/\s+/g, "");
    if (!/^([0-9a-fA-F]{2})+$/.test(hex)) return "Enter hex digits in pairs, such as 0000001a7b.";
    return Uint8Array.from(hex.match(/../g)!, (b) => parseInt(b, 16));
  }
  try {
    return Uint8Array.from(atob(raw.trim()), (c) => c.charCodeAt(0));
  } catch {
    return "Enter valid base64.";
  }
}

/** Whether the check has a probe once saved: bytes to send (typed or stored) or a reply to expect. */
export const hasProbe = (v: MonitorFormValues) =>
  v.expectValue !== "" || (v.sendDirty ? v.send !== "" : v.sendStored);

const TARGET_MOVED =
  "the host, the scheme or the location changed: enter the value again, or remove it.";

/** Mirrors the server: a new host or location, or http after https, needs the stored secrets again. */
function targetMoved(opened: MonitorFormValues, v: MonitorFormValues): boolean {
  const from = new URL(opened.url);
  const to = new URL(v.url.trim());
  return (
    opened.speculaId !== v.speculaId ||
    from.host !== to.host ||
    (from.protocol === "https:" && to.protocol === "http:")
  );
}

/** `opened` is what the form of an existing monitor opened with. */
export function validateMonitorForm(
  v: MonitorFormValues,
  opened?: MonitorFormValues,
): MonitorFormErrors {
  const errors: MonitorFormErrors = {};
  const name = v.name.trim();
  if (!name) errors.name = "Enter a name.";
  else if ([...name].length > NAME_MAX) errors.name = `Use ${NAME_MAX} characters or fewer.`;
  if (v.type === "heartbeat") {
    if (seconds(v.expectedIntervalSeconds, INTERVAL_MIN, INTERVAL_MAX) === undefined) {
      errors.expectedIntervalSeconds = `Enter whole seconds from ${INTERVAL_MIN} to ${INTERVAL_MAX}.`;
    }
    if (seconds(v.graceSeconds, 0, GRACE_MAX) === undefined) {
      errors.graceSeconds = `Enter whole seconds from 0 to ${GRACE_MAX}.`;
    }
    return errors;
  }
  if (v.type === "tcp") {
    const hostError = validateHost(v.host);
    if (hostError) errors.host = hostError;
    const portError = validatePort(v.port);
    if (portError) errors.port = portError;
    if (![1, 2, 3].includes(v.failureThreshold)) {
      errors.failureThreshold = "Choose 1, 2 or 3 failed checks.";
    }
    const sending = v.sendDirty ? v.send !== "" : v.sendStored;
    if (v.sendDirty && v.send !== "") {
      const bytes = decodeSend(v.sendEncoding, v.send);
      if (typeof bytes === "string") errors.send = bytes;
      else if (bytes.length > SEND_MAX_BYTES) errors.send = `Use ${SEND_MAX_BYTES} bytes or fewer.`;
    }
    if (sending && v.expectValue === "") errors.expect = "Enter what the reply must contain.";
    else if ([...v.expectValue].length > EXPECT_MAX) {
      errors.expect = `Use ${EXPECT_MAX} characters or fewer.`;
    }
    if (hasProbe(v)) {
      if (seconds(v.readTimeoutSeconds, 1, 10) === undefined) {
        errors.readTimeoutSeconds = "Enter whole seconds from 1 to 10.";
      }
      if (seconds(v.maxResponseBytes, 1, MAX_RESPONSE_LIMIT) === undefined) {
        errors.maxResponseBytes = `Enter a number of bytes from 1 to ${MAX_RESPONSE_LIMIT}.`;
      }
    }
    return errors;
  }
  const urlError = validateMonitorUrl(v.url, v.speculaId !== "");
  if (urlError) errors.url = urlError;
  if (v.expectedMode === "exact" && !EXPECTED_STATUS_PATTERN.test(v.expectedCode.trim())) {
    errors.expectedStatus = EXPECTED_STATUS_MESSAGE;
  }
  if (![1, 2, 3].includes(v.failureThreshold)) {
    errors.failureThreshold = "Choose 1, 2 or 3 failed checks.";
  }
  const headersError = validateHeaders(v.headers);
  if (headersError) errors.headers = headersError;
  const allowsBody = BODY_METHODS.includes(v.method);
  if (!allowsBody && (v.bodyDirty ? v.body !== "" : v.bodyStored || v.body !== "")) {
    errors.body = `A ${v.method} request cannot have a body. Choose another method or remove the body.`;
  } else if (new TextEncoder().encode(v.body).length > BODY_MAX_BYTES) {
    errors.body = "Use 64 KiB or less.";
  }
  if (opened && !urlError && targetMoved(opened, v)) {
    const kept = v.headers.findIndex((h) => h.stored && h.value === "");
    if (kept >= 0) errors.headers ??= `Header ${kept + 1}: ${TARGET_MOVED}`;
    if (v.bodyStored && !v.bodyDirty) errors.body ??= capitalize(TARGET_MOVED);
  }
  const jsonField = v.contentMode === "json_field" ? v.contentField.trim() : "";
  if (v.contentValue !== "" && v.method === "HEAD") {
    errors.content = "The answer to HEAD has no body. Choose another method or empty this field.";
  } else if ([...v.contentValue].length > CONTENT_MAX) {
    errors.content = `Use ${CONTENT_MAX} characters or fewer.`;
  } else if (jsonField !== "" && v.contentValue === "") {
    errors.content = "Enter the value of the field, or empty the field too.";
  }
  if (v.contentValue !== "" && v.contentMode === "json_field" && !validJsonPath(jsonField)) {
    errors.contentField =
      "Enter up to 10 names separated by dots, such as status or checks.0.status.";
  }
  if (v.maxResponseMs.trim() !== "" && seconds(v.maxResponseMs, 1, RESPONSE_MS_MAX) === undefined) {
    errors.maxResponseMs = `Enter whole milliseconds from 1 to ${RESPONSE_MS_MAX}, or leave it empty.`;
  }
  return errors;
}

function validJsonPath(path: string): boolean {
  const parts = path.split(".");
  return [...path].length <= CONTENT_FIELD_MAX && parts.length <= 10 && !parts.includes("");
}

/** Mirrors the server's header rules that can be checked without it. */
export function validateHeaders(rows: HeaderRow[]): string | undefined {
  if (rows.length > MAX_HEADERS) return `Use at most ${MAX_HEADERS} headers.`;
  const seen = new Set<string>();
  for (const [i, r] of rows.entries()) {
    const name = r.name.trim();
    const n = i + 1;
    if (!name || name.length > 64 || !HEADER_NAME.test(name)) {
      return `Header ${n}: enter a valid header name, such as Authorization.`;
    }
    if (DENIED_HEADER.test(name)) return `Header ${n}: ${name} cannot be set.`;
    if (seen.has(name.toLowerCase())) return `Header ${n}: ${name} is already set.`;
    seen.add(name.toLowerCase());
    if (!r.stored && r.value === "") return `Header ${n}: enter a value.`;
    if (r.value.length > 2048) return `Header ${n}: use 2048 characters or fewer for the value.`;
    // eslint-disable-next-line no-control-regex -- the server refuses control characters in values.
    if (/[\u0000-\u0008\u000a-\u001f\u007f]/.test(r.value)) {
      return `Header ${n}: the value must not contain line breaks or control characters.`;
    }
  }
  return undefined;
}

/** The settings sub-object of the form's type, as create and PATCH send it. */
function settings(
  v: MonitorFormValues,
): Pick<MonitorCreate, "http"> | Pick<MonitorCreate, "tcp"> | Pick<MonitorCreate, "heartbeat"> {
  if (v.type === "tcp") {
    const tcp: NonNullable<MonitorCreate["tcp"]> = {
      host: v.host.trim(),
      port: Number(v.port.trim()),
      failureThreshold: v.failureThreshold,
    };
    // An empty value removes a stored rule.
    if (v.expectValue !== "" || v.expectStored) {
      tcp.expect = { mode: v.expectMode, value: v.expectValue };
    }
    // Stored bytes are kept unless replaced; an empty replacement removes them.
    if (v.sendDirty || (!v.sendStored && v.send !== "")) {
      tcp.send = { encoding: v.sendEncoding, value: v.send };
    }
    if (hasProbe(v)) {
      tcp.readTimeoutSeconds = Number(v.readTimeoutSeconds.trim());
      tcp.maxResponseBytes = Number(v.maxResponseBytes.trim());
    }
    return { tcp };
  }
  if (v.type === "heartbeat") {
    return {
      heartbeat: {
        expectedIntervalSeconds: Number(v.expectedIntervalSeconds.trim()),
        graceSeconds: Number(v.graceSeconds.trim()),
      },
    };
  }
  const send: Partial<NonNullable<MonitorCreate["http"]>> = {
    method: v.method,
    headers: v.headers.map((h) => {
      const name = h.name.trim();
      // A stored header with no new value keeps what the server has.
      return h.stored && h.value === "" ? { name } : { name, value: h.value };
    }),
  };
  if (v.bodyDirty || (!v.bodyStored && v.body !== "")) send.body = v.body;
  // An empty value removes a stored rule, 0 removes a stored limit.
  if (v.contentValue !== "" || v.contentStored) {
    send.content = {
      mode: v.contentMode,
      value: v.contentValue,
      ...(v.contentMode === "json_field" ? { field: v.contentField.trim() } : {}),
    };
  }
  if (v.maxResponseMs.trim() !== "" || v.maxResponseStored) {
    send.maxResponseMs = Number(v.maxResponseMs.trim());
  }
  return {
    http: {
      url: v.url.trim(),
      expectedStatus: v.expectedMode === "2xx" ? "2xx" : v.expectedCode.trim(),
      failureThreshold: v.failureThreshold,
      ...send,
    },
  };
}

const locationOf = (v: MonitorFormValues): MonitorLocationInput =>
  v.speculaId ? { type: "specula", speculaId: v.speculaId } : { type: "cloud" };

/** The PATCH body: every field of the form, the settings in the sub-object of the type. */
export function toMonitorRequest(v: MonitorFormValues): MonitorUpdate {
  return {
    name: v.name.trim(),
    notificationsEnabled: v.notificationsEnabled,
    incidentsOnStatusPage: v.incidentsOnStatusPage,
    incidentsEnabled: v.incidentsEnabled,
    pageOnCall: v.pageOnCall,
    channelIds: v.channelIds,
    ...(v.projectId ? { projectId: v.projectId } : {}),
    // Heartbeats have no location.
    ...(v.type !== "heartbeat" ? { location: locationOf(v) } : {}),
    ...settings(v),
  };
}

/** The entries of `after` that differ from `before`. */
export function changedOf<T extends object>(before: T, after: T): Partial<T> {
  return Object.fromEntries(
    Object.entries(after).filter(
      ([k, v]) => JSON.stringify(v) !== JSON.stringify(before[k as keyof T]),
    ),
  ) as Partial<T>;
}

/**
 * The PATCH body of an edit: only what differs from `opened`, the values the form opened with, so
 * a save does not undo what a colleague changed since. A list or a rule is one value, sent whole.
 */
export function toMonitorChanges(opened: MonitorFormValues, v: MonitorFormValues): MonitorUpdate {
  const before = toMonitorRequest(opened);
  const { http, tcp, heartbeat, ...rest } = changedOf(before, toMonitorRequest(v));
  return {
    ...rest,
    ...(http ? { http: changedOf(before.http ?? {}, http) } : {}),
    ...(tcp ? { tcp: changedOf(before.tcp ?? {}, tcp) } : {}),
    ...(heartbeat ? { heartbeat: changedOf(before.heartbeat ?? {}, heartbeat) } : {}),
  };
}

/**
 * Moving to another project keeps only the selected channels that a monitor of that project may
 * use: organization-wide ones and the new project's. Unknown ids are kept for the server to
 * decide.
 */
export function channelsForProject(
  selected: string[],
  projectId: string,
  known: Channel[] | undefined,
): string[] {
  return selected.filter((id) => {
    const c = known?.find((k) => k.id === id);
    return !c || c.projectId === null || c.projectId === projectId;
  });
}

/** The create body: the type and its settings sub-object. */
export function toCreateRequest(v: MonitorFormValues): MonitorCreate {
  return {
    type: v.type,
    name: v.name.trim(),
    notificationsEnabled: v.notificationsEnabled,
    incidentsOnStatusPage: v.incidentsOnStatusPage,
    incidentsEnabled: v.incidentsEnabled,
    pageOnCall: v.pageOnCall,
    channelIds: v.channelIds,
    ...(v.projectId ? { projectId: v.projectId } : {}),
    ...(v.type !== "heartbeat" && v.speculaId ? { location: locationOf(v) } : {}),
    ...settings(v),
  };
}

/**
 * Splits a failed save into messages for form fields and one general message. Field errors for
 * fields the form does not show (for example `http.intervalSeconds`) go into the general message.
 */
export function mapServerErrors(err: unknown): {
  fields: MonitorFormErrors;
  general?: string;
} {
  if (!(err instanceof ApiError)) return { fields: {}, general: errorMessage(err) };
  const fields: MonitorFormErrors = {};
  const other: string[] = [];
  for (const fe of err.fieldErrors) {
    const header = /^http\.headers\[(\d+)\]\.(name|value)$/.exec(fe.field);
    if (header) {
      fields.headers ??= `Header ${Number(header[1]) + 1}: ${fe.message}`;
      continue;
    }
    const field = Object.hasOwn(serverFields, fe.field)
      ? serverFields[fe.field]
      : formFields.find((f) => f === fe.field);
    if (field) fields[field] ??= capitalize(fe.message);
    else other.push(`${fe.field}: ${fe.message}`);
  }
  if (other.length > 0) return { fields, general: other.join(" ") };
  if (Object.keys(fields).length > 0) return { fields };
  return { fields, general: errorMessage(err) };
}

const capitalize = (s: string) => (s ? s[0]!.toUpperCase() + s.slice(1) : s);

/** "https://" plus what the user typed, unless they typed a scheme of their own. */
export function withHttps(typed: string): string {
  const value = typed.trim();
  if (!value) return "";
  return /^[a-z][a-z0-9+.-]*:\/\//i.test(value) ? value : `https://${value}`;
}

/** The URL as the field shows it, next to its fixed "https://". */
export const withoutHttps = (url: string) => url.replace(/^https:\/\//i, "");

/**
 * The setup in one plain sentence, as the user fills in the form. Parts not filled in yet are
 * `blank`, so the page can show them as placeholders.
 */
export function describeSetup(v: MonitorFormValues): { text: string; blank?: boolean }[] {
  const alerts = v.notificationsEnabled;
  if (v.type === "heartbeat") {
    const interval = Number(v.expectedIntervalSeconds);
    const grace = Number(v.graceSeconds);
    const intervalOk = /^[0-9]+$/.test(v.expectedIntervalSeconds.trim()) && interval > 0;
    const graceOk = /^[0-9]+$/.test(v.graceSeconds.trim());
    return [
      { text: "Expects a ping every " },
      intervalOk ? { text: formatDuration(interval) } : { text: "…", blank: true },
      { text: alerts ? " and sends an alert " : " and marks it down " },
      ...(graceOk && grace === 0
        ? [{ text: "the moment one is late." }]
        : [
            { text: "if one is more than " },
            graceOk ? { text: formatDuration(grace) } : { text: "…", blank: true },
            { text: " late." },
          ]),
    ];
  }
  if (v.type === "tcp") {
    const host = v.host.trim();
    const port = v.port.trim();
    return [
      { text: "Connects to " },
      host && port ? { text: `${host}:${port}` } : { text: "your host and port", blank: true },
      ...(hasProbe(v)
        ? [{ text: v.expectValue !== "" ? ", expects a matching reply," : ", sends bytes," }]
        : []),
      { text: " every minute" },
      { text: alerts ? " and sends an alert after " : " and marks it down after " },
      {
        text:
          v.failureThreshold === 1
            ? "the first failure."
            : `${v.failureThreshold} failures in a row.`,
      },
    ];
  }
  const host = withoutHttps(v.url.trim()).replace(/\/$/, "");
  const expected = [
    ...(v.expectedMode === "exact"
      ? [
          EXPECTED_STATUS_PATTERN.test(v.expectedCode.trim())
            ? { text: `HTTP ${v.expectedCode.trim()}` }
            : { text: "a status code", blank: true },
        ]
      : []),
    ...(v.contentValue !== "" ? [{ text: "the right content" }] : []),
    ...(v.maxResponseMs.trim() !== ""
      ? [{ text: `an answer within ${v.maxResponseMs.trim()} ms` }]
      : []),
  ];
  return [
    { text: v.method === "GET" ? "Checks " : `Sends ${v.method} to ` },
    host ? { text: host } : { text: "your URL", blank: true },
    { text: " every minute" },
    ...expected.flatMap((part, i) => [{ text: i === 0 ? ", expects " : " and " }, part]),
    ...(expected.length > 0 ? [{ text: "," }] : []),
    { text: alerts ? " and sends an alert after " : " and marks it down after " },
    {
      text:
        v.failureThreshold === 1
          ? "the first failure."
          : `${v.failureThreshold} failures in a row.`,
    },
  ];
}
