-- table: seo_daily_metrics（按工程/提供方/天/指标的汇总）

-- @phase ddl
CREATE TABLE public.seo_daily_metrics (
    project_id uuid NOT NULL,
    provider text NOT NULL,
    day date NOT NULL,
    metric text NOT NULL,
    value numeric NOT NULL
);

ALTER TABLE ONLY public.seo_daily_metrics FORCE ROW LEVEL SECURITY;
ALTER TABLE public.seo_daily_metrics ENABLE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.seo_daily_metrics
    USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid))
    WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.seo_daily_metrics
    ADD CONSTRAINT seo_daily_metrics_pkey PRIMARY KEY (project_id, provider, day, metric);

-- @phase idx
-- 原 idx_seo_daily_metrics_project_day 已被 seo_daily_metrics_pkey (project_id, provider, day, metric) 逆向扫描覆盖（EXPLAIN 实测 shared hit=32 一致）。

-- @phase fk
ALTER TABLE ONLY public.seo_daily_metrics
    ADD CONSTRAINT seo_daily_metrics_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.seo_daily_metrics IS 'GSC/GA4 每日指标汇总；按工程/提供方/天/指标唯一';
