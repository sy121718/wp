-- table: doc_corrections（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase ddl
-- 单据更正的版本记录：追加式，禁止改删。
-- 一次「更正」= 同事务内先写本表一行（before/after/diff），再 SET LOCAL app.correction_id，
-- 可冻结表的防篡改触发器据此放行那一次 UPDATE。
CREATE TABLE public.doc_corrections (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid,
    doc_type text NOT NULL,
    doc_id text NOT NULL,
    version integer NOT NULL,
    before_snapshot jsonb DEFAULT '{}'::jsonb NOT NULL,
    after_snapshot jsonb DEFAULT '{}'::jsonb NOT NULL,
    diff jsonb DEFAULT '{}'::jsonb NOT NULL,
    reason text NOT NULL,
    attachment_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    operator_id text DEFAULT ''::text NOT NULL,
    operator_name text DEFAULT ''::text NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT ck_doc_corrections_keys CHECK (((btrim(doc_type) <> ''::text) AND (btrim(doc_id) <> ''::text))),
    CONSTRAINT ck_doc_corrections_reason CHECK ((btrim(reason) <> ''::text)),
    CONSTRAINT ck_doc_corrections_version CHECK ((version > 0))
);

CREATE TRIGGER trg_doc_corrections_append_only BEFORE DELETE OR UPDATE ON public.doc_corrections FOR EACH ROW EXECUTE FUNCTION public.doc_corrections_append_only();

-- 工程隔离：project_id 可空（非工程单据的更正行），用「全局行逃生」谓词，
-- 工程内的更正记录只对本工程可见。
ALTER TABLE ONLY public.doc_corrections FORCE ROW LEVEL SECURITY;

ALTER TABLE public.doc_corrections ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.doc_corrections USING (((project_id IS NULL) OR (project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid))) WITH CHECK (((project_id IS NULL) OR (project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)));

-- @phase constr
ALTER TABLE ONLY public.doc_corrections
    ADD CONSTRAINT doc_corrections_pkey PRIMARY KEY (id);

-- 同一单据的版本号唯一（版本按单据递增，防止并发写出两个 v2）。
CREATE UNIQUE INDEX uq_doc_corrections_version ON public.doc_corrections USING btree (doc_type, doc_id, version);

-- @phase idx
CREATE INDEX idx_doc_corrections_doc ON public.doc_corrections USING btree (doc_type, doc_id, create_time DESC);

CREATE INDEX idx_doc_corrections_project ON public.doc_corrections USING btree (project_id, create_time DESC);

-- @phase comment
COMMENT ON TABLE public.doc_corrections IS '单据更正版本（追加式，禁止改删）：一次更正一行，记录 before/after/diff 与原因';

COMMENT ON COLUMN public.doc_corrections.doc_type IS '单据类型标识（与可冻结表约定的类型名对应，如 order / purchase_order）';

COMMENT ON COLUMN public.doc_corrections.doc_id IS '单据 id（文本形式，兼容 uuid 与 bigint）';

COMMENT ON COLUMN public.doc_corrections.version IS '该单据的更正版本号，从 1 递增；(doc_type, doc_id, version) 唯一';

COMMENT ON COLUMN public.doc_corrections.diff IS '本次更正实际改动的字段与旧值/新值（白名单内字段）';
