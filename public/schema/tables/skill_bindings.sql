-- table: skill_bindings（工程启停技能）
-- 同一技能在一个工程只有一条绑定；停用不删除历史运行。

-- @phase ddl
CREATE TABLE public.skill_bindings (
    project_id uuid NOT NULL,
    skill_key text NOT NULL,
    enabled boolean NOT NULL DEFAULT true,
    config jsonb NOT NULL DEFAULT '{}'::jsonb,
    create_time timestamp with time zone NOT NULL DEFAULT now(),
    update_time timestamp with time zone NOT NULL DEFAULT now()
);

ALTER TABLE ONLY public.skill_bindings FORCE ROW LEVEL SECURITY;

ALTER TABLE public.skill_bindings ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.skill_bindings
    USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid))
    WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

ALTER TABLE ONLY public.skill_bindings ADD CONSTRAINT skill_bindings_pkey PRIMARY KEY (project_id, skill_key);

-- @phase fk
ALTER TABLE ONLY public.skill_bindings
    ADD CONSTRAINT skill_bindings_project_id_fkey FOREIGN KEY (project_id)
    REFERENCES public.projects(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.skill_bindings
    ADD CONSTRAINT skill_bindings_package_fkey FOREIGN KEY (skill_key)
    REFERENCES public.skill_packages(skill_key) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.skill_bindings IS '工程级技能启停；运行必须处于启用状态';
