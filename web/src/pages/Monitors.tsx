import { usePermissions } from "../lib/permissions";
import { keepPreviousData, useInfiniteQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState, type KeyboardEvent } from "react";
import { Link, useNavigate } from "react-router-dom";
import { ApiError, errorMessage, errorMeta } from "../api/client";
import {
  listMonitorsPage,
  POLL_MS,
  queryKeys,
  type MonitorList,
  type MonitorStatusFilter,
  type MonitorListItem,
  type Usage,
} from "../api/endpoints";
import OnCallNow from "../components/OnCallNow";
import {
  Badge,
  Button,
  buttonClass,
  cx,
  DotShape,
  ErrorState,
  Input,
  Select,
  Skeleton,
  StatusIndicator,
  Sweep,
  Table,
  Td,
  Th,
  Tr,
  TriangleShape,
} from "../components/ui";
import { expectationText, isHeartbeat } from "../lib/heartbeat";
import { formatAgo, formatClock, formatMs, formatPercent, formatSince } from "../lib/format";
import {
  downReason,
  targetText,
  monitorState,
  quietState,
  statusText,
  summaryLine,
  summaryParts,
  totalMonitors,
} from "../lib/monitors";
import { atHeartbeatLimit, atMonitorLimit, countOf, useUsage } from "../lib/usage";
import { useDebounced } from "../lib/useDebounced";
import { useNow } from "../lib/useNow";
import { ROLE_HINTS } from "../lib/roles";
import { useProjectScope } from "../lib/useProjectScope";
import { ALL_PROJECTS } from "../lib/projects";

