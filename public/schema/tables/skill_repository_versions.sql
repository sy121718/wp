-- table: skill_repository_versions（工程私有仓库技能，预览与安装版本共享不可变证据）

-- @phase ddl
CREATE TABLE public.skill_repository_versions (
    id uuid NOT NULL PRIMARY KEY,
    project_id uuid NOT NULL,
    skill_key text NOT NULL CHECK (skill_key ~ '^repo_[0-9a-f]{24}$'),
    repository text NOT NULL,
    entry text NOT NULL,
    revision text NOT NULL,
    offline boolean NOT NULL,
    content_hash text NOT NULL,
    name text NOT NULL,
    description text NOT NULL,
    records jsonb NOT NULL,
    actor_id bigint NOT NULL,
    expires_at timestamptz NOT NULL,
    installed_at timestamptz,
    generation text NOT NULL,
    active boolean NOT NULL DEFAULT false,
    enabled boolean NOT NULL DEFAULT false,
    CHECK (NOT active OR installed_at IS NOT NULL),
    CHECK (NOT enabled OR active)
);

ALTER TABLE ONLY public.skill_repository_versions FORCE ROW LEVEL SECURITY;
ALTER TABLE public.skill_repository_versions ENABLE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.skill_repository_versions
    USING (project_id = NULLIF(current_setting('app.project_id', true),'')::uuid)
    WITH CHECK (project_id = NULLIF(current_setting('app.project_id', true),'')::uuid);

CREATE UNIQUE INDEX skill_repository_current ON public.skill_repository_versions(project_id,skill_key) WHERE active;
CREATE UNIQUE INDEX skill_repository_preview ON public.skill_repository_versions(project_id,actor_id) WHERE installed_at IS NULL;
CREATE INDEX skill_repository_history ON public.skill_repository_versions(project_id,skill_key,installed_at DESC);

-- @phase fk
ALTER TABLE ONLY public.skill_repository_versions
    ADD CONSTRAINT skill_repository_project_fkey FOREIGN KEY (project_id)
    REFERENCES public.projects(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.skill_repository_versions IS '工程私有仓库技能版本。只保存可检索的证据，不保存原始归档或脚本';
