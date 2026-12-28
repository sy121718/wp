-- table: skill_personal_run_snapshots
-- @phase ddl
CREATE TABLE public.skill_personal_run_snapshots (
    id uuid NOT NULL PRIMARY KEY,
    owner_id bigint NOT NULL CHECK (owner_id > 0),
    skill_key text NOT NULL,
    skill_version text NOT NULL,
    params_hash text NOT NULL,
    params jsonb NOT NULL DEFAULT '{}'::jsonb,
    status text NOT NULL DEFAULT 'running' CHECK (status IN ('running','completed','failed')),
    result jsonb,
    evidence jsonb NOT NULL DEFAULT '{}'::jsonb,
    error text NOT NULL DEFAULT '',
    started_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    create_time timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE ONLY public.skill_personal_run_snapshots FORCE ROW LEVEL SECURITY;
ALTER TABLE public.skill_personal_run_snapshots ENABLE ROW LEVEL SECURITY;
CREATE POLICY skill_personal_access ON public.skill_personal_run_snapshots
    USING (owner_id = NULLIF(current_setting('app.skill_owner_id', true), '')::bigint)
    WITH CHECK (owner_id = NULLIF(current_setting('app.skill_owner_id', true), '')::bigint);

-- @phase idx
CREATE INDEX idx_skill_personal_runs ON public.skill_personal_run_snapshots(owner_id,started_at DESC,id DESC);

-- @phase comment
COMMENT ON TABLE public.skill_personal_run_snapshots IS '个人技能运行快照，仅保留输入摘要、版本证据和结果摘要';
