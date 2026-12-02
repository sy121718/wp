-- table: inventory_skus（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase ddl
-- SKU 主档：工程内 sku_code 唯一；被任何实体引用后 sku_code 不可改、不可物理删除（只允许停用）。
-- 名称/图片/条码/规格/单位只在这里维护；库存行不再重复存这些展示字段。
CREATE TABLE public.inventory_skus (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    sku_code text NOT NULL,
    name text DEFAULT ''::text NOT NULL,
    image_url text DEFAULT ''::text NOT NULL,
    barcode text DEFAULT ''::text NOT NULL,
    spec_value text DEFAULT ''::text NOT NULL,
    unit text DEFAULT ''::text NOT NULL,
    -- 预警覆盖：固定阈值优先于动态补货点；勾选不预警则跳过全部预警。
    alert_fixed_threshold integer DEFAULT 0 NOT NULL,
    alert_lead_days integer DEFAULT 0 NOT NULL,
    alert_safety_days integer DEFAULT 0 NOT NULL,
    alert_disabled boolean DEFAULT false NOT NULL,
    status text DEFAULT 'active'::text NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT ck_inventory_skus_code CHECK ((btrim(sku_code) <> ''::text)),
    CONSTRAINT ck_inventory_skus_alert CHECK (((alert_fixed_threshold >= 0) AND (alert_lead_days >= 0) AND (alert_safety_days >= 0))),
    CONSTRAINT inventory_skus_status_check CHECK ((status = ANY (ARRAY['active'::text, 'disabled'::text])))
);

ALTER TABLE ONLY public.inventory_skus FORCE ROW LEVEL SECURITY;

ALTER TABLE public.inventory_skus ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.inventory_skus USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.inventory_skus
    ADD CONSTRAINT inventory_skus_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.inventory_skus
    ADD CONSTRAINT uq_inventory_skus_code UNIQUE (project_id, sku_code);

-- @phase idx
CREATE INDEX idx_inventory_skus_status ON public.inventory_skus USING btree (project_id, status);

CREATE INDEX idx_inventory_skus_name ON public.inventory_skus USING btree (project_id, name);

-- @phase comment
COMMENT ON TABLE public.inventory_skus IS 'SKU 主档（工程内 sku_code 唯一；被引用后编码禁改、禁物理删除，只允许停用）';

COMMENT ON COLUMN public.inventory_skus.spec_value IS '规格值（口味 / 尺寸等），供商品属性选项默认带入';

COMMENT ON COLUMN public.inventory_skus.alert_fixed_threshold IS '预警固定阈值：>0 时优先于动态补货点';

COMMENT ON COLUMN public.inventory_skus.alert_lead_days IS '预警提前期天数（补货点 = 日均出库 × (提前期 + 安全天数)）';

COMMENT ON COLUMN public.inventory_skus.alert_safety_days IS '预警安全库存天数';

COMMENT ON COLUMN public.inventory_skus.alert_disabled IS '勾选不预警：跳过缺货 / 低库存 / 积压全部预警';
