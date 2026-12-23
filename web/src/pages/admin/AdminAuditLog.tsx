import { useInfiniteQuery } from "@tanstack/react-query";
import { useState, type SubmitEvent } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { errorMessage, errorMeta } from "../../api/client";
import {
  listAdminAuditLog,
  queryKeys,
  type AdminAuditEntry,
  type AdminAuditFilter,
} from "../../api/endpoints";
import {
  Button,
  EmptyNote,
  ErrorState,
  Field,
  Input,
  Loading,
  Skeleton,
  Table,
  Td,
  Th,
  Tr,
} from "../../components/ui";
import { formatTimestamp } from "../../lib/format";
import { fromLocalInput, toLocalInput } from "../../lib/incidents";
import { adminTitle } from "./AdminOverview";

const FIELDS = [
  "organizationId",
  "action",
  "entityType",
  "entityId",
  "actorUserId",
  "from",
  "to",
] as const;
type Name = (typeof FIELDS)[number];
type Values = Record<Name, string>;
type Errors = Partial<Record<Name, string>>;

const UUID = /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i;

/** What the API accepts in each text filter; its own answer would name the parameter, not the field. */
const RULES: Partial<Record<Name, [RegExp, string]>> = {
  organizationId: [UUID, "Enter the organization id from the organization's page."],
  actorUserId: [UUID, "Enter the user id from the user's page."],
  action: [/^[a-z0-9_.]+$/, "Use lowercase letters, digits, dots and underscores."],
  entityType: [/^[a-z0-9_]+$/, "Use lowercase letters, digits and underscores."],
  entityId: [/^[A-Za-z0-9_-]+$/, "Use letters, digits, hyphens and underscores."],
};

function valuesOf(params: URLSearchParams): Values {
  const values = Object.fromEntries(FIELDS.map((f) => [f, params.get(f) ?? ""])) as Values;
  // The form of the input, so a time in a hand-written link is shown when it is in use.
  for (const f of ["from", "to"] as const) values[f] = toLocalInput(fromLocalInput(values[f]));
  return values;
}

const NO_VALUES = valuesOf(new URLSearchParams());

function filterOf(values: Values): AdminAuditFilter {
  const sent = {
    ...values,
    from: fromLocalInput(values.from) ?? "",
    to: fromLocalInput(values.to) ?? "",
  };
  return Object.fromEntries(Object.entries(sent).filter(([, v]) => v !== ""));
}

