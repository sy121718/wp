-- table: kb_chunks（知识文档分块与检索证据）
-- 标准档用 simple tsv + pg_trgm；不依赖 zhparser/pg_jieba。

-- @phase ddl
CREATE TABLE public.kb_chunks (
    id uuid NOT NULL,
    project_id uuid NOT NULL,
    document_id uuid NOT NULL,
    document_version_id uuid NOT NULL,
    chunk_no integer NOT NULL,
    content text NOT NULL,
    start_offset integer NOT NULL,
    end_offset integer NOT NULL,
    tsv tsvector GENERATED ALWAYS AS (to_tsvector('simple', content)) STORED,
    create_time timestamp with time zone NOT NULL DEFAULT now()
);

ALTER TABLE ONLY public.kb_chunks FORCE ROW LEVEL SECURITY;

ALTER TABLE public.kb_chunks ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.kb_chunks
    USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid))
    WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.kb_chunks
    ADD CONSTRAINT kb_chunks_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.kb_chunks
    ADD CONSTRAINT kb_chunks_project_id_key UNIQUE (project_id, id);

ALTER TABLE ONLY public.kb_chunks
    ADD CONSTRAINT kb_chunks_version_chunk_key UNIQUE (project_id, document_version_id, chunk_no);

ALTER TABLE ONLY public.kb_chunks
    ADD CONSTRAINT kb_chunks_offsets_check CHECK (
        chunk_no >= 0 AND start_offset >= 0 AND end_offset >= start_offset
    );

-- @phase idx
CREATE INDEX idx_kb_chunks_version ON public.kb_chunks
    USING btree (project_id, document_version_id, chunk_no);

CREATE INDEX idx_kb_chunks_tsv ON public.kb_chunks USING gin (tsv);

CREATE INDEX idx_kb_chunks_content_trgm ON public.kb_chunks
    USING gin (content ext_shared.gin_trgm_ops);

-- @phase fk
ALTER TABLE ONLY public.kb_chunks
    ADD CONSTRAINT kb_chunks_project_id_fkey FOREIGN KEY (project_id)
    REFERENCES public.projects(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.kb_chunks
    ADD CONSTRAINT kb_chunks_document_fkey FOREIGN KEY (project_id, document_id)
    REFERENCES public.kb_documents(project_id, id) ON DELETE CASCADE;

ALTER TABLE ONLY public.kb_chunks
    ADD CONSTRAINT kb_chunks_version_fkey FOREIGN KEY (project_id, document_version_id)
    REFERENCES public.kb_document_versions(project_id, id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.kb_chunks IS '知识文档分块；tsv + pg_trgm 为标准检索路径';
