import type {
  Check,
  HttpMonitor,
  MonitorDetail,
  MonitorList,
  MonitorListItem,
  TcpMonitor,
} from "../api/endpoints";
import {
  describeErrorKind,
  formatDuration,
  formatPercent,
  formatSince,
  secondsBetween,
} from "./format";

type StatusFields = Pick<MonitorListItem, "paused" | "status" | "statusSince">;

/** "Paused", "Pending", "Up" or "Down 12 min". */
export function statusText(monitor: StatusFields, now: number): string {
  if (monitor.paused) return "Paused";
  if (monitor.status === "unknown") return "Pending";
  if (monitor.status === "up") return "Up";
  return `Down ${formatDuration(secondsBetween(monitor.statusSince, now))}`;
}

export type MonitorState = "up" | "down" | "paused" | "pending";

/** The state a status indicator shows: paused wins over the last known status. */
export function monitorState(monitor: Pick<MonitorListItem, "paused" | "status">): MonitorState {
  if (monitor.paused) return "paused";
  if (monitor.status === "unknown") return "pending";
  return monitor.status;
}

/** How many monitors the list covers: the summary counts all of them, the items only the loaded pages. */
export function totalMonitors({ summary }: Pick<MonitorList, "summary">): number {
  return summary.up + summary.down + summary.paused + summary.unknown;
}

/** The parts of the summary line; `down` marks the part that needs attention. */
export function summaryParts(list: MonitorList): { text: string; down: boolean }[] {
  const { up, down, paused, unknown } = list.summary;
  const total = totalMonitors(list);
  const parts = [
    { text: `${total} ${total === 1 ? "monitor" : "monitors"}`, down: false },
    { text: `${up} up`, down: false },
    { text: `${down} down`, down: down > 0 },
    { text: `${paused} paused`, down: false },
  ];
  if (unknown > 0) parts.push({ text: `${unknown} pending`, down: false });
  return parts;
}

/** "3 monitors · 1 up · 1 down · 1 paused" (pending ones are added only when there are some). */
export function summaryLine(list: MonitorList): string {
  return summaryParts(list)
    .map((p) => p.text)
    .join(" · ");
}

/**
 * The calm headline when nothing is down, from the list's own figures; null while something is
 * down or when every monitor is paused.
 */
export function quietState(list: MonitorList): { title: string; detail: string } | null {
  const active = list.items.filter((m) => !m.paused);
  const { up, down, unknown } = list.summary;
  if (down > 0 || up + unknown === 0) return null;
  const title = list.summary.unknown > 0 ? "Nothing is down." : "Everything is up.";
  const measured = active.filter((m) => m.uptime24h != null);
  const lowest = measured.reduce<(typeof measured)[number] | undefined>(
    (low, m) => (low === undefined || m.uptime24h! < low.uptime24h! ? m : low),
    undefined,
  );
  // The figures come from the loaded pages; say so while more are to load.
  const scope = list.nextCursor ? " among the monitors shown" : "";
  if (!lowest || lowest.uptime24h! >= 100) {
    return { title, detail: `No failed checks in the last 24 hours${scope}.` };
  }
  return {
    title,
    detail: `Lowest uptime in the last 24 hours${scope}: ${formatPercent(lowest.uptime24h)}, ${lowest.name}.`,
  };
}

