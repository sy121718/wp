-- table: inventory_settings（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase ddl
-- 仓库设置：每工程一行，类型化列 + CHECK。
CREATE TABLE public.inventory_settings (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    -- 动态预警参数
    alert_enabled boolean DEFAULT true NOT NULL,
    default_lead_days integer DEFAULT 7 NOT NULL,
    default_safety_days integer DEFAULT 7 NOT NULL,
    replenish_cycle_days integer DEFAULT 30 NOT NULL,
    overstock_days integer DEFAULT 60 NOT NULL,
    -- 动态预警统计口径
    stat_window_days integer DEFAULT 30 NOT NULL,
    min_history_days integer DEFAULT 7 NOT NULL,
    in_transit_included boolean DEFAULT true NOT NULL,
    fallback_threshold integer DEFAULT 0 NOT NULL,
    -- 凭证要求（出库 / 调拨 / 退货入库 / 成本重估）
    require_ship_voucher boolean DEFAULT true NOT NULL,
    require_transfer_voucher boolean DEFAULT true NOT NULL,
    require_return_voucher boolean DEFAULT true NOT NULL,
    require_reval_voucher boolean DEFAULT true NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT inventory_settings_days_check CHECK (((default_lead_days >= 0) AND (default_safety_days >= 0) AND (replenish_cycle_days > 0) AND (overstock_days > 0) AND (stat_window_days > 0) AND (min_history_days >= 0) AND (fallback_threshold >= 0)))
);

ALTER TABLE ONLY public.inventory_settings FORCE ROW LEVEL SECURITY;

ALTER TABLE public.inventory_settings ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.inventory_settings USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.inventory_settings
    ADD CONSTRAINT inventory_settings_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.inventory_settings
    ADD CONSTRAINT uq_inventory_settings_project UNIQUE (project_id);

-- @phase fk
ALTER TABLE ONLY public.inventory_settings
    ADD CONSTRAINT inventory_settings_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.inventory_settings IS '仓库设置（每工程一行，类型化）：动态预警参数 + 凭证要求';

COMMENT ON COLUMN public.inventory_settings.overstock_days IS '积压判定天数：近该天数内零出库且有待售库存即积压';

COMMENT ON COLUMN public.inventory_settings.stat_window_days IS '日均出库统计窗口天数';

COMMENT ON COLUMN public.inventory_settings.min_history_days IS '最少历史天数：不足则该 SKU 走兜底阈值';

COMMENT ON COLUMN public.inventory_settings.in_transit_included IS '在途量是否计入可用量';

COMMENT ON COLUMN public.inventory_settings.fallback_threshold IS '无历史兜底补货阈值（0 表示不兜底）';
