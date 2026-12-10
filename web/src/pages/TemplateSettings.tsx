import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError } from "../api/client";
import {
  getFindingTemplate,
  getIncidentTemplate,
  getPostmortemTemplate,
  incidentKeys,
  setFindingTemplate,
  setIncidentTemplate,
  setPostmortemTemplate,
} from "../api/endpoints";
import { Button, ErrorState, Field, Loading, Textarea } from "../components/ui";
import { useToast } from "../components/Toasts";

const LABELS = { postmortem: "Postmortem", incident: "Incident", finding: "Finding" } as const;

type Kind = "postmortem" | "incident" | "finding";

const KINDS = {
  postmortem: {
    key: incidentKeys.template,
    get: getPostmortemTemplate,
    set: setPostmortemTemplate,
    builtIn: "Use the built-in template",
    reset: "Back to the built-in template",
  },
  incident: {
    key: incidentKeys.incidentTemplate,
    get: getIncidentTemplate,
    set: setIncidentTemplate,
    builtIn: "Use the built-in template",
    reset: "Back to the built-in template",
  },
  finding: {
    key: incidentKeys.findingTemplate,
    get: getFindingTemplate,
    set: setFindingTemplate,
    builtIn: "Use the built-in template",
    reset: "Back to the built-in template",
  },
} as const;

/** The text new postmortems, or new incidents' summaries, start from. */
export default function TemplateSettings({ kind }: { kind: Kind }) {
  const k = KINDS[kind];
  const template = useQuery({ queryKey: k.key, queryFn: k.get });
  if (template.isPending) return <Loading label="Loading the template" />;
  if (template.isError) return <ErrorState title="Could not load the template." />;
  return <Editor kind={kind} initial={template.data.bodyMd} custom={template.data.custom} />;
}

function Editor({ kind, initial, custom }: { kind: Kind; initial: string; custom: boolean }) {
  const k = KINDS[kind];
  const client = useQueryClient();
  const toast = useToast();
  const [body, setBody] = useState(initial);
  const [error, setError] = useState<string>();
  const save = useMutation({
    mutationFn: (text: string) => k.set(text),
    onSuccess: (saved) => {
      client.setQueryData(k.key, saved);
      setBody(saved.bodyMd);
      setError(undefined);
      toast(saved.custom ? "Template saved" : k.reset);
    },
    onError: (err) =>
      setError(
        err instanceof ApiError && err.fieldErrors.length > 0
          ? (err.fieldErrorMap().bodyMd ?? "Could not save the template.")
          : "Could not save the template.",
      ),
  });
  return (
    <div className="flex flex-col gap-3">
      <Field label={`${LABELS[kind]} template (Markdown)`} error={error}>
        {(c) => (
          <Textarea
            {...c}
            rows={16}
            maxLength={200_000}
            value={body}
            onChange={(e) => setBody(e.target.value)}
          />
        )}
      </Field>
      <div className="flex gap-2">
        <Button
          aria-label={`Save ${kind} template`}
          busy={save.isPending}
          disabled={body === initial}
          onClick={() => save.mutate(body)}
        >
          Save
        </Button>
        {custom && (
          <Button variant="ghost" disabled={save.isPending} onClick={() => save.mutate("")}>
            {k.builtIn}
          </Button>
        )}
      </div>
    </div>
  );
}
