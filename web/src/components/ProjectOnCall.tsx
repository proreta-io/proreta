import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { ApiError, errorMessage, errorMeta } from "../api/client";
import {
  getProjectOnCall,
  listOnCallSchedules,
  POLL_MS,
  queryKeys,
  setProjectOnCall,
} from "../api/endpoints";
import { usePermissions } from "../lib/permissions";
import { useNow } from "../lib/useNow";
import { OnCallNowText, StaleNote } from "./OnCallNow";
import { useToast } from "./Toasts";
import { ErrorState, Field, Select } from "./ui";

/**
 * The on-call schedule of a project. The choice is between the schedules of the organization, so it
 * needs a role there besides managing the project. Hidden while there is nothing to show or choose.
 */
export default function ProjectOnCall({ project }: { project: { id: string; name: string } }) {
  const can = usePermissions();
  const queryClient = useQueryClient();
  const toast = useToast();
  const now = useNow();
  const read = can.org("organization.oncall.read");
  const choose = read && can.inProject(project.id, "project.update");
  const onCall = useQuery({
    queryKey: queryKeys.onCallProject(project.id),
    queryFn: () => getProjectOnCall(project.id),
    enabled: can.inProject(project.id, "oncall.read"),
    refetchInterval: POLL_MS,
  });
  const schedules = useQuery({
    queryKey: queryKeys.onCall,
    queryFn: listOnCallSchedules,
    enabled: choose,
  });
  const select = useMutation({
    mutationFn: (scheduleId: string | null) => setProjectOnCall(project.id, scheduleId),
    onSuccess: (result) => {
      toast(
        result.schedule
          ? `${project.name} uses the on-call schedule ${result.schedule.name}`
          : `${project.name} uses no on-call schedule`,
      );
      // Pending until the new choice is back, so the select cannot offer the old one.
      return queryClient.invalidateQueries({ queryKey: queryKeys.onCall });
    },
    onError: (err) => {
      // The only field is the schedule: somebody has deleted it since the list was read.
      const gone = err instanceof ApiError && err.fieldErrors.length > 0;
      toast(
        `Not changed. ${gone ? "The schedule does not exist any more." : errorMessage(err)}`,
        "error",
      );
      void queryClient.invalidateQueries({ queryKey: queryKeys.onCall });
    },
  });

  const failed = [onCall, schedules].find((q) => q.isError && !q.data);
  const schedule = onCall.data?.schedule;
  const items = schedules.data?.items ?? [];
  if (!failed && !schedule && items.length === 0) return null;

  return (
    <section
      aria-labelledby="project-on-call-heading"
      className="flex flex-col gap-4 border-t border-border pt-6"
    >
      <h2 id="project-on-call-heading" className="text-lead font-semibold">
        On-call schedule of {project.name}
      </h2>
      {failed ? (
        <ErrorState
          variant="section"
          title="Cannot load the on-call schedule"
          detail={errorMessage(failed.error)}
          meta={errorMeta(failed.error)}
          onRetry={() => void failed.refetch()}
        />
      ) : (
        <>
          {choose && onCall.data ? (
            <Field label="Schedule" className="sm:w-80">
              {(c) => (
                <Select
                  {...c}
                  value={select.isPending ? (select.variables ?? "") : (schedule?.id ?? "")}
                  disabled={select.isPending || !schedules.data}
                  onChange={(e) => select.mutate(e.target.value || null)}
                >
                  <option value="">None</option>
                  {schedule && !items.some((s) => s.id === schedule.id) && (
                    <option value={schedule.id}>{schedule.name}</option>
                  )}
                  {items.map((s) => (
                    <option key={s.id} value={s.id}>
                      {s.name}
                    </option>
                  ))}
                </Select>
              )}
            </Field>
          ) : (
            schedule && <p>{schedule.name}</p>
          )}
          {schedule && onCall.data?.now && (
            <p>
              On call now:{" "}
              <OnCallNowText value={onCall.data.now} zone={schedule.timeZone} now={now} />
              {read && (
                <>
                  {" "}
                  <Link to={`/on-call/${schedule.id}`} className="underline underline-offset-3">
                    Open the schedule
                  </Link>
                </>
              )}
            </p>
          )}
          <StaleNote show={onCall.isError} />
        </>
      )}
    </section>
  );
}