export default function Monitors() {
  const now = useNow();
  const [query, setQuery] = useState("");
  const [status, setStatus] = useState<MonitorStatusFilter | "">("");
  // The server does the searching and filtering; the text goes out when the typing pauses.
  const search = useDebounced(query.trim(), 300);
  const filter = useRef<HTMLInputElement>(null);
  const { projectId, projects, setChoice } = useProjectScope();
  const queryClient = useQueryClient();
  const monitors = useInfiniteQuery({
    queryKey: queryKeys.monitorPages(projectId, search, status),
    queryFn: ({ pageParam }) =>
      listMonitorsPage(projectId, pageParam, { q: search, status: status || undefined }),
    // The previous result stays on screen while a new filter loads: the search box keeps its place.
    placeholderData: keepPreviousData,
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.nextCursor ?? undefined,
    // The summary counts every monitor, so the first page has it; the items are the loaded pages.
    select: (data): MonitorList => ({
      summary: data.pages[0]!.summary,
      items: data.pages.flatMap((p) => p.items),
      nextCursor: data.pages.at(-1)!.nextCursor,
    }),
    refetchInterval: POLL_MS,
  });
  const projectName = projects.data?.items.find((p) => p.id === projectId)?.name;
  // The remembered project was deleted or the user lost access to it (404): back to all projects,
  // with a fresh project list.
  const goneProject =
    projectId !== undefined && monitors.error instanceof ApiError && monitors.error.status === 404;
  useEffect(() => {
    if (!goneProject) return;
    setChoice(ALL_PROJECTS);
    void queryClient.invalidateQueries({ queryKey: queryKeys.projects });
  }, [goneProject, setChoice, queryClient]);
  const usage = useUsage();
  const down = monitors.data?.summary.down ?? 0;
  // The sweep marks refreshes, not the first load.
  const [firstLoad, setFirstLoad] = useState(0);
  if (firstLoad === 0 && monitors.dataUpdatedAt > 0) setFirstLoad(monitors.dataUpdatedAt);

  // A background tab still shows an outage in its title.
  useEffect(() => {
    document.title = down > 0 ? `▲ ${down} down · Proreta` : "Proreta";
    return () => {
      document.title = "Proreta";
    };
  }, [down]);

  // The summary counts every monitor, so a filter with no match still has the filter box.
  const hasMonitors = monitors.data !== undefined && totalMonitors(monitors.data) > 0;

  // "/" jumps to the filter from anywhere on the page, unless the user is typing; with nothing
  // focused and the first row on screen, ArrowDown starts on it (further down it scrolls as usual).
  useEffect(() => {
    if (!hasMonitors) return;
    function onKey(e: globalThis.KeyboardEvent) {
      if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey) return;
      // The "/" key types "." on a Ukrainian layout; its code stays "Slash".
      if (e.key === "/" || (e.code === "Slash" && e.key === "." && !e.shiftKey)) {
        const typing =
          e.target instanceof Element &&
          e.target.closest("input, textarea, select, [contenteditable=true]");
        if (typing) return;
        e.preventDefault();
        filter.current?.focus();
      } else if (
        e.key === "ArrowDown" &&
        !e.shiftKey &&
        (document.activeElement === document.body || document.activeElement === null)
      ) {
        const first = document.querySelector<HTMLElement>("[data-monitor-link]");
        const box = first?.getBoundingClientRect();
        if (!first || !box || box.top < 0 || box.bottom > window.innerHeight) return;
        e.preventDefault();
        first.focus();
      }
    }
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [hasMonitors]);

  const list = monitors.data;

  return (
    <section className="flex flex-col">
      <div className="flex flex-wrap items-end justify-between gap-x-6 gap-y-3.5 pt-6 pb-5 sm:pt-10 sm:pb-6">
        <div className="flex min-w-0 flex-col gap-2">
          <h1 className="text-headline leading-[1.1] font-semibold tracking-[-0.02em] sm:text-display">
            Monitors
          </h1>
          {projectName && (
            <p className="text-caption text-muted-foreground">Project {projectName}</p>
          )}
          {hasMonitors && list && <Summary list={list} />}
          {monitors.isPending && <Skeleton className="w-60" />}
        </div>
        {hasMonitors && (
          <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2 max-sm:w-full">
            <div className="relative min-w-0 flex-1 sm:w-[280px] sm:flex-none">
              <Input
                ref={filter}
                type="search"
                aria-label="Filter by name or URL"
                placeholder="Filter by name or URL"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Escape") {
                    e.preventDefault();
                    if (query) setQuery("");
                    else e.currentTarget.blur();
                  } else if (e.key === "ArrowDown") {
                    const first = document.querySelector<HTMLElement>("[data-monitor-link]");
                    if (first) {
                      e.preventDefault();
                      first.focus();
                    }
                  }
                }}
              />
            </div>
            <Select
              aria-label="Status"
              value={status}
              onChange={(e) => setStatus(e.target.value as MonitorStatusFilter | "")}
              className="max-sm:w-full sm:w-36"
            >
              <option value="">All statuses</option>
              <option value="down">Down</option>
              <option value="up">Up</option>
              <option value="unknown">Pending</option>
              <option value="paused">Paused</option>
            </Select>
            <AddMonitor usage={usage.data} />
          </div>
        )}
      </div>

      <OnCallNow projectId={projectId} projects={projects.data?.items ?? []} now={now} />

      {monitors.isPending ? (
        <LoadingTable />
      ) : monitors.isError && !list ? (
        <ErrorState
          title="Cannot load monitors"
          detail={`${errorMessage(monitors.error)} Your monitors keep running.`}
          meta={errorMeta(monitors.error)}
          onRetry={() => void monitors.refetch()}
        />
      ) : list && !hasMonitors ? (
        <EmptyMonitors usage={usage.data} />
      ) : list ? (
        <MonitorTable
          list={list}
          projectOf={
            // Across several projects each row says where it belongs.
            projectId === undefined && (projects.data?.items.length ?? 0) > 1
              ? // Empty for a project created since the list loaded, rather than a wrong name.
                (id) => projects.data?.items.find((p) => p.id === id)?.name ?? ""
              : undefined
          }
          query={search}
          status={status}
          busy={monitors.isPlaceholderData}
          now={now}
          clearQuery={() => {
            setQuery("");
            setStatus("");
            filter.current?.focus();
          }}
          focusFilter={() => filter.current?.focus()}
          more={
            list.nextCursor
              ? { loading: monitors.isFetchingNextPage, load: () => void monitors.fetchNextPage() }
              : null
          }
          sweepKey={
            monitors.dataUpdatedAt > firstLoad && firstLoad > 0 ? monitors.dataUpdatedAt : 0
          }
          updated={`Last updated ${formatClock(monitors.dataUpdatedAt)}${monitors.isError ? " · The last update failed, retrying" : ""}`}
        />
      ) : null}
    </section>
  );
}

function Summary({ list }: { list: MonitorList }) {
  return (
    <p className="text-[14px] text-muted-foreground">
      <span className="sr-only">{summaryLine(list)}</span>
      <span aria-hidden="true" className="flex flex-wrap items-center gap-x-2 gap-y-0.5">
        {summaryParts(list).map((part, i) => (
          <span key={part.text} className="inline-flex items-center gap-2">
            {i > 0 && (
              <span aria-hidden="true" className="text-subtle-foreground">
                ·
              </span>
            )}
            {part.down ? (
              <span className="inline-flex items-center gap-1.5 font-semibold text-down">
                <TriangleShape />
                {part.text}
              </span>
            ) : (
              part.text
            )}
          </span>
        ))}
      </span>
    </p>
  );
}

