import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError } from "../api/client";
import { getIncidentReopenWindow, incidentKeys, setIncidentReopenWindow } from "../api/endpoints";
import { Button, ErrorState, Field, Input, Loading } from "../components/ui";
import { useToast } from "../components/Toasts";

/** How long after a recovery a new failure reopens the monitor's incident. */
export default function ReopenSettings() {
  const window = useQuery({
    queryKey: incidentKeys.reopenWindow,
    queryFn: getIncidentReopenWindow,
  });
  if (window.isPending) return <Loading label="Loading the setting" />;
  if (window.isError) return <ErrorState title="Could not load the setting." />;
  return <Editor initial={window.data.minutes} />;
}

function Editor({ initial }: { initial: number }) {
  const client = useQueryClient();
  const toast = useToast();
  const [value, setValue] = useState(String(initial));
  const [error, setError] = useState<string>();
  const minutes = Number(value);
  const valid = value.trim() !== "" && Number.isInteger(minutes) && minutes >= 0 && minutes <= 1440;
  const save = useMutation({
    mutationFn: setIncidentReopenWindow,
    onSuccess: (saved) => {
      client.setQueryData(incidentKeys.reopenWindow, saved);
      setValue(String(saved.minutes));
      setError(undefined);
      toast("Saved");
    },
    onError: (err) =>
      setError(
        err instanceof ApiError && err.fieldErrors.length > 0
          ? (err.fieldErrorMap().minutes ?? "Could not save.")
          : "Could not save.",
      ),
  });
  return (
    <div className="flex flex-col gap-3">
      <Field
        label="Reopen window (minutes)"
        error={error ?? (valid ? undefined : "Enter 0 to 1440.")}
      >
        {(c) => (
          <Input
            {...c}
            mono
            inputMode="numeric"
            value={value}
            onChange={(e) => setValue(e.target.value)}
          />
        )}
      </Field>
      <div>
        <Button
          aria-label="Save reopen window"
          busy={save.isPending}
          disabled={!valid || minutes === initial}
          onClick={() => save.mutate(minutes)}
        >
          Save
        </Button>
      </div>
    </div>
  );
}
