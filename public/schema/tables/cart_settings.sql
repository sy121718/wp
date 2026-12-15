-- table: cart_settings（购物车/弃购设置：每工程一行）

-- @phase ddl
CREATE TABLE public.cart_settings (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    tracking_enabled boolean DEFAULT true NOT NULL,
    abandon_after_minutes integer DEFAULT 60 NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL,
    recovery_enabled boolean DEFAULT false NOT NULL,
    recovery_coupon_enabled boolean DEFAULT false NOT NULL,
    recovery_coupon_type text DEFAULT 'fixed'::text NOT NULL,
    recovery_coupon_amount integer DEFAULT 0 NOT NULL,
    recovery_coupon_expire_days integer DEFAULT 7 NOT NULL,
    recovery_email_enabled boolean DEFAULT false NOT NULL,
    recovery_email_template_key text DEFAULT 'cart_abandoned'::text NOT NULL,
    CONSTRAINT cart_settings_minutes_check CHECK (((abandon_after_minutes >= 5) AND (abandon_after_minutes <= 10080))),
    CONSTRAINT cart_settings_recovery_type_check CHECK ((recovery_coupon_type = ANY (ARRAY['fixed'::text, 'percent'::text]))),
    CONSTRAINT cart_settings_recovery_amount_check CHECK ((recovery_coupon_amount >= 0)),
    CONSTRAINT cart_settings_recovery_expire_check CHECK (((recovery_coupon_expire_days >= 1) AND (recovery_coupon_expire_days <= 365)))
);

ALTER TABLE ONLY public.cart_settings FORCE ROW LEVEL SECURITY;

ALTER TABLE public.cart_settings ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.cart_settings USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.cart_settings
    ADD CONSTRAINT cart_settings_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.cart_settings
    ADD CONSTRAINT uq_cart_settings_project UNIQUE (project_id);

-- @phase fk
ALTER TABLE ONLY public.cart_settings
    ADD CONSTRAINT cart_settings_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.cart_settings IS '购物车与弃购设置（每工程一行）';
COMMENT ON COLUMN public.cart_settings.tracking_enabled IS '是否记录购物车快照以追踪弃购';
COMMENT ON COLUMN public.cart_settings.abandon_after_minutes IS '购物车最后活跃超过该分钟数且未下单即视为弃购（5–10080）';
COMMENT ON COLUMN public.cart_settings.recovery_enabled IS '是否允许对弃购快照发起挽回';
COMMENT ON COLUMN public.cart_settings.recovery_coupon_enabled IS '挽回复用：是否生成召回优惠券';
COMMENT ON COLUMN public.cart_settings.recovery_coupon_type IS '召回券折扣类型：fixed（减免金额）/ percent（百分比）';
COMMENT ON COLUMN public.cart_settings.recovery_coupon_amount IS '召回券面额：fixed 为分，percent 为百分比';
COMMENT ON COLUMN public.cart_settings.recovery_coupon_expire_days IS '召回券有效期（天，1–365）';
COMMENT ON COLUMN public.cart_settings.recovery_email_enabled IS '挽回复用：是否可发挽回邮件';
COMMENT ON COLUMN public.cart_settings.recovery_email_template_key IS '召回邮件使用的邮件模板 key（mail_templates.template_key）';
