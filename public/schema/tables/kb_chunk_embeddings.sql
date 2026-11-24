-- table: kb_chunk_embeddings（分块向量；仅 pgvector 可用时创建）
-- HNSW + cosine；空间隔离，不把不同模型/维度的向量混算。

-- @phase ddl
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_available_extensions WHERE name = 'vector') THEN
        CREATE EXTENSION IF NOT EXISTS vector;
        IF to_regclass('public.kb_chunk_embeddings') IS NULL THEN
            CREATE TABLE public.kb_chunk_embeddings (
                id uuid NOT NULL,
                project_id uuid NOT NULL,
                space_id uuid NOT NULL,
                chunk_id uuid NOT NULL,
                document_version_id uuid NOT NULL,
                dimensions integer NOT NULL DEFAULT 1536,
                embedding vector(1536) NOT NULL,
                create_time timestamp with time zone NOT NULL DEFAULT now()
            );
            ALTER TABLE public.kb_chunk_embeddings FORCE ROW LEVEL SECURITY;
            ALTER TABLE public.kb_chunk_embeddings ENABLE ROW LEVEL SECURITY;
            CREATE POLICY project_isolation ON public.kb_chunk_embeddings
                USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid))
                WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));
        END IF;
    END IF;
END $$;

-- @phase constr
DO $$
BEGIN
    IF to_regclass('public.kb_chunk_embeddings') IS NOT NULL THEN
        ALTER TABLE ONLY public.kb_chunk_embeddings
            ADD CONSTRAINT kb_chunk_embeddings_pkey PRIMARY KEY (id);
        ALTER TABLE ONLY public.kb_chunk_embeddings
            ADD CONSTRAINT kb_chunk_embeddings_project_space_chunk_key UNIQUE (project_id, space_id, chunk_id);
        ALTER TABLE ONLY public.kb_chunk_embeddings
            ADD CONSTRAINT kb_chunk_embeddings_dimensions_check CHECK (dimensions = 1536);
    END IF;
END $$;

-- @phase idx
DO $$
BEGIN
    IF to_regclass('public.kb_chunk_embeddings') IS NOT NULL THEN
        CREATE INDEX IF NOT EXISTS idx_kb_chunk_embeddings_space ON public.kb_chunk_embeddings
            USING btree (project_id, space_id);
        CREATE INDEX IF NOT EXISTS idx_kb_chunk_embeddings_hnsw ON public.kb_chunk_embeddings
            USING hnsw (embedding vector_cosine_ops) WITH (m = 16, ef_construction = 64);
    END IF;
END $$;

-- @phase fk
DO $$
BEGIN
    IF to_regclass('public.kb_chunk_embeddings') IS NOT NULL THEN
        ALTER TABLE ONLY public.kb_chunk_embeddings
            ADD CONSTRAINT kb_chunk_embeddings_project_id_fkey FOREIGN KEY (project_id)
            REFERENCES public.projects(id) ON DELETE CASCADE;
        ALTER TABLE ONLY public.kb_chunk_embeddings
            ADD CONSTRAINT kb_chunk_embeddings_space_fkey FOREIGN KEY (project_id, space_id)
            REFERENCES public.kb_embedding_spaces(project_id, id) ON DELETE CASCADE;
        ALTER TABLE ONLY public.kb_chunk_embeddings
            ADD CONSTRAINT kb_chunk_embeddings_chunk_fkey FOREIGN KEY (project_id, chunk_id)
            REFERENCES public.kb_chunks(project_id, id) ON DELETE CASCADE;
    END IF;
END $$;

-- @phase comment
DO $$
BEGIN
    IF to_regclass('public.kb_chunk_embeddings') IS NOT NULL THEN
        COMMENT ON TABLE public.kb_chunk_embeddings IS '分块向量：pgvector + HNSW cosine，空间隔离';
    END IF;
END $$;
