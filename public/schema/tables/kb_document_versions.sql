-- table: kb_document_versions（知识文档版本）
-- 新版本追加，不覆盖历史；每文档只允许一个 current。

-- @phase ddl
CREATE TABLE public.kb_document_versions (
    id uuid NOT NULL,
    project_id uuid NOT NULL,
    document_id uuid NOT NULL,
    version_no integer NOT NULL,
    content text NOT NULL,
    content_sha256 text NOT NULL,
    source_uri text NOT NULL DEFAULT '',
    observed_at timestamp with time zone NOT NULL DEFAULT now(),
    is_current boolean NOT NULL DEFAULT true,
    create_time timestamp with time zone NOT NULL DEFAULT now()
);

ALTER TABLE ONLY public.kb_document_versions FORCE ROW LEVEL SECURITY;

ALTER TABLE public.kb_document_versions ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.kb_document_versions
    USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid))
    WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.kb_document_versions
    ADD CONSTRAINT kb_document_versions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.kb_document_versions
    ADD CONSTRAINT kb_document_versions_project_id_key UNIQUE (project_id, id);

ALTER TABLE ONLY public.kb_document_versions
    ADD CONSTRAINT kb_document_versions_doc_version_key UNIQUE (project_id, document_id, version_no);

-- @phase idx
CREATE UNIQUE INDEX idx_kb_document_versions_current ON public.kb_document_versions
    USING btree (project_id, document_id) WHERE is_current;

-- @phase fk
ALTER TABLE ONLY public.kb_document_versions
    ADD CONSTRAINT kb_document_versions_project_id_fkey FOREIGN KEY (project_id)
    REFERENCES public.projects(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.kb_document_versions
    ADD CONSTRAINT kb_document_versions_document_fkey FOREIGN KEY (project_id, document_id)
    REFERENCES public.kb_documents(project_id, id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.kb_document_versions IS '知识文档版本；修订追加新版本，current 唯一';
