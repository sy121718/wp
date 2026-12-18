-- table: im_report_jobs（IM 定时数据汇报任务表，带工程隔离 RLS）

-- @phase ddl
CREATE TABLE public.im_report_jobs (
    id uuid NOT NULL,
    project_id uuid NOT NULL,
    bot_id uuid NOT NULL,
    name character varying(120) NOT NULL,
    target_type character varying(16) NOT NULL,
    target_id character varying(256) NOT NULL,
    cron_expr character varying(64) NOT NULL,
    metrics_json jsonb DEFAULT '["traffic", "orders", "inventory"]'::jsonb NOT NULL,
    ai_summary boolean DEFAULT false NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    last_run_at timestamp with time zone,
    last_status character varying(32) DEFAULT ''::character varying NOT NULL,
    last_error text DEFAULT ''::text NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone
);

ALTER TABLE ONLY public.im_report_jobs FORCE ROW LEVEL SECURITY;
ALTER TABLE public.im_report_jobs ENABLE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.im_report_jobs
    USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid))
    WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.im_report_jobs
    ADD CONSTRAINT im_report_jobs_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_im_report_jobs_project_status ON public.im_report_jobs USING btree (project_id, status);

CREATE INDEX idx_im_report_jobs_bot ON public.im_report_jobs USING btree (bot_id);

-- @phase fk
ALTER TABLE ONLY public.im_report_jobs
    ADD CONSTRAINT im_report_jobs_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.im_report_jobs
    ADD CONSTRAINT im_report_jobs_bot_id_fkey FOREIGN KEY (bot_id) REFERENCES public.im_bots(id) ON DELETE RESTRICT;

-- @phase comment
COMMENT ON TABLE public.im_report_jobs IS 'IM 定时数据汇报任务表；按工程隔离 RLS';
