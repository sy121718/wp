-- table: order_post_adjustments（完结后调整单：追加式，不改原订单利润字段）

-- @phase ddl
CREATE TABLE public.order_post_adjustments (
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
    voucher_attachment_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    adjust_day date DEFAULT CURRENT_DATE NOT NULL,
    operator_id text DEFAULT ''::text NOT NULL,
    operator_name text DEFAULT ''::text NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT order_post_adjustments_kind_check CHECK ((kind = ANY (ARRAY['refund'::text, 'fee'::text, 'after_sale_cost'::text, 'other'::text])))
);

ALTER TABLE ONLY public.order_post_adjustments FORCE ROW LEVEL SECURITY;

ALTER TABLE public.order_post_adjustments ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.order_post_adjustments USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

CREATE TRIGGER trg_order_post_adjustments_append_only
    BEFORE UPDATE OR DELETE ON public.order_post_adjustments
    FOR EACH ROW EXECUTE FUNCTION public.master_data_changes_append_only();

-- @phase constr
ALTER TABLE ONLY public.order_post_adjustments
    ADD CONSTRAINT order_post_adjustments_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_order_post_adjustments_order ON public.order_post_adjustments USING btree (order_id, adjust_day, id);

-- @phase fk
ALTER TABLE ONLY public.order_post_adjustments
    ADD CONSTRAINT order_post_adjustments_order_fkey FOREIGN KEY (order_id) REFERENCES public.orders(id);

ALTER TABLE ONLY public.order_post_adjustments
    ADD CONSTRAINT order_post_adjustments_project_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id);

-- @phase comment
COMMENT ON TABLE public.order_post_adjustments IS '完结后调整单（追加式）：晚到退款/费用按独立日期记账，不改原订单利润列';
