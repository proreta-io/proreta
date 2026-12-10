import { useState } from "react";
import { Badge, Button, Field, Segmented, Textarea } from "./ui";
import { Markdown } from "../lib/markdown";

/** A Markdown text with a Write / Preview switch; raw HTML is never rendered. */
export default function MarkdownField({
  label,
  hint,
  value,
  onChange,
  editable,
  error,
  public: isPublic = false,
  onInsertTemplate,
  rows,
  max = 204_800,
}: {
  label: string;
  hint: string;
  value: string;
  onChange: (value: string) => void;
  editable: boolean;
  error?: string;
  public?: boolean;
  onInsertTemplate?: () => void;
  rows?: number;
  max?: number;
}) {
  const [mode, setMode] = useState<"write" | "preview">(editable ? "write" : "preview");
  const showing = editable ? mode : "preview";
  const name = label.toLowerCase().replaceAll(" ", "-");
  return (
    <div className="flex flex-col gap-2 surface p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="flex items-center gap-2">
          <h3 className="text-body font-semibold">{label}</h3>
          {isPublic ? <Badge tone="plan">Public</Badge> : <Badge>Internal</Badge>}
        </span>
        <span className="flex items-center gap-2">
          {onInsertTemplate && showing === "write" && (
            <Button variant="ghost" size="small" onClick={onInsertTemplate}>
              Insert template
            </Button>
          )}
          {editable && (
            <Segmented
              label={`${label}: write or preview`}
              name={`${name}-mode`}
              size="small"
              value={mode}
              onChange={setMode}
              options={[
                { value: "write", label: "Write" },
                { value: "preview", label: "Preview" },
              ]}
            />
          )}
        </span>
      </div>
      {showing === "write" ? (
        <Field label={label} hint={`${hint} Markdown; raw HTML is not allowed.`} error={error}>
          {(c) => (
            <Textarea
              {...c}
              rows={rows ?? (isPublic ? 6 : 14)}
              maxLength={max}
              value={value}
              onChange={(e) => onChange(e.target.value)}
            />
          )}
        </Field>
      ) : value.trim() ? (
        <div aria-label={`${label} preview`} role="region" className="py-1">
          <Markdown source={value} />
        </div>
      ) : (
        <p className="text-muted-foreground">Nothing written yet.</p>
      )}
    </div>
  );
}
