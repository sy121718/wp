-- table: seo_jobs（AI 只读任务）
-- 一条任务由多个角色节点按顺序执行；暂停/取消在领取与推进处拦截。

-- @phase ddl
CREATE TABLE public.seo_jobs (
    id uuid NOT NULL,
    project_id uuid NOT NULL,
    state text NOT NULL DEFAULT 'ready',
    version bigint NOT NULL DEFAULT 0,
    goal text NOT NULL,
    skill_key text NOT NULL DEFAULT 'knowledge_search',
    created_by bigint NOT NULL DEFAULT 0,
    currency text NOT NULL DEFAULT 'USD',
    cost_amount numeric(18,6) NOT NULL DEFAULT 0,
    waiting_reason text NOT NULL DEFAULT '',
    create_time timestamp with time zone NOT NULL DEFAULT now(),
    update_time timestamp with time zone NOT NULL DEFAULT now()
);

ALTER TABLE ONLY public.seo_jobs FORCE ROW LEVEL SECURITY;

ALTER TABLE public.seo_jobs ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.seo_jobs
    USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid))
    WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.seo_jobs
    ADD CONSTRAINT seo_jobs_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.seo_jobs
    ADD CONSTRAINT seo_jobs_project_id_key UNIQUE (project_id, id);

ALTER TABLE ONLY public.seo_jobs
    ADD CONSTRAINT seo_jobs_state_check CHECK (
        state IN ('draft', 'ready', 'running', 'paused', 'succeeded', 'failed', 'cancelled')
    );

ALTER TABLE ONLY public.seo_jobs
    ADD CONSTRAINT seo_jobs_goal_len_check CHECK (char_length(goal) <= 4000);

ALTER TABLE ONLY public.seo_jobs
    ADD CONSTRAINT seo_jobs_cost_check CHECK (cost_amount >= 0);

-- @phase idx
CREATE INDEX idx_seo_jobs_project_state ON public.seo_jobs
    USING btree (project_id, state, create_time DESC, id DESC);

-- @phase fk
ALTER TABLE ONLY public.seo_jobs
    ADD CONSTRAINT seo_jobs_project_id_fkey FOREIGN KEY (project_id)
    REFERENCES public.projects(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.seo_jobs IS 'AI 只读任务：目标、技能、状态与费用；节点在 seo_job_nodes';

COMMENT ON COLUMN public.seo_jobs.state IS 'draft / ready / running / paused / succeeded / failed / cancelled';

COMMENT ON COLUMN public.seo_jobs.version IS '任务级 CAS 版本；暂停、恢复、取消都按版本推进';
