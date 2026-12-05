-- table: inventory_sku_daily_out（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase ddl
-- SKU 每日出库汇总：夜间任务按 UTC 日期桶汇总，幂等；用于动态预警的日均计算。
CREATE TABLE public.inventory_sku_daily_out (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    sku_code text NOT NULL,
    out_day date NOT NULL,
    out_quantity integer DEFAULT 0 NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT ck_inventory_sku_daily_out_qty CHECK ((out_quantity >= 0))
);

-- 工程隔离：夜间汇总任务按工程写入，project_id NOT NULL，用严格谓词。
ALTER TABLE ONLY public.inventory_sku_daily_out FORCE ROW LEVEL SECURITY;

ALTER TABLE public.inventory_sku_daily_out ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.inventory_sku_daily_out USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.inventory_sku_daily_out
    ADD CONSTRAINT inventory_sku_daily_out_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.inventory_sku_daily_out
    ADD CONSTRAINT uq_inventory_sku_daily_out UNIQUE (project_id, sku_code, out_day);

-- @phase idx
CREATE INDEX idx_inventory_sku_daily_out_day ON public.inventory_sku_daily_out USING btree (project_id, out_day DESC);

-- @phase comment
COMMENT ON TABLE public.inventory_sku_daily_out IS 'SKU 每日出库汇总（派生表，可按流水全量重建；UTC 日期分桶）';

COMMENT ON COLUMN public.inventory_sku_daily_out.out_day IS '出库日期（UTC 日期桶，由流水 create_time AT TIME ZONE ''UTC'' 取日期）';
