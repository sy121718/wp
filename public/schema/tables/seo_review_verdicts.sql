-- table: seo_review_verdicts（任务复核结论）
-- 复核人与 writer 必须是不同身份；打回必须写明原因。

-- @phase ddl
CREATE TABLE public.seo_review_verdicts (
    id uuid NOT NULL,
    project_id uuid NOT NULL,
    job_id uuid NOT NULL,
    writer_actor bigint NOT NULL DEFAULT 0,
    reviewer_actor bigint NOT NULL DEFAULT 0,
    decision text NOT NULL,
    note text NOT NULL DEFAULT '',
    findings jsonb NOT NULL DEFAULT '[]'::jsonb,
    create_time timestamp with time zone NOT NULL DEFAULT now(),
    CONSTRAINT seo_review_verdicts_pkey PRIMARY KEY (id)
);

ALTER TABLE ONLY public.seo_review_verdicts FORCE ROW LEVEL SECURITY;

ALTER TABLE public.seo_review_verdicts ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.seo_review_verdicts
    USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid))
    WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.seo_review_verdicts
    ADD CONSTRAINT seo_review_verdicts_decision_check CHECK (
        decision IN ('pass', 'revise', 'reject')
    );

ALTER TABLE ONLY public.seo_review_verdicts
    ADD CONSTRAINT seo_review_verdicts_independent_check CHECK (
        writer_actor <> reviewer_actor
    );

-- @phase idx
CREATE INDEX idx_seo_review_verdicts_job ON public.seo_review_verdicts
    USING btree (project_id, job_id, create_time DESC, id DESC);

-- @phase fk
ALTER TABLE ONLY public.seo_review_verdicts
    ADD CONSTRAINT seo_review_verdicts_project_id_fkey FOREIGN KEY (project_id)
    REFERENCES public.projects(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.seo_review_verdicts
    ADD CONSTRAINT seo_review_verdicts_job_fkey FOREIGN KEY (project_id, job_id)
    REFERENCES public.seo_jobs(project_id, id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.seo_review_verdicts IS '任务复核结论：pass / revise / reject；writer 与 reviewer 必须不同';
