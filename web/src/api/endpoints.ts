import { ApiError, client, setCsrfToken, unwrap, type Schemas } from "./client";

export type SessionInfo = Schemas["SessionInfo"];
export type MonitorList = Schemas["MonitorList"];
export type MonitorListItem = Schemas["MonitorListItem"];
export type MonitorDetail = Schemas["MonitorDetail"];
export type MonitorCreate = Schemas["MonitorCreate"];
export type MonitorUpdate = Schemas["MonitorUpdate"];
export type HttpMonitor = Schemas["HttpMonitor"];
export type TcpMonitor = Schemas["TcpMonitor"];
export type HeartbeatMonitor = Schemas["HeartbeatMonitor"];
export type StatsRange = Schemas["StatsRange"];
export type LatencyPoint = Schemas["LatencyPoint"];
export type Check = Schemas["Check"];
export type Incident = Schemas["Incident"];
export type Specula = Schemas["Specula"];
export type SpeculaCreate = Schemas["SpeculaCreate"];
export type SpeculaUpdate = Schemas["SpeculaUpdate"];
export type SpeculaCreated = Schemas["SpeculaCreated"];
export type SpeculaStatus = Schemas["SpeculaStatus"];
export type SlotLossReason = Schemas["SlotLossReason"];
export type MonitorGap = Schemas["MonitorGap"];
export type GapsRange = Exclude<StatsRange, "30d">;
export type MonitorLocationInput = Schemas["MonitorLocationInput"];
export type Channel = Schemas["Channel"];
export type ChannelCreate = Schemas["ChannelCreate"];
export type ChannelUpdate = Schemas["ChannelUpdate"];
export type ChannelEvent = Schemas["ChannelEvent"];
export type ChannelTemplatePreviewRequest = Schemas["ChannelTemplatePreviewRequest"];
export type Usage = Schemas["Usage"];
export type PermissionsInfo = Schemas["PermissionsInfo"];
export type ProjectPermissions = Schemas["ProjectPermissions"];
export type PermissionDefinition = Schemas["PermissionDefinition"];
export type AdminStats = Schemas["AdminStats"];
export type AdminOrganization = Schemas["AdminOrganization"];
export type AdminOrganizationUpdate = Schemas["AdminOrganizationUpdate"];
export type AdminEmailSettings = Schemas["AdminEmailSettings"];
export type AdminEmailConnectionUpdate = Schemas["AdminEmailConnectionUpdate"];
export type AdminEmailFeaturesUpdate = Schemas["AdminEmailFeaturesUpdate"];
export type AdminEmailTestResult = Schemas["AdminEmailTestResult"];
export type AdminRegistrationSettings = Schemas["AdminRegistrationSettings"];
export type AdminRetentionSettings = Schemas["AdminRetentionSettings"];
export type AdminTelegramBot = Schemas["AdminTelegramBot"];
export type TelegramAccount = Schemas["TelegramAccount"];
export type TelegramCode = Schemas["TelegramCode"];
export type AdminPlan = Schemas["AdminPlan"];
/** One number per resource: a plan's limits, or the use of them. */
export type ResourceCounts = Schemas["ResourceCounts"];
export type AdminProject = Schemas["AdminProject"];
export type AdminUserSummary = Schemas["AdminUserSummary"];
export type AdminAuditEntry = Schemas["AdminAuditEntry"];
export type AdminStatusPageDomain = Schemas["AdminStatusPageDomain"];
export type StatusPageDomainState = Schemas["StatusPageDomainState"];
export type AdminUserDetail = Schemas["AdminUserDetail"];
export type AdminUserMembership = Schemas["AdminUserMembership"];
export type AdminMember = Schemas["AdminMember"];
export type MembershipRole = Schemas["MembershipRole"];
export type Member = Schemas["Member"];
export type MemberIncidentAccess = Schemas["MemberIncidentAccess"];
export type Invitation = Schemas["Invitation"];
export type InvitationRole = Schemas["InvitationRole"];
export type InvitationExpiry = Schemas["InvitationExpiry"];
/** How a new invitation is delivered and how long it works: the optional fields of the create request. */
export type InvitationOptions = Pick<
  Schemas["InvitationCreate"],
  "email" | "sendEmail" | "bindToEmail" | "expiresIn"
>;
export type InvitationPreview = Schemas["InvitationPreview"];
export type Project = Schemas["Project"];
export type ProjectMember = Schemas["ProjectMember"];
export type ProjectRole = Schemas["ProjectRole"];
export type StatusPage = Schemas["StatusPage"];
export type StatusPageCreate = Schemas["StatusPageCreate"];
export type StatusPageUpdate = Schemas["StatusPageUpdate"];
export type StatusPageComponent = Schemas["StatusPageComponent"];
export type StatusPageComponentInput = Schemas["StatusPageComponentInput"];
export type StatusPageSnapshot = Schemas["StatusPageSnapshot"];
export type StatusPageDomain = Schemas["StatusPageDomain"];
export type OAuthProvider = Schemas["OAuthProvider"];
export type AuthProviders = Schemas["AuthProviders"];
export type Identity = Schemas["Identity"];
export type ApiToken = Schemas["ApiToken"];
export type ApiTokenScope = Schemas["ApiTokenScope"];
export type AuthDomain = Schemas["AuthDomain"];
export type AuthDomainRole = Schemas["AuthDomainRole"];
export type AuthDomainUpdate = Schemas["AuthDomainUpdate"];

/** Page size of the admin lists (the API default; at most 100). */
export const ADMIN_PAGE_SIZE = 25;

/** Dashboard refresh interval. TanStack Query pauses it while the tab is hidden. */
export const POLL_MS = 15_000;

export const queryKeys = {
  me: ["me"] as const,
  monitors: ["monitors"] as const,
  monitorList: (projectId: string | undefined) => ["monitors", "list", projectId ?? "all"] as const,
  monitorPages: (projectId: string | undefined, q = "", status = "") =>
    ["monitors", "list", projectId ?? "all", "pages", q, status] as const,
  monitor: (id: string) => ["monitors", id] as const,
  stats: (id: string, range: StatsRange) => ["monitors", id, "stats", range] as const,
  checks: (id: string) => ["monitors", id, "checks"] as const,
  gaps: (id: string, range: GapsRange) => ["monitors", id, "gaps", range] as const,
  incidents: (id: string) => ["monitors", id, "incidents"] as const,
  specula: ["specula"] as const,
  speculaLosses: (id: string, range: StatsRange) => ["specula", id, "slot-losses", range] as const,
  speculaFor: (projectId: string | undefined) => ["specula", "for", projectId ?? "all"] as const,
  channels: ["channels"] as const,
  channelsFor: (projectId: string | undefined) => ["channels", "for", projectId ?? "all"] as const,
  projects: ["projects"] as const,
  projectMembers: (id: string) => ["projects", id, "members"] as const,
  projectInvitations: (id: string) => ["projects", id, "invitations"] as const,
  usage: ["usage"] as const,
  permissions: ["permissions"] as const,
  statusPages: ["status-pages"] as const,
  statusPageComponents: (id: string) => ["status-pages", id, "components"] as const,
  statusPagePreview: (id: string) => ["status-pages", id, "preview"] as const,
  statusPageDomains: (id: string) => ["status-pages", id, "domains"] as const,
  publicConfig: ["public-config"] as const,
  authProviders: ["auth-providers"] as const,
  identities: ["identities"] as const,
  accountDeletion: ["account-deletion"] as const,
  telegramAccount: ["telegram", "account"] as const,
  apiTokens: ["api-tokens"] as const,
  authDomains: ["auth-domains"] as const,
  adminStats: ["admin", "stats"] as const,
  adminEmail: ["admin", "email"] as const,
  adminTelegramBot: ["admin", "telegram-bot"] as const,
  adminRegistration: ["admin", "registration"] as const,
  adminRetention: ["admin", "retention"] as const,
  adminPlans: ["admin", "plans"] as const,
  adminPlan: (key: string) => ["admin", "plans", key] as const,
  adminOrganizations: (query: string, offset: number, includeDeleted: boolean) =>
    ["admin", "organizations", { query, offset, includeDeleted }] as const,
  adminOrganization: (id: string) => ["admin", "organization", id] as const,
  adminProjects: (id: string) => ["admin", "organization", id, "projects"] as const,
  adminProjectMembers: (id: string, projectId: string) =>
    ["admin", "organization", id, "projects", projectId, "members"] as const,
  adminAllUsers: (query: string, status: string, offset: number) =>
    ["admin", "all-users", { query, status, offset }] as const,
  adminDomains: (query: string, state: string, offset: number) =>
    ["admin", "domains", { query, state, offset }] as const,
  adminAuditLog: (filter: AdminAuditFilter) => ["admin", "audit-log", filter] as const,
  adminUser: (id: string) => ["admin", "user", id] as const,
  adminMembers: (id: string) => ["admin", "organization", id, "members"] as const,
  adminInvitations: (id: string) => ["admin", "organization", id, "invitations"] as const,
  adminUsage: (id: string) => ["admin", "organization", id, "usage"] as const,
  adminAuthDomains: (id: string) => ["admin", "organization", id, "auth-domains"] as const,
  adminChannels: (id: string) => ["admin", "organization", id, "channels"] as const,
  adminStatusPages: (id: string) => ["admin", "organization", id, "status-pages"] as const,
  adminSpecula: (id: string) => ["admin", "organization", id, "specula"] as const,
  organizations: ["organizations"] as const,
  members: ["members"] as const,
  onCall: ["on-call"] as const,
  onCallSchedule: (id: string) => ["on-call", "schedule", id] as const,
  onCallContacts: ["on-call", "contacts"] as const,
  onCallProject: (projectId: string) => ["on-call", "project", projectId] as const,
  invitations: ["invitations"] as const,
  invitationPreview: (token: string) => ["invitation-preview", token] as const,
};

