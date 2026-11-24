-- table: seo_tool_calls（任务工具调用）
-- 只读调用直接落结果；写调用若结果未知，必须核对读回值，不能盲目重试。

-- @phase ddl
CREATE TABLE public.seo_tool_calls (
    id uuid NOT NULL,
    project_id uuid NOT NULL,
    job_id uuid NOT NULL,
    node_id uuid NOT NULL,
    operation text NOT NULL,
    target text NOT NULL DEFAULT '',
    params jsonb NOT NULL DEFAULT '{}'::jsonb,
    params_hash text NOT NULL,
    status text NOT NULL DEFAULT 'started',
    attempt integer NOT NULL DEFAULT 1,
    remote_id text NOT NULL DEFAULT '',
    readback jsonb,
    error text NOT NULL DEFAULT '',
    create_time timestamp with time zone NOT NULL DEFAULT now(),
    update_time timestamp with time zone NOT NULL DEFAULT now(),
    CONSTRAINT seo_tool_calls_pkey PRIMARY KEY (id)
);

ALTER TABLE ONLY public.seo_tool_calls FORCE ROW LEVEL SECURITY;

ALTER TABLE public.seo_tool_calls ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.seo_tool_calls
    USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid))
    WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.seo_tool_calls
    ADD CONSTRAINT seo_tool_calls_status_check CHECK (
        status IN ('started', 'succeeded', 'failed', 'unknown')
    );

-- @phase idx
CREATE INDEX idx_seo_tool_calls_job ON public.seo_tool_calls
    USING btree (project_id, job_id, create_time DESC, id DESC);

CREATE INDEX idx_seo_tool_calls_unknown ON public.seo_tool_calls
    USING btree (project_id, status, create_time);

-- @phase fk
ALTER TABLE ONLY public.seo_tool_calls
    ADD CONSTRAINT seo_tool_calls_project_id_fkey FOREIGN KEY (project_id)
    REFERENCES public.projects(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.seo_tool_calls
    ADD CONSTRAINT seo_tool_calls_job_fkey FOREIGN KEY (project_id, job_id)
    REFERENCES public.seo_jobs(project_id, id) ON DELETE CASCADE;

ALTER TABLE ONLY public.seo_tool_calls
    ADD CONSTRAINT seo_tool_calls_node_fkey FOREIGN KEY (project_id, node_id)
    REFERENCES public.seo_job_nodes(project_id, id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.seo_tool_calls IS '任务工具调用：参数哈希、尝试次数、读回与未知结果核对';

COMMENT ON COLUMN public.seo_tool_calls.status IS 'started / succeeded / failed / unknown';
