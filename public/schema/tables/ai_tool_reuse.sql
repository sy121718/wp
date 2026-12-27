-- table: ai_tool_reuse
-- @phase ddl
CREATE TABLE public.ai_tool_reuse (
    owner_id bigint NOT NULL CHECK (owner_id > 0),
    project_id varchar(64) NOT NULL CHECK (project_id <> ''),
    site_id varchar(64) NOT NULL,
    tool_key varchar(48) NOT NULL,
    state varchar(16) NOT NULL DEFAULT 'collecting' CHECK (state IN ('collecting','suggested','enabled','ignored','disabled')),
    seen text[] NOT NULL CHECK (cardinality(seen) BETWEEN 1 AND 3),
    version bigint NOT NULL DEFAULT 1,
    first_seen timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_seen timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    decided_at timestamptz,
    last_used_at timestamptz,
    use_count bigint NOT NULL DEFAULT 0
);
-- @phase constr
ALTER TABLE ONLY public.ai_tool_reuse ADD CONSTRAINT ai_tool_reuse_pkey PRIMARY KEY (owner_id, project_id, site_id, tool_key);
-- @phase comment
COMMENT ON TABLE public.ai_tool_reuse IS '本人同一工程、站点的只读工具提议和启停状态，最多保存三个执行轮次摘要，不保存请求与结果';
