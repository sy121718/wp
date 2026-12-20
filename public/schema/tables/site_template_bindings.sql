-- table: site_template_bindings（站点级默认内容模板绑定）

-- @phase ddl
CREATE TABLE public.site_template_bindings (
    project_id uuid NOT NULL,
    site_id uuid NOT NULL,
    entity_type text NOT NULL,
    template_role text NOT NULL,
    template_id uuid NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT site_template_bindings_entity_type_check CHECK ((char_length(entity_type) > 0 AND char_length(entity_type) <= 64)),
    CONSTRAINT site_template_bindings_role_check CHECK ((char_length(template_role) > 0 AND char_length(template_role) <= 64))
);

ALTER TABLE ONLY public.site_template_bindings FORCE ROW LEVEL SECURITY;

ALTER TABLE public.site_template_bindings ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.site_template_bindings USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.site_template_bindings
    ADD CONSTRAINT site_template_bindings_pkey PRIMARY KEY (site_id, entity_type, template_role);

-- @phase idx
CREATE INDEX idx_site_template_bindings_template ON public.site_template_bindings USING btree (template_id);

-- @phase fk
ALTER TABLE ONLY public.site_template_bindings
    ADD CONSTRAINT site_template_bindings_site_project_fkey FOREIGN KEY (site_id, project_id) REFERENCES public.sites(id, project_id) ON DELETE CASCADE;

ALTER TABLE ONLY public.site_template_bindings
    ADD CONSTRAINT site_template_bindings_template_id_fkey FOREIGN KEY (template_id) REFERENCES public.content_templates(id) ON DELETE RESTRICT;

-- @phase comment
COMMENT ON TABLE public.site_template_bindings IS '站点默认内容模板绑定：解析顺序为 实例显式指定 → 本站默认模板 → 工程默认模板';
