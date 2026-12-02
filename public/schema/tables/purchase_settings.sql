-- table: purchase_settings（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase ddl
CREATE TABLE public.purchase_settings (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    default_currency text DEFAULT ''::text NOT NULL,
    default_term_days integer DEFAULT 0 NOT NULL,
    alloc_method text DEFAULT 'qty'::text NOT NULL,
    match_tolerance_pct integer DEFAULT 5 NOT NULL,
    due_alert_days integer DEFAULT 7 NOT NULL,
    code_prefix text DEFAULT 'PO'::text NOT NULL,
    require_receipt_voucher boolean DEFAULT true NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT purchase_settings_term_check CHECK ((default_term_days >= 0)),
    CONSTRAINT purchase_settings_tol_check CHECK (((match_tolerance_pct >= 0) AND (match_tolerance_pct <= 100))),
    CONSTRAINT purchase_settings_alloc_check CHECK ((alloc_method = ANY (ARRAY['qty'::text]))),
    CONSTRAINT purchase_settings_due_check CHECK ((due_alert_days >= 0))
);

ALTER TABLE ONLY public.purchase_settings FORCE ROW LEVEL SECURITY;

ALTER TABLE public.purchase_settings ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.purchase_settings USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.purchase_settings
    ADD CONSTRAINT purchase_settings_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.purchase_settings
    ADD CONSTRAINT uq_purchase_settings_project UNIQUE (project_id);

-- @phase fk
ALTER TABLE ONLY public.purchase_settings
    ADD CONSTRAINT purchase_settings_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.purchase_settings IS '采购设置（每工程一行，类型化）：默认币种/账期/分摊方式/容差/提醒/单号规则/凭证要求';

COMMENT ON COLUMN public.purchase_settings.alloc_method IS '到岸费用分摊方式（第一版仅 qty，保留枚举列）';

COMMENT ON COLUMN public.purchase_settings.match_tolerance_pct IS '三单对照容差百分比：超差标红提示但不拦截';
