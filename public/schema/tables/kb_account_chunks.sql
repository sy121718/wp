-- table: kb_account_chunks（个人与平台知识分块，按所属账户和版本双重关联）
-- @phase ddl
CREATE TABLE public.kb_account_chunks (
    id uuid NOT NULL,
    owner_id bigint NOT NULL CHECK (owner_id >= 0),
    document_version_id uuid NOT NULL,
    chunk_no integer NOT NULL CHECK (chunk_no >= 0),
    content text NOT NULL,
    start_offset integer NOT NULL CHECK (start_offset >= 0),
    end_offset integer NOT NULL CHECK (end_offset >= start_offset),
    tsv tsvector GENERATED ALWAYS AS (to_tsvector('simple', content)) STORED
);
ALTER TABLE ONLY public.kb_account_chunks FORCE ROW LEVEL SECURITY;
ALTER TABLE public.kb_account_chunks ENABLE ROW LEVEL SECURITY;

-- 个人空间只能写本人，公共空间须显式开启发布权限。空身份不允许读写任何资料。
CREATE POLICY kb_account_access ON public.kb_account_chunks
    USING (owner_id = NULLIF(current_setting('app.kb_owner_id', true), '')::bigint AND owner_id > 0)
    WITH CHECK (owner_id = NULLIF(current_setting('app.kb_owner_id', true), '')::bigint AND owner_id > 0);
CREATE POLICY kb_platform_read ON public.kb_account_chunks FOR SELECT
    USING (owner_id = 0 AND NULLIF(current_setting('app.kb_owner_id', true), '')::bigint > 0);
CREATE POLICY kb_platform_manage ON public.kb_account_chunks
    USING (owner_id = 0 AND NULLIF(current_setting('app.kb_owner_id', true), '')::bigint > 0
           AND current_setting('app.kb_platform_write', true) = 'true')
    WITH CHECK (owner_id = 0 AND NULLIF(current_setting('app.kb_owner_id', true), '')::bigint > 0
           AND current_setting('app.kb_platform_write', true) = 'true');

-- @phase constr
ALTER TABLE ONLY public.kb_account_chunks
    ADD CONSTRAINT kb_account_chunks_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.kb_account_chunks
    ADD CONSTRAINT kb_account_chunks_version UNIQUE (owner_id, document_version_id, chunk_no);

-- @phase idx
CREATE INDEX idx_kb_account_chunks_tsv ON public.kb_account_chunks USING gin (tsv);
CREATE INDEX idx_kb_account_chunks_trgm ON public.kb_account_chunks USING gin (content ext_shared.gin_trgm_ops);

-- @phase fk
ALTER TABLE ONLY public.kb_account_chunks
    ADD CONSTRAINT kb_account_chunks_document_fkey FOREIGN KEY (owner_id, document_version_id)
    REFERENCES public.kb_account_documents(owner_id, id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.kb_account_chunks IS '个人与平台知识分块，按所属账户和版本双重关联';
