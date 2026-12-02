-- table: order_fees（订单附加费用：手续费 / 退货物流费 / 退款 / 其他；冻结汇率与主币种金额）

-- @phase ddl
CREATE TABLE public.order_fees (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    order_id bigint NOT NULL,
    kind text NOT NULL,
    currency text DEFAULT 'CNY'::text NOT NULL,
    fx_rate numeric(18,8),
    fx_rate_id bigint,
    amount bigint DEFAULT 0 NOT NULL,
    base_amount bigint DEFAULT 0 NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    operator_id text DEFAULT ''::text NOT NULL,
    operator_name text DEFAULT ''::text NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT order_fees_kind_check CHECK ((kind = ANY (ARRAY['payment_fee'::text, 'return_shipping'::text, 'refund'::text, 'other'::text])))
);

ALTER TABLE ONLY public.order_fees FORCE ROW LEVEL SECURITY;

ALTER TABLE public.order_fees ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.order_fees USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.order_fees
    ADD CONSTRAINT order_fees_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_order_fees_order ON public.order_fees USING btree (order_id, create_time DESC);

-- @phase fk
ALTER TABLE ONLY public.order_fees
    ADD CONSTRAINT order_fees_order_fkey FOREIGN KEY (order_id) REFERENCES public.orders(id);

ALTER TABLE ONLY public.order_fees
    ADD CONSTRAINT order_fees_project_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id);

-- @phase comment
COMMENT ON TABLE public.order_fees IS '订单附加费用：手续费/退货物流费/退款/其他；币种与冻结汇率、主币种金额快照';