export async function login(login: string, password: string): Promise<SessionInfo> {
  const session = await unwrap(client.POST("/api/v1/auth/login", { body: { login, password } }));
  setCsrfToken(session.csrfToken);
  return session;
}

/**
 * Registers a new account and organization; the answer is a session, exactly like login. With an
 * invitation token the account joins the inviting organization instead.
 */
export async function register(
  email: string,
  password: string,
  inviteToken?: string,
  displayName?: string,
  turnstileToken?: string,
): Promise<SessionInfo> {
  const name = displayName?.trim();
  const body = {
    email,
    password,
    ...(inviteToken ? { inviteToken } : {}),
    ...(name ? { displayName: name } : {}),
    ...(turnstileToken ? { turnstileToken } : {}),
  };
  const session = await unwrap(client.POST("/api/v1/auth/register", { body }));
  setCsrfToken(session.csrfToken);
  return session;
}

/**
 * Changes the signed-in user's password. The server ends every session and answers with a new one
 * in the same organization (new cookie, new CSRF token). `currentPassword` is undefined
 * when the session does not need it (`currentPasswordRequired`).
 */
export async function changePassword(
  currentPassword: string | undefined,
  newPassword: string,
): Promise<SessionInfo> {
  const session = await unwrap(
    client.POST("/api/v1/auth/password", { body: { currentPassword, newPassword } }),
  );
  setCsrfToken(session.csrfToken);
  return session;
}

/** The organizations that deleting the own account closes, or that stop it (`needsOwner`). */
export const getAccountDeletion = () => unwrap(client.GET("/api/v1/auth/account-deletion"));

/** Deletes the own account; `organizationIds` are the organizations the user agreed to delete. */
export const deleteAccount = (currentPassword: string | undefined, organizationIds: string[]) =>
  unwrap(
    client.POST("/api/v1/auth/account-deletion", { body: { currentPassword, organizationIds } }),
  );

/** Settings the app needs before login (no session). */
export const getPublicConfig = () => unwrap(client.GET("/api/v1/public/config"));

/** The current session, or null when not logged in. */
export async function getMe(): Promise<SessionInfo | null> {
  try {
    const session = await unwrap(client.GET("/api/v1/auth/me"));
    setCsrfToken(session.csrfToken);
    return session;
  } catch (err) {
    if (err instanceof ApiError && err.status === 401) {
      setCsrfToken(null);
      return null;
    }
    throw err;
  }
}

export async function logout(): Promise<void> {
  try {
    await unwrap(client.POST("/api/v1/auth/logout"));
  } finally {
    setCsrfToken(null);
  }
}

export type MonitorStatusFilter = "up" | "down" | "paused" | "unknown";

/** The server-side filter of the monitor list: text in the name, URL or host:port, and a status. */
export type MonitorFilter = { q?: string; status?: MonitorStatusFilter };

/**
 * One page of the monitors the user sees, down first; with a project id only that project's.
 * The summary always counts every monitor, not the filtered ones.
 */
export const listMonitorsPage = (
  projectId?: string,
  cursor?: string,
  { q, status }: MonitorFilter = {},
  limit?: number,
) =>
  unwrap(
    client.GET("/api/v1/monitors", {
      params: {
        query: {
          ...(projectId ? { projectId } : {}),
          ...(cursor ? { cursor } : {}),
          ...(q ? { q } : {}),
          ...(status ? { status } : {}),
          ...(limit ? { limit } : {}),
        },
      },
    }),
  );

const monitorPath = (monitorId: string) => ({ params: { path: { monitorId } } });

export const getMonitor = (monitorId: string) =>
  unwrap(client.GET("/api/v1/monitors/{monitorId}", monitorPath(monitorId)));

export const createMonitor = (body: MonitorCreate) =>
  unwrap(client.POST("/api/v1/monitors", { body }));

export const updateMonitor = (monitorId: string, body: MonitorUpdate) =>
  unwrap(client.PATCH("/api/v1/monitors/{monitorId}", { ...monitorPath(monitorId), body }));

export const deleteMonitor = (monitorId: string) =>
  unwrap(client.DELETE("/api/v1/monitors/{monitorId}", monitorPath(monitorId)));

export const pauseMonitor = (monitorId: string) =>
  unwrap(client.POST("/api/v1/monitors/{monitorId}/pause", monitorPath(monitorId)));

export const resumeMonitor = (monitorId: string) =>
  unwrap(client.POST("/api/v1/monitors/{monitorId}/resume", monitorPath(monitorId)));

/** A new secret URL for a heartbeat; the old one stops working. Shown once. */
export const regenerateHeartbeatToken = (monitorId: string) =>
  unwrap(client.POST("/api/v1/monitors/{monitorId}/heartbeat-token", monitorPath(monitorId)));

export const getMonitorStats = (monitorId: string, range: StatsRange) =>
  unwrap(
    client.GET("/api/v1/monitors/{monitorId}/stats", {
      params: { path: { monitorId }, query: { range } },
    }),
  );

export const listChecks = (monitorId: string, limit = 20) =>
  unwrap(
    client.GET("/api/v1/monitors/{monitorId}/checks", {
      params: { path: { monitorId }, query: { limit } },
    }),
  );

/** The checks a Specula skipped for the monitor, newest first, at most 100. */
export const listGaps = (monitorId: string, range: GapsRange) =>
  unwrap(
    client.GET("/api/v1/monitors/{monitorId}/gaps", {
      params: { path: { monitorId }, query: { range } },
    }),
  );

export const listIncidents = (monitorId: string) =>
  unwrap(client.GET("/api/v1/monitors/{monitorId}/incidents", monitorPath(monitorId)));

/** The Specula executors the user sees; with a project id, those a monitor of it may run at. */
export const listSpecula = (projectId?: string, includeRevoked = false) =>
  unwrap(
    client.GET("/api/v1/specula", {
      params: {
        query: {
          ...(projectId ? { projectId } : {}),
          ...(includeRevoked ? { includeRevoked } : {}),
        },
      },
    }),
  );

const speculaPath = (speculaId: string) => ({ params: { path: { speculaId } } });

export const getSpeculaSlotLosses = (speculaId: string, range: StatsRange) =>
  unwrap(
    client.GET("/api/v1/specula/{speculaId}/slot-losses", {
      params: { path: { speculaId }, query: { range } },
    }),
  );

