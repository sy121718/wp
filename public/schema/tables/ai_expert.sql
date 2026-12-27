-- table: ai_expert
-- @phase ddl
CREATE TABLE public.ai_expert (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    owner_id bigint NOT NULL CHECK (owner_id > 0),
    project_id varchar(64) NOT NULL,
    site_id varchar(64) NOT NULL,
    version bigint NOT NULL DEFAULT 1 CHECK (version BETWEEN 1 AND 9007199254740991),
    name varchar(60) NOT NULL CHECK (btrim(name) <> ''),
    base varchar(32) NOT NULL CHECK (base <> ''),
    instructions varchar(12000) NOT NULL CHECK (btrim(instructions) <> ''),
    triggers varchar(500) NOT NULL DEFAULT '',
    background varchar(4000) NOT NULL DEFAULT '',
    skill_key varchar(64) NOT NULL DEFAULT '',
    reviewer varchar(32) NOT NULL DEFAULT '',
    enabled boolean NOT NULL DEFAULT false,
    auto boolean NOT NULL DEFAULT false,
    CHECK (project_id <> '' OR (site_id = '' AND skill_key = '')),
    CHECK (NOT auto OR triggers <> ''),
    CHECK (reviewer <> base)
);
-- @phase constr
ALTER TABLE ONLY public.ai_expert ADD CONSTRAINT ai_expert_pkey PRIMARY KEY (id);
-- @phase idx
CREATE UNIQUE INDEX idx_ai_expert_scope_name ON public.ai_expert (owner_id, project_id, site_id, lower(name));
-- @phase comment
COMMENT ON TABLE public.ai_expert IS '个人专家预设，精确隔离账号、工程、站点，不授予任何用户权限';
