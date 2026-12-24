import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type SubmitEvent } from "react";
import { ApiError, errorMessage, errorMeta } from "../../api/client";
import {
  deleteAdminTelegramBot,
  getAdminTelegramBot,
  queryKeys,
  setAdminTelegramBot,
  testAdminTelegramBot,
  type AdminTelegramBot,
} from "../../api/endpoints";
import { useToast } from "../../components/Toasts";
import {
  Alert,
  Button,
  ConfirmDialog,
  ErrorState,
  Field,
  Input,
  Loading,
  Skeleton,
  WriteOnlyValue,
} from "../../components/ui";
import { formatDateTime } from "../../lib/format";
import { adminTitle } from "./AdminOverview";

/** What a failed read means, in the admin's words. */
const FAILURES: Record<string, string> = {
  conflict:
    "Another program reads this bot, or the bot has a webhook. Two installations must not share one bot: make a bot of its own for this one.",
  bad_token: "Telegram does not accept the token any more. Store the current one.",
  rate_limited: "Telegram asked Proreta to wait. It continues by itself.",
};
const UNREACHABLE =
  "Proreta cannot reach api.telegram.org. The api and jobs processes need outgoing access to it on port 443.";

/** The one Telegram bot of the installation, set by the platform admin. */
export default function AdminTelegram() {
  const bot = useQuery({
    queryKey: queryKeys.adminTelegramBot,
    queryFn: getAdminTelegramBot,
    refetchInterval: (query) => (query.state.data?.configured ? 15_000 : false),
  });
  return (
    <section className="flex flex-col gap-8">
      <h1 className={adminTitle}>Telegram bot</h1>
      {bot.isPending && (
        <Loading label="Loading the Telegram bot…">
          <Skeleton className="h-24 w-full" />
        </Loading>
      )}
      {bot.isError && !bot.data && (
        <ErrorState
          title="Cannot load the Telegram bot"
          detail={errorMessage(bot.error)}
          meta={errorMeta(bot.error)}
          onRetry={() => void bot.refetch()}
        />
      )}
      {bot.data && (
        <div className="flex max-w-[640px] flex-col gap-10">
          <p className="text-muted-foreground">
            One bot for this installation. Organizations link their Telegram groups to it, and
            people their accounts, to acknowledge incidents and page the person on call from
            Telegram. It is off until you store a token. A message does not make a sound on a muted
            phone.
          </p>
          <TokenForm key={bot.data.updatedAt} bot={bot.data} />
          {bot.data.configured && <Connection bot={bot.data} />}
        </div>
      )}
    </section>
  );
}

function TokenForm({ bot }: { bot: AdminTelegramBot }) {
  const queryClient = useQueryClient();
  const toast = useToast();
  const [token, setToken] = useState("");
  const [replacing, setReplacing] = useState(!bot.configured);
  const [removing, setRemoving] = useState(false);
  const changed = () => void queryClient.invalidateQueries({ queryKey: queryKeys.telegramAccount });

  const save = useMutation({
    mutationFn: () => setAdminTelegramBot(token.trim()),
    onSuccess: (next) => {
      setToken("");
      queryClient.setQueryData(queryKeys.adminTelegramBot, next);
      changed();
      toast(`Bot @${next.username} saved.`);
    },
  });
  const remove = useMutation({
    mutationFn: deleteAdminTelegramBot,
    onSuccess: () => {
      setRemoving(false);
      void queryClient.invalidateQueries({ queryKey: queryKeys.adminTelegramBot });
      changed();
      toast("Telegram bot removed.");
    },
  });
  const fieldError = save.error instanceof ApiError ? save.error.fieldErrorMap().token : undefined;

  const submit = (e: SubmitEvent) => {
    e.preventDefault();
    save.mutate();
  };
  return (
    <section aria-labelledby="bot-heading" className="flex flex-col gap-4">
      <h2 id="bot-heading" className="text-lead font-semibold">
        {bot.configured ? `@${bot.username}` : "No bot is set"}
      </h2>
      <form onSubmit={submit} className="flex flex-col gap-[18px]">
        {save.error && !fieldError && <Alert>{errorMessage(save.error)}</Alert>}
        {replacing ? (
          <Field
            label={bot.configured ? "New bot token" : "Bot token"}
            hint={
              bot.configured
                ? "A new token of the same bot keeps every link. With another bot, people link their groups and accounts again."
                : "In Telegram, send /newbot to @BotFather and paste the token it returns. Make a new bot: a bot serves one installation only. The token is stored encrypted and never shown again."
            }
            error={fieldError}
          >
            {(c) => (
              <Input
                {...c}
                name="token"
                type="text"
                mono
                secret
                required
                maxLength={200}
                autoComplete="off"
                autoCapitalize="off"
                spellCheck={false}
                placeholder="123456:ABC-DEF…"
                value={token}
                onChange={(e) => setToken(e.target.value)}
              />
            )}
          </Field>
        ) : (
          <WriteOnlyValue
            label="Bot token"
            hint="Stored encrypted. It cannot be shown again, only replaced."
            onReplace={() => setReplacing(true)}
          />
        )}
        <div className="flex flex-wrap gap-2">
          {replacing && (
            <Button type="submit" busy={save.isPending}>
              {save.isPending ? "Checking…" : "Save bot"}
            </Button>
          )}
          {bot.configured && (
            <Button variant="secondary" onClick={() => setRemoving(true)}>
              Remove bot
            </Button>
          )}
        </div>
      </form>
      {removing && (
        <ConfirmDialog
          title="Remove the Telegram bot?"
          confirmLabel="Remove bot"
          busy={remove.isPending}
          onCancel={() => setRemoving(false)}
          onConfirm={() => remove.mutate()}
        >
          <p>
            The token is erased. Every linked group stops getting alerts and shows as failed, and
            linked accounts stop working. They work again if you set the same bot again.
          </p>
          {remove.error && <Alert>{errorMessage(remove.error)}</Alert>}
        </ConfirmDialog>
      )}
    </section>
  );
}

function Connection({ bot }: { bot: AdminTelegramBot }) {
  const test = useMutation({ mutationFn: testAdminTelegramBot });
  const err = test.error;
  return (
    <section aria-labelledby="connection-heading" className="flex flex-col gap-4">
      <h2 id="connection-heading" className="text-lead font-semibold">
        Connection
      </h2>
      {bot.error ? (
        <Alert title="The bot does not get messages now.">
          {FAILURES[bot.error] ?? UNREACHABLE}{" "}
          <span className="text-muted-foreground">({bot.error})</span>
        </Alert>
      ) : (
        <p>
          {bot.lastReadAt
            ? `Last read ${formatDateTime(bot.lastReadAt)}.`
            : "Not read yet. The first read takes up to half a minute."}
        </p>
      )}
      {err && (
        <Alert title="The test failed.">
          {err instanceof ApiError && err.status === 429
            ? "Tests are limited. Try again shortly."
            : errorMessage(err)}
        </Alert>
      )}
      {test.data && (
        <p role="status">
          {test.data.messageSent
            ? "Telegram accepted the token, and the bot sent you a message."
            : "Telegram accepted the token. To get a test message, link your own account in your profile first."}
        </p>
      )}
      <div>
        <Button variant="secondary" busy={test.isPending} onClick={() => test.mutate()}>
          Test
        </Button>
      </div>
    </section>
  );
}