export const createSpecula = (body: SpeculaCreate) =>
  unwrap(client.POST("/api/v1/specula", { body }));

export const updateSpecula = (speculaId: string, body: SpeculaUpdate) =>
  unwrap(client.PATCH("/api/v1/specula/{speculaId}", { ...speculaPath(speculaId), body }));

export const revokeSpecula = (speculaId: string) =>
  unwrap(client.DELETE("/api/v1/specula/{speculaId}", speculaPath(speculaId)));

/** The channels the user sees; with a project id, those a monitor of that project may select. */
export const listChannels = (projectId?: string) =>
  unwrap(client.GET("/api/v1/channels", { params: { query: projectId ? { projectId } : {} } }));

const channelPath = (channelId: string) => ({ params: { path: { channelId } } });

export const createChannel = (body: ChannelCreate) =>
  unwrap(client.POST("/api/v1/channels", { body }));

export const updateChannel = (channelId: string, body: ChannelUpdate) =>
  unwrap(client.PATCH("/api/v1/channels/{channelId}", { ...channelPath(channelId), body }));

export const deleteChannel = (channelId: string) =>
  unwrap(client.DELETE("/api/v1/channels/{channelId}", channelPath(channelId)));

export const previewChannelTemplate = (body: ChannelTemplatePreviewRequest) =>
  unwrap(client.POST("/api/v1/channels/preview-template", { body }));

export const testChannel = (channelId: string) =>
  unwrap(client.POST("/api/v1/channels/{channelId}/test", channelPath(channelId)));

/** The Telegram account the user linked to the bot of the installation. */
export const getTelegramAccount = () => unwrap(client.GET("/api/v1/telegram/account"));
export const unlinkTelegramAccount = () => unwrap(client.DELETE("/api/v1/telegram/account"));
export const createTelegramAccountCode = () =>
  unwrap(client.POST("/api/v1/telegram/account/codes"));
/** A one-time code that links a Telegram group as a channel, or links an existing channel again. */
export const createTelegramGroupCode = (body: Schemas["TelegramGroupCodeCreate"]) =>
  unwrap(client.POST("/api/v1/telegram/group-codes", { body }));

export const getUsage = () => unwrap(client.GET("/api/v1/usage"));

export const getPermissions = () => unwrap(client.GET("/api/v1/permissions"));

// Platform admin panel (experimental API). Every call answers 403 to anybody but the platform
// admin.

export const getAdminStats = () => unwrap(client.GET("/api/v1/admin/stats"));

export const listAdminOrganizations = (query: string, offset: number, includeDeleted: boolean) =>
  unwrap(
    client.GET("/api/v1/admin/organizations", {
      params: { query: { query, offset, limit: ADMIN_PAGE_SIZE, includeDeleted } },
    }),
  );

const organizationPath = (organizationId: string) => ({ params: { path: { organizationId } } });

/** A new organization with its first owner; an invitation link, when there is one, is in this answer only. */
export const createAdminOrganization = (body: Schemas["AdminOrganizationCreate"]) =>
  unwrap(client.POST("/api/v1/admin/organizations", { body }));

export const getAdminOrganization = (organizationId: string) =>
  unwrap(
    client.GET("/api/v1/admin/organizations/{organizationId}", organizationPath(organizationId)),
  );

export const updateAdminOrganization = (organizationId: string, body: AdminOrganizationUpdate) =>
  unwrap(
    client.PATCH("/api/v1/admin/organizations/{organizationId}", {
      ...organizationPath(organizationId),
      body,
    }),
  );

export const deleteAdminOrganization = (organizationId: string) =>
  unwrap(
    client.DELETE("/api/v1/admin/organizations/{organizationId}", organizationPath(organizationId)),
  );

export const listAdminMembers = (organizationId: string) =>
  unwrap(
    client.GET("/api/v1/admin/organizations/{organizationId}/members", {
      params: { path: { organizationId } },
    }),
  );

/** Adds an existing user to the organization or changes their role (any of the four roles). */
export const setAdminMember = (
  organizationId: string,
  userId: string,
  role: MembershipRole | null,
) =>
  unwrap(
    client.PUT("/api/v1/admin/organizations/{organizationId}/members/{userId}", {
      params: { path: { organizationId, userId } },
      body: { role },
    }),
  );

export const removeAdminMember = (organizationId: string, userId: string) =>
  unwrap(
    client.DELETE("/api/v1/admin/organizations/{organizationId}/members/{userId}", {
      params: { path: { organizationId, userId } },
    }),
  );

export const listAdminInvitations = (organizationId: string) =>
  unwrap(
    client.GET("/api/v1/admin/organizations/{organizationId}/invitations", {
      params: { path: { organizationId } },
    }),
  );

/** A new invitation; its link is in this answer only. */
export const createAdminInvitation = (
  organizationId: string,
  role: InvitationRole,
  label: string,
  options: InvitationOptions = {},
) =>
  unwrap(
    client.POST("/api/v1/admin/organizations/{organizationId}/invitations", {
      params: { path: { organizationId } },
      body: {
        role,
        ...(label ? { label } : {}),
        ...options,
      },
    }),
  );

export const revokeAdminInvitation = (organizationId: string, invitationId: string) =>
  unwrap(
    client.POST("/api/v1/admin/organizations/{organizationId}/invitations/{invitationId}/revoke", {
      params: { path: { organizationId, invitationId } },
    }),
  );

/** A new temporary password for the user, returned once; all of the user's sessions end. */
export const resetAdminUserPassword = (userId: string) =>
  unwrap(
    client.POST("/api/v1/admin/users/{userId}/reset-password", {
      params: { path: { userId } },
    }),
  );

export type AdminUserStatusFilter = "active" | "disabled" | "deleted";

export const listAdminAllUsers = (
  query: string,
  status: AdminUserStatusFilter | "",
  offset: number,
) =>
  unwrap(
    client.GET("/api/v1/admin/users", {
      params: {
        query: { query, offset, limit: ADMIN_PAGE_SIZE, ...(status ? { status } : {}) },
      },
    }),
  );

/** Filters of the audit log; an absent one matches everything. */
export type AdminAuditFilter = Partial<
  Record<
    "organizationId" | "action" | "entityType" | "entityId" | "actorUserId" | "from" | "to",
    string
  >
>;

export const listAdminAuditLog = (filter: AdminAuditFilter, cursor?: string) =>
  unwrap(
    client.GET("/api/v1/admin/audit-log", {
      params: { query: { ...filter, limit: 50, ...(cursor ? { cursor } : {}) } },
    }),
  );

export const listAdminStatusPageDomains = (
  query: string,
  state: StatusPageDomainState | "",
  offset: number,
) =>
  unwrap(
    client.GET("/api/v1/admin/status-page-domains", {
      params: {
        query: { query, offset, limit: ADMIN_PAGE_SIZE, ...(state ? { state: [state] } : {}) },
      },
    }),
  );

/** The abuse switch: stops (or restores) serving a host; the reason is audited. */
export const setAdminStatusPageDomainDisabled = (
  domainId: string,
  disabled: boolean,
  reason: string,
) =>
  unwrap(
    client.POST(
      disabled
        ? "/api/v1/admin/status-page-domains/{domainId}/disable"
        : "/api/v1/admin/status-page-domains/{domainId}/enable",
      { params: { path: { domainId } }, body: { reason } },
    ),
  );

const userPath = (userId: string) => ({ params: { path: { userId } } });

/** One user with every membership and the number of open sessions. */
export const getAdminUser = (userId: string) =>
  unwrap(client.GET("/api/v1/admin/users/{userId}", userPath(userId)));

/** Refuses sign-in and deletes all of the user's sessions. */
export const disableAdminUser = (userId: string) =>
  unwrap(client.POST("/api/v1/admin/users/{userId}/disable", userPath(userId)));

/** Erases the person and keeps a tombstone; cannot be undone. */
export const deleteAdminUser = (userId: string) =>
  unwrap(client.DELETE("/api/v1/admin/users/{userId}", userPath(userId)));

export const enableAdminUser = (userId: string) =>
  unwrap(client.POST("/api/v1/admin/users/{userId}/enable", userPath(userId)));