/** The checked target as the list and the details show it: a URL without https://, or host:port. */
export function targetText(m: Pick<MonitorListItem, "http" | "tcp">): string {
  if (m.tcp) return `${m.tcp.host}:${m.tcp.port}`;
  return (m.http?.url ?? "").replace(/^https:\/\//i, "");
}

/** Why a monitor is down, in words: "Timed out after 10 s", "DNS lookup failed". */
export function downReason(
  monitor: Pick<MonitorListItem, "lastErrorKind" | "http" | "tcp">,
): string {
  const timeout = monitor.http?.timeoutSeconds ?? monitor.tcp?.timeoutSeconds;
  if (monitor.lastErrorKind === "timeout" && timeout !== undefined) {
    return `Timed out after ${timeout} s`;
  }
  return describeErrorKind(monitor.lastErrorKind);
}

/**
 * The status line of the details page, e.g. "Down for 12 min · HTTP 503 · since 14:02". The HTTP
 * code comes from the latest check when the code is what failed; otherwise the error kind is shown.
 */
export function statusLine(
  monitor: Pick<MonitorDetail, "paused" | "status" | "statusSince" | "lastErrorKind" | "location">,
  latestCheck: Check | undefined,
  now: number,
): string {
  if (monitor.paused) return "Paused. Checks are stopped until you resume the monitor.";
  if (monitor.status === "unknown") {
    return monitor.location?.upgradeRequired
      ? "Not checked. The Specula needs an upgrade to run this check"
      : "Waiting for the first check";
  }
  const duration = formatDuration(secondsBetween(monitor.statusSince, now));
  const since = `since ${formatSince(monitor.statusSince, now)}`;
  if (monitor.status === "up") return `Up for ${duration} · ${since}`;
  const reason =
    latestCheck?.errorKind === "unexpected_status" && latestCheck.httpStatus != null
      ? `HTTP ${latestCheck.httpStatus}`
      : describeErrorKind(monitor.lastErrorKind);
  return `Down for ${duration} · ${reason} · ${since}`;
}

/** How many of the latest checks failed in a row, and the newest success among the loaded ones. */
export function failureStreak(checks: Check[]): {
  count: number;
  all: boolean;
  lastSuccess?: Check;
} {
  const i = checks.findIndex((c) => c.ok);
  return i < 0
    ? { count: checks.length, all: true }
    : { count: i, all: false, lastSuccess: checks[i] };
}

/** "every 60 s · 10 s timeout · expects 2xx · alerts after 2 failed checks". */
/**
 * What an http monitor sends besides the URL, for the details page: the method when it is not
 * GET, the header names and whether a body is stored. Values are never known to the client.
 */
export function requestSummary(
  m: Pick<HttpMonitor, "method" | "headerNames" | "bodySet">,
): string | undefined {
  const parts = [
    m.method !== "GET" ? m.method : "",
    m.headerNames.length > 0 ? `headers: ${m.headerNames.join(", ")}` : "",
    m.bodySet ? "body set (hidden)" : "",
  ].filter(Boolean);
  return parts.length > 0 ? parts.join(" · ") : undefined;
}

export function tcpCheckSettings(
  m: Pick<TcpMonitor, "intervalSeconds" | "timeoutSeconds" | "failureThreshold">,
): string {
  const after =
    m.failureThreshold === 1
      ? "alerts on the first failure"
      : `alerts after ${m.failureThreshold} failed checks`;
  return `every ${m.intervalSeconds} s · ${m.timeoutSeconds} s timeout · ${after}`;
}

export function checkSettings(
  m: Pick<
    HttpMonitor,
    "intervalSeconds" | "timeoutSeconds" | "expectedStatus" | "failureThreshold" | "maxResponseMs"
  >,
): string {
  const expects = m.expectedStatus === "2xx" ? "expects 2xx" : `expects HTTP ${m.expectedStatus}`;
  const after =
    m.failureThreshold === 1
      ? "alerts on the first failure"
      : `alerts after ${m.failureThreshold} failed checks`;
  const limit = m.maxResponseMs ? ` · answers within ${m.maxResponseMs} ms` : "";
  return `every ${m.intervalSeconds} s · ${m.timeoutSeconds} s timeout · ${expects}${limit} · ${after}`;
}

/** The content rule of an http monitor in one line. */
export function contentSummary(c: NonNullable<HttpMonitor["content"]>): string {
  if (c.mode === "json_field") return `the JSON field ${c.field} is ${c.value}`;
  return `the answer ${c.mode === "contains" ? "contains" : "does not contain"} ${c.value}`;
}

/** What a tcp check says and expects after it connects, in one line; undefined for a plain check. */
export function tcpProbeSummary(
  m: Pick<TcpMonitor, "sendSet" | "expect" | "readTimeoutSeconds" | "maxResponseBytes">,
): string | undefined {
  if (!m.sendSet && !m.expect) return undefined;
  const parts = [
    m.sendSet ? "sends bytes (hidden)" : "",
    m.expect
      ? m.expect.mode === "regex"
        ? `expects a reply matching ${m.expect.value}`
        : `expects a reply containing ${m.expect.value}`
      : "",
    m.readTimeoutSeconds ? `${m.readTimeoutSeconds} s to reply` : "",
    m.maxResponseBytes ? `reads up to ${m.maxResponseBytes} bytes` : "",
  ].filter(Boolean);
  return parts.join(" · ");
}
