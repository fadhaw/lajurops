-- On-call schedule of the whole bureau (docs/design/oncall.md).

-- Three capital letters the spreadsheet and the On-Call page use for a
-- person. Optional, because existing accounts have none.
ALTER TABLE users ADD COLUMN initial text UNIQUE CHECK (initial ~ '^[A-Z]{3}$');

-- Settings: one row for the whole bureau; no row until on-call is set up.
CREATE TABLE oncall_settings (
    only_row  boolean PRIMARY KEY DEFAULT true CHECK (only_row),
    tz        text NOT NULL,                        -- whose midnight is the handover, e.g. Asia/Jakarta
    turn_days integer NOT NULL DEFAULT 3 CHECK (turn_days BETWEEN 1 AND 14),
    min_rest  integer NOT NULL DEFAULT 7 CHECK (min_rest BETWEEN 0 AND 30),  -- free days between turns before a warning
    pic5_id   uuid REFERENCES users(id) ON DELETE SET NULL,
    source    text NOT NULL DEFAULT 'excel' CHECK (source IN ('excel', 'app')),  -- where the schedule is made
    pasted_at timestamptz,                          -- the last import
    pasted_by uuid REFERENCES users(id) ON DELETE SET NULL
);

-- The teams in the rotation, in the order of the first round. No cascade: a
-- workspace in the rotation can't be deleted.
CREATE TABLE oncall_teams (
    workspace_id uuid PRIMARY KEY REFERENCES workspaces(id),
    position     integer NOT NULL
);

-- Who takes turns, in order. A person is in one list only.
CREATE TABLE oncall_members (
    user_id      uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    workspace_id uuid REFERENCES oncall_teams(workspace_id) ON DELETE CASCADE,  -- empty: shares PIC4
    position     integer NOT NULL,
    active       boolean NOT NULL DEFAULT true      -- false: skipped for now, but keeps their place
);

-- The schedule: one row per day and PIC.
CREATE TABLE oncall_days (
    day          date NOT NULL,
    pic          integer NOT NULL CHECK (pic BETWEEN 1 AND 5),
    workspace_id uuid REFERENCES workspaces(id) ON DELETE SET NULL,  -- the team; empty for PIC4 and PIC5
    turn_start   date NOT NULL CHECK (turn_start <= day),
    planned_id   uuid REFERENCES users(id) ON DELETE SET NULL,  -- who the plan or spreadsheet chose
    user_id      uuid REFERENCES users(id) ON DELETE SET NULL,  -- who is on call, after changes
    changed_by   uuid REFERENCES users(id) ON DELETE SET NULL,  -- the admin who changed it by hand
    PRIMARY KEY (day, pic)
);
-- Nobody holds two places on the same day.
CREATE UNIQUE INDEX oncall_days_person_idx ON oncall_days (user_id, day);
