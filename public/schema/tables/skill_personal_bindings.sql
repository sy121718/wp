-- table: skill_personal_bindings
-- @phase ddl
CREATE TABLE public.skill_personal_bindings (
    owner_id bigint NOT NULL CHECK (owner_id > 0),
    skill_key text NOT NULL,
    enabled boolean NOT NULL DEFAULT true,
    config jsonb NOT NULL DEFAULT '{}'::jsonb,
    create_time timestamptz NOT NULL DEFAULT now(),
    update_time timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (owner_id,skill_key)
);

ALTER TABLE ONLY public.skill_personal_bindings FORCE ROW LEVEL SECURITY;
ALTER TABLE public.skill_personal_bindings ENABLE ROW LEVEL SECURITY;
CREATE POLICY skill_personal_access ON public.skill_personal_bindings
    USING (owner_id = NULLIF(current_setting('app.skill_owner_id', true), '')::bigint)
    WITH CHECK (owner_id = NULLIF(current_setting('app.skill_owner_id', true), '')::bigint);

-- @phase fk
ALTER TABLE ONLY public.skill_personal_bindings
    ADD CONSTRAINT skill_personal_bindings_package_fkey FOREIGN KEY (skill_key)
    REFERENCES public.skill_packages(skill_key) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.skill_personal_bindings IS '个人内置技能启停，按后台账号隔离';
