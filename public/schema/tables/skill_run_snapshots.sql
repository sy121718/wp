-- table: skill_run_snapshots（技能运行快照）
-- 运行保存技能版本、参数哈希、结果与证据；不复用旧脚本运行时。

-- @phase ddl
CREATE TABLE public.skill_run_snapshots (
    id uuid NOT NULL,
    project_id uuid NOT NULL,
    skill_key text NOT NULL,
    skill_version text NOT NULL,
    params_hash text NOT NULL,
    params jsonb NOT NULL DEFAULT '{}'::jsonb,
    status text NOT NULL DEFAULT 'running',
    result jsonb,
    evidence jsonb NOT NULL DEFAULT '{}'::jsonb,
    error text NOT NULL DEFAULT '',
    started_at timestamp with time zone NOT NULL DEFAULT now(),
    finished_at timestamp with time zone,
    create_time timestamp with time zone NOT NULL DEFAULT now()
);

ALTER TABLE ONLY public.skill_run_snapshots FORCE ROW LEVEL SECURITY;

ALTER TABLE public.skill_run_snapshots ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.skill_run_snapshots
    USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid))
    WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

ALTER TABLE ONLY public.skill_run_snapshots ADD CONSTRAINT skill_run_snapshots_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.skill_run_snapshots
    ADD CONSTRAINT skill_run_snapshots_status_check CHECK (status IN ('running', 'completed', 'failed'));

-- @phase idx
CREATE INDEX idx_skill_run_snapshots_project ON public.skill_run_snapshots
    USING btree (project_id, started_at DESC, id DESC);

-- @phase fk
ALTER TABLE ONLY public.skill_run_snapshots
    ADD CONSTRAINT skill_run_snapshots_project_id_fkey FOREIGN KEY (project_id)
    REFERENCES public.projects(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.skill_run_snapshots IS '技能运行快照：版本、参数、结果、证据与终态';
