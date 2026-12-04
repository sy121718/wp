-- table: sys_l10n_job（AI 预译作业：幂等去重、租约领取、取消与限额的持久事实）

-- @phase ddl
CREATE TABLE public.sys_l10n_job (
    id uuid NOT NULL,
    project_id uuid NOT NULL,
    entity_type text NOT NULL,
    entity_id text NOT NULL,
    slot_path text NOT NULL,
    lang text NOT NULL,
    field_kind text NOT NULL,
    source_hash text NOT NULL,
    mode text NOT NULL,
    status text NOT NULL,
    attempt integer DEFAULT 0 NOT NULL,
    job_token uuid,
    provider_key text,
    model text,
    error_key text,
    output_bytes integer,
    create_by bigint DEFAULT 0 NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL,
    started_at timestamp with time zone,
    finished_at timestamp with time zone
);

ALTER TABLE ONLY public.sys_l10n_job FORCE ROW LEVEL SECURITY;

ALTER TABLE public.sys_l10n_job ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.sys_l10n_job USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.sys_l10n_job
    ADD CONSTRAINT pk_sys_l10n_job PRIMARY KEY (id);

ALTER TABLE ONLY public.sys_l10n_job
    ADD CONSTRAINT ck_sys_l10n_job_kind CHECK ((field_kind = ANY (ARRAY['plain'::text, 'text'::text, 'html'::text, 'media'::text, 'url'::text, 'slug'::text])));

ALTER TABLE ONLY public.sys_l10n_job
    ADD CONSTRAINT ck_sys_l10n_job_mode CHECK ((mode = ANY (ARRAY['auto'::text, 'manual'::text, 'batch'::text])));

ALTER TABLE ONLY public.sys_l10n_job
    ADD CONSTRAINT ck_sys_l10n_job_status CHECK ((status = ANY (ARRAY['pending'::text, 'running'::text, 'done'::text, 'failed'::text, 'skipped'::text, 'canceled'::text])));

ALTER TABLE ONLY public.sys_l10n_job
    ADD CONSTRAINT ck_sys_l10n_job_hash CHECK ((source_hash ~ '^[0-9a-f]{64}$'::text));

ALTER TABLE ONLY public.sys_l10n_job
    ADD CONSTRAINT ck_sys_l10n_job_attempt CHECK ((attempt >= 0));

-- @phase idx
CREATE UNIQUE INDEX uq_sys_l10n_job_active ON public.sys_l10n_job USING btree (project_id, entity_type, entity_id, slot_path, lang, source_hash) WHERE (status = ANY (ARRAY['pending'::text, 'running'::text]));

CREATE INDEX idx_sys_l10n_job_queue ON public.sys_l10n_job USING btree (project_id, status, create_time);

CREATE INDEX idx_sys_l10n_job_entity ON public.sys_l10n_job USING btree (project_id, entity_type, entity_id, lang);

-- @phase fk
ALTER TABLE ONLY public.sys_l10n_job
    ADD CONSTRAINT sys_l10n_job_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.sys_l10n_job IS 'AI 预译作业：同一 (project, entity, slot, lang, source_hash) 同时只允许一条 pending/running，天然幂等去重';

COMMENT ON COLUMN public.sys_l10n_job.source_hash IS '派发时的主语言源文哈希；回调时与当前源文比对，不匹配即丢弃（原文已再变）';

COMMENT ON COLUMN public.sys_l10n_job.mode IS 'auto 事件驱动 / manual 单条手动 / batch 批量预译';

COMMENT ON COLUMN public.sys_l10n_job.status IS 'pending 待领取 / running 已领取 / done 已写草稿 / failed 调用失败 / skipped 前提已失效 / canceled 人工取消';

COMMENT ON COLUMN public.sys_l10n_job.job_token IS '领取租约 token：worker 崩溃后超时可被重新领取，旧租约的回调不可写';

COMMENT ON INDEX public.uq_sys_l10n_job_active IS '幂等去重：同一槽位同一源文同时只有一条活动作业';
