-- table: inventory_purchase_return_items（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase ddl
CREATE TABLE public.inventory_purchase_return_items (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    return_id uuid NOT NULL,
    project_id uuid NOT NULL,
    receipt_item_id uuid,
    sku_code text NOT NULL,
    quantity integer NOT NULL,
    unit_cost numeric(12,2),
    base_amount numeric(14,2) DEFAULT 0 NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT ck_purchase_return_item_qty CHECK ((quantity > 0))
);

-- @phase constr
ALTER TABLE ONLY public.inventory_purchase_return_items
    ADD CONSTRAINT inventory_purchase_return_items_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_purchase_return_items_return ON public.inventory_purchase_return_items USING btree (return_id);

-- @phase comment
COMMENT ON TABLE public.inventory_purchase_return_items IS '采购退货行：成本取原收货行冻结主币种成本';
