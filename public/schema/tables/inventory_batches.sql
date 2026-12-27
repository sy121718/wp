-- table: inventory_batches（仓库库存批次表：记录每次入库/调拨签收/盘盈批次余量与精确单位成本）

-- @phase ddl
CREATE TABLE public.inventory_batches (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    warehouse_id uuid NOT NULL,
    stock_id uuid NOT NULL,
    sku_code text NOT NULL,
    batch_no text NOT NULL,
    source_type text DEFAULT 'manual'::text NOT NULL,
    source_ref text DEFAULT ''::text NOT NULL,
    received_at timestamp with time zone DEFAULT now() NOT NULL,
    initial_quantity integer NOT NULL,
    remaining_quantity integer NOT NULL,
    currency text DEFAULT 'CNY'::text NOT NULL,
    fx_rate numeric(18,8),
    unit_cost numeric(14,4) DEFAULT 0 NOT NULL,
    unit_freight numeric(14,4) DEFAULT 0 NOT NULL,
    base_unit_cost numeric(14,4) DEFAULT 0 NOT NULL,
    status text DEFAULT 'active'::text NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    operator_id text DEFAULT ''::text NOT NULL,
    operator_name text DEFAULT ''::text NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT ck_inventory_batches_qty CHECK ((initial_quantity > 0) AND (remaining_quantity >= 0) AND (remaining_quantity <= initial_quantity)),
    CONSTRAINT ck_inventory_batches_status CHECK ((status = ANY (ARRAY['active'::text, 'depleted'::text, 'closed'::text]))),
    CONSTRAINT ck_inventory_batches_source_type CHECK ((source_type = ANY (ARRAY['purchase'::text, 'transfer'::text, 'manual'::text, 'import'::text, 'return'::text, 'reconcile'::text])))
);

ALTER TABLE ONLY public.inventory_batches FORCE ROW LEVEL SECURITY;

ALTER TABLE public.inventory_batches ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.inventory_batches USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.inventory_batches
    ADD CONSTRAINT inventory_batches_pkey PRIMARY KEY (id);

CREATE UNIQUE INDEX uq_inventory_batches_no ON public.inventory_batches USING btree (project_id, batch_no);

-- @phase idx
CREATE INDEX idx_inventory_batches_fifo ON public.inventory_batches USING btree (project_id, warehouse_id, sku_code, received_at ASC, create_time ASC) WHERE (remaining_quantity > 0);

CREATE INDEX idx_inventory_batches_stock ON public.inventory_batches USING btree (project_id, stock_id, received_at DESC);

-- @phase fk
ALTER TABLE ONLY public.inventory_batches
    ADD CONSTRAINT inventory_batches_project_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id);

ALTER TABLE ONLY public.inventory_batches
    ADD CONSTRAINT inventory_batches_warehouse_fkey FOREIGN KEY (warehouse_id) REFERENCES public.inventory_warehouses(id);

-- @phase comment
COMMENT ON TABLE public.inventory_batches IS '仓库入库批次：支持按最早入库时间(FIFO)或指定批次出库、成本精确追溯与对账巡检';
