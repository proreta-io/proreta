-- +goose Up
SET LOCAL lock_timeout = '5s';

-- On-call schedules: a schedule belongs to an organization and a project selects at most one. The
-- person on call is calculated from these rows; nothing here is switched by a job.
CREATE TABLE on_call_schedules (
    tenant_id  uuid NOT NULL REFERENCES tenants (id),
    id         uuid NOT NULL,
    name       text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, id)
);
CREATE UNIQUE INDEX on_call_schedules_name_idx ON on_call_schedules (tenant_id, lower(name));

-- One version of the settings, in force from starts_at until the next version. shifts is always read
-- and written as a whole; people who leave the organization stay in it, so the turns do not move.
CREATE TABLE on_call_rotations (
    tenant_id   uuid NOT NULL,
    schedule_id uuid NOT NULL,
    starts_at   timestamptz NOT NULL,
    time_zone   text NOT NULL CHECK (char_length(time_zone) BETWEEN 1 AND 64),
    shifts      jsonb NOT NULL CHECK (jsonb_typeof(shifts) = 'array'),
    PRIMARY KEY (tenant_id, schedule_id, starts_at),
    FOREIGN KEY (tenant_id, schedule_id) REFERENCES on_call_schedules (tenant_id, id) ON DELETE CASCADE
);

-- One person is on call from starts_at (included) to ends_at (excluded), whatever the shifts say.
CREATE TABLE on_call_overrides (
    tenant_id   uuid NOT NULL,
    id          uuid NOT NULL,
    schedule_id uuid NOT NULL,
    user_id     uuid NOT NULL REFERENCES users (id),
    starts_at   timestamptz NOT NULL,
    ends_at     timestamptz NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, id),
    CHECK (starts_at < ends_at),
    FOREIGN KEY (tenant_id, schedule_id) REFERENCES on_call_schedules (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX on_call_overrides_schedule_idx ON on_call_overrides (tenant_id, schedule_id, ends_at);

CREATE TABLE on_call_projects (
    tenant_id   uuid NOT NULL,
    project_id  uuid NOT NULL,
    schedule_id uuid NOT NULL,
    PRIMARY KEY (tenant_id, project_id),
    FOREIGN KEY (tenant_id, project_id) REFERENCES projects (tenant_id, id),
    FOREIGN KEY (tenant_id, schedule_id) REFERENCES on_call_schedules (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX on_call_projects_schedule_idx ON on_call_projects (tenant_id, schedule_id);

ALTER TABLE on_call_schedules ENABLE ROW LEVEL SECURITY;
ALTER TABLE on_call_schedules FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON on_call_schedules
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE on_call_rotations ENABLE ROW LEVEL SECURITY;
ALTER TABLE on_call_rotations FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON on_call_rotations
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE on_call_overrides ENABLE ROW LEVEL SECURITY;
ALTER TABLE on_call_overrides FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON on_call_overrides
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE on_call_projects ENABLE ROW LEVEL SECURITY;
ALTER TABLE on_call_projects FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON on_call_projects
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

GRANT SELECT, INSERT, DELETE, UPDATE (name) ON on_call_schedules TO proreta_api;
GRANT SELECT, INSERT, DELETE ON on_call_rotations, on_call_overrides TO proreta_api;
GRANT SELECT, INSERT, DELETE, UPDATE (schedule_id) ON on_call_projects TO proreta_api;
