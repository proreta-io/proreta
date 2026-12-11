import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { errorMessage } from "../api/client";
import {
  createApiToken,
  listApiTokens,
  queryKeys,
  revokeApiToken,
  type ApiToken,
  type ApiTokenScope,
} from "../api/endpoints";
import { useToast } from "../components/Toasts";
import {
  Alert,
  Badge,
  Button,
  ConfirmDialog,
  CopyField,
  EmptyNote,
  ErrorState,
  Field,
  Input,
  Loading,
  Select,
  Skeleton,
} from "../components/ui";
import { formatDateTime } from "../lib/format";
import { useNow } from "../lib/useNow";

const SCOPES: Record<ApiTokenScope, string> = {
  read: "Read only: list and view",
  write: "Read and write: also create and pause monitors",
};

/**
 * The user's API tokens, for scripts and MCP clients. The secret is shown once, in component state
 * only; a revoked token stays in the list so its history is visible.
 */
export default function ApiTokens() {
  const queryClient = useQueryClient();
  const toast = useToast();
  const tokens = useQuery({ queryKey: queryKeys.apiTokens, queryFn: listApiTokens });
  const [name, setName] = useState("");
  const [scope, setScope] = useState<ApiTokenScope>("read");
  const [days, setDays] = useState("90");
  const [error, setError] = useState<string | undefined>();
  const [secret, setSecret] = useState<string | undefined>();
  const [confirm, setConfirm] = useState<ApiToken | null>(null);

  const create = useMutation({
    mutationFn: () =>
      createApiToken({
        name: name.trim(),
        scope,
        expiresInDays: Number(days),
      }),
    onSuccess: (res) => {
      setSecret(res.token);
      setName("");
      void queryClient.invalidateQueries({ queryKey: queryKeys.apiTokens });
    },
    onError: (err) => setError(errorMessage(err)),
  });
  const revoke = useMutation({
    mutationFn: (id: string) => revokeApiToken(id),
    onSuccess: () => {
      setConfirm(null);
      toast("Token revoked");
      void queryClient.invalidateQueries({ queryKey: queryKeys.apiTokens });
    },
    onError: (err) => {
      setConfirm(null);
      setError(errorMessage(err));
    },
  });

  const daysNumber = Number(days);
  const daysValid = Number.isInteger(daysNumber) && daysNumber >= 1 && daysNumber <= 365;

  return (
    <div className="flex flex-col gap-4">
      <p className="max-w-[60ch] text-muted-foreground">
        A token lets a script or an AI agent act as you, with your current role, within its scope.
        Keep it secret; it is shown only once.
      </p>
      {error && <Alert>{error}</Alert>}
      {secret && (
        <div className="flex max-w-[640px] flex-col gap-3 surface p-4">
          <CopyField label="New token" value={secret} copyLabel="Copy token" once />
          <p className="text-muted-foreground">
            Proreta keeps only a hash and cannot show it again. If you lose it, revoke it and create
            a new one.
          </p>
          <Button
            variant="secondary"
            size="small"
            className="self-start"
            onClick={() => setSecret(undefined)}
          >
            Done
          </Button>
        </div>
      )}
      <form
        className="flex max-w-[640px] flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          setError(undefined);
          setSecret(undefined);
          if (name.trim() && daysValid) create.mutate();
        }}
      >
        <Field label="Token name" hint="For example: Claude agent, deploy script.">
          {(c) => (
            <Input {...c} value={name} maxLength={100} onChange={(e) => setName(e.target.value)} />
          )}
        </Field>
        <Field label="Access">
          {(c) => (
            <Select
              {...c}
              value={scope}
              onChange={(e) => setScope(e.target.value as ApiTokenScope)}
            >
              {Object.entries(SCOPES).map(([v, label]) => (
                <option key={v} value={v}>
                  {label}
                </option>
              ))}
            </Select>
          )}
        </Field>
        <Field
          label="Expires in (days)"
          hint="1 to 365."
          error={daysValid ? undefined : "Enter a whole number from 1 to 365"}
        >
          {(c) => (
            <Input
              {...c}
              inputMode="numeric"
              value={days}
              onChange={(e) => setDays(e.target.value)}
            />
          )}
        </Field>
        <Button
          type="submit"
          className="self-start"
          busy={create.isPending}
          disabled={!name.trim() || !daysValid}
        >
          Create token
        </Button>
      </form>
      <List tokens={tokens} onRevoke={setConfirm} />
      {confirm && (
        <ConfirmDialog
          title={`Revoke ${confirm.name}?`}
          confirmLabel="Revoke"
          busy={revoke.isPending}
          onConfirm={() => revoke.mutate(confirm.id)}
          onCancel={() => setConfirm(null)}
        >
          Whatever uses this token stops working at once. This cannot be undone; create a new token
          if you need one again.
        </ConfirmDialog>
      )}
    </div>
  );
}

function List({
  tokens,
  onRevoke,
}: {
  tokens: ReturnType<typeof useQuery<{ items: ApiToken[] }>>;
  onRevoke: (t: ApiToken) => void;
}) {
  const now = useNow(60_000);
  if (tokens.isPending) {
    return (
      <Loading label="Loading your API tokens…">
        <Skeleton className="w-full" />
      </Loading>
    );
  }
  if (tokens.isError) {
    return (
      <ErrorState
        variant="section"
        title="Cannot load your API tokens."
        onRetry={() => void tokens.refetch()}
      />
    );
  }
  if (tokens.data.items.length === 0) return <EmptyNote>You have no API tokens.</EmptyNote>;
  return (
    <ul aria-label="API tokens" className="flex flex-col border-t border-border">
      {tokens.data.items.map((t) => {
        const expired = !t.revokedAt && new Date(t.expiresAt).getTime() <= now;
        return (
          <li
            key={t.id}
            className="flex flex-col gap-2 border-b border-border py-3 sm:flex-row sm:items-center sm:gap-4"
          >
            <div className="flex min-w-0 flex-1 flex-col gap-0.5">
              <span className="flex items-center gap-2 font-medium">
                <span className="break-all">{t.name}</span>
                <Badge>{t.scope === "write" ? "Read and write" : "Read only"}</Badge>
                {t.revokedAt && <Badge tone="warning">Revoked</Badge>}
                {expired && <Badge tone="warning">Expired</Badge>}
              </span>
              <span className="text-caption text-muted-foreground">
                Created {formatDateTime(t.createdAt)} · Expires {formatDateTime(t.expiresAt)} · Last
                used {t.lastUsedAt ? formatDateTime(t.lastUsedAt) : "never"}
              </span>
            </div>
            {!t.revokedAt && !expired && (
              <Button
                variant="secondary"
                size="small"
                className="self-start sm:self-center"
                aria-label={`Revoke ${t.name}`}
                onClick={() => onRevoke(t)}
              >
                Revoke
              </Button>
            )}
          </li>
        );
      })}
    </ul>
  );
}
