-- 0018_copilot_threads.sql
-- Add persistent multi-thread conversation grouping for AI Director runs.

CREATE TABLE IF NOT EXISTS agent_copilot_threads (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    dept_id TEXT NOT NULL DEFAULT '',
    workspace_id TEXT NOT NULL,
    title TEXT NOT NULL,
    skill_slug TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_agent_copilot_threads_user_ws
    ON agent_copilot_threads (user_id, workspace_id, updated_at DESC);

ALTER TABLE agent_copilot_runs
    ADD COLUMN IF NOT EXISTS thread_id TEXT REFERENCES agent_copilot_threads(id) ON DELETE CASCADE;

CREATE INDEX IF NOT EXISTS idx_agent_copilot_runs_thread
    ON agent_copilot_runs (thread_id, created_at ASC)
    WHERE thread_id IS NOT NULL;
