-- @phase ddl
CREATE TABLE public.payment_channels (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    code character varying(40) NOT NULL,
    driver character varying(32) NOT NULL,
    title character varying(80) NOT NULL,
    description character varying(300) DEFAULT '' NOT NULL,
    icon_url character varying(255) DEFAULT '' NOT NULL,
    enabled boolean DEFAULT false NOT NULL,
    mode character varying(16) DEFAULT 'sandbox' NOT NULL,
    sort integer DEFAULT 100 NOT NULL,
    supported_currencies jsonb DEFAULT '[]'::jsonb NOT NULL,
    min_amount bigint DEFAULT 0 NOT NULL,
    max_amount bigint DEFAULT 0 NOT NULL,
    fee_rate_bps integer DEFAULT 0 NOT NULL,
    fee_fixed_cents bigint DEFAULT 0 NOT NULL,
    public_config jsonb DEFAULT '{}'::jsonb NOT NULL,
    encrypted_secrets text DEFAULT '' NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE public.payment_channels ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.payment_channels FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.payment_channels
    USING (project_id = NULLIF(current_setting('app.project_id', true), '')::uuid)
    WITH CHECK (project_id = NULLIF(current_setting('app.project_id', true), '')::uuid);

-- @phase constr
ALTER TABLE public.payment_channels
    ADD CONSTRAINT payment_channels_pkey PRIMARY KEY (id),
    ADD CONSTRAINT uq_payment_channels_project_id UNIQUE (project_id, id),
    ADD CONSTRAINT ck_payment_channels_driver CHECK (driver IN ('bacs', 'cod', 'mock', 'wintopay_card', 'wintopay_redirect', 'stripe', 'paypal', 'external_app')),
    ADD CONSTRAINT ck_payment_channels_mode CHECK (mode IN ('live', 'sandbox')),
    ADD CONSTRAINT ck_payment_channels_bounds CHECK (min_amount >= 0 AND max_amount >= 0 AND (max_amount = 0 OR max_amount >= min_amount)),
    ADD CONSTRAINT ck_payment_channels_fee CHECK (fee_rate_bps BETWEEN 0 AND 10000 AND fee_fixed_cents >= 0);

-- @phase idx
CREATE UNIQUE INDEX uq_payment_channels_project_code ON public.payment_channels (project_id, code);

-- @phase fk
ALTER TABLE public.payment_channels
    ADD CONSTRAINT payment_channels_project_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id);

-- @phase comment
COMMENT ON TABLE public.payment_channels IS '工程支付通道与加密凭证';
