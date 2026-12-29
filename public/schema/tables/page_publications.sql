-- table: page_publications（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase ddl
CREATE TABLE public.page_publications (
    page_id uuid NOT NULL,
    lang text NOT NULL,
    active_path text,
    artifact_id uuid,
    artifact_hash text DEFAULT ''::text NOT NULL,
    published_at timestamp with time zone,
    update_time timestamp with time zone CONSTRAINT page_publications_updated_at_not_null NOT NULL,
    receipt_id bigint,
    input_version bigint DEFAULT 0 NOT NULL,
    slot text NOT NULL,
    draft_version bigint,
    CONSTRAINT page_publications_slot_check CHECK (
        (slot = 'live' AND active_path IS NOT NULL AND published_at IS NOT NULL AND draft_version IS NULL)
        OR (slot = 'staged' AND active_path IS NULL AND published_at IS NULL AND receipt_id IS NULL
            AND input_version = 0 AND artifact_id IS NOT NULL AND draft_version IS NOT NULL)
    )
);

-- @phase constr
ALTER TABLE ONLY public.page_publications
    ADD CONSTRAINT page_publications_pkey PRIMARY KEY (page_id, lang, slot);

-- @phase comment
COMMENT ON TABLE public.page_publications IS '页面每语言的线上与暂存产物，可同时存在并独立更新';

COMMENT ON COLUMN public.page_publications.slot IS 'live 为已激活的线上产物，staged 为待发布的暂存产物';

COMMENT ON COLUMN public.page_publications.draft_version IS '暂存产物对应的草稿版本，线上为 NULL';

COMMENT ON COLUMN public.page_publications.artifact_hash IS '该语言对应产物的内容 hash（回滚/校验用）';

COMMENT ON COLUMN public.page_publications.input_version IS '该语言激活产物对齐的页面输入代次（多语全部对齐当前 input_version 才允许清除 pages.stale）';

COMMENT ON COLUMN public.page_publications.receipt_id IS '成功激活该语言产物的发布回执 id（复用预登记回执 ID 作为 attempt 身份）；NULL = 历史行，收敛退既有判据';
