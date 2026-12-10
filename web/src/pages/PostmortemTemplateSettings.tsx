import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError } from "../api/client";
import { getPostmortemTemplate, incidentKeys, setPostmortemTemplate } from "../api/endpoints";
import { Button, ErrorState, Field, Loading, Textarea } from "../components/ui";
import { useToast } from "../components/Toasts";

/** The text new postmortems start from: the organization's own, or the built-in one. */
export default function PostmortemTemplateSettings() {
  const template = useQuery({ queryKey: incidentKeys.template, queryFn: getPostmortemTemplate });
  if (template.isPending) return <Loading label="Loading the template" />;
  if (template.isError) return <ErrorState title="Could not load the template." />;
  return <Editor initial={template.data.bodyMd} custom={template.data.custom} />;
}

function Editor({ initial, custom }: { initial: string; custom: boolean }) {
  const client = useQueryClient();
  const toast = useToast();
  const [body, setBody] = useState(initial);
  const [error, setError] = useState<string>();
  const save = useMutation({
    mutationFn: (text: string) => setPostmortemTemplate(text),
    onSuccess: (saved) => {
      client.setQueryData(incidentKeys.template, saved);
      setBody(saved.bodyMd);
      setError(undefined);
      toast(saved.custom ? "Template saved" : "Back to the built-in template");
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
      <Field label="Template (Markdown)" error={error}>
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
        <Button busy={save.isPending} disabled={body === initial} onClick={() => save.mutate(body)}>
          Save
        </Button>
        {custom && (
          <Button variant="ghost" disabled={save.isPending} onClick={() => save.mutate("")}>
            Use the built-in template
          </Button>
        )}
      </div>
    </div>
  );
}
