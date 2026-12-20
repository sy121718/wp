-- table: site_page_views_daily（站点级每日访问预聚合；与工程级 page_views_daily 分别从明细重算）

-- @phase ddl
CREATE TABLE public.site_page_views_daily (
    project_id uuid NOT NULL,
    site_id uuid NOT NULL,
    day date NOT NULL,
    scope text DEFAULT 'path'::text NOT NULL,
    path text NOT NULL,
    views bigint DEFAULT 0 NOT NULL,
    visitors bigint DEFAULT 0 NOT NULL,
    rolled_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT site_page_views_daily_scope_check CHECK ((scope = ANY (ARRAY['all'::text, 'path'::text])))
);

ALTER TABLE ONLY public.site_page_views_daily FORCE ROW LEVEL SECURITY;

ALTER TABLE public.site_page_views_daily ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.site_page_views_daily USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.site_page_views_daily
    ADD CONSTRAINT site_page_views_daily_pkey PRIMARY KEY (project_id, site_id, day, scope, path);

-- @phase idx
CREATE INDEX idx_site_page_views_daily_site_day ON public.site_page_views_daily USING btree (project_id, site_id, day DESC);

-- @phase fk
ALTER TABLE ONLY public.site_page_views_daily
    ADD CONSTRAINT site_page_views_daily_site_project_fkey FOREIGN KEY (site_id, project_id) REFERENCES public.sites(id, project_id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.site_page_views_daily IS '按站点按天预聚合的访问统计：all=本站总计（path 为空），path=本站路径聚合';
