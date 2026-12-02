-- table: inventory_outbound_order_items（出库单明细：实发仓 + 实发数量 + 冻结单位成本快照）

-- @phase ddl
CREATE TABLE public.inventory_outbound_order_items (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    outbound_order_id uuid NOT NULL,
    product_name text DEFAULT ''::text NOT NULL,
    variant_label text DEFAULT ''::text NOT NULL,
    sku_code text DEFAULT ''::text NOT NULL,
    quantity integer DEFAULT 0 NOT NULL,
    shipped_quantity integer DEFAULT 0 NOT NULL,
    warehouse_id uuid NOT NULL,
    unit_cost_snapshot numeric(14,2),
    create_time timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE ONLY public.inventory_outbound_order_items FORCE ROW LEVEL SECURITY;

ALTER TABLE public.inventory_outbound_order_items ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.inventory_outbound_order_items USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.inventory_outbound_order_items
    ADD CONSTRAINT inventory_outbound_order_items_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.inventory_outbound_order_items
    ADD CONSTRAINT inventory_outbound_order_items_qty_check CHECK ((quantity >= 0 AND shipped_quantity >= 0));

-- @phase idx
CREATE INDEX idx_inventory_outbound_order_items_order ON public.inventory_outbound_order_items USING btree (outbound_order_id, id);

-- @phase fk
ALTER TABLE ONLY public.inventory_outbound_order_items
    ADD CONSTRAINT inventory_outbound_order_items_order_fkey FOREIGN KEY (outbound_order_id) REFERENCES public.inventory_outbound_orders(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.inventory_outbound_order_items
    ADD CONSTRAINT inventory_outbound_order_items_project_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id);

-- @phase comment
COMMENT ON TABLE public.inventory_outbound_order_items IS '出库单明细：商品型号/口味只读展示快照 + sku_code + 实发仓与实发数量 + 冻结单位成本快照（订单域经 source_ref 回读成本）';