/** The audit log of all organizations, newest first; the filters live in the URL. */
export default function AdminAuditLog() {
  const [params, setParams] = useSearchParams();
  const filter = filterOf(valuesOf(params));
  const filtered = Object.keys(filter).length > 0;

  const log = useInfiniteQuery({
    queryKey: queryKeys.adminAuditLog(filter),
    queryFn: ({ pageParam }) => listAdminAuditLog(filter, pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.nextCursor ?? undefined,
  });
  const entries = log.data?.pages.flatMap((p) => p.items);

  return (
    <section className="flex flex-col">
      <h1 className={adminTitle}>Audit log</h1>
      <p className="max-w-[640px] pb-5 text-muted-foreground">
        Changes and sign-ins in all organizations, newest first. Rows are permanent.
      </p>
      <Filters
        params={params}
        onApply={(values) => {
          const next = new URLSearchParams(Object.entries(values).filter(([, v]) => v !== ""));
          if (next.toString() === params.toString()) void log.refetch();
          else setParams(next);
        }}
      />

      {log.isPending && (
        <Loading label="Loading the audit log…" className="border-t border-border pt-3">
          {["60%", "45%", "70%"].map((w) => (
            <span key={w} className="block" style={{ width: w }}>
              <Skeleton />
            </span>
          ))}
        </Loading>
      )}
      {log.isError && !log.isFetchNextPageError && (
        <ErrorState
          title="Cannot load the audit log"
          detail={errorMessage(log.error)}
          meta={errorMeta(log.error)}
          onRetry={() => void log.refetch()}
        />
      )}
      {entries && entries.length === 0 && (
        <EmptyNote>
          {filtered ? "No audit rows match these filters." : "The audit log is empty."}
        </EmptyNote>
      )}
      {entries && entries.length > 0 && (
        <div className="flex flex-col gap-3">
          <Table>
            <thead>
              <tr>
                <Th>Time</Th>
                <Th>Action</Th>
                <Th>Actor</Th>
                <Th>Organization</Th>
                <Th>Details</Th>
              </tr>
            </thead>
            <tbody>
              {entries.map((e) => (
                <EntryRow key={e.id} entry={e} />
              ))}
            </tbody>
          </Table>
          {log.isFetchNextPageError && (
            <ErrorState
              variant="section"
              title="Cannot load more rows."
              detail={errorMessage(log.error)}
              meta={errorMeta(log.error)}
            />
          )}
          {log.hasNextPage && (
            <div>
              <Button
                variant="secondary"
                size="small"
                disabled={log.isFetchingNextPage}
                onClick={() => void log.fetchNextPage()}
              >
                {log.isFetchingNextPage ? "Loading…" : "Load more"}
              </Button>
            </div>
          )}
        </div>
      )}
    </section>
  );
}

function Filters({
  params,
  onApply,
}: {
  params: URLSearchParams;
  onApply: (values: Values) => void;
}) {
  const search = params.toString();
  const [applied, setApplied] = useState(search);
  const [draft, setDraft] = useState(() => valuesOf(params));
  const [errors, setErrors] = useState<Errors>({});
  // Back and Forward change the URL without the form: show the filters that are in use.
  if (applied !== search) {
    setApplied(search);
    setDraft(valuesOf(params));
    setErrors({});
  }

  function onSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    const values = { ...draft };
    const found: Errors = {};
    for (const f of FIELDS) {
      values[f] = values[f].trim();
      const rule = RULES[f];
      if (rule && values[f] !== "" && !rule[0].test(values[f])) found[f] = rule[1];
    }
    setErrors(found);
    if (Object.keys(found).length === 0) onApply(values);
  }

  const field = (name: Name, label: string, hint?: string) => (
    <Field label={label} hint={hint} error={errors[name]}>
      {(control) => (
        <Input
          {...control}
          type={name === "from" || name === "to" ? "datetime-local" : "text"}
          name={name}
          mono
          maxLength={100}
          autoComplete="off"
          value={draft[name]}
          onChange={(e) => setDraft({ ...draft, [name]: e.target.value })}
        />
      )}
    </Field>
  );

  return (
    <form
      role="search"
      aria-label="Filter the audit log"
      onSubmit={onSubmit}
      className="flex flex-col gap-4 pb-6"
    >
      <div className="grid gap-x-5 gap-y-3 sm:grid-cols-2 lg:grid-cols-4">
        {field("action", "Action", "“admin.” with the dot finds every action that starts with it.")}
        {field("entityType", "Entity type", "Such as monitor or user.")}
        {field("entityId", "Entity id")}
        {field("actorUserId", "Actor (user id)")}
        {field("organizationId", "Organization id")}
        {field("from", "From", "Your local time.")}
        {field("to", "Before", "Your local time.")}
      </div>
      <div className="flex gap-2">
        <Button type="submit" variant="secondary">
          Apply filters
        </Button>
        <Button
          variant="ghost"
          onClick={() => {
            setDraft(NO_VALUES);
            setErrors({});
            onApply(NO_VALUES);
          }}
        >
          Clear
        </Button>
      </div>
    </form>
  );
}

function EntryRow({ entry }: { entry: AdminAuditEntry }) {
  const details = JSON.stringify(entry.metadata);
  return (
    <Tr className="align-top">
      <Td className="font-mono text-mono whitespace-nowrap">
        <time dateTime={entry.createdAt}>{formatTimestamp(entry.createdAt)}</time>
      </Td>
      <Td>
        <span className="block font-mono text-[13px] font-medium">{entry.action}</span>
        <span className="block font-mono text-mono text-muted-foreground">
          {entry.entityType}
          {entry.entityId !== null && ` ${entry.entityId}`}
        </span>
      </Td>
      <Td>
        <Actor entry={entry} />
        {entry.ip !== null && (
          <span className="block font-mono text-mono text-muted-foreground">{entry.ip}</span>
        )}
      </Td>
      <Td>
        <Link
          to={`/admin/organizations/${entry.organizationId}`}
          className="font-medium hover:underline"
        >
          {entry.organizationName}
        </Link>
        <span className="block font-mono text-mono text-subtle-foreground">
          {entry.organizationSlug}
        </span>
      </Td>
      <Td className="min-w-56 font-mono text-mono [overflow-wrap:anywhere]">
        {details === "{}" ? <span className="text-subtle-foreground">—</span> : details}
      </Td>
    </Tr>
  );
}

function Actor({ entry }: { entry: AdminAuditEntry }) {
  if (entry.actorUserId === null)
    return <span className="block text-muted-foreground">No signed-in user</span>;
  return (
    <>
      <Link
        to={`/admin/users/${entry.actorUserId}`}
        className="font-mono text-[13px] font-medium break-all hover:underline"
      >
        {entry.actorDeleted ? "Deleted account" : entry.actorLogin}
      </Link>
      {entry.actorDisplayName && (
        <span className="block text-caption text-muted-foreground">{entry.actorDisplayName}</span>
      )}
    </>
  );
}
