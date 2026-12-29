import { useMutation, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Link } from "react-router-dom";
import { errorMessage } from "../../api/client";
import {
  listOnCallSchedules,
  queryKeys,
  updateOnCallSchedule,
  type OnCallSchedule,
  type OnCallScheduleUpdate,
} from "../../api/endpoints";
import SettingsSection from "../../components/SettingsSection";
import { useToast } from "../../components/Toasts";
import { Alert, Button, Checkbox, ErrorState, Field, Input, Loading } from "../../components/ui";
import { useOnCallContacts } from "./contacts";
import { useRefreshOnCall } from "./useRefreshOnCall";

const validDelay = (v: string) => /^\d{1,4}$/.test(v) && Number(v) <= 1440;

/** Whether a monitor that goes down pages the person on call, and for which projects. */
export default function AutomaticPage({
  schedule: s,
  manage,
}: {
  schedule: OnCallSchedule;
  manage: boolean;
}) {
  const list = useQuery({ queryKey: queryKeys.onCall, queryFn: listOnCallSchedules });
  const other = list.data?.items.find((x) => x.main && x.id !== s.id);
  const { noBot } = useOnCallContacts();
  const { enabled, delayMinutes } = s.automaticPage;
  // The saved values in the key: a change by somebody else, or a save, starts the form again.
  const key = `${s.main} ${enabled} ${delayMinutes}`;
  const section = {
    id: "automatic-page",
    title: "When a monitor goes down",
    description: "Proreta can page the person on call in Telegram.",
  };
  // Without the list the page would claim that this schedule decides.
  if (!s.main && !list.data)
    return (
      <SettingsSection {...section}>
        {list.isError ? (
          <ErrorState
            title="Cannot load the schedules"
            detail={errorMessage(list.error)}
            onRetry={() => void list.refetch()}
          />
        ) : (
          <Loading label="Loading the setting…" />
        )}
      </SettingsSection>
    );
  return (
    <SettingsSection {...section}>
      <div className="flex flex-col gap-4">
        {!s.main && other && (
          <p>
            <Link to={`/on-call/${other.id}`} className="underline underline-offset-3">
              {other.name}
            </Link>{" "}
            is the main schedule. It decides for all projects, so this schedule pages nobody by
            itself.
          </p>
        )}
        {noBot && (
          <p>
            This installation has no Telegram bot, so nobody gets a page. A platform admin sets it.
          </p>
        )}
        {manage ? (
          <PageForm key={key} schedule={s} other={other} />
        ) : (
          (s.main || !other) && (
            <p>
              {enabled
                ? `The person on call is paged ${delayMinutes === 0 ? "at once" : `after ${delayMinutes} min`}, for ${s.main ? "all projects" : "the projects that use this schedule"}.`
                : "Nobody is paged."}
            </p>
          )
        )}
      </div>
    </SettingsSection>
  );
}

function PageForm({
  schedule: s,
  other,
}: {
  schedule: OnCallSchedule;
  other: OnCallSchedule | undefined;
}) {
  const refresh = useRefreshOnCall();
  const toast = useToast();
  const saved = s.automaticPage;
  const [main, setMain] = useState(s.main);
  const [enabled, setEnabled] = useState(saved.enabled);
  const [delay, setDelay] = useState(String(saved.delayMinutes));
  const decides = main || !other;
  const valid = validDelay(delay);
  const pageChanged =
    enabled !== saved.enabled || (enabled && valid && Number(delay) !== saved.delayMinutes);
  const save = useMutation({
    mutationFn: (body: OnCallScheduleUpdate) => updateOnCallSchedule(s.id, body),
    onSuccess: () => {
      toast("Saved");
      return refresh();
    },
  });

  return (
    <form
      noValidate
      aria-label="When a monitor goes down"
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        if (decides && enabled && !valid) return;
        save.mutate({
          ...(main !== s.main ? { main } : {}),
          ...(decides && pageChanged
            ? {
                automaticPage: {
                  enabled,
                  delayMinutes: enabled ? Number(delay) : saved.delayMinutes,
                },
              }
            : {}),
        });
      }}
    >
      <Checkbox
        label="Main schedule"
        description={
          other
            ? `Its person on call is paged for the monitors of all projects. It takes the place of ${other.name}.`
            : "Its person on call is paged for the monitors of all projects. Without a main schedule, each project uses its own schedule."
        }
        checked={main}
        onChange={(e) => setMain(e.target.checked)}
      />
      {decides && (
        <Checkbox
          label="Page the person on call"
          description={
            main
              ? "For all projects. Off: nobody is paged for any project."
              : "For the projects that use this schedule."
          }
          checked={enabled}
          onChange={(e) => setEnabled(e.target.checked)}
        />
      )}
      {decides && enabled && (
        <Field
          label="Wait first"
          error={valid ? undefined : "Enter a number from 0 to 1440."}
          hint="Nobody is paged if the monitor recovers or somebody acknowledges the incident in this time."
        >
          {(c) => (
            <Input
              {...c}
              inputMode="numeric"
              end="min"
              className="max-w-[160px]"
              value={delay}
              onChange={(e) => setDelay(e.target.value)}
            />
          )}
        </Field>
      )}
      {save.isError && <Alert title="Not saved.">{errorMessage(save.error)}</Alert>}
      <div>
        <Button
          type="submit"
          variant="secondary"
          busy={save.isPending}
          disabled={main === s.main && !(decides && pageChanged) && (!decides || valid || !enabled)}
        >
          Save
        </Button>
      </div>
    </form>
  );
}