function MonitorTable({
  list,
  projectOf,
  query,
  status,
  busy,
  now,
  clearQuery,
  focusFilter,
  more,
  sweepKey,
  updated,
}: {
  list: MonitorList;
  projectOf?: (projectId: string) => string;
  query: string;
  status: MonitorStatusFilter | "";
  busy: boolean;
  now: number;
  clearQuery: () => void;
  focusFilter: () => void;
  more: { loading: boolean; load: () => void } | null;
  sweepKey: number;
  updated: string;
}) {
  const navigate = useNavigate();
  // The server orders the list (down first) and filters it; this is what it sent.
  const visible = list.items;
  const filtering = query !== "" || status !== "";
  const shownDown = visible.filter((m) => monitorState(m) === "down").length;
  // Down monitors the filter leaves out, known once every match is loaded.
  const hiddenDown = filtering && !list.nextCursor ? Math.max(0, list.summary.down - shownDown) : 0;
  const quiet = quietState(list);
  const downNames = visible
    .filter((m) => monitorState(m) === "down")
    .map((m) => `${m.name} is down.`)
    .join(" ");

  // Arrow keys move between rows; up from the first row goes back to the filter.
  function onRowKeys(e: KeyboardEvent<HTMLElement>) {
    const links = [...e.currentTarget.querySelectorAll<HTMLElement>("[data-monitor-link]")];
    const i = links.indexOf(document.activeElement as HTMLElement);
    if (i < 0) return;
    const next = { ArrowDown: i + 1, ArrowUp: i - 1, Home: 0, End: links.length - 1 }[e.key];
    if (next === undefined) return;
    e.preventDefault();
    if (next < 0) focusFilter();
    else links[Math.min(next, links.length - 1)]?.focus();
  }

  return (
    <>
      {quiet && !filtering && (
        <div className="flex flex-col gap-1.5 pb-5">
          <span className="eyebrow flex items-center gap-2">
            <DotShape className="text-success" />
            All quiet
          </span>
          <span className="text-[20px] leading-[1.15] font-semibold tracking-[-0.015em] sm:text-headline">
            {quiet.title}
          </span>
          <span className="text-[14px] text-muted-foreground">{quiet.detail}</span>
        </div>
      )}

      <p aria-live="polite" className="sr-only">
        {downNames}
      </p>
      {filtering && !busy && (
        <p role="status" className="sr-only">
          {visible.length === 0
            ? "No monitors match."
            : `${visible.length}${list.nextCursor ? " or more" : ""} ${visible.length === 1 && !list.nextCursor ? "monitor matches" : "monitors match"}.`}
        </p>
      )}

      {hiddenDown > 0 && (
        <div
          role="status"
          className="mb-2 flex flex-wrap items-center gap-2.5 rounded-lg border border-down-border bg-down-tint px-4 py-2.5 text-[13px]"
        >
          <TriangleShape className="text-down" />
          <span className="min-w-40 flex-1">
            {hiddenDown === 1
              ? "1 down monitor is hidden by this filter."
              : `${hiddenDown} down monitors are hidden by this filter.`}
          </span>
          <Button variant="link" onClick={clearQuery}>
            Show all
          </Button>
        </div>
      )}

      {visible.length === 0 ? (
        <div className="flex flex-col items-start gap-2.5 surface px-6 pt-11 pb-12">
          <h2 className="text-[17px] font-semibold">
            {query
              ? `No monitors match “${query}”.`
              : `No ${status === "unknown" ? "pending" : status} monitors.`}
          </h2>
          <p className="text-muted-foreground">
            {query
              ? `Searched the names and URLs of ${countOf(totalMonitors(list), "monitor", "monitors")}.`
              : `Of ${countOf(totalMonitors(list), "monitor", "monitors")}, none is ${status === "unknown" ? "pending" : status}.`}
          </p>
          <Button variant="secondary" size="small" className="mt-1" onClick={clearQuery}>
            Clear filter
          </Button>
        </div>
      ) : (
        <div className="relative overflow-hidden" aria-busy={busy}>
          <Sweep runKey={sweepKey} />
          <Table>
            <thead>
              <tr>
                <Th className="w-[132px] max-sm:w-auto sm:min-w-[132px]">Status</Th>
                <Th>Monitor</Th>
                {projectOf && <Th className="max-lg:hidden">Project</Th>}
                <Th numeric className="max-sm:hidden">
                  Uptime 24h
                </Th>
                <Th numeric className="max-sm:hidden">
                  Resp
                </Th>
                <Th numeric className="max-sm:hidden">
                  Checked
                </Th>
              </tr>
            </thead>
            {/* eslint-disable-next-line jsx-a11y/no-noninteractive-element-interactions -- arrow keys move focus between the row links, which are the focusable elements. */}
            <tbody onKeyDown={onRowKeys}>
              {visible.map((m) => (
                <MonitorRow
                  key={m.id}
                  monitor={m}
                  now={now}
                  project={projectOf?.(m.projectId)}
                  onOpen={() => void navigate(`/monitors/${m.id}`)}
                />
              ))}
            </tbody>
          </Table>
        </div>
      )}

      {more && (
        <div className="flex flex-wrap items-center gap-3 pt-3">
          <Button variant="secondary" size="small" disabled={more.loading} onClick={more.load}>
            {more.loading ? "Loading…" : "Load more"}
          </Button>
          <span className="text-caption text-muted-foreground">
            {filtering
              ? `Showing ${list.items.length} matching monitors`
              : `Showing ${list.items.length} of ${totalMonitors(list)} monitors`}
          </span>
        </div>
      )}

      <div className="px-px py-2 font-mono text-mono text-muted-foreground">{updated}</div>
    </>
  );
}