/** Grants or revokes the platform-admin flag; answers the user afterwards. */
export const setAdminPlatformAdmin = (userId: string, enabled: boolean) =>
  unwrap(
    client.PUT("/api/v1/admin/users/{userId}/platform-admin", {
      params: { path: { userId } },
      body: { enabled },
    }),
  );

/** Deletes all of the user's sessions; answers how many were open. */
export const revokeAdminUserSessions = (userId: string) =>
  unwrap(client.POST("/api/v1/admin/users/{userId}/sessions/revoke", userPath(userId)));

export const getAdminEmailSettings = () => unwrap(client.GET("/api/v1/admin/email"));

/** Saves the SMTP connection. The password is write-only: leave it out to keep the stored one. */
export const updateAdminEmailSettings = (body: AdminEmailConnectionUpdate) =>
  unwrap(client.PUT("/api/v1/admin/email", { body }));

export const deleteAdminEmailSettings = () => unwrap(client.DELETE("/api/v1/admin/email"));

export const updateAdminEmailFeatures = (body: AdminEmailFeaturesUpdate) =>
  unwrap(client.PUT("/api/v1/admin/email/features", { body }));

export const getAdminTelegramBot = () => unwrap(client.GET("/api/v1/admin/telegram-bot"));
export const setAdminTelegramBot = (token: string) =>
  unwrap(client.PUT("/api/v1/admin/telegram-bot", { body: { token } }));
export const deleteAdminTelegramBot = () => unwrap(client.DELETE("/api/v1/admin/telegram-bot"));
export const testAdminTelegramBot = () => unwrap(client.POST("/api/v1/admin/telegram-bot/test"));

export const getAdminRegistration = () => unwrap(client.GET("/api/v1/admin/registration"));

/** `true` or `false` is the platform admin's choice; `null` follows the installation setting again. */
export const updateAdminRegistration = (enabled: boolean | null) =>
  unwrap(client.PUT("/api/v1/admin/registration", { body: { enabled } }));
export const getAdminRetention = () => unwrap(client.GET("/api/v1/admin/retention"));
/** A null value returns that retention to its default. */
export const updateAdminRetention = (deliveryDays: number | null, rollupMonths: number | null) =>
  unwrap(client.PUT("/api/v1/admin/retention", { body: { deliveryDays, rollupMonths } }));

export const listAdminPlans = () => unwrap(client.GET("/api/v1/admin/plans"));
/** One plan with `peakUsage`, the highest use of each resource among its organizations. */
export const getAdminPlan = (key: string) =>
  unwrap(client.GET("/api/v1/admin/plans/{key}", { params: { path: { key } } }));
export const createAdminPlan = (body: Schemas["AdminPlanCreate"]) =>
  unwrap(client.POST("/api/v1/admin/plans", { body }));
export const updateAdminPlan = (key: string, body: Schemas["AdminPlanUpdate"]) =>
  unwrap(client.PUT("/api/v1/admin/plans/{key}", { params: { path: { key } }, body }));
export const deleteAdminPlan = (key: string) =>
  unwrap(client.DELETE("/api/v1/admin/plans/{key}", { params: { path: { key } } }));

/** Queues a real test message; poll getAdminEmailSettings for the result. */
export const sendAdminTestEmail = (to: string) =>
  unwrap(client.POST("/api/v1/admin/email/test", { body: to ? { to } : {} }));

// Organizations, members and invitations.

export const listOrganizations = () => unwrap(client.GET("/api/v1/auth/organizations"));

/** Replaces the session with one in another organization (new cookie and CSRF token). */
export async function switchOrganization(organizationId: string): Promise<SessionInfo> {
  const session = await unwrap(
    client.POST("/api/v1/auth/switch-organization", { body: { organizationId } }),
  );
  setCsrfToken(session.csrfToken);
  return session;
}

/** One page of the members the user sees, oldest first. */
export const listMembersPage = (cursor?: string) =>
  unwrap(client.GET("/api/v1/members", { params: { query: cursor ? { cursor } : {} } }));

const memberPath = (userId: string) => ({ params: { path: { userId } } });

/** Gives a member another organization role; null leaves them with their projects only. */
/** The people who may be named on organization incidents, or with source security on organization security. */
export const listIncidentPeople = (source: "manual" | "security") =>
  unwrap(client.GET("/api/v1/incident-people", { params: { query: { source } } }));

/** Gives or takes away the organization-wide access to security findings and incidents of a member. */
export const setMemberSecurityAccess = (
  userId: string,
  securityAccess: MemberIncidentAccess | null,
) =>
  unwrap(
    client.PUT("/api/v1/members/{userId}/security-access", {
      params: { path: { userId } },
      body: { securityAccess },
    }),
  );

/** Gives or takes away the organization-wide access to incidents of a member. */
export const setMemberIncidentAccess = (
  userId: string,
  incidentAccess: MemberIncidentAccess | null,
) =>
  unwrap(
    client.PUT("/api/v1/members/{userId}/incident-access", {
      params: { path: { userId } },
      body: { incidentAccess },
    }),
  );

export const updateMember = (userId: string, role: MembershipRole | null) =>
  unwrap(client.PATCH("/api/v1/members/{userId}", { ...memberPath(userId), body: { role } }));

export const removeMember = (userId: string) =>
  unwrap(client.DELETE("/api/v1/members/{userId}", memberPath(userId)));

/** The invitations the caller may see; with a project id only those into that project. */
export const listInvitations = (projectId?: string) =>
  unwrap(
    client.GET("/api/v1/invitations", {
      ...(projectId ? { params: { query: { projectId } } } : {}),
    }),
  );

/**
 * A new invitation; its link is in this answer only. With a project id it invites into that
 * project and the role is the role there.
 */
export const createInvitation = (
  role: InvitationRole,
  label: string,
  options: InvitationOptions = {},
  projectId?: string,
) =>
  unwrap(
    client.POST("/api/v1/invitations", {
      body: {
        role,
        ...(projectId ? { projectId } : {}),
        ...(label ? { label } : {}),
        ...options,
      },
    }),
  );

export const revokeInvitation = (invitationId: string) =>
  unwrap(
    client.POST("/api/v1/invitations/{invitationId}/revoke", {
      params: { path: { invitationId } },
    }),
  );

/** Confirms an address with the token of the emailed link; works without a session. */
export const verifyEmail = (token: string) =>
  unwrap(client.POST("/api/v1/auth/verify-email", { body: { token } }));

/** Emails a reset link if the address has an account; the answer is the same either way. */
export const requestPasswordReset = (email: string) =>
  unwrap(client.POST("/api/v1/auth/forgot-password", { body: { email } }));

/** Sets a new password with the token of the emailed link; ends every session of the account. */
export const resetPassword = (token: string, password: string) =>
  unwrap(client.POST("/api/v1/auth/reset-password", { body: { token, password } }));

/** Asks for a new verification email for the signed-in user. */
export const resendEmailVerification = () =>
  unwrap(client.POST("/api/v1/auth/resend-verification"));

/** What an invitation link offers; works without a session. */
export const lookupInvitation = (token: string) =>
  unwrap(client.POST("/api/v1/invitations/lookup", { body: { token } }));

/** Joins the inviting organization as the signed-in user; the session moves there. */
export async function acceptInvitation(token: string): Promise<SessionInfo> {
  const session = await unwrap(client.POST("/api/v1/invitations/accept", { body: { token } }));
  setCsrfToken(session.csrfToken);
  return session;
}

export async function leaveOrganization(): Promise<void> {
  await unwrap(client.POST("/api/v1/organization/leave"));
  setCsrfToken(null);
}

export const deleteOrganization = () => unwrap(client.DELETE("/api/v1/organization"));

// Projects.

export const listProjects = () => unwrap(client.GET("/api/v1/projects"));

const projectPath = (projectId: string) => ({ params: { path: { projectId } } });

export const createProject = (name: string) =>
  unwrap(client.POST("/api/v1/projects", { body: { name } }));

