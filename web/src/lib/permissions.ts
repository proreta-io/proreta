import { useQuery } from "@tanstack/react-query";
import { useMemo, type ReactNode } from "react";
import {
  getPermissions,
  queryKeys,
  type MembershipRole,
  type PermissionDefinition,
  type PermissionsInfo,
  type ProjectPermissions,
} from "../api/endpoints";
import { useAuth } from "../auth/AuthProvider";

/**
 * What the signed-in person may do, as the server worked it out (internal/authz): the UI only
 * hides or disables what the server would refuse. A permission held through the organization role
 * is held in every project; a project role holds project permissions in that project only.
 */
export interface Permissions {
  /** False until the server has answered; nothing is granted before that. */
  ready: boolean;
  /** The organization role; null for a person who belongs through projects only. */
  organizationRole: MembershipRole | null;
  /** Held through the organization role (account permissions are held by everybody). */
  org: (permission: string) => boolean;
  /** Held in one project (an organization role holds its project permissions in every project). */
  inProject: (projectId: string, permission: string) => boolean;
  /** Held through the organization role or in at least one project. */
  anywhere: (permission: string) => boolean;
  /**
   * Held for the organization's own incidents (no project): through the organization role or the
   * incident access. Reading also follows any project role; managing (publishing, the access
   * list) is the organization role alone.
   */
  orgIncident: (permission: string) => boolean;
  /**
   * Held for the organization's own security findings and security incidents: through the
   * organization role or the security access.
   */
  orgSecurity: (permission: string) => boolean;
  /** The projects in which the permission is held. */
  projectsWith: (permission: string) => ProjectPermissions[];
  /** Every project the person sees, with the role and permissions there. */
  projects: ProjectPermissions[];
  /** Every permission with its level and the roles that hold it (the help page). */
  catalogue: PermissionDefinition[];
}

export function permissionsFrom(info: PermissionsInfo | undefined): Permissions {
  const org = new Set(info?.organization ?? []);
  const projects = info?.projects ?? [];
  const byId = new Map(projects.map((p) => [p.projectId, new Set(p.permissions)]));
  const projectsWith = (permission: string) =>
    projects.filter((p) => p.permissions.includes(permission));
  const access = info?.incidentAccess ?? null;
  // The incident access grants these for organization incidents (mirrors internal/authz).
  const byAccess = (permission: string) =>
    permission === "incident.read" || permission === "postmortem.read"
      ? access !== null
      : access === "work" &&
        (permission === "incident.create" ||
          permission === "incident.update" ||
          permission === "postmortem.write");
  const security = info?.securityAccess ?? null;
  // The security access grants these for organization security findings and incidents.
  const bySecurity = (permission: string) =>
    permission === "security.read" ||
    permission === "incident.read" ||
    permission === "postmortem.read"
      ? security !== null
      : security === "work" &&
        (permission === "security.manage" ||
          permission === "incident.create" ||
          permission === "incident.update" ||
          permission === "postmortem.write");
  const anywhereIncident = (permission: string) =>
    org.has(permission) || byAccess(permission) || projectsWith(permission).length > 0;
  const anywhere = (permission: string) => anywhereIncident(permission) || bySecurity(permission);
  return {
    ready: info !== undefined,
    organizationRole: info?.organizationRole ?? null,
    org: (permission) => org.has(permission),
    inProject: (projectId, permission) =>
      org.has(permission) || (byId.get(projectId)?.has(permission) ?? false),
    anywhere,
    orgIncident: (permission) =>
      permission === "incident.read" || permission === "postmortem.read"
        ? anywhereIncident(permission)
        : org.has(permission) || (permission !== "incident.manage" && byAccess(permission)),
    orgSecurity: (permission) => org.has(permission) || bySecurity(permission),
    projectsWith,
    projects,
    catalogue: info?.catalogue ?? [],
  };
}

/** The permissions of the session; refetched when the organization changes (the app resets its queries) and when roles are edited. */
export function usePermissions(): Permissions {
  const session = useAuth().session;
  const query = useQuery({
    queryKey: queryKeys.permissions,
    queryFn: getPermissions,
    enabled: !!session,
    staleTime: 30_000,
  });
  return useMemo(() => permissionsFrom(query.data), [query.data]);
}

/**
 * Renders the children only when the permission is held (nothing at all until the server has
 * answered, so a fallback does not flash): in the project when `project` is given,
 * through the organization role when `organization` is set, otherwise anywhere (organization or
 * at least one project).
 */
export function Can({
  permission,
  project,
  organization,
  fallback = null,
  children,
}: {
  permission: string;
  project?: string | null;
  organization?: boolean;
  fallback?: ReactNode;
  children: ReactNode;
}) {
  const can = usePermissions();
  if (!can.ready) return null;
  const held = organization
    ? can.org(permission)
    : project
      ? can.inProject(project, permission)
      : can.anywhere(permission);
  return held ? children : fallback;
}

type Held = Pick<Permissions, "org" | "inProject">;

/** Whether the person manages a channel of a project, or an organization-wide one when projectId is empty. */
export function canManageChannelOf(can: Held, projectId: string | null | undefined): boolean {
  return projectId ? can.inProject(projectId, "channel.manage") : can.org("channel.manage");
}

/** Whether the person manages a status page of a project, or an organization-level one when projectId is empty. */
export function canManageStatusPageOf(can: Held, projectId: string | null | undefined): boolean {
  return projectId
    ? can.inProject(projectId, "statuspage.manage")
    : can.org("organization.statuspages.manage");
}
