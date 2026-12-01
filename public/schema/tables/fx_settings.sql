-- table: fx_settings（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase ddl
-- 汇率同步设置：每工程一行，类型化列 + CHECK，不放 JSON 键值袋。
CREATE TABLE public.fx_settings (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    auto_sync_enabled boolean DEFAULT true NOT NULL,
    provider text DEFAULT 'ecb'::text NOT NULL,
    deviation_threshold_pct integer DEFAULT 20 NOT NULL,
    stale_alert_days integer DEFAULT 3 NOT NULL,
    block_on_stale boolean DEFAULT false NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT fx_settings_deviation_check CHECK (((deviation_threshold_pct > 0) AND (deviation_threshold_pct <= 100))),
    CONSTRAINT fx_settings_stale_days_check CHECK ((stale_alert_days >= 0))
);

ALTER TABLE ONLY public.fx_settings FORCE ROW LEVEL SECURITY;

ALTER TABLE public.fx_settings ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.fx_settings USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.fx_settings
    ADD CONSTRAINT fx_settings_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.fx_settings
    ADD CONSTRAINT uq_fx_settings_project UNIQUE (project_id);

-- @phase fk
ALTER TABLE ONLY public.fx_settings
    ADD CONSTRAINT fx_settings_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.fx_settings IS '汇率同步设置（每工程一行，类型化列）';

COMMENT ON COLUMN public.fx_settings.auto_sync_enabled IS '是否启用每日自动同步';

COMMENT ON COLUMN public.fx_settings.provider IS '汇率提供方标识（RateProvider 实现名）';

COMMENT ON COLUMN public.fx_settings.deviation_threshold_pct IS '偏离阈值（百分比）：新汇率相对上一条偏离超过该值时暂不入表，转待人工确认';

COMMENT ON COLUMN public.fx_settings.stale_alert_days IS '过期告警天数：最新汇率生效超过该天数视为过期';

COMMENT ON COLUMN public.fx_settings.block_on_stale IS '过期是否阻断：true 时取过期汇率按业务错误拒绝';