export const renameProject = (projectId: string, name: string) =>
  unwrap(
    client.PATCH("/api/v1/projects/{projectId}", { ...projectPath(projectId), body: { name } }),
  );

export const deleteProject = (projectId: string) =>
  unwrap(client.DELETE("/api/v1/projects/{projectId}", projectPath(projectId)));

export const listProjectMembers = (projectId: string) =>
  unwrap(client.GET("/api/v1/projects/{projectId}/members", projectPath(projectId)));

/** Gives a member of the organization a direct role in a project (never lowers its inherited role). */
export const putProjectMember = (projectId: string, userId: string, role: ProjectRole) =>
  unwrap(
    client.PUT("/api/v1/projects/{projectId}/members/{userId}", {
      params: { path: { projectId, userId } },
      body: { role },
    }),
  );

export const removeProjectMember = (projectId: string, userId: string) =>
  unwrap(
    client.DELETE("/api/v1/projects/{projectId}/members/{userId}", {
      params: { path: { projectId, userId } },
    }),
  );

// Status page. Every role reads the settings; maintainers and owners change them.

export const listStatusPages = () => unwrap(client.GET("/api/v1/status-pages"));

const statusPagePath = (statusPageId: string) => ({ params: { path: { statusPageId } } });

export const createStatusPage = (body: StatusPageCreate) =>
  unwrap(client.POST("/api/v1/status-pages", { body }));

export const updateStatusPage = (statusPageId: string, body: StatusPageUpdate) =>
  unwrap(
    client.PATCH("/api/v1/status-pages/{statusPageId}", { ...statusPagePath(statusPageId), body }),
  );

export const deleteStatusPage = (statusPageId: string) =>
  unwrap(client.DELETE("/api/v1/status-pages/{statusPageId}", statusPagePath(statusPageId)));

/** Write-only: the password is never returned. */
export const setStatusPagePassword = (statusPageId: string, password: string) =>
  unwrap(
    client.PUT("/api/v1/status-pages/{statusPageId}/password", {
      ...statusPagePath(statusPageId),
      body: { password },
    }),
  );

export const clearStatusPagePassword = (statusPageId: string) =>
  unwrap(
    client.DELETE("/api/v1/status-pages/{statusPageId}/password", statusPagePath(statusPageId)),
  );

export const listStatusPageComponents = (statusPageId: string) =>
  unwrap(
    client.GET("/api/v1/status-pages/{statusPageId}/components", statusPagePath(statusPageId)),
  );

/** Replaces the components: the list is the new content and order of the page. */
export const putStatusPageComponents = (statusPageId: string, items: StatusPageComponentInput[]) =>
  unwrap(
    client.PUT("/api/v1/status-pages/{statusPageId}/components", {
      ...statusPagePath(statusPageId),
      body: { items },
    }),
  );

/** The public view as /status/<slug>.json would serve it now, also while unpublished. */
export const previewStatusPage = (statusPageId: string) =>
  unwrap(client.GET("/api/v1/status-pages/{statusPageId}/preview", statusPagePath(statusPageId)));

// Custom domains of a status page (404 `custom-domains-disabled` when the installation has them off).

const domainPath = (statusPageId: string, domainId: string) => ({
  params: { path: { statusPageId, domainId } },
});

export const listStatusPageDomains = (statusPageId: string) =>
  unwrap(client.GET("/api/v1/status-pages/{statusPageId}/domains", statusPagePath(statusPageId)));

export const addStatusPageDomain = (statusPageId: string, host: string) =>
  unwrap(
    client.POST("/api/v1/status-pages/{statusPageId}/domains", {
      ...statusPagePath(statusPageId),
      body: { host },
    }),
  );

export const verifyStatusPageDomain = (statusPageId: string, domainId: string) =>
  unwrap(
    client.POST(
      "/api/v1/status-pages/{statusPageId}/domains/{domainId}/verify",
      domainPath(statusPageId, domainId),
    ),
  );

export const setPrimaryStatusPageDomain = (statusPageId: string, domainId: string) =>
  unwrap(
    client.PATCH("/api/v1/status-pages/{statusPageId}/domains/{domainId}", {
      ...domainPath(statusPageId, domainId),
      body: { primary: true },
    }),
  );

export const removeStatusPageDomain = (statusPageId: string, domainId: string) =>
  unwrap(
    client.DELETE(
      "/api/v1/status-pages/{statusPageId}/domains/{domainId}",
      domainPath(statusPageId, domainId),
    ),
  );

// OAuth sign-in.

/** The providers the login page offers and whether the password form is on (no session). */
export const getAuthProviders = () => unwrap(client.GET("/api/v1/auth/providers"));

/**
 * Starts a sign-in or link at a provider and returns the URL to navigate the window to. An
 * invitation token goes in this body only, never in a URL; a link sends the CSRF token (apiFetch).
 */
export const startOAuth = (
  provider: OAuthProvider,
  body: { intent?: "login" | "link"; inviteToken?: string },
) =>
  unwrap(
    client.POST("/api/v1/auth/oauth/{provider}/start", { params: { path: { provider } }, body }),
  );

export const listIdentities = () => unwrap(client.GET("/api/v1/auth/identities"));

export const unlinkIdentity = (provider: OAuthProvider) =>
  unwrap(client.DELETE("/api/v1/auth/identities/{provider}", { params: { path: { provider } } }));

export const listApiTokens = () => unwrap(client.GET("/api/v1/auth/api-tokens"));

export const createApiToken = (body: Schemas["ApiTokenCreate"]) =>
  unwrap(client.POST("/api/v1/auth/api-tokens", { body }));

export const revokeApiToken = (tokenId: string) =>
  unwrap(client.DELETE("/api/v1/auth/api-tokens/{tokenId}", { params: { path: { tokenId } } }));

export const listAuthDomains = () => unwrap(client.GET("/api/v1/organization/auth-domains"));

/** Claims a Workspace domain; it always starts with the viewer role. */
export const createAuthDomain = (domain: string) =>
  unwrap(client.POST("/api/v1/organization/auth-domains", { body: { domain } }));

export const updateAuthDomain = (domainId: string, body: AuthDomainUpdate) =>
  unwrap(
    client.PATCH("/api/v1/organization/auth-domains/{domainId}", {
      params: { path: { domainId } },
      body,
    }),
  );

export const deleteAuthDomain = (domainId: string) =>
  unwrap(
    client.DELETE("/api/v1/organization/auth-domains/{domainId}", {
      params: { path: { domainId } },
    }),
  );

const adminProjectPath = (organizationId: string, projectId: string) => ({
  params: { path: { organizationId, projectId } },
});

export const listAdminProjects = (organizationId: string) =>
  unwrap(
    client.GET("/api/v1/admin/organizations/{organizationId}/projects", {
      params: { path: { organizationId } },
    }),
  );

export const createAdminProject = (organizationId: string, name: string) =>
  unwrap(
    client.POST("/api/v1/admin/organizations/{organizationId}/projects", {
      params: { path: { organizationId } },
      body: { name },
    }),
  );

export const renameAdminProject = (organizationId: string, projectId: string, name: string) =>
  unwrap(
    client.PATCH("/api/v1/admin/organizations/{organizationId}/projects/{projectId}", {
      ...adminProjectPath(organizationId, projectId),
      body: { name },
    }),
  );

export const deleteAdminProject = (organizationId: string, projectId: string) =>
  unwrap(
    client.DELETE(
      "/api/v1/admin/organizations/{organizationId}/projects/{projectId}",
      adminProjectPath(organizationId, projectId),
    ),
  );

export const listAdminProjectMembers = (organizationId: string, projectId: string) =>
  unwrap(
    client.GET(
      "/api/v1/admin/organizations/{organizationId}/projects/{projectId}/members",
      adminProjectPath(organizationId, projectId),
    ),
  );

/** Gives a member of the organization a direct role in a project. */
export const putAdminProjectMember = (
  organizationId: string,
  projectId: string,
  userId: string,
  role: ProjectRole,
) =>
  unwrap(
    client.PUT(
      "/api/v1/admin/organizations/{organizationId}/projects/{projectId}/members/{userId}",
      { params: { path: { organizationId, projectId, userId } }, body: { role } },
    ),
  );