function MonitorRow({
  monitor: m,
  now,
  project,
  onOpen,
}: {
  monitor: MonitorListItem;
  now: number;
  /** The project's name, when the list shows monitors of several projects. */
  project?: string;
  onOpen: () => void;
}) {
  const state = monitorState(m);
  const isDown = state === "down";
  const heartbeat = isHeartbeat(m);
  const checkedAt = m.heartbeat ? m.heartbeat.lastPingAt : m.lastCheckedAt;
  const checked = formatAgo(checkedAt, now);
  const responseMs = m.http?.lastResponseMs ?? m.tcp?.lastResponseMs;
  const figure = cx("text-mono", isDown ? "font-medium text-down" : "text-muted-foreground");
  return (
    <Tr tone={isDown ? "down" : "default"} interactive onClick={onOpen}>
      <Td className={cx("align-top sm:align-middle", isDown && "py-3.5")}>
        <StatusIndicator status={state} label={statusText(m, now)} checkedAt={checkedAt} />
      </Td>
      {/* Takes the width the figures leave, so a long URL truncates instead of pushing them out. */}
      <Td className={cx("w-full max-w-0 min-w-40", isDown && "py-3.5")}>
        <div className="flex min-w-0 flex-col gap-1">
          <span className="flex min-w-0 flex-wrap items-baseline gap-x-2.5 gap-y-1">
            <Link
              to={`/monitors/${m.id}`}
              data-monitor-link
              className={cx(
                "font-medium [overflow-wrap:anywhere] hover:underline",
                isDown ? "text-[15px] font-semibold" : "text-[14.5px]",
                state === "paused" && "text-muted-foreground",
              )}
              onClick={(e) => e.stopPropagation()}
            >
              {m.name}
            </Link>
            {heartbeat && <Badge tone="strong">Watchdog</Badge>}
            {m.tcp && <Badge>TCP</Badge>}
            <span className="min-w-0 truncate font-mono text-mono text-subtle-foreground">
              {m.heartbeat ? expectationText(m.heartbeat) : targetText(m)}
            </span>
          </span>
          {isDown && (
            <span className="text-caption">
              {downReason(m)} · since {formatSince(m.statusSince, now)}
            </span>
          )}
          {project && (
            <span className="text-caption text-muted-foreground lg:hidden">{project}</span>
          )}
          <span className="font-mono text-mono text-muted-foreground sm:hidden">
            {[formatPercent(m.uptime24h), formatMs(responseMs), checked]
              .filter((part) => part !== "—")
              .join(" · ")}
          </span>
        </div>
      </Td>
      {project !== undefined && (
        <Td className="text-caption text-muted-foreground max-lg:hidden">
          <span title={project} className="block max-w-40 truncate">
            {project}
          </span>
        </Td>
      )}
      <Td numeric className={cx(figure, "max-sm:hidden")}>
        {formatPercent(m.uptime24h)}
      </Td>
      <Td numeric className={cx(figure, "max-sm:hidden")}>
        {formatMs(responseMs)}
      </Td>
      <Td numeric className="text-subtle-foreground max-sm:hidden">
        {checked}
      </Td>
    </Tr>
  );
}

