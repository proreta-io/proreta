import { useQueries, useQuery } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { errorMessage, errorMeta } from "../api/client";
import {
  getProjectOnCall,
  listOnCallSchedules,
  POLL_MS,
  queryKeys,
  type OnCallNow as Now,
  type OnCallPerson,
} from "../api/endpoints";
import { formatInZone, knownZone, personName } from "../lib/onCall";
import { usePermissions } from "../lib/permissions";
import { Badge, ErrorState } from "./ui";

/** Who is on call, until when and why, in the time zone of the schedule. */
export function OnCallNowText({
  value,
  zone,
  now,
  nameOf = personName,
}: {
  value: Now;
  zone: string;
  now: number;
  nameOf?: (p: OnCallPerson) => string;
}) {
  const until = value.until && (
    <>
      {" until "}
      <time dateTime={value.until}>{formatInZone(value.until, zone, now)}</time> {knownZone(zone)}
    </>
  );
  if (!value.person) return <span>Nobody is on call{until}</span>;
  const why = value.override ? "override" : value.shift;
  return (
    <span className="inline-flex flex-wrap items-center gap-x-2 gap-y-1">
      <span className="break-words">
        <strong className="font-semibold">{nameOf(value.person)}</strong>
        {until}
        {why && <span className="text-muted-foreground"> · {why}</span>}
      </span>
      {!value.person.available && <Badge tone="warning">Not available</Badge>}
    </span>
  );
}

/** Data from before a failed refresh is still on screen; without this it would pass for current. */
export function StaleNote({ show }: { show: boolean }) {
  return show ? (
    <p role="status" className="text-caption text-muted-foreground">
      The last update failed, retrying. This may be out of date.
    </p>
  ) : null;
}

interface Row {
  id: string;
  name: string;
  zone: string;
  now: Now;
  projects: string[];
}

/**
 * Who is on call for the projects on screen, one line per schedule. Nothing at all for projects
 * without a schedule, so an installation that does not use on-call sees no empty block.
 */
export default function OnCallNow({
  projectId,
  projects,
  now,
}: {
  projectId: string | undefined;
  projects: { id: string; name: string }[];
  now: number;
}) {
  const can = usePermissions();
  // One request with an organization role. A project role may not read the schedules, only who is
  // on call in its projects.
  const all = can.org("organization.oncall.read");
  const schedules = useQuery({
    queryKey: queryKeys.onCall,
    queryFn: listOnCallSchedules,
    enabled: all,
    refetchInterval: POLL_MS,
  });
  const visible = projects.filter((p) => projectId === undefined || p.id === projectId);
  const own = visible.filter((p) => can.ready && !all && can.inProject(p.id, "oncall.read"));
  const single = useQueries({
    queries: own.map((p) => ({
      queryKey: queryKeys.onCallProject(p.id),
      queryFn: () => getProjectOnCall(p.id),
      refetchInterval: POLL_MS,
    })),
  });

  const rows = new Map<string, Row>();
  for (const s of schedules.data?.items ?? []) {
    const names = visible.filter((p) => s.projectIds.includes(p.id)).map((p) => p.name);
    if (names.length > 0)
      rows.set(s.id, {
        id: s.id,
        name: s.name,
        zone: s.current.timeZone,
        now: s.now,
        projects: names,
      });
  }
  for (const [i, { data }] of single.entries()) {
    if (!data?.schedule || !data.now) continue;
    const { id, name, timeZone: zone } = data.schedule;
    const row = rows.get(id) ?? { id, name, zone, now: data.now, projects: [] };
    rows.set(id, { ...row, projects: [...row.projects, own[i]!.name] });
  }
  const queries = [schedules, ...single];
  const failed = queries.find((q) => q.isError && !q.data);
  if (rows.size === 0 && !failed) return null;

  return (
    <section aria-labelledby="on-call-now-heading" className="flex flex-col gap-2 pb-6">
      <h2 id="on-call-now-heading" className="eyebrow">
        On call now
      </h2>
      {rows.size > 0 && (
        <ul className="surface divide-y divide-border-faint">
          {[...rows.values()].map((r) => (
            <li
              key={r.id}
              className="flex flex-col gap-x-6 gap-y-1 px-4 py-2.5 sm:flex-row sm:items-baseline sm:justify-between"
            >
              <OnCallNowText value={r.now} zone={r.zone} now={now} />
              <span className="min-w-0 text-caption break-words text-muted-foreground sm:text-right">
                {all ? (
                  <Link to={`/on-call/${r.id}`} className="underline underline-offset-3">
                    {r.name}
                  </Link>
                ) : (
                  r.name
                )}
                {projectId === undefined && projects.length > 1 && ` · ${r.projects.join(", ")}`}
              </span>
            </li>
          ))}
        </ul>
      )}
      <StaleNote show={queries.some((q) => q.isError && q.data)} />
      {failed && (
        <ErrorState
          variant="section"
          title="Cannot load who is on call"
          detail={errorMessage(failed.error)}
          meta={errorMeta(failed.error)}
          onRetry={() => void failed.refetch()}
        />
      )}
    </section>
  );
}
