-- table: inventory_reservations（尚未核销的预占，按来源与实际库存行归属）

-- @phase ddl
CREATE TABLE public.inventory_reservations (
    project_id uuid NOT NULL,
    stock_id uuid NOT NULL,
    source_type text NOT NULL,
    source_ref text NOT NULL,
    quantity integer NOT NULL CHECK (quantity > 0),
    create_time timestamptz NOT NULL DEFAULT now(),
    update_time timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE public.inventory_reservations ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.inventory_reservations FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.inventory_reservations
    USING (project_id = NULLIF(current_setting('app.project_id', true), '')::uuid)
    WITH CHECK (project_id = NULLIF(current_setting('app.project_id', true), '')::uuid);

-- @phase constr
ALTER TABLE ONLY public.inventory_reservations
    ADD CONSTRAINT inventory_reservations_pkey PRIMARY KEY (project_id, source_type, source_ref, stock_id);

-- @phase idx
CREATE INDEX idx_inventory_reservations_stock ON public.inventory_reservations (stock_id);

-- @phase fk
ALTER TABLE ONLY public.inventory_reservations
    ADD CONSTRAINT inventory_reservations_stock_fkey FOREIGN KEY (project_id, stock_id)
    REFERENCES public.inventory_stocks (project_id, id);

-- @phase comment
COMMENT ON TABLE public.inventory_reservations IS '按来源与库存行保存剩余预占，核销至零删除。存量汇总无明细时不得推断归属。';