function LoadingTable() {
  return (
    <Table>
      <thead>
        <tr>
          <Th className="w-[132px]">Status</Th>
          <Th>Monitor</Th>
          <Th numeric>Checked</Th>
        </tr>
      </thead>
      <tbody aria-busy="true">
        {["60%", "42%", "70%", "50%", "64%"].map((width) => (
          <Tr key={width}>
            <Td>
              <Skeleton className="w-12" />
            </Td>
            <Td>
              <span className="block" style={{ width }}>
                <Skeleton />
              </span>
            </Td>
            <Td>
              <Skeleton className="ml-auto w-12" />
            </Td>
          </Tr>
        ))}
        <tr>
          <td colSpan={3} className="px-4 py-2 font-mono text-mono text-muted-foreground">
            Loading monitors…
          </td>
        </tr>
      </tbody>
    </Table>
  );
}

function EmptyMonitors({ usage }: { usage: Usage | undefined }) {
  return (
    <div className="flex flex-col gap-7 surface px-5 pt-10 pb-11 sm:px-10">
      <div aria-hidden="true" className="flex flex-col gap-1.5">
        <div className="flex h-14 items-end justify-end border-b border-dashed border-input">
          <span className="h-[22px] w-0.5 bg-foreground" />
        </div>
        <div className="flex justify-between font-mono text-micro text-subtle-foreground">
          <span>24 h ago</span>
          <span className="text-muted-foreground">Now</span>
        </div>
      </div>
      <div className="flex max-w-[560px] flex-col gap-2.5">
        <h2 className="text-[28px] leading-[1.15] font-semibold tracking-[-0.02em]">
          Start your first monitor
        </h2>
        <p className="text-[14.5px] text-muted-foreground">
          Proreta checks a URL every minute, or waits for a heartbeat from your jobs, and alerts you
          in Slack when something fails.
        </p>
      </div>
      <div className="grid max-w-[640px] gap-px bg-border-faint sm:grid-cols-2">
        <div className="flex flex-col items-start gap-1.5 bg-background px-4 py-3.5">
          <Badge>HTTP</Badge>
          <span className="text-[14px] font-medium">Check a URL</span>
          <span className="text-caption text-muted-foreground">
            Alerts when it stops answering or returns an error.
            {usage && (
              <span className="mt-1 block">
                Your {usage.plan.name} plan includes{" "}
                {countOf(usage.limits.monitors, "monitor", "monitors")}.
              </span>
            )}
          </span>
        </div>
        <div className="flex flex-col items-start gap-1.5 bg-background px-4 py-3.5">
          <Badge>Watchdog</Badge>
          <span className="text-[14px] font-medium">Watch a job</span>
          <span className="text-caption text-muted-foreground">
            Your job or Alertmanager&apos;s Watchdog alert pings Proreta; it alerts when the pings
            stop.
            {usage && (
              <span className="mt-1 block">
                Your plan includes {countOf(usage.limits.heartbeats, "watchdog", "watchdogs")}.
              </span>
            )}
          </span>
        </div>
      </div>
      <AddMonitor usage={usage} />
    </div>
  );
}

/** True when neither another HTTP monitor nor another watchdog fits the plan. */
function atAllLimits(usage: Usage | undefined): boolean {
  return atMonitorLimit(usage) && atHeartbeatLimit(usage);
}

/**
 * The add link, or when both of the plan's limits (HTTP monitors and watchdogs) are reached a
 * button marked aria-disabled with the reason next to it (the server enforces the limits anyway).
 */
function AddMonitor({ usage }: { usage: Usage | undefined }) {
  const can = usePermissions();
  if (!can.ready) return null;
  if (!can.anywhere("monitor.create")) {
    // Viewers read only; the API refuses a create anyway.
    return (
      <p className="max-w-[320px] self-start text-caption text-muted-foreground">
        {ROLE_HINTS.editMonitors}
      </p>
    );
  }
  if (!usage || !atAllLimits(usage)) {
    return (
      <Link to="/monitors/new" className={cx(buttonClass(), "self-start")}>
        Add monitor
      </Link>
    );
  }
  return (
    <div className="flex flex-wrap items-center gap-3">
      <span id="monitor-limit" className="max-w-[320px] text-caption text-muted-foreground">
        The {usage.plan.name} plan allows {countOf(usage.limits.monitors, "monitor", "monitors")}{" "}
        and {countOf(usage.limits.heartbeats, "watchdog", "watchdogs")}. Delete one to add a new
        one.
      </span>
      <Button aria-disabled="true" aria-describedby="monitor-limit">
        Add monitor
      </Button>
    </div>
  );
}
