-- table: contents（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase ddl
CREATE TABLE public.contents (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    entity_type text NOT NULL,
    slug text NOT NULL,
    revision bigint DEFAULT 1 NOT NULL,
    data jsonb DEFAULT '{}'::jsonb NOT NULL,
    create_time timestamp with time zone DEFAULT now() CONSTRAINT contents_created_at_not_null NOT NULL,
    update_time timestamp with time zone DEFAULT now() CONSTRAINT contents_updated_at_not_null NOT NULL,
    title text GENERATED ALWAYS AS ((data ->> 'title'::text)) STORED,
    meta jsonb DEFAULT '{}'::jsonb NOT NULL,
    item jsonb DEFAULT '{}'::jsonb NOT NULL,
    CONSTRAINT contents_entity_type_check CHECK ((entity_type = ANY (ARRAY['article'::text, 'article_category'::text])))
);

ALTER TABLE public.contents FORCE ROW LEVEL SECURITY;

CREATE UNIQUE INDEX uq_contents_project_type_slug ON public.contents USING btree (project_id, entity_type, slug);

ALTER TABLE public.contents ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.contents USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.contents
    ADD CONSTRAINT contents_pkey PRIMARY KEY (id);

-- @phase fk
ALTER TABLE ONLY public.contents
    ADD CONSTRAINT contents_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;

-- @phase idx
CREATE INDEX idx_contents_body_block ON public.contents (project_id, btrim(data->>'bodyBlockId')) WHERE entity_type = 'article' AND data->>'bodyBlockId' IS NOT NULL;

CREATE INDEX idx_contents_category_ids ON public.contents USING gin (((data -> 'categoryIds'::text)) jsonb_path_ops) WHERE (entity_type = 'article'::text);

CREATE INDEX idx_contents_title_trgm ON public.contents USING gin (title ext_shared.gin_trgm_ops);

CREATE INDEX idx_contents_project_type_updated ON public.contents USING btree (project_id, entity_type, update_time DESC, id DESC);

-- @phase comment
COMMENT ON TABLE public.contents IS 'CMS 内容实体（0-A2 content 模块，docs/02-domain.md）；按工程隔离（RLS project_isolation）';

COMMENT ON COLUMN public.contents.title IS '由 data->>''title'' 生成的查询列（审计 DB-024）：只读，供检索与排序用；写入仍只写 data';
