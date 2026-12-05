-- table: inventory_purchase_bills（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase ddl
-- 采购账单：记账即冻结；作废走冲销（追加冲销单并引用原单），不物理改删。
CREATE TABLE public.inventory_purchase_bills (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    bill_no text NOT NULL,
    source_id uuid NOT NULL,
    currency text DEFAULT 'CNY'::text NOT NULL,
    amount numeric(14,2) NOT NULL,
    fx_rate numeric(18,8),
    fx_rate_id bigint,
    base_amount numeric(14,2) DEFAULT 0 NOT NULL,
    booked_at date NOT NULL,
    due_at date,
    order_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    attachment_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    reversal_of uuid,
    is_reversal boolean DEFAULT false NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    operator_id text DEFAULT ''::text NOT NULL,
    operator_name text DEFAULT ''::text NOT NULL,
    frozen_at timestamp with time zone,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT ck_purchase_bill_amount CHECK ((amount > (0)::numeric)),
    CONSTRAINT ck_purchase_bill_base CHECK ((base_amount >= (0)::numeric))
);

CREATE TRIGGER trg_purchase_bills_freeze_guard BEFORE UPDATE OR DELETE ON public.inventory_purchase_bills FOR EACH ROW EXECUTE FUNCTION public.doc_freeze_guard('purchase_bill');

-- 工程隔离：project_id NOT NULL，无全局行，用严格谓词（与 inventory_purchase_orders.sql 同口径）。
ALTER TABLE ONLY public.inventory_purchase_bills FORCE ROW LEVEL SECURITY;

ALTER TABLE public.inventory_purchase_bills ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.inventory_purchase_bills USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.inventory_purchase_bills
    ADD CONSTRAINT inventory_purchase_bills_pkey PRIMARY KEY (id);

CREATE UNIQUE INDEX uq_purchase_bills_no ON public.inventory_purchase_bills USING btree (project_id, upper(bill_no));

-- @phase idx
CREATE INDEX idx_purchase_bills_source ON public.inventory_purchase_bills USING btree (project_id, source_id, booked_at DESC);

CREATE INDEX idx_purchase_bills_due ON public.inventory_purchase_bills USING btree (project_id, due_at) WHERE (NOT is_reversal);

-- @phase comment
COMMENT ON TABLE public.inventory_purchase_bills IS '采购账单（记账即冻结；作废走冲销，追加 is_reversal 行并引用 reversal_of）';

COMMENT ON COLUMN public.inventory_purchase_bills.due_at IS '到期日 = 记账日 + 建单时快照的账期天数';

COMMENT ON COLUMN public.inventory_purchase_bills.order_ids IS '关联采购单 id 数组（支持多单关联）';

COMMENT ON COLUMN public.inventory_purchase_bills.base_amount IS '主币种金额（记账时按 fx_rate 冻结）';
