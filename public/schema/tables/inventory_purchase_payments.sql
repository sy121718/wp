-- table: inventory_purchase_payments（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase ddl
-- 采购付款：记账即冻结；支持定金/预付（bill_id 为空）。汇兑差异不进库存成本。
CREATE TABLE public.inventory_purchase_payments (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    payment_no text NOT NULL,
    source_id uuid NOT NULL,
    bill_id uuid,
    bill_applied_amount numeric(14,2),
    order_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    currency text DEFAULT 'CNY'::text NOT NULL,
    amount numeric(14,2) NOT NULL,
    fx_rate numeric(18,8),
    fx_rate_id bigint,
    base_amount numeric(14,2) DEFAULT 0 NOT NULL,
    fx_diff_base numeric(14,2) DEFAULT 0 NOT NULL,
    method text DEFAULT ''::text NOT NULL,
    paid_at date NOT NULL,
    attachment_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    reversal_of uuid,
    is_reversal boolean DEFAULT false NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    operator_id text DEFAULT ''::text NOT NULL,
    operator_name text DEFAULT ''::text NOT NULL,
    frozen_at timestamp with time zone,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT ck_purchase_payment_amount CHECK ((amount > (0)::numeric)),
    CONSTRAINT ck_purchase_payment_base CHECK ((base_amount >= (0)::numeric)),
    CONSTRAINT ck_purchase_payment_bill_applied CHECK (bill_applied_amount IS NULL OR (bill_id IS NOT NULL AND bill_applied_amount > 0))
);

CREATE TRIGGER trg_purchase_payments_freeze_guard BEFORE UPDATE OR DELETE ON public.inventory_purchase_payments FOR EACH ROW EXECUTE FUNCTION public.doc_freeze_guard('purchase_payment');

-- 工程隔离：project_id NOT NULL，无全局行，用严格谓词。
ALTER TABLE ONLY public.inventory_purchase_payments FORCE ROW LEVEL SECURITY;

ALTER TABLE public.inventory_purchase_payments ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.inventory_purchase_payments USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.inventory_purchase_payments
    ADD CONSTRAINT inventory_purchase_payments_pkey PRIMARY KEY (id);

CREATE UNIQUE INDEX uq_purchase_payments_no ON public.inventory_purchase_payments USING btree (project_id, upper(payment_no));

-- @phase idx
CREATE INDEX idx_purchase_payments_bill ON public.inventory_purchase_payments USING btree (bill_id) WHERE (bill_id IS NOT NULL);

CREATE INDEX idx_purchase_payments_source ON public.inventory_purchase_payments USING btree (project_id, source_id, paid_at DESC);

-- @phase comment
COMMENT ON TABLE public.inventory_purchase_payments IS '采购付款（记账即冻结；bill_id 为空表示定金/预付；作废走冲销）';

COMMENT ON COLUMN public.inventory_purchase_payments.fx_diff_base IS '汇兑差异（主币种）：实付主币减本次核销的账面本金，不进库存成本';

COMMENT ON COLUMN public.inventory_purchase_payments.bill_applied_amount IS '本次核销账单原币金额；空值为预付或未记录原币核销额的历史付款';

COMMENT ON COLUMN public.inventory_purchase_payments.bill_id IS '关联账单；为空表示定金/预付';
