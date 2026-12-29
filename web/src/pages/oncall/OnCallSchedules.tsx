import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { errorMessage, errorMeta } from "../../api/client";
import { listOnCallSchedules, POLL_MS, queryKeys } from "../../api/endpoints";
import { OnCallNowText, StaleNote } from "../../components/OnCallNow";
import {
  Badge,
  buttonClass,
  EmptyNote,
  ErrorState,
  Loading,
  Skeleton,
  Table,
  Td,
  Th,
  Tr,
} from "../../components/ui";
import { usePermissions } from "../../lib/permissions";
import { useNow } from "../../lib/useNow";

/** The on-call schedules of the organization. */
export default function OnCallSchedules() {
  const manage = usePermissions().org("organization.oncall.manage");
  const now = useNow();
  const list = useQuery({
    queryKey: queryKeys.onCall,
    queryFn: listOnCallSchedules,
    refetchInterval: POLL_MS,
  });
  const items = list.data?.items ?? [];

  return (
    <section className="flex max-w-[960px] flex-col gap-6">
      <div className="flex flex-col gap-2 pt-6 sm:pt-10">
        <h1 className="text-headline leading-[1.1] font-semibold tracking-[-0.02em] sm:text-display">
          On-call schedules
        </h1>
        <p className="text-muted-foreground">
          A schedule says who is on call at each moment. Projects select a schedule on{" "}
          <Link to="/projects" className="underline underline-offset-3">
            Projects
          </Link>
          . A schedule can page the person on call when a monitor goes down.
        </p>
      </div>
      {manage && (
        <div>
          <Link to="/on-call/new" className={buttonClass()}>
            New schedule
          </Link>
        </div>
      )}
      <StaleNote show={list.isError && !!list.data} />
      {list.isPending ? (
        <Loading label="Loading schedules…">
          <Skeleton className="w-2/3" />
          <Skeleton className="w-1/2" />
        </Loading>
      ) : list.isError && !list.data ? (
        <ErrorState
          title="Cannot load the schedules"
          detail={errorMessage(list.error)}
          meta={errorMeta(list.error)}
          onRetry={() => void list.refetch()}
        />
      ) : items.length === 0 ? (
        <EmptyNote>No on-call schedules.</EmptyNote>
      ) : (
        <Table>
          <thead>
            <tr>
              <Th>Name</Th>
              <Th>On call now</Th>
              <Th className="max-sm:hidden">Projects</Th>
            </tr>
          </thead>
          <tbody>
            {items.map((s) => (
              <Tr key={s.id}>
                <Td>
                  <Link
                    to={`/on-call/${s.id}`}
                    className="font-medium break-words underline underline-offset-3"
                  >
                    {s.name}
                  </Link>{" "}
                  {s.main && <Badge>Main</Badge>}
                </Td>
                <Td>
                  <OnCallNowText value={s.now} zone={s.current.timeZone} now={now} />
                </Td>
                <Td className="font-mono text-caption max-sm:hidden">{s.projectIds.length}</Td>
              </Tr>
            ))}
          </tbody>
        </Table>
      )}
    </section>
  );
}
