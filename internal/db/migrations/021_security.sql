-- Access tokens issued up to revoked_at are refused: set when a user is
-- disabled, deleted or loses the admin role, or their password is reset. Kept
-- apart from users (by Keycloak id), so it also outlives a removed user.
CREATE TABLE token_revocations (
    keycloak_sub  text PRIMARY KEY,
    revoked_at    timestamptz NOT NULL
);

-- Dates outside 1900-2199 can't come from normal use, and one that lands
-- after the year 9999 can't be sent as JSON, which emptied whole task lists.
-- Clear the ones already stored, then keep new ones out.
UPDATE tasks SET start_at = NULL WHERE start_at < '1900-01-01Z' OR start_at >= '2200-01-01Z';
UPDATE tasks SET end_at = NULL WHERE end_at < '1900-01-01Z' OR end_at >= '2200-01-01Z';
UPDATE tasks SET created_at = now() WHERE created_at < '1900-01-01Z' OR created_at >= '2200-01-01Z';
UPDATE tasks SET updated_at = now() WHERE updated_at < '1900-01-01Z' OR updated_at >= '2200-01-01Z';
UPDATE tasks SET completed_at = now() WHERE completed_at < '1900-01-01Z' OR completed_at >= '2200-01-01Z';
UPDATE runbook_steps SET start_at = NULL WHERE start_at < '1900-01-01Z' OR start_at >= '2200-01-01Z';
UPDATE runbook_steps SET done_at = now() WHERE done_at < '1900-01-01Z' OR done_at >= '2200-01-01Z';
UPDATE task_comments SET created_at = now() WHERE created_at < '1900-01-01Z' OR created_at >= '2200-01-01Z';
UPDATE task_comments SET updated_at = now() WHERE updated_at < '1900-01-01Z' OR updated_at >= '2200-01-01Z';

ALTER TABLE tasks ADD CONSTRAINT tasks_dates_in_range CHECK (
    (start_at IS NULL OR (start_at >= '1900-01-01Z' AND start_at < '2200-01-01Z')) AND
    (end_at IS NULL OR (end_at >= '1900-01-01Z' AND end_at < '2200-01-01Z')) AND
    (completed_at IS NULL OR (completed_at >= '1900-01-01Z' AND completed_at < '2200-01-01Z')) AND
    created_at >= '1900-01-01Z' AND created_at < '2200-01-01Z' AND
    updated_at >= '1900-01-01Z' AND updated_at < '2200-01-01Z');
ALTER TABLE runbook_steps ADD CONSTRAINT runbook_steps_dates_in_range CHECK (
    (start_at IS NULL OR (start_at >= '1900-01-01Z' AND start_at < '2200-01-01Z')) AND
    (done_at IS NULL OR (done_at >= '1900-01-01Z' AND done_at < '2200-01-01Z')));
ALTER TABLE task_comments ADD CONSTRAINT task_comments_dates_in_range CHECK (
    created_at >= '1900-01-01Z' AND created_at < '2200-01-01Z' AND
    updated_at >= '1900-01-01Z' AND updated_at < '2200-01-01Z');

-- One time zone Postgres doesn't know (e.g. "Local") failed the reminder
-- query for everyone. The browser reports the zone again on the next visit.
UPDATE notification_settings SET tz = ''
WHERE tz <> '' AND tz NOT IN (SELECT name FROM pg_timezone_names);

-- Comments restored from a backup: who imported them, and the author the
-- backup names. author_id is only set when an admin imported it (or the
-- importer wrote it), since a backup file can claim anything.
ALTER TABLE task_comments ADD COLUMN imported boolean NOT NULL DEFAULT false;
ALTER TABLE task_comments ADD COLUMN imported_author text NOT NULL DEFAULT '';
