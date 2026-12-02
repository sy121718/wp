-- table: inventory_purchase_orders（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase ddl
CREATE TABLE public.inventory_purchase_orders (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    code text NOT NULL,
    source_id uuid NOT NULL,
    warehouse_id uuid NOT NULL,
    status text DEFAULT 'ordered'::text NOT NULL,
    ordered_at timestamp with time zone DEFAULT now() NOT NULL,
    expected_at timestamp with time zone,
    remark text DEFAULT ''::text NOT NULL,
    operator_id text DEFAULT ''::text NOT NULL,
    metadata jsonb DEFAULT '{}'::jsonb NOT NULL,
    shipping_fee numeric(12,2) DEFAULT 0 NOT NULL,
    tax_fee numeric(12,2) DEFAULT 0 NOT NULL,
    other_fee numeric(12,2) DEFAULT 0 NOT NULL,
    currency text DEFAULT 'CNY'::text NOT NULL,
    fx_rate numeric(18,8),
    fx_rate_id bigint,
    base_total numeric(14,2) DEFAULT 0 NOT NULL,
    payment_status text DEFAULT 'unpaid'::text NOT NULL,
    frozen_at timestamp with time zone,
    payment_term_days_snapshot integer DEFAULT 0 NOT NULL,
    alloc_method_snapshot text DEFAULT 'qty'::text NOT NULL,
    match_tolerance_pct_snapshot integer DEFAULT 0 NOT NULL,
    create_time timestamp with time zone DEFAULT now() CONSTRAINT inventory_purchase_orders_created_at_not_null NOT NULL,
    update_time timestamp with time zone DEFAULT now() CONSTRAINT inventory_purchase_orders_updated_at_not_null NOT NULL,
    CONSTRAINT ck_inventory_purchase_orders_fees CHECK (((shipping_fee >= (0)::numeric) AND (tax_fee >= (0)::numeric) AND (other_fee >= (0)::numeric))),
    CONSTRAINT inventory_purchase_orders_status_check CHECK ((status = ANY (ARRAY['draft'::text, 'ordered'::text, 'partial'::text, 'received'::text, 'exception'::text, 'finished'::text, 'cancelled'::text]))),
    CONSTRAINT ck_purchase_payment_status CHECK ((payment_status = ANY (ARRAY['unpaid'::text, 'partial'::text, 'paid'::text]))),
    CONSTRAINT ck_purchase_alloc_method CHECK ((alloc_method_snapshot = ANY (ARRAY['qty'::text])))
);

ALTER TABLE ONLY public.inventory_purchase_orders FORCE ROW LEVEL SECURITY;

CREATE UNIQUE INDEX uq_inventory_purchase_orders_project_code ON public.inventory_purchase_orders USING btree (project_id, upper(code));

CREATE TRIGGER trg_purchase_orders_freeze_guard BEFORE UPDATE OR DELETE ON public.inventory_purchase_orders FOR EACH ROW EXECUTE FUNCTION public.doc_freeze_guard('purchase_order');

CREATE TRIGGER trg_inventory_purchase_orders_status_guard BEFORE UPDATE OF status ON public.inventory_purchase_orders FOR EACH ROW EXECUTE FUNCTION public.fn_inventory_purchase_order_status_guard();

ALTER TABLE public.inventory_purchase_orders ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.inventory_purchase_orders USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.inventory_purchase_orders
    ADD CONSTRAINT inventory_purchase_orders_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_inventory_purchase_orders_project_status ON public.inventory_purchase_orders USING btree (project_id, status, create_time DESC);

CREATE INDEX idx_inventory_purchase_orders_source ON public.inventory_purchase_orders USING btree (source_id);

-- @phase fk
ALTER TABLE ONLY public.inventory_purchase_orders
    ADD CONSTRAINT inventory_purchase_orders_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id);

ALTER TABLE ONLY public.inventory_purchase_orders
    ADD CONSTRAINT inventory_purchase_orders_source_id_fkey FOREIGN KEY (source_id) REFERENCES public.inventory_sources(id);

ALTER TABLE ONLY public.inventory_purchase_orders
    ADD CONSTRAINT inventory_purchase_orders_warehouse_id_fkey FOREIGN KEY (warehouse_id) REFERENCES public.inventory_warehouses(id);

-- @phase comment
COMMENT ON COLUMN public.inventory_purchase_orders.currency IS '采购币种';
COMMENT ON COLUMN public.inventory_purchase_orders.fx_rate IS '下单参考汇率（币种 → 站点主币种）';
COMMENT ON COLUMN public.inventory_purchase_orders.base_total IS '主币种金额快照';
COMMENT ON COLUMN public.inventory_purchase_orders.payment_status IS '付款状态：独立于订单状态，由已付 vs 账单推导';
COMMENT ON COLUMN public.inventory_purchase_orders.frozen_at IS '完结冻结时刻：收齐自动完结或关单';
COMMENT ON COLUMN public.inventory_purchase_orders.payment_term_days_snapshot IS '建单时快照的账期天数（只影响之后新建账单）';
COMMENT ON COLUMN public.inventory_purchase_orders.alloc_method_snapshot IS '建单时快照的到岸费用分摊方式';
COMMENT ON COLUMN public.inventory_purchase_orders.match_tolerance_pct_snapshot IS '建单时快照的三单对照容差百分比';

COMMENT ON TABLE public.inventory_purchase_orders IS '采购单头（来源 = inventory_sources 货源，issue #18）';

COMMENT ON COLUMN public.inventory_purchase_orders.shipping_fee IS '整单运费：收货时按各批到货件数分摊进单位到岸成本，不直接计入任何行单价';

COMMENT ON COLUMN public.inventory_purchase_orders.tax_fee IS '整单税费：收货时按件数分摊进单位到岸成本';

COMMENT ON COLUMN public.inventory_purchase_orders.other_fee IS '整单其他费用（报关 / 保险等）：收货时按件数分摊进单位到岸成本';

COMMENT ON COLUMN public.inventory_purchase_orders.status IS 'draft 草稿（未下单，不可收货）/ ordered 已下单待收货 / partial 部分到货 / received 已到货 / exception 异常（暂停收货，可解除）/ finished 提前关单 / cancelled 取消';
