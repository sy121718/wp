-- table: inventory_batch_allocations（批次消耗/出库/退回/冲销/调拨追溯流水）

-- @phase ddl
CREATE TABLE public.inventory_batch_allocations (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    batch_id uuid NOT NULL,
    warehouse_id uuid NOT NULL,
    sku_code text NOT NULL,
    action_type text NOT NULL,
    ref_type text NOT NULL,
    ref_id text NOT NULL,
    ref_item_id text DEFAULT ''::text NOT NULL,
    quantity integer NOT NULL,
    unit_cost numeric(14,4) DEFAULT 0 NOT NULL,
    base_unit_cost numeric(14,4) DEFAULT 0 NOT NULL,
    total_base_cost numeric(16,4) DEFAULT 0 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    operator_id text DEFAULT ''::text NOT NULL,
    operator_name text DEFAULT ''::text NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT ck_inventory_batch_alloc_action CHECK ((action_type = ANY (ARRAY['inbound'::text, 'outbound'::text, 'return_in'::text, 'reverse_in'::text, 'purchase_return'::text, 'transfer_out'::text, 'transfer_in'::text, 'adjust_out'::text, 'adjust_in'::text]))),
    CONSTRAINT ck_inventory_batch_alloc_qty CHECK ((quantity > 0))
);

ALTER TABLE ONLY public.inventory_batch_allocations FORCE ROW LEVEL SECURITY;

ALTER TABLE public.inventory_batch_allocations ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.inventory_batch_allocations USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.inventory_batch_allocations
    ADD CONSTRAINT inventory_batch_allocations_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_inventory_batch_alloc_batch ON public.inventory_batch_allocations USING btree (project_id, batch_id, create_time DESC);

CREATE INDEX idx_inventory_batch_alloc_ref ON public.inventory_batch_allocations USING btree (project_id, ref_type, ref_id);

-- @phase fk
ALTER TABLE ONLY public.inventory_batch_allocations
    ADD CONSTRAINT inventory_batch_allocations_batch_fkey FOREIGN KEY (batch_id) REFERENCES public.inventory_batches(id);

-- @phase comment
COMMENT ON TABLE public.inventory_batch_allocations IS '批次出入库与成本追溯流水：关联出库单、调拨单、采购退货与发货冲销';
