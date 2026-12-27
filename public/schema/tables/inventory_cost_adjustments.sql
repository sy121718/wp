-- table: inventory_cost_adjustments（显式成本调整 / 发货冲销 / 批次对账修复独立审计单）

-- @phase ddl
CREATE TABLE public.inventory_cost_adjustments (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    adjustment_no text NOT NULL,
    adjust_type text NOT NULL,
    ref_type text NOT NULL,
    ref_id text NOT NULL,
    warehouse_id uuid,
    sku_code text DEFAULT ''::text NOT NULL,
    batch_id uuid,
    quantity_delta integer DEFAULT 0 NOT NULL,
    cost_delta numeric(16,4) DEFAULT 0 NOT NULL,
    currency text DEFAULT 'CNY'::text NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    attachment_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    operator_id text DEFAULT ''::text NOT NULL,
    operator_name text DEFAULT ''::text NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT ck_inventory_cost_adj_type CHECK ((adjust_type = ANY (ARRAY['outbound_reverse'::text, 'order_cost_adjust'::text, 'batch_reconcile'::text, 'batch_cost_adjust'::text])))
);

ALTER TABLE ONLY public.inventory_cost_adjustments FORCE ROW LEVEL SECURITY;

ALTER TABLE public.inventory_cost_adjustments ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.inventory_cost_adjustments USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.inventory_cost_adjustments
    ADD CONSTRAINT inventory_cost_adjustments_pkey PRIMARY KEY (id);

CREATE UNIQUE INDEX uq_inventory_cost_adj_no ON public.inventory_cost_adjustments USING btree (project_id, adjustment_no);

-- @phase idx
CREATE INDEX idx_inventory_cost_adj_ref ON public.inventory_cost_adjustments USING btree (project_id, ref_type, ref_id, create_time DESC);

CREATE INDEX idx_inventory_cost_adj_type ON public.inventory_cost_adjustments USING btree (project_id, adjust_type, create_time DESC);

-- @phase fk
ALTER TABLE ONLY public.inventory_cost_adjustments
    ADD CONSTRAINT inventory_cost_adjustments_project_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id);

-- @phase comment
COMMENT ON TABLE public.inventory_cost_adjustments IS '不可变显式成本调整、发货冲销与批次对账修复单（不直接篡改已冻结出库单）';
