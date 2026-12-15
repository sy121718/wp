-- table: order_notify_settings（订单状态通知：每个状态用哪个邮件模板，空串 = 不发）

-- @phase ddl
CREATE TABLE public.order_notify_settings (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    pending_tpl text DEFAULT ''::text NOT NULL,
    paid_tpl text DEFAULT 'order_confirmed'::text NOT NULL,
    processing_tpl text DEFAULT ''::text NOT NULL,
    shipped_tpl text DEFAULT 'order_shipped'::text NOT NULL,
    completed_tpl text DEFAULT ''::text NOT NULL,
    cancelled_tpl text DEFAULT ''::text NOT NULL,
    refunded_tpl text DEFAULT 'order_refunded'::text NOT NULL,
    note_tpl text DEFAULT ''::text NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE ONLY public.order_notify_settings FORCE ROW LEVEL SECURITY;

ALTER TABLE public.order_notify_settings ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.order_notify_settings USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.order_notify_settings
    ADD CONSTRAINT order_notify_settings_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.order_notify_settings
    ADD CONSTRAINT uq_order_notify_settings_project UNIQUE (project_id);

-- @phase fk
ALTER TABLE ONLY public.order_notify_settings
    ADD CONSTRAINT order_notify_settings_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.order_notify_settings IS '订单状态通知设置（每工程一行）：每个状态选一个邮件模板 key，空串表示该状态不发邮件';
COMMENT ON COLUMN public.order_notify_settings.pending_tpl IS '订单待处理（pending）通知模板 key，默认空（不发）';
COMMENT ON COLUMN public.order_notify_settings.paid_tpl IS '订单已付款通知模板 key，默认 order_confirmed';
COMMENT ON COLUMN public.order_notify_settings.processing_tpl IS '订单处理中（ready_to_ship/部分发货）通知模板 key，默认空（不发）';
COMMENT ON COLUMN public.order_notify_settings.shipped_tpl IS '订单已发货通知模板 key，默认 order_shipped';
COMMENT ON COLUMN public.order_notify_settings.completed_tpl IS '订单已完成通知模板 key，默认空（不发）';
COMMENT ON COLUMN public.order_notify_settings.cancelled_tpl IS '订单已取消通知模板 key，默认空（不发）';
COMMENT ON COLUMN public.order_notify_settings.refunded_tpl IS '订单已退款通知模板 key，默认 order_refunded';
COMMENT ON COLUMN public.order_notify_settings.note_tpl IS '订单留言通知模板 key，默认空（不发）';
