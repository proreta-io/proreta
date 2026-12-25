import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { ApiError } from "../../api/client";
import {
  createManagedIncident,
  getIncidentTemplate,
  incidentKeys,
  type IncidentSeverity,
  type ManagedIncident,
} from "../../api/endpoints";
import MarkdownField from "../../components/MarkdownField";
import MonitorPicker, { type PickedMonitor } from "../../components/MonitorPicker";
import { useToast } from "../../components/Toasts";
import { Alert, Button, Checkbox, Field, Input, Segmented, Select } from "../../components/ui";
import {
  fromLocalInput,
  incidentErrorMessage,
  incidentRef,
  SEVERITIES,
  SEVERITY_LABELS,
  toLocalInput,
} from "../../lib/incidents";
import { usePermissions } from "../../lib/permissions";

const TITLE_MAX = 200;
const SUMMARY_MAX = 100_000;
/** The value of the project choice that opens an incident of the whole organization. */
const ORG = "__organization";

type Errors = Partial<
  Record<
    | "title"
    | "publicTitle"
    | "severity"
    | "summary"
    | "monitorIds"
    | "awareAt"
    | "startedAt"
    | "project",
    string
  >
>;

/** Opens a manual or security incident in a project the person may open incidents in. */
export default function CreateIncidentForm({
  projectId,
  onClose,
  onCreated,
}: {
  /** The project of the list, preselected. */
  projectId: string | undefined;
  onClose: () => void;
  onCreated: (incident: ManagedIncident) => void;
}) {
  const can = usePermissions();
  const queryClient = useQueryClient();
  const toast = useToast();
  const projects = can.projectsWith("incident.create");
  // An organization role holds the permission in every project; the list of projects is then
  // every project the person sees.
  const choices = can.org("incident.create") ? can.projects : projects;
  // The whole organization is one more place to open an incident in (an organization role of
  // member or higher, or the incident access "work").
  const orgManual = can.orgIncident("incident.create");
  const orgSecurity = can.orgSecurity("security.manage");
  const orgChoice = orgManual || orgSecurity;
  const [project, setProject] = useState(
    projectId ?? choices[0]?.projectId ?? (orgChoice ? ORG : ""),
  );
  const wholeOrg = project === ORG;
  const [kindChoice, setKind] = useState<"manual" | "security">("manual");
  // For the whole organization only the kinds the person may open there.
  const kinds: ("manual" | "security")[] = wholeOrg
    ? [...(orgManual ? (["manual"] as const) : []), ...(orgSecurity ? (["security"] as const) : [])]
    : ["manual", "security"];
  const kind = kinds.includes(kindChoice) ? kindChoice : (kinds[0] ?? "manual");
  const [title, setTitle] = useState("");
  const [publicTitle, setPublicTitle] = useState("");
  const [severity, setSeverity] = useState<IncidentSeverity>("sev3");
  const [summary, setSummary] = useState("");
  // The organization's template fills an empty summary once it has loaded.
  const template = useQuery({
    queryKey: incidentKeys.incidentTemplate,
    queryFn: getIncidentTemplate,
    staleTime: Infinity,
  });
  const [seeded, setSeeded] = useState(false);
  if (!seeded && template.data) {
    setSeeded(true);
    if (summary === "") setSummary(template.data.bodyMd);
  }
  const [monitors, setMonitors] = useState<PickedMonitor[]>([]);
  const [pick, setPick] = useState<PickedMonitor | null>(null);
  // A monitor that was chosen but not added yet counts too: the form shows its name.
  const monitorIds = [...monitors, ...(pick ? [pick] : [])].map((m) => m.id);
  const [projectIds, setProjectIds] = useState<string[]>([]);
  const [awareAt, setAwareAt] = useState(() => toLocalInput(new Date().toISOString()));
  const [startedAt, setStartedAt] = useState("");
  const [errors, setErrors] = useState<Errors>({});
  const [general, setGeneral] = useState<string>();
  const titleInput = useRef<HTMLInputElement>(null);
  useEffect(() => titleInput.current?.focus(), []);

  const create = useMutation({
    mutationFn: () =>
      createManagedIncident(wholeOrg ? null : project, {
        source: kind,
        title: title.trim(),
        severity,
        ...(publicTitle.trim() ? { publicTitle: publicTitle.trim() } : {}),
        ...(summary.trim() ? { summary: summary.trim() } : {}),
        ...(fromLocalInput(startedAt) ? { startedAt: fromLocalInput(startedAt) } : {}),
        ...(monitorIds.length ? { monitorIds } : {}),
        ...(wholeOrg && projectIds.length ? { projectIds } : {}),
        ...(kind === "security" && fromLocalInput(awareAt)
          ? { awareAt: fromLocalInput(awareAt) }
          : {}),
      }),
    onSuccess: (incident) => {
      void queryClient.invalidateQueries({ queryKey: incidentKeys.all });
      toast(`${incidentRef(incident) ?? "Incident"} opened`);
      onCreated(incident);
    },
    onError: (err) => {
      if (err instanceof ApiError && err.status === 422 && err.fieldErrors.length > 0) {
        const map = err.fieldErrors.reduce<Errors>((acc, f) => {
          const field = f.field.split(".")[0] as keyof Errors;
          acc[field] ??= f.message;
          return acc;
        }, {});
        setErrors(map);
        const known = [
          "title",
          "publicTitle",
          "severity",
          "summary",
          "monitorIds",
          "awareAt",
          "startedAt",
        ];
        setGeneral(
          err.fieldErrors.some((f) => !known.includes(f.field.split(".")[0]!))
            ? incidentErrorMessage(err)
            : undefined,
        );
      } else {
        setGeneral(incidentErrorMessage(err));
      }
    },
  });

  function submit() {
    const found: Errors = {};
    if (!project) found.project = "Choose a project.";
    if (!title.trim()) found.title = "Enter a title.";
    else if ([...title.trim()].length > TITLE_MAX)
      found.title = `Use ${TITLE_MAX} characters or fewer.`;
    if ([...publicTitle.trim()].length > TITLE_MAX)
      found.publicTitle = `Use ${TITLE_MAX} characters or fewer.`;
    if (summary.length > SUMMARY_MAX) found.summary = `Use ${SUMMARY_MAX} characters or fewer.`;
    if (kind === "security" && awareAt && !fromLocalInput(awareAt))
      found.awareAt = "Enter a date and time.";
    if (startedAt && !fromLocalInput(startedAt)) found.startedAt = "Enter a date and time.";
    setErrors(found);
    setGeneral(undefined);
    if (Object.keys(found).length === 0) create.mutate();
  }

  return (
    <form
      aria-label="Open an incident"
      noValidate
      className="flex max-w-[720px] flex-col gap-4 surface p-5"
      onSubmit={(e) => {
        e.preventDefault();
        submit();
      }}
    >
      {general && <Alert title="Could not open it.">{general}</Alert>}
      {choices.length + (orgChoice ? 1 : 0) > 1 && (
        <Field label="Project" error={errors.project}>
          {(c) => (
            <Select
              {...c}
              value={project}
              onChange={(e) => {
                setProject(e.target.value);
                setMonitors([]);
                setPick(null);
              }}
            >
              {orgChoice && <option value={ORG}>Whole organization</option>}
              {choices.map((p) => (
                <option key={p.projectId} value={p.projectId}>
                  {p.name}
                </option>
              ))}
            </Select>
          )}
        </Field>
      )}
      {wholeOrg && choices.length + 1 === 1 && (
        <p className="text-caption text-muted-foreground">
          This incident belongs to the whole organization, not to a project.
        </p>
      )}
      {kinds.length > 1 && (
        <div className="flex flex-col gap-1.5">
          <span className="text-caption font-medium text-foreground">Type</span>
          <Segmented
            label="Type"
            name="incidentKind"
            value={kind}
            onChange={setKind}
            options={kinds.map((k) =>
              k === "manual"
                ? { value: k, label: "Incident" }
                : { value: k, label: "Security incident" },
            )}
          />
          {kind === "security" && (
            <span className="text-caption">
              Restricted: only you, its commander, the people you add to its access list and the
              organization owners {wholeOrg && "and the people with security access "}see it.
            </span>
          )}
        </div>
      )}
      <Field label="Title" hint="Internal: never shown on a status page." error={errors.title}>
        {(c) => (
          <Input
            {...c}
            ref={titleInput}
            autoComplete="off"
            maxLength={TITLE_MAX * 2}
            value={title}
            onChange={(e) => setTitle(e.target.value)}
          />
        )}
      </Field>
      <Field
        label="Public title (optional)"
        hint="What status pages show once you publish the incident on one."
        error={errors.publicTitle}
      >
        {(c) => (
          <Input
            {...c}
            autoComplete="off"
            maxLength={TITLE_MAX * 2}
            value={publicTitle}
            onChange={(e) => setPublicTitle(e.target.value)}
          />
        )}
      </Field>
      <Field label="Severity" error={errors.severity}>
        {(c) => (
          <Select
            {...c}
            value={severity}
            onChange={(e) => setSeverity(e.target.value as IncidentSeverity)}
          >
            {SEVERITIES.map((s) => (
              <option key={s} value={s}>
                {SEVERITY_LABELS[s]}
              </option>
            ))}
          </Select>
        )}
      </Field>
      <MarkdownField
        label="Summary (optional)"
        hint="Internal."
        value={summary}
        onChange={setSummary}
        editable
        error={errors.summary}
        rows={10}
        max={SUMMARY_MAX}
      />
      <Field
        label="Started at (optional)"
        hint="Leave empty for now. Set it to record an incident that began earlier."
        error={errors.startedAt}
      >
        {(c) => (
          <Input
            {...c}
            type="datetime-local"
            value={startedAt}
            onChange={(e) => setStartedAt(e.target.value)}
          />
        )}
      </Field>
      {kind === "security" && (
        <Field
          label="Aware since"
          hint="When your organization became aware. Reporting deadlines count from it."
          error={errors.awareAt}
        >
          {(c) => (
            <Input
              {...c}
              type="datetime-local"
              value={awareAt}
              onChange={(e) => setAwareAt(e.target.value)}
            />
          )}
        </Field>
      )}
      {wholeOrg && can.projects.length > 0 && (
        <fieldset className="flex flex-col gap-1">
          <legend className="pb-1.5 text-caption font-medium text-foreground">
            Affected projects (optional)
          </legend>
          <span className="pb-1 text-caption text-muted-foreground">
            Each listed project shows the incident and its channels are notified.
          </span>
          <div className="flex max-h-40 flex-col gap-1 overflow-y-auto">
            {can.projects.map((p) => (
              <Checkbox
                key={p.projectId}
                label={p.name}
                checked={projectIds.includes(p.projectId)}
                onChange={(e) =>
                  setProjectIds((ids) =>
                    e.target.checked ? [...ids, p.projectId] : ids.filter((x) => x !== p.projectId),
                  )
                }
              />
            ))}
          </div>
        </fieldset>
      )}
      {project && (
        <fieldset className="flex flex-col gap-2">
          <legend className="pb-1.5 text-caption font-medium text-foreground">
            Affected monitors (optional)
          </legend>
          {monitors.length > 0 && (
            <ul className="flex flex-col gap-1">
              {monitors.map((m) => (
                <li key={m.id} className="flex items-center justify-between gap-2">
                  <span className="min-w-0 [overflow-wrap:anywhere]">{m.name}</span>
                  <Button
                    variant="ghost"
                    size="small"
                    aria-label={`Remove ${m.name}`}
                    onClick={() => setMonitors(monitors.filter((x) => x.id !== m.id))}
                  >
                    Remove
                  </Button>
                </li>
              ))}
            </ul>
          )}
          <div className="flex items-end gap-2">
            <MonitorPicker
              // The text of the search belongs to the project it was typed for.
              key={project}
              label="Add a monitor"
              projectId={wholeOrg ? undefined : project}
              exclude={new Set(monitors.map((m) => m.id))}
              picked={pick}
              onPick={setPick}
              projectOf={
                wholeOrg
                  ? (id) => can.projects.find((p) => p.projectId === id)?.name ?? ""
                  : undefined
              }
              className="min-w-0 flex-1"
            />
            <Button
              variant="secondary"
              disabled={!pick}
              onClick={() => {
                if (!pick) return;
                setMonitors([...monitors, pick]);
                setPick(null);
              }}
            >
              Add
            </Button>
          </div>
          {errors.monitorIds && (
            <span role="alert" className="text-caption text-down">
              {errors.monitorIds}
            </span>
          )}
        </fieldset>
      )}
      <div className="flex flex-col gap-2 sm:flex-row">
        <Button type="submit" busy={create.isPending}>
          Open incident
        </Button>
        <Button variant="ghost" onClick={onClose}>
          Cancel
        </Button>
      </div>
    </form>
  );
}
