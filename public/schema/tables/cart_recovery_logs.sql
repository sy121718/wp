-- table: cart_recovery_logs（弃购挽回动作流水：发券 / 发邮件 / 人工备注 / 电话回访）

-- @phase ddl
CREATE TABLE public.cart_recovery_logs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    snapshot_id uuid NOT NULL,
    user_id bigint,
    order_id bigint,
    action_type text NOT NULL,
    coupon_code text DEFAULT ''::text NOT NULL,
    status text DEFAULT 'sent'::text NOT NULL,
    note text DEFAULT ''::text NOT NULL,
    operator_id bigint DEFAULT 0 NOT NULL,
    operator_name text DEFAULT ''::text NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT cart_recovery_logs_action_type_check CHECK ((action_type = ANY (ARRAY['coupon'::text, 'email'::text, 'note'::text, 'call'::text]))),
    CONSTRAINT cart_recovery_logs_status_check CHECK ((status = ANY (ARRAY['sent'::text, 'failed'::text, 'recorded'::text, 'converted'::text])))
);

ALTER TABLE ONLY public.cart_recovery_logs FORCE ROW LEVEL SECURITY;

ALTER TABLE public.cart_recovery_logs ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.cart_recovery_logs USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.cart_recovery_logs
    ADD CONSTRAINT cart_recovery_logs_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_cart_recovery_logs_project_snapshot ON public.cart_recovery_logs USING btree (project_id, snapshot_id, create_time DESC);

CREATE INDEX idx_cart_recovery_logs_project_user ON public.cart_recovery_logs USING btree (project_id, user_id, create_time DESC) WHERE (user_id IS NOT NULL);

-- @phase fk
ALTER TABLE ONLY public.cart_recovery_logs
    ADD CONSTRAINT cart_recovery_logs_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.cart_recovery_logs
    ADD CONSTRAINT cart_recovery_logs_snapshot_id_fkey FOREIGN KEY (snapshot_id) REFERENCES public.cart_snapshots(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.cart_recovery_logs IS '弃购挽回动作流水：记录每条购物车快照的发券、邮件召回及人工跟进动作';
COMMENT ON COLUMN public.cart_recovery_logs.snapshot_id IS '关联的购物车快照 ID';
COMMENT ON COLUMN public.cart_recovery_logs.user_id IS '关联的客户 user_id（匿名访客为空）';
COMMENT ON COLUMN public.cart_recovery_logs.order_id IS '关联的成交订单 ID（如有）';
COMMENT ON COLUMN public.cart_recovery_logs.action_type IS '挽回动作类型：coupon（发券）/ email（邮件）/ note（备注）/ call（电话回访）';
COMMENT ON COLUMN public.cart_recovery_logs.coupon_code IS '关联的召回优惠券码（如有）';
COMMENT ON COLUMN public.cart_recovery_logs.status IS '动作状态：sent（已发送）/ failed（失败）/ recorded（已登记）/ converted（已挽回成交）';
COMMENT ON COLUMN public.cart_recovery_logs.note IS '人工跟进备注或动作说明';
COMMENT ON COLUMN public.cart_recovery_logs.operator_id IS '操作人 ID（系统自动挽回为 0）';
COMMENT ON COLUMN public.cart_recovery_logs.operator_name IS '操作人名称（系统自动挽回为 system）';
