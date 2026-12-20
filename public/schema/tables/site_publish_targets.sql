-- table: site_publish_targets（通用实体向站点投放关系：投放意愿，不是已上线证明）

-- @phase ddl
CREATE TABLE public.site_publish_targets (
    project_id uuid NOT NULL,
    site_id uuid NOT NULL,
    entity_type text NOT NULL,
    entity_id uuid NOT NULL,
    enabled boolean DEFAULT true NOT NULL,
    revision bigint DEFAULT 1 NOT NULL,
    seo_override jsonb DEFAULT '{}'::jsonb NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT site_publish_targets_entity_type_check CHECK ((char_length(entity_type) > 0 AND char_length(entity_type) <= 64))
);

ALTER TABLE ONLY public.site_publish_targets FORCE ROW LEVEL SECURITY;

ALTER TABLE public.site_publish_targets ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.site_publish_targets USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.site_publish_targets
    ADD CONSTRAINT site_publish_targets_pkey PRIMARY KEY (site_id, entity_type, entity_id);

-- @phase idx
CREATE INDEX idx_site_publish_targets_project_entity ON public.site_publish_targets USING btree (project_id, entity_type, entity_id, enabled);

-- @phase fk
ALTER TABLE ONLY public.site_publish_targets
    ADD CONSTRAINT site_publish_targets_site_project_fkey FOREIGN KEY (site_id, project_id) REFERENCES public.sites(id, project_id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.site_publish_targets IS '实体投放关系（属主 presentation）：记录投放意愿与版本，不代表已发布；发布激活与撤回按 revision 协调';
COMMENT ON COLUMN public.site_publish_targets.seo_override IS '站点级 SEO 覆盖（标题、描述、按角色/语言区分的索引与 Canonical 策略）';
