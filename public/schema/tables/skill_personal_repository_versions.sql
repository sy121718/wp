-- table: skill_personal_repository_versions
-- @phase ddl
CREATE TABLE public.skill_personal_repository_versions (
    id uuid NOT NULL PRIMARY KEY,
    owner_id bigint NOT NULL CHECK (owner_id > 0),
    skill_key text NOT NULL CHECK (skill_key ~ '^repo_[0-9a-f]{24}$'),
    repository text NOT NULL,
    entry text NOT NULL,
    revision text NOT NULL,
    offline boolean NOT NULL,
    content_hash text NOT NULL,
    name text NOT NULL,
    description text NOT NULL,
    records jsonb NOT NULL,
    actor_id bigint NOT NULL CHECK (actor_id = owner_id),
    expires_at timestamptz NOT NULL,
    installed_at timestamptz,
    generation text NOT NULL,
    active boolean NOT NULL DEFAULT false,
    enabled boolean NOT NULL DEFAULT false,
    CHECK (NOT active OR installed_at IS NOT NULL),
    CHECK (NOT enabled OR active)
);

ALTER TABLE ONLY public.skill_personal_repository_versions FORCE ROW LEVEL SECURITY;
ALTER TABLE public.skill_personal_repository_versions ENABLE ROW LEVEL SECURITY;
CREATE POLICY skill_personal_access ON public.skill_personal_repository_versions
    USING (owner_id = NULLIF(current_setting('app.skill_owner_id', true), '')::bigint)
    WITH CHECK (owner_id = NULLIF(current_setting('app.skill_owner_id', true), '')::bigint);

-- @phase idx
CREATE UNIQUE INDEX skill_personal_repository_current ON public.skill_personal_repository_versions(owner_id,skill_key) WHERE active;
CREATE UNIQUE INDEX skill_personal_repository_preview ON public.skill_personal_repository_versions(owner_id) WHERE installed_at IS NULL;
CREATE INDEX skill_personal_repository_history ON public.skill_personal_repository_versions(owner_id,skill_key,installed_at DESC);

-- @phase comment
COMMENT ON TABLE public.skill_personal_repository_versions IS '账号私有技能版本与待核验预览，仅保存可检索资料';
