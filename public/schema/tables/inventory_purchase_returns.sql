-- table: inventory_purchase_returns（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase ddl
-- 采购退货：按原收货行冻结成本出库给供应商，冲减应付（运费不退），完成后冻结。
CREATE TABLE public.inventory_purchase_returns (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    return_no text NOT NULL,
    source_id uuid NOT NULL,
    order_id uuid,
    warehouse_id uuid NOT NULL,
    currency text DEFAULT 'CNY'::text NOT NULL,
    fx_rate numeric(18,8),
    fx_rate_id bigint,
    base_total numeric(14,2) DEFAULT 0 NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    attachment_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    operator_id text DEFAULT ''::text NOT NULL,
    operator_name text DEFAULT ''::text NOT NULL,
    frozen_at timestamp with time zone,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT ck_purchase_return_reason CHECK (true)
);

CREATE TRIGGER trg_purchase_returns_freeze_guard BEFORE UPDATE OR DELETE ON public.inventory_purchase_returns FOR EACH ROW EXECUTE FUNCTION public.doc_freeze_guard('purchase_return');

-- 工程隔离：project_id NOT NULL，无全局行，用严格谓词。
ALTER TABLE ONLY public.inventory_purchase_returns FORCE ROW LEVEL SECURITY;

ALTER TABLE public.inventory_purchase_returns ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.inventory_purchase_returns USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.inventory_purchase_returns
    ADD CONSTRAINT inventory_purchase_returns_pkey PRIMARY KEY (id);

CREATE UNIQUE INDEX uq_purchase_returns_no ON public.inventory_purchase_returns USING btree (project_id, upper(return_no));

-- @phase idx
CREATE INDEX idx_purchase_returns_order ON public.inventory_purchase_returns USING btree (order_id) WHERE (order_id IS NOT NULL);

-- @phase comment
COMMENT ON TABLE public.inventory_purchase_returns IS '采购退货（完成后冻结）：按原收货成本出库、冲减应付、运费不退';

COMMENT ON COLUMN public.inventory_purchase_returns.base_total IS '退货主币种金额（按原收货行冻结成本）';