export const removeAdminProjectMember = (
  organizationId: string,
  projectId: string,
  userId: string,
) =>
  unwrap(
    client.DELETE(
      "/api/v1/admin/organizations/{organizationId}/projects/{projectId}/members/{userId}",
      { params: { path: { organizationId, projectId, userId } } },
    ),
  );

// Settings of an organization as its owner sees them (platform admin only).
const orgPath = (organizationId: string) => ({ params: { path: { organizationId } } });

export const getAdminUsage = (organizationId: string) =>
  unwrap(client.GET("/api/v1/admin/organizations/{organizationId}/usage", orgPath(organizationId)));

export const listAdminAuthDomains = (organizationId: string) =>
  unwrap(
    client.GET(
      "/api/v1/admin/organizations/{organizationId}/auth-domains",
      orgPath(organizationId),
    ),
  );

export const updateAdminAuthDomain = (
  organizationId: string,
  domainId: string,
  body: AuthDomainUpdate,
) =>
  unwrap(
    client.PATCH("/api/v1/admin/organizations/{organizationId}/auth-domains/{domainId}", {
      params: { path: { organizationId, domainId } },
      body,
    }),
  );

export const deleteAdminAuthDomain = (organizationId: string, domainId: string) =>
  unwrap(
    client.DELETE("/api/v1/admin/organizations/{organizationId}/auth-domains/{domainId}", {
      params: { path: { organizationId, domainId } },
    }),
  );

export const listAdminChannels = (organizationId: string) =>
  unwrap(
    client.GET("/api/v1/admin/organizations/{organizationId}/channels", orgPath(organizationId)),
  );

export const listAdminStatusPages = (organizationId: string) =>
  unwrap(
    client.GET(
      "/api/v1/admin/organizations/{organizationId}/status-pages",
      orgPath(organizationId),
    ),
  );

export const listAdminSpecula = (organizationId: string) =>
  unwrap(
    client.GET("/api/v1/admin/organizations/{organizationId}/specula", orgPath(organizationId)),
  );

export const createAdminSpecula = (organizationId: string, body: SpeculaCreate) =>
  unwrap(
    client.POST("/api/v1/admin/organizations/{organizationId}/specula", {
      ...orgPath(organizationId),
      body,
    }),
  );

export const updateAdminSpecula = (
  organizationId: string,
  speculaId: string,
  body: SpeculaUpdate,
) =>
  unwrap(
    client.PATCH("/api/v1/admin/organizations/{organizationId}/specula/{speculaId}", {
      params: { path: { organizationId, speculaId } },
      body,
    }),
  );

export const revokeAdminSpecula = (organizationId: string, speculaId: string) =>
  unwrap(
    client.DELETE("/api/v1/admin/organizations/{organizationId}/specula/{speculaId}", {
      params: { path: { organizationId, speculaId } },
    }),
  );

// Incident management (experimental operations). `listIncidents` above is a monitor's incidents;
// these are the managed ones of the incidents area.

export type ManagedIncident = Schemas["ManagedIncident"];
export type ManagedIncidentList = Schemas["ManagedIncidentList"];
export type ManagedIncidentCreate = Schemas["ManagedIncidentCreate"];
export type ManagedIncidentUpdate = Schemas["ManagedIncidentUpdate"];
export type IncidentStatus = Schemas["IncidentStatus"];
export type IncidentSeverity = Schemas["IncidentSeverity"];
export type IncidentSource = Schemas["IncidentSource"];
export type IncidentAudience = Schemas["IncidentAudience"];
export type IncidentEvent = Schemas["IncidentEvent"];
export type IncidentEventCreate = Schemas["IncidentEventCreate"];
export type IncidentStatusChange = Schemas["IncidentStatusChange"];
export type IncidentFollowup = Schemas["IncidentFollowup"];
export type IncidentFollowupList = Schemas["IncidentFollowupList"];
export type IncidentFollowupStatus = Schemas["IncidentFollowupStatus"];
export type IncidentFollowupCreate = Schemas["IncidentFollowupCreate"];
export type IncidentFollowupUpdate = Schemas["IncidentFollowupUpdate"];
export type Postmortem = Schemas["Postmortem"];
export type PostmortemStatus = Schemas["PostmortemStatus"];
export type PostmortemUpdate = Schemas["PostmortemUpdate"];
export type IncidentDeadline = Schemas["IncidentDeadline"];
export type IncidentDeadlinePreset = Schemas["IncidentDeadlinePreset"];
export type IncidentDeadlineCreate = Schemas["IncidentDeadlineCreate"];
export type IncidentStats = Schemas["IncidentStats"];
export type SecurityFinding = Schemas["SecurityFinding"];
export type SecurityFindingList = Schemas["SecurityFindingList"];
export type SecurityFindingStatus = Schemas["SecurityFindingStatus"];
export type SecurityFindingSeverity = Schemas["SecurityFindingSeverity"];
export type SecurityFindingCreate = Schemas["SecurityFindingCreate"];
export type SecurityFindingUpdate = Schemas["SecurityFindingUpdate"];

/** The filters of an incident list; empty values are left out of the query. */
export interface IncidentFilter {
  status?: IncidentStatus;
  severity?: IncidentSeverity;
  source?: IncidentSource;
  mine?: boolean;
  /** The archive instead of the live incidents. */
  archived?: boolean;
  /** Only the incidents of the whole organization (no project). */
  organization?: boolean;
}

export const incidentKeys = {
  all: ["incidents"] as const,
  list: (projectId: string | undefined, filter: IncidentFilter) =>
    ["incidents", "list", projectId ?? "all", filter] as const,
  stats: (projectId: string | undefined, from: string) =>
    ["incidents", "stats", projectId ?? "all", from] as const,
  one: (id: string) => ["incidents", id] as const,
  events: (id: string) => ["incidents", id, "events"] as const,
  followups: (id: string) => ["incidents", id, "followups"] as const,
  findingFollowups: (id: string) => ["security-findings", id, "followups"] as const,
  postmortem: (id: string) => ["incidents", id, "postmortem"] as const,
  deadlines: (id: string) => ["incidents", id, "deadlines"] as const,
  access: (id: string) => ["incidents", id, "access"] as const,
  template: ["postmortem-template"] as const,
  incidentTemplate: ["incident-template"] as const,
  reopenWindow: ["incident-reopen-window"] as const,
  findingTemplate: ["finding-template"] as const,
  findings: (projectId: string | undefined, status: string) =>
    ["security-findings", projectId ?? "all", status] as const,
  findingsAll: ["security-findings"] as const,
  finding: (id: string) => ["security-findings", "one", id] as const,
  findingStats: (projectId: string | undefined) =>
    ["security-findings", "stats", projectId ?? "all"] as const,
  // Under findingsAll, so a saved finding refreshes the incident's list too.
  incidentFindings: (id: string) => ["security-findings", "incident", id] as const,
};

const incidentQuery = (filter: IncidentFilter, cursor?: string) => ({
  ...(filter.status ? { status: filter.status } : {}),
  ...(filter.severity ? { severity: filter.severity } : {}),
  ...(filter.source ? { source: filter.source } : {}),
  ...(filter.mine ? { mine: true } : {}),
  ...(filter.archived ? { archived: true } : {}),
  ...(filter.organization ? { organization: true } : {}),
  ...(cursor ? { cursor } : {}),
});

/** One page of incidents: of one project, or of every project the user sees. */
export const listManagedIncidents = (
  projectId: string | undefined,
  filter: IncidentFilter,
  cursor?: string,
) =>
  projectId
    ? unwrap(
        client.GET("/api/v1/projects/{projectId}/incidents", {
          params: { path: { projectId }, query: incidentQuery(filter, cursor) },
        }),
      )
    : unwrap(client.GET("/api/v1/incidents", { params: { query: incidentQuery(filter, cursor) } }));

/** Opens an incident in a project, or of the whole organization when projectId is null. */
export const createManagedIncident = (projectId: string | null, body: ManagedIncidentCreate) =>
  projectId
    ? unwrap(
        client.POST("/api/v1/projects/{projectId}/incidents", { ...projectPath(projectId), body }),
      )
    : unwrap(client.POST("/api/v1/incidents", { body }));

