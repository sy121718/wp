-- table: skill_versions（技能版本快照）
-- 版本追加，不覆盖；运行记录引用具体版本。

-- @phase ddl
CREATE TABLE public.skill_versions (
    id uuid NOT NULL,
    skill_key text NOT NULL,
    version text NOT NULL,
    content_sha256 text NOT NULL,
    manifest jsonb NOT NULL DEFAULT '{}'::jsonb,
    create_time timestamp with time zone NOT NULL DEFAULT now()
);

ALTER TABLE ONLY public.skill_versions ADD CONSTRAINT skill_versions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.skill_versions
    ADD CONSTRAINT skill_versions_key_version_key UNIQUE (skill_key, version);

-- @phase idx
CREATE INDEX idx_skill_versions_key_created ON public.skill_versions
    USING btree (skill_key, create_time DESC);

-- @phase fk
ALTER TABLE ONLY public.skill_versions
    ADD CONSTRAINT skill_versions_package_fkey FOREIGN KEY (skill_key)
    REFERENCES public.skill_packages(skill_key) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.skill_versions IS '技能版本快照；运行必须绑定具体版本';
