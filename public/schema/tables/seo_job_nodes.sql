-- table: seo_job_nodes（任务角色节点）
-- 角色链 coordinator → planner → worker → reviewer；领取用租约，终态用版本 CAS。

-- @phase ddl
CREATE TABLE public.seo_job_nodes (
    id uuid NOT NULL,
    project_id uuid NOT NULL,
    job_id uuid NOT NULL,
    node_key text NOT NULL,
    role text NOT NULL,
    title text NOT NULL DEFAULT '',
    state text NOT NULL DEFAULT 'pending',
    version bigint NOT NULL DEFAULT 0,
    attempts integer NOT NULL DEFAULT 0,
    worker text NOT NULL DEFAULT '',
    lease_until timestamp with time zone,
    depends_on text NOT NULL DEFAULT '',
    input jsonb NOT NULL DEFAULT '{}'::jsonb,
    result jsonb NOT NULL DEFAULT '{}'::jsonb,
    evidence jsonb NOT NULL DEFAULT '{}'::jsonb,
    error text NOT NULL DEFAULT '',
    started_at timestamp with time zone,
    finished_at timestamp with time zone,
    create_time timestamp with time zone NOT NULL DEFAULT now(),
    update_time timestamp with time zone NOT NULL DEFAULT now()
);

ALTER TABLE ONLY public.seo_job_nodes FORCE ROW LEVEL SECURITY;

ALTER TABLE public.seo_job_nodes ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.seo_job_nodes
    USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid))
    WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.seo_job_nodes
    ADD CONSTRAINT seo_job_nodes_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.seo_job_nodes
    ADD CONSTRAINT seo_job_nodes_project_id_key UNIQUE (project_id, id);

ALTER TABLE ONLY public.seo_job_nodes
    ADD CONSTRAINT seo_job_nodes_job_key UNIQUE (project_id, job_id, node_key);

ALTER TABLE ONLY public.seo_job_nodes
    ADD CONSTRAINT seo_job_nodes_role_check CHECK (
        role IN ('coordinator', 'planner', 'worker', 'reviewer')
    );

ALTER TABLE ONLY public.seo_job_nodes
    ADD CONSTRAINT seo_job_nodes_state_check CHECK (
        state IN ('pending', 'running', 'succeeded', 'failed', 'skipped', 'cancelled')
    );

-- @phase idx
CREATE INDEX idx_seo_job_nodes_claim ON public.seo_job_nodes
    USING btree (project_id, state, lease_until, create_time, id);

CREATE INDEX idx_seo_job_nodes_job ON public.seo_job_nodes
    USING btree (project_id, job_id, create_time, id);

-- @phase fk
ALTER TABLE ONLY public.seo_job_nodes
    ADD CONSTRAINT seo_job_nodes_project_id_fkey FOREIGN KEY (project_id)
    REFERENCES public.projects(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.seo_job_nodes
    ADD CONSTRAINT seo_job_nodes_job_fkey FOREIGN KEY (project_id, job_id)
    REFERENCES public.seo_jobs(project_id, id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.seo_job_nodes IS '任务角色节点：租约领取、版本 CAS、证据与建议';

COMMENT ON COLUMN public.seo_job_nodes.depends_on IS '前置节点 node_key；空串表示可直接领取';

COMMENT ON COLUMN public.seo_job_nodes.state IS 'pending / running / succeeded / failed / skipped / cancelled';
