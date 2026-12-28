-- table: kb_account_documents（个人与平台文档的版本记录，owner_id 为 0 时属于平台）
-- @phase ddl
CREATE TABLE public.kb_account_documents (
    id uuid NOT NULL,
    owner_id bigint NOT NULL CHECK (owner_id >= 0),
    document_id uuid NOT NULL,
    doc_key varchar(100) NOT NULL,
    title varchar(200) NOT NULL,
    doc_type varchar(50) NOT NULL,
    source_uri varchar(2000) NOT NULL DEFAULT '',
    version_no integer NOT NULL CHECK (version_no > 0),
    is_current boolean NOT NULL DEFAULT true,
    content text NOT NULL,
    content_sha256 varchar(64) NOT NULL,
    observed_at timestamp with time zone NOT NULL,
    deleted_at timestamp with time zone
);
ALTER TABLE ONLY public.kb_account_documents FORCE ROW LEVEL SECURITY;
ALTER TABLE public.kb_account_documents ENABLE ROW LEVEL SECURITY;

-- 个人空间只能写本人，公共空间须显式开启发布权限。空身份不允许读写任何资料。
CREATE POLICY kb_account_access ON public.kb_account_documents
    USING (owner_id = NULLIF(current_setting('app.kb_owner_id', true), '')::bigint AND owner_id > 0)
    WITH CHECK (owner_id = NULLIF(current_setting('app.kb_owner_id', true), '')::bigint AND owner_id > 0);
CREATE POLICY kb_platform_read ON public.kb_account_documents FOR SELECT
    USING (owner_id = 0 AND NULLIF(current_setting('app.kb_owner_id', true), '')::bigint > 0);
CREATE POLICY kb_platform_manage ON public.kb_account_documents
    USING (owner_id = 0 AND NULLIF(current_setting('app.kb_owner_id', true), '')::bigint > 0
           AND current_setting('app.kb_platform_write', true) = 'true')
    WITH CHECK (owner_id = 0 AND NULLIF(current_setting('app.kb_owner_id', true), '')::bigint > 0
           AND current_setting('app.kb_platform_write', true) = 'true');

-- @phase constr
ALTER TABLE ONLY public.kb_account_documents
    ADD CONSTRAINT kb_account_documents_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.kb_account_documents
    ADD CONSTRAINT kb_account_documents_owner_key UNIQUE (owner_id, id);
ALTER TABLE ONLY public.kb_account_documents
    ADD CONSTRAINT kb_account_documents_version UNIQUE (owner_id, document_id, version_no);

-- @phase idx
CREATE UNIQUE INDEX idx_kb_account_documents_key ON public.kb_account_documents (owner_id, doc_key) WHERE is_current;
CREATE UNIQUE INDEX idx_kb_account_documents_current ON public.kb_account_documents (owner_id, document_id) WHERE is_current;
CREATE INDEX idx_kb_account_documents_list ON public.kb_account_documents (owner_id, observed_at DESC) WHERE is_current AND deleted_at IS NULL;

-- @phase comment
COMMENT ON TABLE public.kb_account_documents IS '个人与平台文档的版本记录，owner_id 为 0 时属于平台';
