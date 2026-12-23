-- table: product_settings（商品设置：每工程一行，类型化；修改写 setting_audit_logs）

-- @phase ddl
CREATE TABLE public.product_settings (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    warn_below_cost boolean DEFAULT true NOT NULL,
    default_bundle_layout text DEFAULT 'list'::text NOT NULL,
    catalog_page_size integer DEFAULT 12 NOT NULL,
    default_product_status text DEFAULT 'draft'::text NOT NULL,
    allow_comments boolean DEFAULT true NOT NULL,
    comment_purchase_required boolean DEFAULT true NOT NULL,
    catalog_mode boolean DEFAULT false NOT NULL,
    new_badge_days integer DEFAULT 0 NOT NULL,
    create_time timestamp with time zone DEFAULT now() CONSTRAINT product_settings_created_at_not_null NOT NULL,
    update_time timestamp with time zone DEFAULT now() CONSTRAINT product_settings_updated_at_not_null NOT NULL,
    CONSTRAINT product_settings_layout_check CHECK ((default_bundle_layout = ANY (ARRAY['list'::text, 'table'::text, 'grid'::text]))),
    CONSTRAINT product_settings_catalog_page_size_check CHECK ((catalog_page_size >= 1) AND (catalog_page_size <= 60)),
    CONSTRAINT product_settings_default_status_check CHECK ((default_product_status = ANY (ARRAY['draft'::text, 'published'::text]))),
    CONSTRAINT product_settings_new_badge_days_check CHECK ((new_badge_days >= 0) AND (new_badge_days <= 365))
);

ALTER TABLE ONLY public.product_settings FORCE ROW LEVEL SECURITY;

CREATE UNIQUE INDEX uq_product_settings_project ON public.product_settings USING btree (project_id);

ALTER TABLE public.product_settings ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.product_settings USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.product_settings
    ADD CONSTRAINT product_settings_pkey PRIMARY KEY (id);

-- @phase fk
ALTER TABLE ONLY public.product_settings
    ADD CONSTRAINT product_settings_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id);

-- @phase comment
COMMENT ON TABLE public.product_settings IS '商品设置：每工程一行；修改写 setting_audit_logs 审计';

COMMENT ON COLUMN public.product_settings.warn_below_cost IS '售价低于 SKU 构成当前成本合计时是否提示（仅提示不拦截）';

COMMENT ON COLUMN public.product_settings.default_bundle_layout IS '套装默认展示样式：list / table / grid（新建套装时的初值）';

COMMENT ON COLUMN public.product_settings.catalog_page_size IS '前台商品目录默认每页条数（1–60，仅 pageSize 缺省时生效）';

COMMENT ON COLUMN public.product_settings.default_product_status IS '新建商品默认状态：draft（草稿）/ published（直接发布，需通过可发布校验）';

COMMENT ON COLUMN public.product_settings.allow_comments IS '是否允许商品评论总开关（关闭后前台隐藏评价表单且接口拒绝提交）';

COMMENT ON COLUMN public.product_settings.comment_purchase_required IS '商品评论是否要求购买过该商品（true=已购可评，false=登录即可评，仍进审核队列）';

COMMENT ON COLUMN public.product_settings.catalog_mode IS '目录模式：前台隐藏加购与价格，整站降级为纯展示目录';

COMMENT ON COLUMN public.product_settings.new_badge_days IS '新品标天数：上架 N 天内前台显示新品标，0 关闭';
