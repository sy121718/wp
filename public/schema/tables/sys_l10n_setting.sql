-- table: sys_l10n_setting（工程级 AI 预译开关与限额）

-- @phase ddl
CREATE TABLE public.sys_l10n_setting (
    project_id uuid NOT NULL,
    auto_translate boolean DEFAULT false NOT NULL,
    provider_key text DEFAULT ''::text NOT NULL,
    model text DEFAULT ''::text NOT NULL,
    max_concurrency integer DEFAULT 2 NOT NULL,
    batch_limit integer DEFAULT 20 NOT NULL,
    version bigint DEFAULT 1 NOT NULL,
    update_by bigint DEFAULT 0 NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE ONLY public.sys_l10n_setting FORCE ROW LEVEL SECURITY;

ALTER TABLE public.sys_l10n_setting ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.sys_l10n_setting USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.sys_l10n_setting
    ADD CONSTRAINT pk_sys_l10n_setting PRIMARY KEY (project_id);

ALTER TABLE ONLY public.sys_l10n_setting
    ADD CONSTRAINT ck_sys_l10n_setting_concurrency CHECK (((max_concurrency >= 1) AND (max_concurrency <= 8)));

ALTER TABLE ONLY public.sys_l10n_setting
    ADD CONSTRAINT ck_sys_l10n_setting_batch CHECK (((batch_limit >= 1) AND (batch_limit <= 100)));

ALTER TABLE ONLY public.sys_l10n_setting
    ADD CONSTRAINT ck_sys_l10n_setting_version CHECK ((version > 0));

-- @phase fk
ALTER TABLE ONLY public.sys_l10n_setting
    ADD CONSTRAINT sys_l10n_setting_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.sys_l10n_setting IS '工程级 AI 预译设置；无行即默认值（关闭、provider 由 AI 模块择优、并发 2、单批 20）';

COMMENT ON COLUMN public.sys_l10n_setting.auto_translate IS '事件驱动开关：主语言保存/发布出现 missing 或 stale 槽位时派发预译；默认关闭';

COMMENT ON COLUMN public.sys_l10n_setting.max_concurrency IS '同一工程同时执行的 AI 作业上限（1–8）';

COMMENT ON COLUMN public.sys_l10n_setting.batch_limit IS '单次批量预译最多入队的槽位数（1–100）';
