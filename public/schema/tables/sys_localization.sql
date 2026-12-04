-- table: sys_localization（内容本地化槽位：已审生效值 approved_* 与待审草稿 draft_* 双侧分离）

-- @phase ddl
CREATE TABLE public.sys_localization (
    project_id uuid NOT NULL,
    entity_type text NOT NULL,
    entity_id text NOT NULL,
    slot_path text NOT NULL,
    lang text NOT NULL,
    field_kind text NOT NULL,
    approved_text text,
    approved_source_hash text,
    approved_source_text text,
    approved_engine text,
    approved_at timestamp with time zone,
    draft_text text,
    draft_source_hash text,
    draft_engine text,
    draft_job_id text,
    draft_updated_at timestamp with time zone,
    row_token uuid NOT NULL,
    version bigint DEFAULT 1 NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE ONLY public.sys_localization FORCE ROW LEVEL SECURITY;

ALTER TABLE public.sys_localization ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.sys_localization USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.sys_localization
    ADD CONSTRAINT pk_sys_localization PRIMARY KEY (project_id, entity_type, entity_id, slot_path, lang);

ALTER TABLE ONLY public.sys_localization
    ADD CONSTRAINT ck_sys_l10n_kind CHECK ((field_kind = ANY (ARRAY['plain'::text, 'text'::text, 'html'::text, 'media'::text, 'url'::text, 'slug'::text])));

ALTER TABLE ONLY public.sys_localization
    ADD CONSTRAINT ck_sys_l10n_approved CHECK ((((approved_text IS NULL) AND (approved_source_hash IS NULL) AND (approved_source_text IS NULL) AND (approved_engine IS NULL) AND (approved_at IS NULL)) OR ((approved_text IS NOT NULL) AND (approved_source_hash IS NOT NULL) AND (approved_source_text IS NOT NULL) AND (approved_engine IS NOT NULL) AND (approved_at IS NOT NULL) AND (approved_text <> ''::text) AND (approved_source_hash ~ '^[0-9a-f]{64}$'::text) AND (approved_engine = ANY (ARRAY['manual'::text, 'ai'::text, 'import'::text, 'po'::text])))));

ALTER TABLE ONLY public.sys_localization
    ADD CONSTRAINT ck_sys_l10n_draft CHECK ((((draft_text IS NULL) AND (draft_source_hash IS NULL) AND (draft_engine IS NULL) AND (draft_job_id IS NULL) AND (draft_updated_at IS NULL)) OR ((draft_text IS NOT NULL) AND (draft_source_hash IS NOT NULL) AND (draft_engine IS NOT NULL) AND (draft_updated_at IS NOT NULL) AND (draft_text <> ''::text) AND (draft_source_hash ~ '^[0-9a-f]{64}$'::text) AND (draft_engine = ANY (ARRAY['manual'::text, 'ai'::text, 'import'::text, 'po'::text])) AND (((draft_engine = 'ai'::text) AND (draft_job_id IS NOT NULL) AND (draft_job_id <> ''::text)) OR ((draft_engine <> 'ai'::text) AND (draft_job_id IS NULL))))));

ALTER TABLE ONLY public.sys_localization
    ADD CONSTRAINT ck_sys_l10n_version CHECK ((version > 0));

ALTER TABLE ONLY public.sys_localization
    ADD CONSTRAINT ck_sys_l10n_nonempty CHECK ((approved_text IS NOT NULL) OR (draft_text IS NOT NULL));

-- @phase idx
CREATE INDEX idx_sys_l10n_entity_lang ON public.sys_localization USING btree (project_id, entity_type, entity_id, lang);

CREATE INDEX idx_sys_l10n_tm ON public.sys_localization USING btree (project_id, approved_source_hash, lang) WHERE (approved_text IS NOT NULL);

-- @phase fk
ALTER TABLE ONLY public.sys_localization
    ADD CONSTRAINT sys_localization_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.sys_localization IS '内容本地化槽位：approved_* 为已审生效值（构建只读此侧），draft_* 为待审草稿';

COMMENT ON COLUMN public.sys_localization.entity_type IS '实体类型：page / block / presentation / 业务实体类型';

COMMENT ON COLUMN public.sys_localization.entity_id IS '实体标识；归属由 Provider 校验，工程过滤不替代操作授权';

COMMENT ON COLUMN public.sys_localization.slot_path IS '槽位路径：<node_id>.<prop> 或 <node_id>.<sliceA>.<idA>.<prop>';

COMMENT ON COLUMN public.sys_localization.field_kind IS 'plain | text | html | media | url | slug，与 l10n Struct Tag 声明一致';

COMMENT ON COLUMN public.sys_localization.row_token IS '每次 INSERT 生成新值；删除重建不复用，用于并发写与迟到回写比对';

COMMENT ON COLUMN public.sys_localization.version IS '乐观锁版本；任何一次写入递增，人工保存与审核草稿均以 token + version 为条件';

COMMENT ON INDEX public.idx_sys_l10n_tm IS '翻译记忆查询：按已审源哈希 + 语言取历史译文';
