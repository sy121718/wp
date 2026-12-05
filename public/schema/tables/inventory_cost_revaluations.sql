-- table: inventory_cost_revaluations（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase ddl
-- 成本重估单：调整某仓某 SKU 的主币种移动加权平均成本。
-- 完成后冻结：只影响后续出库，绝不回溯历史流水或已冻结单据。
CREATE TABLE public.inventory_cost_revaluations (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    reval_no text NOT NULL,
    warehouse_sku_id uuid NOT NULL,
    sku_code text NOT NULL,
    warehouse_id uuid NOT NULL,
    before_cost numeric(12,2),
    after_cost numeric(12,2) NOT NULL,
    reason text NOT NULL,
    attachment_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    operator_id text DEFAULT ''::text NOT NULL,
    operator_name text DEFAULT ''::text NOT NULL,
    frozen_at timestamp with time zone,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT ck_inventory_reval_cost CHECK ((after_cost >= (0)::numeric)),
    CONSTRAINT ck_inventory_reval_reason CHECK ((btrim(reason) <> ''::text))
);

CREATE TRIGGER trg_inventory_reval_guard BEFORE UPDATE OR DELETE ON public.inventory_cost_revaluations FOR EACH ROW EXECUTE FUNCTION public.doc_freeze_guard('cost_revaluation');

-- 工程隔离：project_id NOT NULL，用严格谓词。
ALTER TABLE ONLY public.inventory_cost_revaluations FORCE ROW LEVEL SECURITY;

ALTER TABLE public.inventory_cost_revaluations ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.inventory_cost_revaluations USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.inventory_cost_revaluations
    ADD CONSTRAINT inventory_cost_revaluations_pkey PRIMARY KEY (id);

CREATE UNIQUE INDEX uq_inventory_reval_no ON public.inventory_cost_revaluations USING btree (project_id, reval_no);

-- @phase idx
CREATE INDEX idx_inventory_reval_sku ON public.inventory_cost_revaluations USING btree (project_id, sku_code, create_time DESC);

-- @phase comment
COMMENT ON TABLE public.inventory_cost_revaluations IS '成本重估单（完成后冻结；只影响后续出库，不回溯历史）';

COMMENT ON COLUMN public.inventory_cost_revaluations.before_cost IS '重估前成本（可能为空 = 尚未核算）';
