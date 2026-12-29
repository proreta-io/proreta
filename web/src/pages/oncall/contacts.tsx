import { useQuery } from "@tanstack/react-query";
import { listOnCallContacts, POLL_MS, queryKeys } from "../../api/endpoints";
import { Alert, Badge, CopyField } from "../../components/ui";

/** Whether Telegram is connected; undefined while unknown and while the installation has no bot. */
export type HasTelegram = (userId: string) => boolean | undefined;

export function useOnCallContacts() {
  const contacts = useQuery({
    queryKey: queryKeys.onCallContacts,
    queryFn: listOnCallContacts,
    refetchInterval: POLL_MS,
  });
  const data = contacts.data;
  const hasTelegram: HasTelegram = (userId) =>
    data?.telegramBot ? data.telegramUserIds.includes(userId) : undefined;
  return { hasTelegram, noBot: data?.telegramBot === false, failed: contacts.isError && !data };
}

export function TelegramBadge({ connected }: { connected: boolean | undefined }) {
  if (connected === undefined) return null;
  return connected ? <Badge>Telegram connected</Badge> : <Badge tone="warning">No Telegram</Badge>;
}

/** Names the people a page cannot reach, with the link that they need. */
export function ContactsWarning({
  contacts: { hasTelegram, failed },
  userIds,
  nameOf,
}: {
  contacts: ReturnType<typeof useOnCallContacts>;
  /** Members only: a person who is not available has another warning. */
  userIds: string[];
  nameOf: (userId: string) => string;
}) {
  if (failed)
    return (
      <Alert tone="neutral" title="Cannot check who connected Telegram.">
        Reload the page to try again.
      </Alert>
    );
  const missing = [...new Set(userIds)].filter((u) => hasTelegram(u) === false);
  if (missing.length === 0) return null;
  return (
    <Alert tone="warning" title="A page cannot reach:">
      <p>
        {missing.map(nameOf).join(", ")}. The bot cannot write to them. Each person must sign in and
        connect Telegram in their own profile. Send them this link.
      </p>
      <div className="mt-2 max-w-[480px]">
        <CopyField
          label="Link to the profile page"
          value={`${window.location.origin}/profile`}
          copyLabel="Copy link"
          once={false}
        />
      </div>
    </Alert>
  );
}
