-- table: order_settings（类型化订单设置：每工程一行；修改写 setting_audit_logs）

-- @phase ddl
CREATE TABLE public.order_settings (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    unpaid_cancel_minutes integer DEFAULT 30 NOT NULL,
    pending_remind_days integer DEFAULT 3 NOT NULL,
    return_window_days integer DEFAULT 7 NOT NULL,
    order_no_prefix text DEFAULT ''::text NOT NULL,
    auto_finish_enabled boolean DEFAULT false NOT NULL,
    auto_finish_days integer DEFAULT 14 NOT NULL,
    allow_unreserved_order boolean DEFAULT false NOT NULL,
    auto_dispatch_on_reserved boolean DEFAULT false NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL,
    notify_templates jsonb DEFAULT '{}'::jsonb NOT NULL,
    CONSTRAINT order_settings_unpaid_check CHECK ((unpaid_cancel_minutes > 0)),
    CONSTRAINT order_settings_remind_check CHECK ((pending_remind_days >= 0)),
    CONSTRAINT order_settings_window_check CHECK ((return_window_days >= 0)),
    CONSTRAINT order_settings_auto_finish_days_check CHECK ((auto_finish_days >= 1 AND auto_finish_days <= 365))
);

ALTER TABLE ONLY public.order_settings FORCE ROW LEVEL SECURITY;

CREATE UNIQUE INDEX uq_order_settings_project ON public.order_settings USING btree (project_id);

ALTER TABLE public.order_settings ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.order_settings USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.order_settings
    ADD CONSTRAINT order_settings_pkey PRIMARY KEY (id);

-- @phase fk
ALTER TABLE ONLY public.order_settings
    ADD CONSTRAINT order_settings_project_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id);

-- @phase comment
COMMENT ON TABLE public.order_settings IS '订单设置：未支付自动取消时长、待完结提醒天数、退货窗口天数、订单号前缀';

COMMENT ON COLUMN public.order_settings.allow_unreserved_order IS '允许缺货保留订单：库存不足时保留订单并标记 reserve_status=failed，待补库后重试预占';

COMMENT ON COLUMN public.order_settings.auto_dispatch_on_reserved IS '预占充足自动推仓：已支付且已预占且仓库 SKU 正常时自动生成默认单包并推送待发包';
