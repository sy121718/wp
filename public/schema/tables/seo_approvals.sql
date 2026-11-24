-- table: seo_approvals（写动作审批）
-- 审批绑定操作、对象、参数哈希与有效期；第一版只读分析不创建写审批。

-- @phase ddl
CREATE TABLE public.seo_approvals (
    id uuid NOT NULL,
    project_id uuid NOT NULL,
    job_id uuid,
    operation text NOT NULL,
    target text NOT NULL DEFAULT '',
    params jsonb NOT NULL DEFAULT '{}'::jsonb,
    params_hash text NOT NULL,
    status text NOT NULL DEFAULT 'pending',
    version bigint NOT NULL DEFAULT 0,
    expires_at timestamp with time zone NOT NULL,
    approved_at timestamp with time zone,
    approved_by bigint NOT NULL DEFAULT 0,
    note text NOT NULL DEFAULT '',
    create_time timestamp with time zone NOT NULL DEFAULT now(),
    update_time timestamp with time zone NOT NULL DEFAULT now()
);

ALTER TABLE ONLY public.seo_approvals FORCE ROW LEVEL SECURITY;

ALTER TABLE public.seo_approvals ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.seo_approvals
    USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid))
    WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.seo_approvals
    ADD CONSTRAINT seo_approvals_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.seo_approvals
    ADD CONSTRAINT seo_approvals_status_check CHECK (
        status IN ('pending', 'approved', 'rejected', 'expired')
    );

-- @phase idx
CREATE INDEX idx_seo_approvals_project_status ON public.seo_approvals
    USING btree (project_id, status, expires_at);

-- @phase fk
ALTER TABLE ONLY public.seo_approvals
    ADD CONSTRAINT seo_approvals_project_id_fkey FOREIGN KEY (project_id)
    REFERENCES public.projects(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.seo_approvals
    ADD CONSTRAINT seo_approvals_job_fkey FOREIGN KEY (project_id, job_id)
    REFERENCES public.seo_jobs(project_id, id) ON DELETE SET NULL (job_id);

-- @phase comment
COMMENT ON TABLE public.seo_approvals IS '写动作审批：操作/对象/参数哈希/有效期，批准后按版本校验';

COMMENT ON COLUMN public.seo_approvals.params_hash IS '规范化 JSON 的 SHA-256；参数、对象或操作任一不一致即拒绝';
