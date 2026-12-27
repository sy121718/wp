-- table: cart_snapshots（弃购购物车快照：每工程每个访客一行，active → abandoned / completed / cleared）

-- @phase ddl
CREATE TABLE public.cart_snapshots (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    site_id uuid NOT NULL,
    visitor_key text NOT NULL,
    items jsonb DEFAULT '[]'::jsonb NOT NULL,
    line_count integer DEFAULT 0 NOT NULL,
    item_count integer DEFAULT 0 NOT NULL,
    total bigint DEFAULT 0 NOT NULL,
    currency text DEFAULT ''::text NOT NULL,
    status text DEFAULT 'active'::text NOT NULL,
    last_active_at timestamp with time zone DEFAULT now() NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL,
    recovery_coupon_code text DEFAULT ''::text NOT NULL,
    recovery_email_sent_at timestamp with time zone,
    recovered_at timestamp with time zone,
    recovery_attempts integer DEFAULT 0 NOT NULL,
    email text DEFAULT ''::text NOT NULL,
    user_id bigint,
    last_order_id bigint,
    CONSTRAINT cart_snapshots_status_check CHECK ((status = ANY (ARRAY['active'::text, 'abandoned'::text, 'completed'::text, 'cleared'::text]))),
    CONSTRAINT cart_snapshots_counts_check CHECK (((line_count >= 0) AND (item_count >= 0) AND (total >= 0))),
    CONSTRAINT cart_snapshots_recovery_attempts_check CHECK ((recovery_attempts >= 0))
);

ALTER TABLE ONLY public.cart_snapshots FORCE ROW LEVEL SECURITY;

ALTER TABLE public.cart_snapshots ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.cart_snapshots USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.cart_snapshots
    ADD CONSTRAINT cart_snapshots_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.cart_snapshots
    ADD CONSTRAINT uq_cart_snapshots_project_site_visitor UNIQUE (project_id, site_id, visitor_key);

ALTER TABLE public.cart_snapshots ADD CONSTRAINT uq_cart_snapshots_scope UNIQUE(id,project_id,site_id);

-- @phase idx
CREATE INDEX idx_cart_snapshots_project_status ON public.cart_snapshots USING btree (project_id, status, last_active_at DESC);

CREATE INDEX idx_cart_snapshots_site_status ON public.cart_snapshots USING btree (project_id, site_id, status, last_active_at DESC);

CREATE INDEX idx_cart_snapshots_project_user ON public.cart_snapshots USING btree (project_id, user_id) WHERE (user_id IS NOT NULL);

CREATE INDEX idx_cart_snapshots_project_email ON public.cart_snapshots USING btree (project_id, lower(email)) WHERE (email <> ''::text);

-- @phase fk
ALTER TABLE ONLY public.cart_snapshots
    ADD CONSTRAINT cart_snapshots_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.cart_snapshots
    ADD CONSTRAINT cart_snapshots_site_project_fkey FOREIGN KEY (site_id, project_id) REFERENCES public.sites(id, project_id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.cart_snapshots IS '购物车快照（弃购追踪）：每工程每个访客一行；超过判定分钟仍为 active 即视为弃购';
COMMENT ON COLUMN public.cart_snapshots.visitor_key IS '匿名访客标识（取自访客 cookie gw_vis 的工程内哈希）';
COMMENT ON COLUMN public.cart_snapshots.items IS '购物车行快照：[{variantId, quantity}]';
COMMENT ON COLUMN public.cart_snapshots.status IS 'active（在途）/ abandoned（已判定弃购）/ completed（已下单）/ cleared（已清空）';
COMMENT ON COLUMN public.cart_snapshots.recovery_coupon_code IS '为该快照生成的召回优惠券码（空=未生成）';
COMMENT ON COLUMN public.cart_snapshots.recovery_email_sent_at IS '最近一次发送挽回邮件的时间';
COMMENT ON COLUMN public.cart_snapshots.recovered_at IS '弃购后回来下单的时间';
COMMENT ON COLUMN public.cart_snapshots.recovery_attempts IS '已发起的挽回动作次数';
COMMENT ON COLUMN public.cart_snapshots.email IS '访客在结算流程里填写的邮箱（用于召回邮件；下单前也会尽力记录）';
COMMENT ON COLUMN public.cart_snapshots.user_id IS '已登录访客对应的客户 user_id（匿名加购为空）';
COMMENT ON COLUMN public.cart_snapshots.last_order_id IS '该快照转化成交后的订单 ID（空=未成交）';
