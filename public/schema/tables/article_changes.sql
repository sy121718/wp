-- table: article_changes

-- @phase ddl
CREATE TABLE public.article_changes (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id uuid NOT NULL,
    article_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('create', 'update', 'category', 'visual')),
    operator_id bigint NOT NULL DEFAULT 0,
    operator_name text NOT NULL DEFAULT '',
    changes jsonb NOT NULL CHECK (jsonb_typeof(changes) = 'array' AND jsonb_array_length(changes) > 0),
    create_time timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE public.article_changes ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.article_changes FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.article_changes
    USING (project_id = NULLIF(current_setting('app.project_id', true), '')::uuid)
    WITH CHECK (project_id = NULLIF(current_setting('app.project_id', true), '')::uuid);

-- @phase idx
CREATE INDEX idx_article_changes_history ON public.article_changes (project_id, article_id, id DESC);
CREATE UNIQUE INDEX uq_article_changes_create ON public.article_changes (project_id, article_id) WHERE kind = 'create';

-- @phase fk
ALTER TABLE public.article_changes ADD CONSTRAINT article_changes_article_fkey
    FOREIGN KEY (article_id) REFERENCES public.contents(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.article_changes IS '文章每次有效保存的修改人和字段差异，随文章删除';
