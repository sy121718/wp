-- table: sites（工程下的独立前台站点；Appearance 为皮肤值副本，不引用 themes）

-- @phase ddl
CREATE TABLE public.sites (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    code text NOT NULL,
    name text NOT NULL,
    status text DEFAULT 'draft'::text NOT NULL,
    is_default boolean DEFAULT false NOT NULL,
    appearance jsonb DEFAULT '{}'::jsonb NOT NULL,
    settings jsonb DEFAULT '{}'::jsonb NOT NULL,
    default_lang text DEFAULT ''::text NOT NULL,
    enabled_langs text[] DEFAULT '{}'::text[] NOT NULL,
    config_version bigint DEFAULT 1 NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL,
    feature_mask bigint DEFAULT 0 NOT NULL CHECK (feature_mask >= 0),
    CONSTRAINT sites_status_check CHECK ((status = ANY (ARRAY['draft'::text, 'active'::text, 'disabled'::text]))),
    CONSTRAINT sites_code_nonempty CHECK ((char_length(code) > 0 AND char_length(code) <= 64)),
    CONSTRAINT sites_name_nonempty CHECK ((char_length(name) > 0 AND char_length(name) <= 120)),
    CONSTRAINT sites_default_lang_in_enabled CHECK (((default_lang = ''::text) OR (default_lang = ANY (enabled_langs))))
);

ALTER TABLE ONLY public.sites FORCE ROW LEVEL SECURITY;

ALTER TABLE public.sites ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.sites USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.sites
    ADD CONSTRAINT sites_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.sites
    ADD CONSTRAINT sites_id_project_id_key UNIQUE (id, project_id);

ALTER TABLE ONLY public.sites
    ADD CONSTRAINT sites_project_id_code_key UNIQUE (project_id, code);

-- @phase idx
CREATE UNIQUE INDEX uq_sites_project_default ON public.sites USING btree (project_id) WHERE (is_default = true);

CREATE INDEX idx_sites_project_status ON public.sites USING btree (project_id, status);

-- @phase fk
ALTER TABLE ONLY public.sites
    ADD CONSTRAINT sites_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.sites IS '工程下的独立前台站点：站点不是新租户，不替代 project_id 与 RLS';
COMMENT ON COLUMN public.sites.appearance IS '本站完整外观配置副本（选择皮肤时拷贝规范化值，不保留 themeId 或关联外键）';
COMMENT ON COLUMN public.sites.settings IS '本站独立配置（名称/描述/GA4/脚本/IndexNow/404/Sitemap/URL规则/销售模式等）';
COMMENT ON COLUMN public.sites.config_version IS '站点配置输入版本：修改外观或站点设置时递增';

COMMENT ON COLUMN public.sites.feature_mask IS '可选功能位集，默认关闭；站点实际生效范围取工程与站点交集';