const incidentPath = (incidentId: string) => ({ params: { path: { incidentId } } });

/** Merges an incident into another one of the same project and returns the other one. */
export const mergeIncident = (incidentId: string, intoId: string) =>
  unwrap(
    client.POST("/api/v1/incidents/{incidentId}/merge", {
      ...incidentPath(incidentId),
      body: { intoId },
    }),
  );

/** The body of a move: a project, or the whole organization when projectId is null. */
const moveBody = (projectId: string | null, version: number) =>
  projectId ? { projectId, version } : { organization: true, version };

/** Moves a manual or security incident to another project, or to the whole organization when projectId is null, and back. */
export const moveIncident = (incidentId: string, projectId: string | null, version: number) =>
  unwrap(
    client.POST("/api/v1/incidents/{incidentId}/move", {
      ...incidentPath(incidentId),
      body: moveBody(projectId, version),
    }),
  );

/** Moves a resolved incident to the archive, or back. */
export const setIncidentArchived = (incidentId: string, archived: boolean) =>
  unwrap(
    archived
      ? client.PUT("/api/v1/incidents/{incidentId}/archive", incidentPath(incidentId))
      : client.DELETE("/api/v1/incidents/{incidentId}/archive", incidentPath(incidentId)),
  );

/** Archives the resolved incidents of a project or of every project the user may update. */
export const archiveResolvedIncidents = (body: { projectId?: string; monitorId?: string }) =>
  unwrap(client.POST("/api/v1/incident-archive", { body }));

/** Deletes the archived incidents of a project or monitor for good (at most 1000 per call). */
export const deleteArchivedIncidents = (body: { projectId?: string; monitorId?: string }) =>
  unwrap(client.POST("/api/v1/incident-archive/purge", { body }));

/** Deletes a resolved incident for good, with its timeline, follow-ups and postmortem. */
export const deleteIncident = (incidentId: string) =>
  unwrap(client.DELETE("/api/v1/incidents/{incidentId}", incidentPath(incidentId)));

export const getManagedIncident = (incidentId: string) =>
  unwrap(client.GET("/api/v1/incidents/{incidentId}", incidentPath(incidentId)));

export const updateManagedIncident = (incidentId: string, body: ManagedIncidentUpdate) =>
  unwrap(client.PATCH("/api/v1/incidents/{incidentId}", { ...incidentPath(incidentId), body }));

export const listIncidentEvents = (incidentId: string, cursor?: string) =>
  unwrap(
    client.GET("/api/v1/incidents/{incidentId}/events", {
      params: { path: { incidentId }, query: cursor ? { cursor } : {} },
    }),
  );

export const postIncidentEvent = (incidentId: string, body: IncidentEventCreate) =>
  unwrap(
    client.POST("/api/v1/incidents/{incidentId}/events", { ...incidentPath(incidentId), body }),
  );

export const redactIncidentEvent = (incidentId: string, eventId: string, reason: string) =>
  unwrap(
    client.POST("/api/v1/incidents/{incidentId}/events/{eventId}/redact", {
      params: { path: { incidentId, eventId } },
      body: { reason },
    }),
  );

export const setIncidentStatus = (incidentId: string, body: IncidentStatusChange) =>
  unwrap(
    client.POST("/api/v1/incidents/{incidentId}/status", { ...incidentPath(incidentId), body }),
  );

export const acknowledgeIncident = (incidentId: string) =>
  unwrap(client.POST("/api/v1/incidents/{incidentId}/acknowledge", incidentPath(incidentId)));

export const setIncidentCommander = (incidentId: string, userId: string | null) =>
  unwrap(
    client.PUT("/api/v1/incidents/{incidentId}/commander", {
      ...incidentPath(incidentId),
      body: { userId },
    }),
  );

export const linkIncidentMonitor = (incidentId: string, monitorId: string) =>
  unwrap(
    client.PUT("/api/v1/incidents/{incidentId}/monitors/{monitorId}", {
      params: { path: { incidentId, monitorId } },
    }),
  );

export const linkIncidentProject = (incidentId: string, projectId: string) =>
  unwrap(
    client.PUT("/api/v1/incidents/{incidentId}/projects/{projectId}", {
      params: { path: { incidentId, projectId } },
    }),
  );

export const unlinkIncidentProject = (incidentId: string, projectId: string) =>
  unwrap(
    client.DELETE("/api/v1/incidents/{incidentId}/projects/{projectId}", {
      params: { path: { incidentId, projectId } },
    }),
  );

export const unlinkIncidentMonitor = (incidentId: string, monitorId: string) =>
  unwrap(
    client.DELETE("/api/v1/incidents/{incidentId}/monitors/{monitorId}", {
      params: { path: { incidentId, monitorId } },
    }),
  );

export type StatusPageImpact = Schemas["StatusPageImpact"];

/** Without an impact a first publication takes the server's default and a repeat keeps the value. */
export const publishIncident = (
  incidentId: string,
  statusPageId: string,
  impact?: StatusPageImpact,
) =>
  unwrap(
    client.PUT("/api/v1/incidents/{incidentId}/status-pages/{statusPageId}", {
      params: { path: { incidentId, statusPageId } },
      ...(impact ? { body: { impact } } : {}),
    }),
  );

export const unpublishIncident = (incidentId: string, statusPageId: string) =>
  unwrap(
    client.DELETE("/api/v1/incidents/{incidentId}/status-pages/{statusPageId}", {
      params: { path: { incidentId, statusPageId } },
    }),
  );

export const setIncidentTags = (incidentId: string, tags: string[]) =>
  unwrap(
    client.PUT("/api/v1/incidents/{incidentId}/tags", {
      ...incidentPath(incidentId),
      body: { tags },
    }),
  );

export const listIncidentFollowups = (incidentId: string) =>
  unwrap(client.GET("/api/v1/incidents/{incidentId}/followups", incidentPath(incidentId)));

export const createIncidentFollowup = (incidentId: string, body: IncidentFollowupCreate) =>
  unwrap(
    client.POST("/api/v1/incidents/{incidentId}/followups", { ...incidentPath(incidentId), body }),
  );

export const updateIncidentFollowup = (
  incidentId: string,
  followupId: string,
  body: IncidentFollowupUpdate,
) =>
  unwrap(
    client.PATCH("/api/v1/incidents/{incidentId}/followups/{followupId}", {
      params: { path: { incidentId, followupId } },
      body,
    }),
  );

export const deleteIncidentFollowup = (incidentId: string, followupId: string) =>
  unwrap(
    client.DELETE("/api/v1/incidents/{incidentId}/followups/{followupId}", {
      params: { path: { incidentId, followupId } },
    }),
  );

export const listFindingFollowups = (findingId: string) =>
  unwrap(
    client.GET("/api/v1/security-findings/{findingId}/followups", {
      params: { path: { findingId } },
    }),
  );

export const createFindingFollowup = (findingId: string, body: IncidentFollowupCreate) =>
  unwrap(
    client.POST("/api/v1/security-findings/{findingId}/followups", {
      params: { path: { findingId } },
      body,
    }),
  );

export const updateFindingFollowup = (
  findingId: string,
  followupId: string,
  body: IncidentFollowupUpdate,
) =>
  unwrap(
    client.PATCH("/api/v1/security-findings/{findingId}/followups/{followupId}", {
      params: { path: { findingId, followupId } },
      body,
    }),
  );

export const deleteFindingFollowup = (findingId: string, followupId: string) =>
  unwrap(
    client.DELETE("/api/v1/security-findings/{findingId}/followups/{followupId}", {
      params: { path: { findingId, followupId } },
    }),
  );

export const getPostmortem = (incidentId: string) =>
  unwrap(client.GET("/api/v1/incidents/{incidentId}/postmortem", incidentPath(incidentId)));

export const putPostmortem = (incidentId: string, body: PostmortemUpdate) =>
  unwrap(
    client.PUT("/api/v1/incidents/{incidentId}/postmortem", { ...incidentPath(incidentId), body }),
  );

