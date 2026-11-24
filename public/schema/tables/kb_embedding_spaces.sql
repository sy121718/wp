-- table: kb_embedding_spaces（工程向量空间）
-- 固定 1536 维首版，换模型建新空间；embedding 表仅在 pgvector 可用时创建。

-- @phase ddl
CREATE TABLE public.kb_embedding_spaces (
    id uuid NOT NULL,
    project_id uuid NOT NULL,
    space_key text NOT NULL,
    name text NOT NULL,
    provider_id bigint NOT NULL DEFAULT 0,
    provider_key text NOT NULL DEFAULT '',
    model text NOT NULL,
    dimensions integer NOT NULL DEFAULT 1536,
    distance text NOT NULL DEFAULT 'cosine',
    normalization text NOT NULL DEFAULT 'l2',
    status text NOT NULL DEFAULT 'active',
    last_error text NOT NULL DEFAULT '',
    create_time timestamp with time zone NOT NULL DEFAULT now(),
    update_time timestamp with time zone NOT NULL DEFAULT now()
);

ALTER TABLE ONLY public.kb_embedding_spaces FORCE ROW LEVEL SECURITY;

ALTER TABLE public.kb_embedding_spaces ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.kb_embedding_spaces
    USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid))
    WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.kb_embedding_spaces
    ADD CONSTRAINT kb_embedding_spaces_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.kb_embedding_spaces
    ADD CONSTRAINT kb_embedding_spaces_project_id_key UNIQUE (project_id, id);

ALTER TABLE ONLY public.kb_embedding_spaces
    ADD CONSTRAINT kb_embedding_spaces_project_key_key UNIQUE (project_id, space_key);

ALTER TABLE ONLY public.kb_embedding_spaces
    ADD CONSTRAINT kb_embedding_spaces_dimensions_check CHECK (dimensions = 1536);

ALTER TABLE ONLY public.kb_embedding_spaces
    ADD CONSTRAINT kb_embedding_spaces_distance_check CHECK (distance = 'cosine');

ALTER TABLE ONLY public.kb_embedding_spaces
    ADD CONSTRAINT kb_embedding_spaces_status_check CHECK (status IN ('active', 'building', 'inactive'));

-- @phase idx
CREATE INDEX idx_kb_embedding_spaces_project ON public.kb_embedding_spaces
    USING btree (project_id, create_time DESC);

-- @phase fk
ALTER TABLE ONLY public.kb_embedding_spaces
    ADD CONSTRAINT kb_embedding_spaces_project_id_fkey FOREIGN KEY (project_id)
    REFERENCES public.projects(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.kb_embedding_spaces IS '工程知识库向量空间；维度固定 1536，换模型另建空间';
