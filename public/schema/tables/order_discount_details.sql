-- table: order_discount_details（下单时逐条折扣规则命中的明细：规则、动作类型、金额）

-- @phase ddl
CREATE TABLE public.order_discount_details (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    order_id bigint NOT NULL,
    rule_id uuid NOT NULL,
    rule_name text DEFAULT ''::text NOT NULL,
    kind text NOT NULL,
    amount bigint DEFAULT 0 NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE ONLY public.order_discount_details FORCE ROW LEVEL SECURITY;

ALTER TABLE public.order_discount_details ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.order_discount_details USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.order_discount_details
    ADD CONSTRAINT order_discount_details_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_order_discount_details_order ON public.order_discount_details USING btree (order_id);

-- @phase comment
COMMENT ON TABLE public.order_discount_details IS '订单折扣规则命中明细：下单时逐条记录 rule_id / rule_name / kind / amount';
