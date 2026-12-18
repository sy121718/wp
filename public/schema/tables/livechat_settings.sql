-- table: livechat_settings（在线客服悬浮球、销售路由与 AI 兜底配置表，带工程隔离 RLS）

-- @phase ddl
CREATE TABLE public.livechat_settings (
    project_id uuid NOT NULL,
    enabled boolean DEFAULT false NOT NULL,
    widget_title character varying(80) DEFAULT '在线客服'::character varying NOT NULL,
    welcome_text character varying(400) DEFAULT '您好！请问有什么可以帮您的？'::character varying NOT NULL,
    theme_color character varying(32) DEFAULT '#2563eb'::character varying NOT NULL,
    "position" character varying(24) DEFAULT 'bottom-right'::character varying NOT NULL,
    handoff_enabled boolean DEFAULT true NOT NULL,
    role_code character varying(64) DEFAULT 'sales'::character varying NOT NULL,
    first_reply_timeout_sec integer DEFAULT 60 NOT NULL,
    max_concurrent integer DEFAULT 5 NOT NULL,
    max_consecutive_timeouts integer DEFAULT 2 NOT NULL,
    daily_ai_token_budget integer DEFAULT 200000 NOT NULL,
    handoff_keywords_json jsonb DEFAULT '["人工", "客服", "转人工", "投诉", "报价"]'::jsonb NOT NULL,
    system_prompt text DEFAULT ''::text NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE ONLY public.livechat_settings FORCE ROW LEVEL SECURITY;
ALTER TABLE public.livechat_settings ENABLE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.livechat_settings
    USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid))
    WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.livechat_settings
    ADD CONSTRAINT livechat_settings_pkey PRIMARY KEY (project_id);

-- @phase fk
ALTER TABLE ONLY public.livechat_settings
    ADD CONSTRAINT livechat_settings_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.livechat_settings IS '在线客服悬浮球样式、销售角色池路由与超时AI兜底配置；按工程隔离 RLS';
