import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { errorMessage } from "../api/client";
import {
  createTelegramAccountCode,
  getTelegramAccount,
  queryKeys,
  unlinkTelegramAccount,
  type TelegramAccount,
} from "../api/endpoints";
import { useToast } from "../components/Toasts";
import {
  Alert,
  Button,
  buttonClass,
  ConfirmDialog,
  ErrorState,
  Loading,
  Skeleton,
} from "../components/ui";
import { formatClock, formatDateTime } from "../lib/format";

const POLL_MS = 3000;

/** The user's own Telegram account, linked to the bot of the installation. Nothing without a bot. */
export default function TelegramAccountSection() {
  const queryClient = useQueryClient();
  const toast = useToast();
  const [confirm, setConfirm] = useState(false);
  const make = useMutation({
    mutationFn: async (before: string | null) => {
      // Opened in the press itself: a browser blocks a window that opens after a request.
      const tab = window.open("", "_blank");
      try {
        const code = await createTelegramAccountCode();
        if (tab) {
          tab.opener = null;
          tab.location.href = code.url;
        }
        return { ...code, before };
      } catch (err) {
        tab?.close();
        throw err;
      }
    },
  });
  const code = make.data;
  const isLinked = (a: TelegramAccount | undefined) =>
    !!a?.active && (!code || a.linkedAt !== code.before);
  const account = useQuery({
    queryKey: queryKeys.telegramAccount,
    queryFn: getTelegramAccount,
    // While a code is open the page waits for its use.
    refetchInterval: (query) => (code && !isLinked(query.state.data) ? POLL_MS : false),
  });
  const unlink = useMutation({
    mutationFn: unlinkTelegramAccount,
    onSuccess: () => {
      setConfirm(false);
      make.reset();
      toast("Telegram disconnected");
      void queryClient.invalidateQueries({ queryKey: queryKeys.telegramAccount });
    },
    onError: () => setConfirm(false),
  });

  const data = account.data;
  if (data && !data.botUsername && !data.linked) return null;
  const waiting = code && !isLinked(data);
  const error = make.error ?? unlink.error;

  return (
    <section aria-labelledby="telegram-heading" className="flex flex-col gap-3">
      <h2 id="telegram-heading" className="text-lead font-semibold">
        Telegram
      </h2>
      {account.isPending && (
        <Loading label="Loading your Telegram account…">
          <Skeleton className="w-full" />
        </Loading>
      )}
      {account.isError && !data && (
        <ErrorState
          variant="section"
          title="Cannot load your Telegram account."
          onRetry={() => void account.refetch()}
        />
      )}
      {data && (
        <div className="flex max-w-[60ch] flex-col items-start gap-4">
          {error && <Alert>{errorMessage(error)}</Alert>}
          <p className="text-muted-foreground">
            With a connected account you can acknowledge incidents, see who is on call and page that
            person in Telegram, with your role in each organization. You need it to get pages when
            you are on call. A message does not make a sound on a muted phone.
          </p>
          {data.linked && (
            <p>
              Connected: <strong className="break-words">{data.name}</strong>
              {data.linkedAt && `, since ${formatDateTime(data.linkedAt)}`}.
            </p>
          )}
          {data.linked && !data.active && (
            <Alert tone="neutral" title="This connection does not work now.">
              {data.botUsername
                ? "The platform admin set another bot. Connect your account again."
                : "This Proreta has no Telegram bot at the moment."}
            </Alert>
          )}
          {waiting && (
            <div className="flex flex-col items-start gap-2">
              <a href={code.url} target="_blank" rel="noreferrer" className={buttonClass()}>
                Open Telegram
              </a>
              <p role="status" className="text-caption text-muted-foreground">
                Press Start in Telegram. If it did not open, use this button. The link works once,
                until {formatClock(Date.parse(code.expiresAt))}. Do not send it to anybody: the
                account that opens it acts as you.
              </p>
            </div>
          )}
          <div className="flex flex-wrap gap-2.5">
            {data.botUsername && (
              <Button
                variant="secondary"
                busy={make.isPending}
                onClick={() => make.mutate(data.active ? data.linkedAt : null)}
              >
                {waiting ? "Try again" : data.linked ? "Connect again" : "Connect Telegram"}
              </Button>
            )}
            {data.linked && (
              <Button variant="secondary" onClick={() => setConfirm(true)}>
                Disconnect Telegram
              </Button>
            )}
          </div>
        </div>
      )}
      {confirm && (
        <ConfirmDialog
          title="Disconnect Telegram?"
          confirmLabel="Disconnect"
          busy={unlink.isPending}
          onConfirm={() => unlink.mutate()}
          onCancel={() => setConfirm(false)}
        >
          The bot no longer knows you: its buttons and commands stop working for you. You can
          connect the account again later.
        </ConfirmDialog>
      )}
    </section>
  );
}
