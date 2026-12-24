import { useLocation } from "react-router-dom";
import { Field, Select } from "../components/ui";
import { ORGANIZATION_WIDE } from "../lib/channels";
import { canManageChannelOf, usePermissions } from "../lib/permissions";
import { useProjectScope } from "../lib/useProjectScope";

/** The projects, and the one a new channel starts in. */
export function useChannelProjects() {
  const scope = useProjectScope();
  const can = usePermissions();
  const projects = scope.projects.data?.items;
  // A new channel starts in the project of ?project=<id> (the monitor form's link), the one the
  // shell is filtered to, or the Default project.
  // Only projects the select offers (those the user manages channels of).
  const asked = new URLSearchParams(useLocation().search).get("project");
  const manageable = projects?.filter((p) => canManageChannelOf(can, p.id)) ?? [];
  const defaultProject =
    [asked, scope.projectId].find((id) => manageable.some((p) => p.id === id)) ??
    manageable.find((p) => p.isDefault)?.id ??
    manageable[0]?.id ??
    // The select (shown with projects) then offers only Organization-wide; without it, "" is the
    // Default project.
    (projects?.length && canManageChannelOf(can, null) ? ORGANIZATION_WIDE : "");
  return { projects, defaultProject };
}

/** Where a channel belongs: a project, or the whole organization. */
export default function ChannelProjectField({
  value,
  error,
  onChange,
}: {
  value: string;
  error?: string;
  onChange: (project: string) => void;
}) {
  const can = usePermissions();
  const { projects } = useChannelProjects();
  if (!projects?.length) return null;
  return (
    <Field
      label="Project"
      hint="Monitors of this project can select the channel, and it gets their alerts when a monitor selects no channel. An organization-wide channel can be selected by every project's monitors. Moving it removes it from monitors of other projects."
      error={error}
    >
      {(c) => (
        <Select {...c} name="project" value={value} onChange={(e) => onChange(e.target.value)}>
          {projects
            .filter((p) => canManageChannelOf(can, p.id))
            .map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          {canManageChannelOf(can, null) && (
            <option value={ORGANIZATION_WIDE}>Organization-wide</option>
          )}
        </Select>
      )}
    </Field>
  );
}