export const setPostmortemStatus = (
  incidentId: string,
  status: PostmortemStatus,
  version: number,
) =>
  unwrap(
    client.POST("/api/v1/incidents/{incidentId}/postmortem/status", {
      ...incidentPath(incidentId),
      body: { status, version },
    }),
  );

export const getPostmortemTemplate = () => unwrap(client.GET("/api/v1/postmortem-template"));

/** Replaces the built-in template for the organization; an empty text goes back to the built-in one. */
export const setPostmortemTemplate = (bodyMd: string) =>
  unwrap(client.PUT("/api/v1/postmortem-template", { body: { bodyMd } }));

export const getIncidentTemplate = () => unwrap(client.GET("/api/v1/incident-template"));

/** Sets the text a new incident's summary starts from; an empty text removes it. */
export const setIncidentTemplate = (bodyMd: string) =>
  unwrap(client.PUT("/api/v1/incident-template", { body: { bodyMd } }));

export const getIncidentReopenWindow = () => unwrap(client.GET("/api/v1/incident-reopen-window"));

/** Minutes after a recovery during which a new failure reopens the incident; 0 turns it off. */
export const setIncidentReopenWindow = (minutes: number) =>
  unwrap(client.PUT("/api/v1/incident-reopen-window", { body: { minutes } }));

export const getFindingTemplate = () => unwrap(client.GET("/api/v1/finding-template"));

/** Sets the text a new finding's description starts from; an empty text goes back to the built-in one. */
export const setFindingTemplate = (bodyMd: string) =>
  unwrap(client.PUT("/api/v1/finding-template", { body: { bodyMd } }));

export const requestIncidentApproval = (incidentId: string, requestedFrom: string, note: string) =>
  unwrap(
    client.POST("/api/v1/incidents/{incidentId}/approvals", {
      ...incidentPath(incidentId),
      body: { kind: "incident", requestedFrom, note },
    }),
  );

export const decideIncidentApproval = (
  incidentId: string,
  approvalId: string,
  decision: "approved" | "rejected",
  note: string,
) =>
  unwrap(
    client.POST("/api/v1/incidents/{incidentId}/approvals/{approvalId}/decision", {
      params: { path: { incidentId, approvalId } },
      body: { decision, note },
    }),
  );

export const listIncidentDeadlines = (incidentId: string) =>
  unwrap(client.GET("/api/v1/incidents/{incidentId}/deadlines", incidentPath(incidentId)));

export const addIncidentDeadline = (incidentId: string, body: IncidentDeadlineCreate) =>
  unwrap(
    client.POST("/api/v1/incidents/{incidentId}/deadlines", { ...incidentPath(incidentId), body }),
  );

export const completeIncidentDeadline = (incidentId: string, deadlineId: string) =>
  unwrap(
    client.POST("/api/v1/incidents/{incidentId}/deadlines/{deadlineId}/complete", {
      params: { path: { incidentId, deadlineId } },
    }),
  );

export const listIncidentAccess = (incidentId: string) =>
  unwrap(client.GET("/api/v1/incidents/{incidentId}/access", incidentPath(incidentId)));

export const grantIncidentAccess = (incidentId: string, userId: string) =>
  unwrap(
    client.PUT("/api/v1/incidents/{incidentId}/access/{userId}", {
      params: { path: { incidentId, userId } },
    }),
  );

export const revokeIncidentAccess = (incidentId: string, userId: string) =>
  unwrap(
    client.DELETE("/api/v1/incidents/{incidentId}/access/{userId}", {
      params: { path: { incidentId, userId } },
    }),
  );

export const getIncidentStats = (projectId: string | undefined, from: string, to: string) =>
  unwrap(
    client.GET("/api/v1/incident-stats", {
      params: { query: { from, to, ...(projectId ? { projectId } : {}) } },
    }),
  );

export const listSecurityFindings = (
  projectId: string | undefined,
  status: SecurityFindingStatus | undefined,
  cursor?: string,
  incidentId?: string,
) =>
  unwrap(
    client.GET("/api/v1/security-findings", {
      params: {
        query: {
          ...(projectId ? { projectId } : {}),
          ...(status ? { status } : {}),
          ...(incidentId ? { incidentId } : {}),
          ...(cursor ? { cursor } : {}),
        },
      },
    }),
  );

export const getSecurityFinding = (findingId: string) =>
  unwrap(client.GET("/api/v1/security-findings/{findingId}", { params: { path: { findingId } } }));

export const getSecurityFindingStats = (projectId: string | undefined) =>
  unwrap(
    client.GET("/api/v1/security-finding-stats", {
      params: { query: projectId ? { projectId } : {} },
    }),
  );

export const createSecurityFinding = (body: SecurityFindingCreate) =>
  unwrap(client.POST("/api/v1/security-findings", { body }));

/** Moves a finding to another project, or to the whole organization when projectId is null, and back. */
export const moveSecurityFinding = (findingId: string, projectId: string | null, version: number) =>
  unwrap(
    client.POST("/api/v1/security-findings/{findingId}/move", {
      params: { path: { findingId } },
      body: moveBody(projectId, version),
    }),
  );

export const updateSecurityFinding = (findingId: string, body: SecurityFindingUpdate) =>
  unwrap(
    client.PATCH("/api/v1/security-findings/{findingId}", {
      params: { path: { findingId } },
      body,
    }),
  );

// The on-call schedules of the organization (experimental operations).

export type OnCallSchedule = Schemas["OnCallSchedule"];
export type OnCallScheduleCreate = Schemas["OnCallScheduleCreate"];
export type OnCallScheduleUpdate = Schemas["OnCallScheduleUpdate"];
export type OnCallRotation = Schemas["OnCallRotation"];
export type OnCallRotationInput = Schemas["OnCallRotationInput"];
export type OnCallShift = Schemas["OnCallShift"];
export type OnCallPerson = Schemas["OnCallPerson"];
export type OnCallOverrideCreate = Schemas["OnCallOverrideCreate"];
export type OnCallNow = Schemas["OnCallNow"];

/** Which members the Telegram bot can write to. */
export const listOnCallContacts = () => unwrap(client.GET("/api/v1/on-call/contacts"));

export const listOnCallSchedules = () => unwrap(client.GET("/api/v1/on-call/schedules"));

const onCallPath = (scheduleId: string) => ({ params: { path: { scheduleId } } });

export const getOnCallSchedule = (scheduleId: string) =>
  unwrap(client.GET("/api/v1/on-call/schedules/{scheduleId}", onCallPath(scheduleId)));

export const createOnCallSchedule = (body: OnCallScheduleCreate) =>
  unwrap(client.POST("/api/v1/on-call/schedules", { body }));

export const updateOnCallSchedule = (scheduleId: string, body: OnCallScheduleUpdate) =>
  unwrap(
    client.PATCH("/api/v1/on-call/schedules/{scheduleId}", { ...onCallPath(scheduleId), body }),
  );

export const deleteOnCallSchedule = (scheduleId: string) =>
  unwrap(client.DELETE("/api/v1/on-call/schedules/{scheduleId}", onCallPath(scheduleId)));

export const createOnCallOverride = (scheduleId: string, body: OnCallOverrideCreate) =>
  unwrap(
    client.POST("/api/v1/on-call/schedules/{scheduleId}/overrides", {
      ...onCallPath(scheduleId),
      body,
    }),
  );

export const deleteOnCallOverride = (scheduleId: string, overrideId: string) =>
  unwrap(
    client.DELETE("/api/v1/on-call/schedules/{scheduleId}/overrides/{overrideId}", {
      params: { path: { scheduleId, overrideId } },
    }),
  );

/** Who is on call for a project now; everybody who sees the project may ask. */
export const getProjectOnCall = (projectId: string) =>
  unwrap(client.GET("/api/v1/projects/{projectId}/on-call", { params: { path: { projectId } } }));

export const setProjectOnCall = (projectId: string, scheduleId: string | null) =>
  unwrap(
    client.PUT("/api/v1/projects/{projectId}/on-call", {
      params: { path: { projectId } },
      body: { scheduleId },
    }),
  );
