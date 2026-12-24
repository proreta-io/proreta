import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { errorMessage } from "../api/client";
import {
  createTelegramGroupCode,
  getTelegramAccount,
  listChannels,
  queryKeys,
  type Channel,
} from "../api/endpoints";
import { useToast } from "../components/Toasts";
import { Alert, Button, buttonClass, CopyField } from "../components/ui";
import { ORGANIZATION_WIDE } from "../lib/channels";
import { formatClock } from "../lib/format";
import ChannelProjectField, { useChannelProjects } from "./ChannelProjectField";

/** How often the page asks whether the code was used. */
const POLL_MS = 3000;

const stamp = (c: Channel) => `${c.id} ${c.updatedAt}`;

/** Links a Telegram group with a one-time code: as a new channel, or as the group of `channel`. */
export default function TelegramGroupPanel({
  channel,
  onClose,
}: {
  channel?: Channel;
  onClose: () => void;
}) {
  const toast = useToast();
  const queryClient = useQueryClient();
  const account = useQuery({ queryKey: queryKeys.telegramAccount, queryFn: getTelegramAccount });
  const { defaultProject } = useChannelProjects();
  const [chosen, setChosen] = useState("");
  const project = chosen || defaultProject;

  const make = useMutation({
    mutationFn: async () => {
      // What is linked before the code: a change after it is this link.
      const before = (await listChannels()).items.filter((c) => c.type === "telegram_bot");
      const code = await createTelegramGroupCode(
        channel
          ? { channelId: channel.id }
          : project === ORGANIZATION_WIDE
            ? { organizationWide: true }
            : project
              ? { projectId: project }
              : {},
      );
      return { ...code, before: before.map(stamp) };
    },
  });
  const code = make.data;
  const channels = useQuery({
    queryKey: queryKeys.channels,
    queryFn: () => listChannels(),
    enabled: !!code,
    refetchInterval: code ? POLL_MS : false,
  });
  const linked =
    code &&
    channels.data?.items.find(
      (c) =>
        c.type === "telegram_bot" &&
        c.status === "active" &&
        !code.before.includes(stamp(c)) &&
        (!channel || c.id === channel.id),
    );
  useEffect(() => {
    if (!linked) return;
    toast(`Telegram group ${linked.name} linked`);
    void queryClient.invalidateQueries({ queryKey: queryKeys.usage });
    onClose();
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once, when the link appears
  }, [linked?.id]);

  return (
    <section aria-labelledby="telegram-group-heading" className="flex flex-col gap-5 surface p-4">
      <h3 id="telegram-group-heading" className="text-lead font-semibold">
        {channel ? `Link ${channel.name} to a Telegram group` : "Link a Telegram group"}
      </h3>
      <p className="text-muted-foreground">
        The group gets the alerts, with an Acknowledge button. Everybody in the group reads them.
        Only people with a role in Proreta and a linked account can acknowledge. Restricted and
        security incidents are never sent there.
      </p>
      {make.error && <Alert title="Could not make a code.">{errorMessage(make.error)}</Alert>}
      {account.data && !account.data.active ? (
        <Alert tone="neutral" title="Link your own Telegram account first.">
          The bot must know who links the group. Do it in your{" "}
          <Link to="/profile#telegram-heading" className="underline underline-offset-3">
            profile
          </Link>
          .
        </Alert>
      ) : code ? (
        <div className="flex flex-col gap-4">
          <a href={code.url} target="_blank" rel="noreferrer" className={buttonClass()}>
            Choose the group in Telegram
          </a>
          {code.command && (
            <CopyField
              label="Or send this in a group the bot is in already"
              value={code.command}
              copyLabel="Copy command"
              once={false}
            />
          )}
          <p role="status" className="text-caption text-muted-foreground">
            Waiting for the group. The code works once, only for you, until{" "}
            {formatClock(Date.parse(code.expiresAt))}.
          </p>
        </div>
      ) : (
        !channel && <ChannelProjectField value={project} onChange={setChosen} />
      )}
      <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
        {account.data?.active && (
          <Button
            variant={code ? "secondary" : "primary"}
            busy={make.isPending}
            onClick={() => make.mutate()}
          >
            {code ? "Make a new code" : "Make a code"}
          </Button>
        )}
        <Button variant="ghost" onClick={onClose}>
          {code ? "Close" : "Cancel"}
        </Button>
      </div>
    </section>
  );
}
