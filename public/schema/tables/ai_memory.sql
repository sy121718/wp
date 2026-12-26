-- table: ai_memory
-- @phase ddl
CREATE TABLE public.ai_memory (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    owner_id bigint NOT NULL CHECK (owner_id > 0),
    project_id varchar(64) NOT NULL,
    site_id varchar(64) NOT NULL,
    category varchar(32) NOT NULL,
    memory_key varchar(80) NOT NULL,
    content varchar(800) NOT NULL,
    version bigint NOT NULL DEFAULT 1,
    update_time timestamptz NOT NULL DEFAULT now()
);
-- @phase constr
ALTER TABLE ONLY public.ai_memory ADD CONSTRAINT ai_memory_pkey PRIMARY KEY (owner_id, project_id, site_id, category, memory_key);
ALTER TABLE ONLY public.ai_memory ADD CONSTRAINT ai_memory_id_key UNIQUE (id);
-- @phase idx
CREATE INDEX idx_ai_memory_recent ON public.ai_memory (owner_id, project_id, site_id, update_time DESC);
-- @phase comment
COMMENT ON TABLE public.ai_memory IS '工作台个人记忆，按账号、工程、站点和类型精确隔离';
