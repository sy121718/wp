-- table: content_settings（文章设置：每工程一行；修改写 setting_audit_logs）

-- @phase ddl
CREATE TABLE public.content_settings (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    article_page_size integer DEFAULT 20 NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT content_settings_page_size_check CHECK ((article_page_size >= 1) AND (article_page_size <= 100))
);

ALTER TABLE ONLY public.content_settings FORCE ROW LEVEL SECURITY;

CREATE UNIQUE INDEX uq_content_settings_project ON public.content_settings USING btree (project_id);

ALTER TABLE public.content_settings ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.content_settings USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.content_settings
    ADD CONSTRAINT content_settings_pkey PRIMARY KEY (id);

-- @phase fk
ALTER TABLE ONLY public.content_settings
    ADD CONSTRAINT content_settings_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.content_settings IS '文章设置（每工程一行）：文章列表默认每页条数';
COMMENT ON COLUMN public.content_settings.article_page_size IS '文章后台列表默认每页条数（1–100），请求未显式给 limit 时生效';
