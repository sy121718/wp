-- @phase ddl
CREATE TABLE public.payment_transactions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    order_id bigint NOT NULL,
    order_no character varying(40) NOT NULL,
    channel_id uuid NOT NULL,
    channel_code character varying(40) NOT NULL,
    driver character varying(32) NOT NULL,
    kind character varying(16) NOT NULL,
    status character varying(24) NOT NULL,
    currency character varying(8) NOT NULL,
    amount_minor bigint NOT NULL,
    provider_trade_no character varying(128) DEFAULT '' NOT NULL,
    provider_request_id character varying(128) DEFAULT '' NOT NULL,
    idempotency_key character varying(128) NOT NULL,
    action_type character varying(24) DEFAULT '' NOT NULL,
    action_payload jsonb DEFAULT '{}'::jsonb NOT NULL,
    fee_rate_bps integer DEFAULT 0 NOT NULL,
    fee_fixed_cents bigint DEFAULT 0 NOT NULL,
    error_code character varying(64) DEFAULT '' NOT NULL,
    error_message character varying(500) DEFAULT '' NOT NULL,
    paid_at timestamp with time zone,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE public.payment_transactions ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.payment_transactions FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.payment_transactions
    USING (project_id = NULLIF(current_setting('app.project_id', true), '')::uuid)
    WITH CHECK (project_id = NULLIF(current_setting('app.project_id', true), '')::uuid);

-- @phase constr
ALTER TABLE public.payment_transactions
    ADD CONSTRAINT payment_transactions_pkey PRIMARY KEY (id),
    ADD CONSTRAINT ck_payment_tx_kind CHECK (kind IN ('charge', 'refund')),
    ADD CONSTRAINT ck_payment_tx_status CHECK (status IN ('pending', 'requires_action', 'succeeded', 'failed', 'cancelled', 'expired')),
    ADD CONSTRAINT ck_payment_tx_amount CHECK (amount_minor >= 0),
    ADD CONSTRAINT ck_payment_tx_fee CHECK (fee_rate_bps BETWEEN 0 AND 10000 AND fee_fixed_cents >= 0);

-- @phase idx
CREATE UNIQUE INDEX uq_payment_tx_idem ON public.payment_transactions (project_id, idempotency_key);
CREATE UNIQUE INDEX uq_payment_tx_provider_trade ON public.payment_transactions (project_id, channel_id, kind, provider_trade_no) WHERE provider_trade_no <> '';
CREATE INDEX idx_payment_tx_order ON public.payment_transactions (project_id, order_id);
CREATE INDEX idx_payment_tx_order_no ON public.payment_transactions (project_id, order_no);

-- @phase fk
ALTER TABLE public.payment_transactions
    ADD CONSTRAINT payment_transactions_channel_fkey FOREIGN KEY (project_id, channel_id) REFERENCES public.payment_channels(project_id, id);

-- @phase comment
COMMENT ON TABLE public.payment_transactions IS '订单支付、退款、上游交易绑定与发起时费率快照';
