-- table: kb_documents（工程级知识库文档）
-- 软删除只是隐藏；版本与分块保留以便审计，但检索立即不可见。

-- @phase ddl
CREATE TABLE public.kb_documents (
    id uuid NOT NULL,
    project_id uuid NOT NULL,
    site_id uuid,
    doc_key text NOT NULL,
    doc_type text NOT NULL DEFAULT 'doc',
    title text NOT NULL,
    source_uri text NOT NULL DEFAULT '',
    license text NOT NULL DEFAULT '',
    visibility text NOT NULL DEFAULT 'project',
    owner_module text NOT NULL DEFAULT '',
    deleted_at timestamp with time zone,
    create_time timestamp with time zone NOT NULL DEFAULT now(),
    update_time timestamp with time zone NOT NULL DEFAULT now()
);

ALTER TABLE ONLY public.kb_documents FORCE ROW LEVEL SECURITY;

ALTER TABLE public.kb_documents ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.kb_documents
    USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid))
    WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.kb_documents
    ADD CONSTRAINT kb_documents_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.kb_documents
    ADD CONSTRAINT kb_documents_project_id_key UNIQUE (project_id, id);

ALTER TABLE ONLY public.kb_documents
    ADD CONSTRAINT kb_documents_project_key_key UNIQUE (project_id, doc_key);

ALTER TABLE ONLY public.kb_documents
    ADD CONSTRAINT kb_documents_visibility_check CHECK (visibility IN ('project', 'restricted', 'private'));

-- @phase idx
CREATE INDEX idx_kb_documents_project_updated ON public.kb_documents
    USING btree (project_id, update_time DESC) WHERE deleted_at IS NULL;

CREATE INDEX idx_kb_documents_project_site ON public.kb_documents
    USING btree (project_id, site_id) WHERE deleted_at IS NULL;

-- @phase fk
ALTER TABLE ONLY public.kb_documents
    ADD CONSTRAINT kb_documents_project_id_fkey FOREIGN KEY (project_id)
    REFERENCES public.projects(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.kb_documents IS '工程级知识库文档；软删除后检索立即不可见';
