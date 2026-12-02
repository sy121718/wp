-- table: inventory_return_inbound_items（退货入库明细：处置方式 good 回库 / scrap 报废）

-- @phase ddl
CREATE TABLE public.inventory_return_inbound_items (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    return_inbound_id uuid NOT NULL,
    sku_code text DEFAULT ''::text NOT NULL,
    quantity integer DEFAULT 0 NOT NULL,
    disposition text DEFAULT 'good'::text NOT NULL,
    warehouse_id uuid,
    unit_cost_snapshot numeric(14,2),
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT inventory_return_inbound_items_disposition_check CHECK ((disposition = ANY (ARRAY['good'::text, 'scrap'::text])))
);

ALTER TABLE ONLY public.inventory_return_inbound_items FORCE ROW LEVEL SECURITY;

ALTER TABLE public.inventory_return_inbound_items ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.inventory_return_inbound_items USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.inventory_return_inbound_items
    ADD CONSTRAINT inventory_return_inbound_items_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.inventory_return_inbound_items
    ADD CONSTRAINT inventory_return_inbound_items_qty_check CHECK ((quantity > 0));

-- @phase idx
CREATE INDEX idx_inventory_return_inbound_items_order ON public.inventory_return_inbound_items USING btree (return_inbound_id, id);

-- @phase fk
ALTER TABLE ONLY public.inventory_return_inbound_items
    ADD CONSTRAINT inventory_return_inbound_items_order_fkey FOREIGN KEY (return_inbound_id) REFERENCES public.inventory_return_inbounds(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.inventory_return_inbound_items
    ADD CONSTRAINT inventory_return_inbound_items_project_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id);

-- @phase comment
COMMENT ON TABLE public.inventory_return_inbound_items IS '退货入库明细：good 良品按原出库成本回库（需落仓），scrap 报废不回库、成本留原订单';
