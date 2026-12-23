-- table: inventory_outbound_orders（仓库出库单：不透明 source_ref 关联订单，不存订单 ID）

-- @phase ddl
CREATE TABLE public.inventory_outbound_orders (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    code text DEFAULT ''::text NOT NULL,
    source_ref text DEFAULT ''::text NOT NULL,
    reservation_ref text DEFAULT '' NOT NULL,
    status text DEFAULT 'pending'::text NOT NULL,
    receiver_name text DEFAULT ''::text NOT NULL,
    receiver_phone text DEFAULT ''::text NOT NULL,
    receiver_country text DEFAULT ''::text NOT NULL,
    receiver_province text DEFAULT ''::text NOT NULL,
    receiver_city text DEFAULT ''::text NOT NULL,
    receiver_district text DEFAULT ''::text NOT NULL,
    receiver_address text DEFAULT ''::text NOT NULL,
    receiver_zip text DEFAULT ''::text NOT NULL,
    carrier_name text DEFAULT ''::text NOT NULL,
    tracking_no text DEFAULT ''::text NOT NULL,
    shipping_currency text DEFAULT 'CNY'::text NOT NULL,
    shipping_cost numeric(14,2),
    shipping_fx_rate numeric(18,8),
    shipping_fx_rate_id bigint,
    shipping_base_cost numeric(14,2),
    voucher_attachment_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    weight numeric(12,3),
    remark text DEFAULT ''::text NOT NULL,
    operator_id text DEFAULT ''::text NOT NULL,
    operator_name text DEFAULT ''::text NOT NULL,
    frozen_at timestamp with time zone,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT inventory_outbound_orders_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'shipped'::text, 'cancelled'::text])))
);

ALTER TABLE ONLY public.inventory_outbound_orders FORCE ROW LEVEL SECURITY;

ALTER TABLE public.inventory_outbound_orders ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.inventory_outbound_orders USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.inventory_outbound_orders
    ADD CONSTRAINT inventory_outbound_orders_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_inventory_outbound_orders_source ON public.inventory_outbound_orders USING btree (project_id, source_ref);

CREATE INDEX idx_inventory_outbound_orders_status ON public.inventory_outbound_orders USING btree (project_id, status, create_time DESC);

-- @phase fk
ALTER TABLE ONLY public.inventory_outbound_orders
    ADD CONSTRAINT inventory_outbound_orders_project_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id);

-- @phase comment
COMMENT ON TABLE public.inventory_outbound_orders IS '仓库出库单：source_ref 为调用方不透明引用号（订单维度），仓库不解析；出库即冻结';

-- @phase fk
CREATE TRIGGER trg_inventory_outbound_orders_freeze_guard
    BEFORE UPDATE OR DELETE ON public.inventory_outbound_orders
    FOR EACH ROW EXECUTE FUNCTION public.doc_freeze_guard('outbound_order');
