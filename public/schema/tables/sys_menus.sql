-- table: sys_menus（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase pre
CREATE SEQUENCE public.sys_menus_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- @phase ddl
CREATE TABLE public.sys_menus (
    id bigint NOT NULL,
    permission_code character varying(100),
    title character varying(50) NOT NULL,
    parent_id bigint DEFAULT 0 NOT NULL,
    type smallint DEFAULT 2 NOT NULL,
    path character varying(100) DEFAULT ''::character varying NOT NULL,
    component character varying(255) DEFAULT ''::character varying NOT NULL,
    external_url character varying(300) DEFAULT ''::character varying NOT NULL,
    icon character varying(50) DEFAULT ''::character varying NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    is_hidden smallint DEFAULT 0 NOT NULL,
    is_public smallint DEFAULT 0 NOT NULL,
    is_system smallint DEFAULT 0 NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    remark character varying(200),
    create_by bigint DEFAULT 0 NOT NULL,
    create_time timestamp with time zone,
    update_by bigint DEFAULT 0 NOT NULL,
    update_time timestamp with time zone,
    deleted_at timestamp with time zone,
    title_key character varying(100)
);

ALTER SEQUENCE public.sys_menus_id_seq OWNED BY public.sys_menus.id;

ALTER TABLE ONLY public.sys_menus ALTER COLUMN id SET DEFAULT nextval('public.sys_menus_id_seq'::regclass);

CREATE TRIGGER trg_sys_menus_sync_menu_permission AFTER INSERT OR UPDATE OF permission_code ON public.sys_menus FOR EACH ROW EXECUTE FUNCTION public.sys_menus_sync_menu_permission();

-- @phase constr
ALTER TABLE ONLY public.sys_menus
    ADD CONSTRAINT sys_menus_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_sys_menus_parent_id ON public.sys_menus USING btree (parent_id);

-- @phase comment
COMMENT ON TABLE public.sys_menus IS '菜单表';

COMMENT ON COLUMN public.sys_menus.permission_code IS '关联权限编码';

COMMENT ON COLUMN public.sys_menus.type IS '类型：1目录 2菜单 3按钮 4iframe 5外链';

COMMENT ON COLUMN public.sys_menus.component IS '已退役（587）：soybean-admin / Vue SPA 时代的组件路径。后台改为 HTMX + Jet SSR 后页面路由只认 path，本列已无生产者与消费者，仅为历史 seed 的写入通道保留，可无视。';

COMMENT ON COLUMN public.sys_menus.status IS '状态：0禁用 1启用';

COMMENT ON COLUMN public.sys_menus.is_hidden IS '是否隐藏：0否 1是';

COMMENT ON COLUMN public.sys_menus.create_time IS '审计 DB-018：由 timestamp 统一为 timestamptz；历史值按会话时区解释';

COMMENT ON COLUMN public.sys_menus.update_time IS '审计 DB-018：由 timestamp 统一为 timestamptz；历史值按会话时区解释';

COMMENT ON COLUMN public.sys_menus.deleted_at IS '审计 DB-018：由 timestamp 统一为 timestamptz；历史值按会话时区解释';

COMMENT ON COLUMN public.sys_menus.title_key IS 'i18n 标题 key（routes 接口按语言翻译，未命中回退 title）';

-- @phase data
INSERT INTO public.sys_menus VALUES
	(12, 'project:create', '新建项目', 7, 3, '', '', '', '', 1, 0, 0, 1, 20, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'project.create'),
	(2, NULL, '库存', 0, 1, '', '', '', 'warehouse', 1, 0, 0, 1, 8, '库存模块一级目录：库存流水 / 仓库 / 货源 / 采购 / 变动原因', 0, '2026-11-15 20:36:54.626655+08', 0, '2026-11-15 20:36:54.628945+08', NULL, 'navInventory'),
	(3, 'inventory:warehouse_list', '仓库管理', 2, 2, '/admin/inventory/warehouses', '', '', '', 1, 0, 0, 1, 7, '仓库实体：短码 / 默认仓 / 状态', 0, '2026-11-15 20:36:54.626655+08', 0, '2026-11-15 20:36:54.628945+08', NULL, 'navWarehouses'),
	(4, 'inventory:reason_list', '变动原因字典', 2, 2, '/admin/inventory/reasons', '', '', '', 1, 0, 0, 1, 8, '库存变动原因的取值集合（内置 + 自定义）', 0, '2026-11-15 20:36:54.626655+08', 0, '2026-11-15 20:36:54.628945+08', NULL, 'navInvReasons'),
	(13, 'project:update', '更新项目', 7, 3, '', '', '', '', 1, 0, 0, 1, 21, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'project.update'),
	(14, 'project:detail', '项目详情', 7, 3, '', '', '', '', 1, 0, 0, 1, 22, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'project.detail'),
	(15, 'page:create', '新建页面', 7, 3, '', '', '', '', 1, 0, 0, 1, 10, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'page.create'),
	(16, 'page:detail', '页面详情', 7, 3, '', '', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'page.detail'),
	(17, 'page:draft_save', '保存草稿', 7, 3, '', '', '', '', 1, 0, 0, 1, 12, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'page.draft_save'),
	(18, 'page:revision_list', '修订记录', 7, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'page.revision_list'),
	(19, 'page:build', '构建页面', 7, 3, '', '', '', '', 1, 0, 0, 1, 14, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'page.build'),
	(20, 'page:publish', '发布页面', 7, 3, '', '', '', '', 1, 0, 0, 1, 15, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'page.publish'),
	(21, 'page:rollback', '回滚页面', 7, 3, '', '', '', '', 1, 0, 0, 1, 16, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'page.rollback'),
	(22, 'page:url_update', '更新页面URL', 7, 3, '', '', '', '', 1, 0, 0, 1, 17, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'page.url_update'),
	(23, 'block:create', '新建区块', 8, 3, '', '', '', '', 1, 0, 0, 1, 10, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'block.create'),
	(24, 'block:detail', '区块详情', 8, 3, '', '', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'block.detail'),
	(25, 'block:update', '更新区块', 8, 3, '', '', '', '', 1, 0, 0, 1, 12, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'block.update'),
	(5, NULL, '内容', 0, 1, '', '', '', 'file-text', 1, 0, 0, 1, 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navContent'),
	(94, NULL, '管理', 0, 1, '', '', '', 'shield-check', 1, 0, 0, 1, 9, NULL, 0, '2026-11-15 20:36:55.534492+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navSystem'),
	(95, NULL, '商品', 0, 1, '', '', '', 'boxes', 1, 0, 0, 1, 2, NULL, 0, '2026-11-15 20:36:55.534492+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navProdRoot'),
	(96, NULL, '订单', 0, 1, '', '', '', 'shopping-cart', 1, 0, 0, 1, 3, NULL, 0, '2026-11-15 20:36:55.534492+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navOrderRoot'),
	(97, NULL, '站点', 0, 1, '', '', '', 'globe', 1, 0, 0, 1, 6, NULL, 0, '2026-11-15 20:36:55.534492+08', 0, '2026-11-15 20:36:56.003241+08', NULL, 'navSite'),
	(54, 'product:tag_recalc', '重算商品标签', 50, 3, '', '', '', '', 1, 0, 0, 1, 43, NULL, 0, '2026-11-15 20:36:55.205987+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'product.tag_recalc'),
	(56, 'product:pricing_preview', '预览定价', 55, 3, '', '', '', '', 1, 0, 0, 1, 50, NULL, 0, '2026-11-15 20:36:55.212196+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'product.pricing_preview'),
	(57, 'product:pricing_apply', '应用定价', 55, 3, '', '', '', '', 1, 0, 0, 1, 51, NULL, 0, '2026-11-15 20:36:55.212196+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'product.pricing_apply'),
	(59, 'inventory:warehouse_create', '新建仓库', 3, 3, '', '', '', '', 1, 0, 0, 1, 60, NULL, 0, '2026-11-15 20:36:55.218377+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'inventory.warehouse_create'),
	(60, 'inventory:warehouse_update', '修改仓库', 3, 3, '', '', '', '', 1, 0, 0, 1, 61, NULL, 0, '2026-11-15 20:36:55.218377+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'inventory.warehouse_update'),
	(61, 'inventory:warehouse_delete', '删除仓库', 3, 3, '', '', '', '', 1, 0, 0, 1, 62, NULL, 0, '2026-11-15 20:36:55.218377+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'inventory.warehouse_delete'),
	(63, 'inventory:source_create', '货源管理', 62, 3, '', '', '', '', 1, 0, 0, 1, 70, NULL, 0, '2026-11-15 20:36:55.227349+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'inventory.source_create'),
	(64, 'inventory:source_update', '货源管理', 62, 3, '', '', '', '', 1, 0, 0, 1, 71, NULL, 0, '2026-11-15 20:36:55.227349+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'inventory.source_update'),
	(65, 'inventory:source_delete', '货源管理', 62, 3, '', '', '', '', 1, 0, 0, 1, 72, NULL, 0, '2026-11-15 20:36:55.227349+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'inventory.source_delete'),
	(67, 'inventory:purchase_create', '采购入库', 66, 3, '', '', '', '', 1, 0, 0, 1, 80, NULL, 0, '2026-11-15 20:36:55.231493+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'inventory.purchase_create'),
	(68, 'inventory:purchase_receipt', '采购入库', 66, 3, '', '', '', '', 1, 0, 0, 1, 81, NULL, 0, '2026-11-15 20:36:55.231493+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'inventory.purchase_receipt'),
	(69, 'inventory:purchase_production', '采购入库', 66, 3, '', '', '', '', 1, 0, 0, 1, 82, NULL, 0, '2026-11-15 20:36:55.231493+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'inventory.purchase_production'),
	(72, 'mail:account_save', '新建 / 编辑账号', 71, 3, '', '', '', '', 1, 0, 0, 1, 60, NULL, 0, '2026-11-15 20:36:55.2406+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'mail.account_save'),
	(73, 'mail:account_delete', '删除账号', 71, 3, '', '', '', '', 1, 0, 0, 1, 61, NULL, 0, '2026-11-15 20:36:55.2406+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'mail.account_delete'),
	(74, 'mail:account_default', '设默认账号', 71, 3, '', '', '', '', 1, 0, 0, 1, 62, NULL, 0, '2026-11-15 20:36:55.2406+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'mail.account_default'),
	(75, 'mail:account_test', '测试发送', 71, 3, '', '', '', '', 1, 0, 0, 1, 63, NULL, 0, '2026-11-15 20:36:55.2406+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'mail.account_test'),
	(92, 'content:list', '文章', 5, 2, '/admin/articles', 'view.articles', '', '', 1, 0, 0, 1, 1, NULL, 0, '2026-11-15 20:36:55.282645+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navArticles'),
	(7, 'page:list', '页面管理', 97, 2, '/admin/pages', 'view.page', '', '', 1, 0, 0, 1, 3, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navPages'),
	(8, 'block:list', '区块管理', 97, 2, '/admin/blocks', 'view.block', '', '', 1, 0, 0, 1, 4, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navBlocks'),
	(9, 'media:list', '媒体管理', 5, 2, '/admin/media', 'view.media', '', '', 1, 0, 0, 1, 6, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navMedia'),
	(1, 'i18n:manage', '文案词条', 94, 2, '/admin/i18n', 'view.i18n', '', '', 1, 0, 0, 1, 7, NULL, 0, '2026-11-15 20:36:54.432004+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navI18n'),
	(36, 'product:list', '商品管理', 95, 2, '/admin/products', 'view.product', '', '', 1, 0, 0, 1, 1, NULL, 0, '2026-11-15 20:36:55.194827+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navProducts'),
	(37, 'product:attribute_list', '商品属性', 95, 2, '/admin/product-attributes', 'view.product.attributes', '', '', 1, 0, 0, 1, 2, NULL, 0, '2026-11-15 20:36:55.198605+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navProdAttrs'),
	(42, 'product:category_list', '商品分类', 95, 2, '/admin/product-categories', 'view.product.categories', '', '', 1, 0, 0, 1, 3, NULL, 0, '2026-11-15 20:36:55.202308+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navProdCats'),
	(43, 'product:brand_list', '商品品牌', 95, 2, '/admin/product-brands', 'view.product.brands', '', '', 1, 0, 0, 1, 4, NULL, 0, '2026-11-15 20:36:55.202308+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navProdBrands'),
	(50, 'product:tag_list', '商品标签', 95, 2, '/admin/product-tags', 'view.product.tags', '', '', 1, 0, 0, 1, 5, NULL, 0, '2026-11-15 20:36:55.205987+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navProdTags'),
	(70, 'masterdata:change_list', '变更记录', 95, 2, '/admin/masterdata/changes', 'view.masterdata.changes', '', '', 1, 0, 0, 1, 12, NULL, 0, '2026-11-15 20:36:55.238929+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navMdChanges'),
	(89, 'order:list', '全部订单', 96, 2, '/admin/orders', 'view.order', '', '', 1, 0, 0, 1, 1, NULL, 0, '2026-11-15 20:36:55.270502+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navOrders'),
	(90, 'order:coupon_list', '优惠码', 122, 2, '/admin/coupons', 'view.order.coupon', '', '', 1, 0, 0, 1, 7, NULL, 0, '2026-11-15 20:36:55.270502+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navCoupons'),
	(93, 'page:redirect_view', '重定向管理', 238, 2, '/admin/page-redirects', 'view.page.redirects', '', '', 1, 0, 0, 1, 4, NULL, 0, '2026-11-15 20:36:55.520069+08', 0, '2026-11-21 00:00:00+00', NULL, 'navRedirects'),
	(71, 'mail:account_list', '邮箱管理', 122, 2, '/admin/mail', 'view.mail', '', '', 1, 0, 0, 1, 5, NULL, 0, '2026-11-15 20:36:55.2406+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navMailAccts'),
	(99, 'admin:list', '管理员', 94, 2, '/admin/administrators', '', '', '', 1, 0, 0, 1, 1, NULL, 0, '2026-11-15 20:36:55.534492+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navAdmins'),
	(100, 'role:list', '角色管理', 94, 2, '/admin/roles', '', '', '', 1, 0, 0, 1, 2, NULL, 0, '2026-11-15 20:36:55.534492+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navRoles'),
	(101, 'menu:list', '菜单管理', 94, 2, '/admin/menus', '', '', '', 1, 0, 0, 1, 3, NULL, 0, '2026-11-15 20:36:55.534492+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navMenus'),
	(102, 'permission:list', '权限资源', 94, 2, '/admin/permissions', '', '', '', 1, 0, 0, 1, 4, NULL, 0, '2026-11-15 20:36:55.534492+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navPerms'),
	(104, 'datarule:list', '数据权限', 94, 2, '/admin/datarules', '', '', '', 1, 0, 0, 1, 6, NULL, 0, '2026-11-15 20:36:55.534492+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navDataRules'),
	(105, 'contenttemplate:list', '内容模板', 97, 2, '/admin/content-templates', '', '', '', 1, 0, 0, 1, 5, NULL, 0, '2026-11-15 20:36:55.534492+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navContentTpls'),
	(106, 'navigation:list', '导航菜单', 97, 2, '/admin/navigations', '', '', '', 1, 0, 0, 1, 6, NULL, 0, '2026-11-15 20:36:55.534492+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navMenusSite'),
	(108, 'order:aftersale_list', '售后单', 96, 2, '/admin/returns', '', '', '', 1, 0, 0, 1, 4, NULL, 0, '2026-11-15 20:36:55.534492+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navReturns'),
	(109, 'project:theme_list', '主题管理', 97, 2, '/admin/themes', '', '', '', 1, 0, 0, 1, 1, NULL, 0, '2026-11-15 20:36:55.534492+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navThemes'),
	(110, 'project:detail', '工程设置', 97, 2, '/admin/settings', '', '', '', 1, 0, 0, 1, 2, NULL, 0, '2026-11-15 20:36:55.534492+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navSiteCfg'),
	(111, 'seo:audit', 'SEO 控制台', 238, 2, '/admin/seo', '', '', '', 1, 0, 0, 1, 3, NULL, 0, '2026-11-15 20:36:55.534492+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navSeo'),
	(55, 'product:pricing_rules', '定价工具', 95, 2, '/admin/product-pricing', 'view.product.pricing', '', '', 1, 0, 0, 1, 6, NULL, 0, '2026-11-15 20:36:55.212196+08', 0, '2026-11-15 20:36:55.599084+08', NULL, 'navProdPricing'),
	(112, 'mail:campaign_list', '群发活动', 122, 2, '/admin/mail/campaigns', '', '', 'send', 1, 0, 0, 1, 2, NULL, 0, '2026-11-15 20:36:55.534492+08', 0, '2026-11-15 20:36:56.003241+08', NULL, 'navCampaigns'),
	(62, 'inventory:source_list', '货源管理', 2, 2, '/admin/inventory/sources', 'view.inventory.sources', '', '', 1, 0, 0, 1, 12, NULL, 0, '2026-11-15 20:36:55.227349+08', 0, '2026-11-15 20:36:56.217957+08', NULL, 'navInvSources'),
	(66, 'inventory:purchase_list', '采购入库', 2, 2, '/admin/inventory/purchases', 'view.inventory.purchases', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:55.231493+08', 0, '2026-11-15 20:36:56.217957+08', NULL, 'navPurchases'),
	(115, NULL, '仪表盘', 0, 2, '/admin', '', '', 'layout-dashboard', 1, 0, 1, 1, 0, NULL, 0, '2026-11-15 20:36:55.534492+08', 0, '2026-11-15 20:36:55.534492+08', NULL, 'navDashboard'),
	(118, 'comment:list', '评论审核', 5, 2, '/admin/comments', 'view.comments', '', '', 1, 0, 0, 1, 30, NULL, 0, '2026-11-15 20:36:55.90286+08', 0, '2026-11-15 20:36:55.90286+08', NULL, 'cmtMenu'),
	(119, 'sysconfig:get', '系统设置', 94, 2, '/admin/system', '', '', 'settings', 1, 0, 0, 1, 8, NULL, 0, '2026-11-15 20:36:55.980196+08', 0, '2026-11-15 20:36:55.980196+08', NULL, 'navSysCfg'),
	(122, NULL, '营销', 0, 1, '', '', '', 'megaphone', 1, 0, 0, 1, 5, '营销模块一级目录：联系人 / 群发活动 / 邮件模板 / 自动化任务', 0, '2026-11-15 20:36:56.003241+08', 0, '2026-11-15 20:36:56.003241+08', NULL, 'navMarketing'),
	(114, 'mail:automation_list', '自动化任务', 122, 2, '/admin/mail/automation', '', '', 'workflow', 1, 0, 0, 1, 4, NULL, 0, '2026-11-15 20:36:55.534492+08', 0, '2026-11-15 20:36:56.003241+08', NULL, 'navAutomation'),
	(123, 'mail:contact_list', '联系人', 122, 2, '/admin/mail/contacts', '', '', 'users', 1, 0, 0, 1, 1, '联系人名单：筛选 / 改状态 / 导入', 0, '2026-11-15 20:36:56.003241+08', 0, '2026-11-15 20:36:56.003241+08', NULL, 'navContacts'),
	(124, 'mail:template_list', '邮件模板', 122, 2, '/admin/mail/templates', '', '', 'mail', 1, 0, 0, 1, 3, '邮件模板：标识 / 语言 / 主题 / 变量', 0, '2026-11-15 20:36:56.003241+08', 0, '2026-11-15 20:36:56.003241+08', NULL, 'navMailTpls'),
	(120, NULL, '大模型', 94, 1, '', '', '', 'sparkles', 1, 0, 0, 1, 10, NULL, 0, '2026-11-15 20:36:55.996319+08', 0, '2026-11-15 20:36:56.033054+08', NULL, 'navAiRoot'),
	(128, 'ai:token_list', '开放 API 令牌', 120, 2, '/admin/ai/tokens', '', '', '', 1, 0, 0, 1, 4, NULL, 0, '2026-11-15 20:36:56.048414+08', 0, '2026-11-15 20:36:56.048414+08', NULL, 'navAiMcp'),
	(130, 'user:customer_list', '客户列表', 129, 2, '/admin/customers', '', '', 'users', 1, 0, 0, 1, 2, NULL, 0, '2026-11-15 20:36:56.077078+08', 0, '2026-11-15 20:36:56.077078+08', NULL, 'navCustList'),
	(131, 'user:customer_list', '客户概览', 129, 2, '/admin/customers/overview', '', '', '', 1, 0, 0, 1, 1, NULL, 0, '2026-11-15 20:36:56.077078+08', 0, '2026-11-15 20:36:56.077078+08', NULL, 'navCustOv'),
	(132, 'user:customer_list', 'RFM 分析', 129, 2, '/admin/customers/rfm', '', '', '', 1, 0, 0, 1, 3, NULL, 0, '2026-11-15 20:36:56.082292+08', 0, '2026-11-15 20:36:56.082292+08', NULL, 'navCustRfm'),
	(133, 'user:customer_list', '群组留存', 129, 2, '/admin/customers/cohort', '', '', '', 1, 0, 0, 1, 4, NULL, 0, '2026-11-15 20:36:56.084836+08', 0, '2026-11-15 20:36:56.084836+08', NULL, 'navCustCohort'),
	(26, 'block:delete', '删除区块', 8, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'block.delete'),
	(27, 'media:upload', '上传媒体', 9, 3, '', '', '', '', 1, 0, 0, 1, 10, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'media.upload'),
	(28, 'media:detail', '媒体详情', 9, 3, '', '', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'media.detail'),
	(29, 'media:update', '更新媒体', 9, 3, '', '', '', '', 1, 0, 0, 1, 12, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'media.update'),
	(30, 'media:delete', '删除媒体', 9, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'media.delete'),
	(31, 'media:category_tree', '媒体分类树', 9, 3, '', '', '', '', 1, 0, 0, 1, 14, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'media.category_tree'),
	(32, 'media:category_create', '新建分类', 9, 3, '', '', '', '', 1, 0, 0, 1, 15, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'media.category_create') ON CONFLICT DO NOTHING;
INSERT INTO public.sys_menus VALUES
	(33, 'media:category_update', '更新分类', 9, 3, '', '', '', '', 1, 0, 0, 1, 16, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'media.category_update'),
	(34, 'media:category_delete', '删除分类', 9, 3, '', '', '', '', 1, 0, 0, 1, 17, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'media.category_delete'),
	(38, 'product:attribute_create', '新建属性组', 37, 3, '', '', '', '', 1, 0, 0, 1, 10, NULL, 0, '2026-11-15 20:36:55.198605+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'product.attribute_create'),
	(39, 'product:attribute_update', '更新属性组', 37, 3, '', '', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:55.198605+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'product.attribute_update'),
	(40, 'product:attribute_delete', '删除属性组', 37, 3, '', '', '', '', 1, 0, 0, 1, 12, NULL, 0, '2026-11-15 20:36:55.198605+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'product.attribute_delete'),
	(41, 'product:attribute_set_values', '保存属性值', 37, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-11-15 20:36:55.198605+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'product.attribute_set_values'),
	(44, 'product:category_create', '新建商品分类', 42, 3, '', '', '', '', 1, 0, 0, 1, 20, NULL, 0, '2026-11-15 20:36:55.202308+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'product.category_create'),
	(125, 'mail:contact_save', '保存联系人', 123, 3, '', '', '', '', 1, 0, 0, 1, 68, NULL, 0, '2026-11-15 20:36:56.018249+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'mail.contact_save'),
	(126, 'mail:contact_delete', '删除联系人', 123, 3, '', '', '', '', 1, 0, 0, 1, 69, NULL, 0, '2026-11-15 20:36:56.018249+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'mail.contact_delete'),
	(127, 'mail:contact_tag', '批量打标签', 123, 3, '', '', '', '', 1, 0, 0, 1, 70, NULL, 0, '2026-11-15 20:36:56.018249+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'mail.contact_tag'),
	(116, 'membership:tier_list', '会员等级与权益', 129, 2, '/admin/membership', 'view.membership', '', '', 1, 0, 0, 1, 6, NULL, 0, '2026-11-15 20:36:55.882563+08', 0, '2026-11-15 20:36:56.217957+08', NULL, 'mbrMenuTiers'),
	(117, 'membership:assign_list', '会员归属', 129, 2, '/admin/membership/assignments', 'view.membership_assignments', '', '', 1, 0, 0, 1, 7, NULL, 0, '2026-11-15 20:36:55.882563+08', 0, '2026-11-15 20:36:56.217957+08', NULL, 'mbrAssignMenu'),
	(129, NULL, '客户', 0, 1, '', '', '', 'users', 1, 0, 0, 1, 4, NULL, 0, '2026-11-15 20:36:56.077078+08', 0, '2026-11-15 20:36:56.217957+08', NULL, 'navCustomers'),
	(45, 'product:category_update', '更新商品分类', 42, 3, '', '', '', '', 1, 0, 0, 1, 21, NULL, 0, '2026-11-15 20:36:55.202308+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'product.category_update'),
	(46, 'product:category_delete', '删除商品分类', 42, 3, '', '', '', '', 1, 0, 0, 1, 22, NULL, 0, '2026-11-15 20:36:55.202308+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'product.category_delete'),
	(47, 'product:brand_create', '新建商品品牌', 43, 3, '', '', '', '', 1, 0, 0, 1, 30, NULL, 0, '2026-11-15 20:36:55.202308+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'product.brand_create'),
	(48, 'product:brand_update', '更新商品品牌', 43, 3, '', '', '', '', 1, 0, 0, 1, 31, NULL, 0, '2026-11-15 20:36:55.202308+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'product.brand_update'),
	(49, 'product:brand_delete', '删除商品品牌', 43, 3, '', '', '', '', 1, 0, 0, 1, 32, NULL, 0, '2026-11-15 20:36:55.202308+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'product.brand_delete'),
	(51, 'product:tag_create', '新建商品标签', 50, 3, '', '', '', '', 1, 0, 0, 1, 40, NULL, 0, '2026-11-15 20:36:55.205987+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'product.tag_create'),
	(52, 'product:tag_update', '更新商品标签', 50, 3, '', '', '', '', 1, 0, 0, 1, 41, NULL, 0, '2026-11-15 20:36:55.205987+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'product.tag_update'),
	(53, 'product:tag_delete', '删除商品标签', 50, 3, '', '', '', '', 1, 0, 0, 1, 42, NULL, 0, '2026-11-15 20:36:55.205987+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'product.tag_delete'),
	(76, 'mail:template_save', '编辑模板', 71, 3, '', '', '', '', 1, 0, 0, 1, 64, NULL, 0, '2026-11-15 20:36:55.2406+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'mail.template_save'),
	(77, 'mail:template_delete', '删除模板', 71, 3, '', '', '', '', 1, 0, 0, 1, 65, NULL, 0, '2026-11-15 20:36:55.2406+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'mail.template_delete'),
	(78, 'mail:contact_import', '导入联系人', 71, 3, '', '', '', '', 1, 0, 0, 1, 66, NULL, 0, '2026-11-15 20:36:55.2406+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'mail.contact_import'),
	(79, 'mail:contact_status', '修改联系人状态', 71, 3, '', '', '', '', 1, 0, 0, 1, 67, NULL, 0, '2026-11-15 20:36:55.2406+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'mail.contact_status'),
	(80, 'mail:campaign_save', '新建 / 编辑活动', 71, 3, '', '', '', '', 1, 0, 0, 1, 70, NULL, 0, '2026-11-15 20:36:55.244177+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'mail.campaign_save'),
	(81, 'mail:campaign_delete', '删除活动', 71, 3, '', '', '', '', 1, 0, 0, 1, 71, NULL, 0, '2026-11-15 20:36:55.244177+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'mail.campaign_delete'),
	(82, 'mail:campaign_start', '启动群发', 71, 3, '', '', '', '', 1, 0, 0, 1, 72, NULL, 0, '2026-11-15 20:36:55.244177+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'mail.campaign_start'),
	(83, 'mail:automation_save', '保存流程', 71, 3, '', '', '', '', 1, 0, 0, 1, 80, NULL, 0, '2026-11-15 20:36:55.248878+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'mail.automation_save'),
	(84, 'mail:automation_status', '启停流程', 71, 3, '', '', '', '', 1, 0, 0, 1, 81, NULL, 0, '2026-11-15 20:36:55.248878+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'mail.automation_status'),
	(85, 'mail:automation_delete', '删除流程', 71, 3, '', '', '', '', 1, 0, 0, 1, 82, NULL, 0, '2026-11-15 20:36:55.248878+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'mail.automation_delete'),
	(86, 'mail:automation_start', '加入流程', 71, 3, '', '', '', '', 1, 0, 0, 1, 83, NULL, 0, '2026-11-15 20:36:55.248878+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'mail.automation_start'),
	(87, 'mail:automation_tick', '补投延时实例', 71, 3, '', '', '', '', 1, 0, 0, 1, 84, NULL, 0, '2026-11-15 20:36:55.248878+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'mail.automation_tick'),
	(88, 'mail:automation_layout', '邮箱管理', 71, 3, '', '', '', '', 1, 0, 0, 1, 85, NULL, 0, '2026-11-15 20:36:55.251869+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'mail.automation_layout'),
	(135, 'admin:create', '新建管理员', 99, 3, '', '', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'admin.create'),
	(136, 'admin:delete', '删除管理员', 99, 3, '', '', '', '', 1, 0, 0, 1, 12, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'admin.delete'),
	(137, 'admin:edit', '编辑管理员', 99, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'admin.edit'),
	(138, 'admin:menu_list', '管理员菜单查看', 99, 3, '', '', '', '', 1, 0, 0, 1, 14, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'admin.menu_list'),
	(139, 'admin:role_list', '管理员角色查看', 99, 3, '', '', '', '', 1, 0, 0, 1, 15, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'admin.role_list'),
	(140, 'ai:chat', 'ai:chat', 240, 3, '', '', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'ai.chat'),
	(141, 'ai:provider_delete', 'ai:provider_delete', 240, 3, '', '', '', '', 1, 0, 0, 1, 12, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'ai.provider_delete'),
	(142, 'ai:provider_models_fetch', 'ai:provider_models_fetch', 240, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'ai.provider_models_fetch'),
	(143, 'ai:provider_models_restore', 'ai:provider_models_restore', 240, 3, '', '', '', '', 1, 0, 0, 1, 14, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'ai.provider_models_restore'),
	(144, 'ai:provider_models_save', 'ai:provider_models_save', 240, 3, '', '', '', '', 1, 0, 0, 1, 15, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'ai.provider_models_save'),
	(145, 'ai:provider_save', 'ai:provider_save', 240, 3, '', '', '', '', 1, 0, 0, 1, 16, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'ai.provider_save'),
	(146, 'ai:provider_status', 'ai:provider_status', 240, 3, '', '', '', '', 1, 0, 0, 1, 17, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'ai.provider_status'),
	(147, 'ai:session_append', 'ai:session_append', 240, 3, '', '', '', '', 1, 0, 0, 1, 18, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'ai.session_append'),
	(148, 'ai:session_archive', 'ai:session_archive', 240, 3, '', '', '', '', 1, 0, 0, 1, 19, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'ai.session_archive'),
	(149, 'ai:session_fold', 'ai:session_fold', 240, 3, '', '', '', '', 1, 0, 0, 1, 20, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'ai.session_fold'),
	(150, 'ai:session_rename', 'ai:session_rename', 240, 3, '', '', '', '', 1, 0, 0, 1, 21, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'ai.session_rename'),
	(151, 'comment:review', 'comment:review', 118, 3, '', '', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'comment.review'),
	(152, 'content:create', '内容创建', 92, 3, '', '', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'content.create'),
	(153, 'contenttemplate:create', '模板创建', 105, 3, '', '', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'contenttemplate.create'),
	(154, 'datarule:create', '新建数据规则', 104, 3, '', '', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'datarule.create'),
	(155, 'datarule:delete', '删除数据规则', 104, 3, '', '', '', '', 1, 0, 0, 1, 12, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'datarule.delete'),
	(156, 'datarule:update', '更新数据规则', 104, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'datarule.update'),
	(160, 'i18n:manage', '文案词条管理', 1, 3, '', '', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'i18n.manage'),
	(161, 'inventory:reason_create', '新建变动原因', 4, 3, '', '', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'inventory.reason_create'),
	(162, 'inventory:reason_update', '修改变动原因', 4, 3, '', '', '', '', 1, 0, 0, 1, 12, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'inventory.reason_update'),
	(163, 'membership:assign_set', 'membership:assign_set', 117, 3, '', '', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'membership.assign_set'),
	(164, 'membership:assign_unlock', 'membership:assign_unlock', 117, 3, '', '', '', '', 1, 0, 0, 1, 12, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'membership.assign_unlock'),
	(165, 'membership:tier_create', 'membership:tier_create', 116, 3, '', '', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'membership.tier_create'),
	(166, 'membership:tier_delete', 'membership:tier_delete', 116, 3, '', '', '', '', 1, 0, 0, 1, 12, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'membership.tier_delete'),
	(167, 'membership:tier_update', 'membership:tier_update', 116, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'membership.tier_update'),
	(168, 'menu:create', '新建菜单', 101, 3, '', '', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'menu.create'),
	(169, 'menu:delete', '删除菜单', 101, 3, '', '', '', '', 1, 0, 0, 1, 12, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'menu.delete'),
	(170, 'menu:update', '更新菜单', 101, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'menu.update'),
	(171, 'navigation:delete', '导航删除', 106, 3, '', '', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'navigation.delete'),
	(172, 'navigation:update', '导航更新', 106, 3, '', '', '', '', 1, 0, 0, 1, 12, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'navigation.update'),
	(173, 'order:coupon_create', '新建优惠码', 90, 3, '', '', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'order.coupon_create'),
	(174, 'order:coupon_update', '修改优惠码', 90, 3, '', '', '', '', 1, 0, 0, 1, 12, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'order.coupon_update'),
	(175, 'order:create', '新建订单', 89, 3, '', '', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'order.create'),
	(176, 'page:delete', '删除页面', 7, 3, '', '', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'page.delete'),
	(177, 'permission:create', '新建权限点', 102, 3, '', '', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'permission.create'),
	(178, 'permission:delete', '删除权限点', 102, 3, '', '', '', '', 1, 0, 0, 1, 12, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'permission.delete'),
	(179, 'permission:update', '更新权限点', 102, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'permission.update'),
	(180, 'product:create', '商品创建', 36, 3, '', '', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'product.create'),
	(181, 'product:delete', '商品删除', 36, 3, '', '', '', '', 1, 0, 0, 1, 12, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'product.delete'),
	(182, 'product:update', '商品更新', 36, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'product.update'),
	(183, 'product:variant_create', '变体创建', 36, 3, '', '', '', '', 1, 0, 0, 1, 14, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'product.variant_create'),
	(184, 'product:variant_generate', '变体组合生成', 36, 3, '', '', '', '', 1, 0, 0, 1, 15, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'product.variant_generate'),
	(185, 'project:theme_create', '新建主题', 109, 3, '', '', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'project.theme_create'),
	(186, 'role:create', '新建角色', 100, 3, '', '', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'role.create'),
	(187, 'role:delete', '删除角色', 100, 3, '', '', '', '', 1, 0, 0, 1, 12, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'role.delete'),
	(188, 'role:menu_list', '角色菜单查看', 100, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'role.menu_list'),
	(189, 'role:update', '更新角色', 100, 3, '', '', '', '', 1, 0, 0, 1, 14, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'role.update'),
	(190, 'seo:audit', '产物 SEO 体检', 111, 3, '', '', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:56.123831+08', 0, '2026-11-15 20:36:56.123831+08', NULL, 'seo.audit'),
	(191, 'inventory:stock_list', '仓库商品 SKU', 2, 2, '/admin/inventory/skus', 'view.inventory.stock_skus', '', '', 1, 0, 0, 1, 1, NULL, 0, '2026-11-15 20:36:56.242741+08', 0, '2026-11-15 20:36:56.242741+08', NULL, 'skuTtl'),
	(192, 'inventory:stock_ensure', '新建仓库 SKU', 191, 3, '', '', '', '', 1, 0, 0, 1, 70, NULL, 0, '2026-11-15 20:36:56.242741+08', 0, '2026-11-15 20:36:56.242741+08', NULL, 'inventory.stock_create'),
	(193, 'inventory:stock_change', '修改仓库 SKU', 191, 3, '', '', '', '', 1, 0, 0, 1, 71, NULL, 0, '2026-11-15 20:36:56.242741+08', 0, '2026-11-15 20:36:56.242741+08', NULL, 'inventory.stock_update'),
	(194, 'inventory:movement_list', '库存流水', 2, 2, '/admin/inventory/movements', 'view.inventory.movements', '', '', 1, 0, 0, 1, 2, NULL, 0, '2026-11-15 20:36:56.249797+08', 0, '2026-11-15 20:36:56.249797+08', NULL, 'moveTitle'),
	(195, 'product:list', '发布记录', 95, 2, '/admin/products/publish-records', 'view.products.publish_records', '', '', 1, 0, 0, 1, 7, NULL, 0, '2026-11-15 20:36:56.283713+08', 0, '2026-11-15 20:36:56.283713+08', NULL, 'navProdPubRec'),
	(196, 'product:publish_attempts', '发布历史', 195, 3, '', '', '', '', 1, 0, 0, 1, 80, NULL, 0, '2026-11-15 20:36:56.299034+08', 0, '2026-11-15 20:36:56.299034+08', NULL, 'product.publish_attempts'),
	(197, 'ai:provider_models_append', 'ai:provider_models_append', 240, 3, '', '', '', '', 1, 0, 0, 1, 11, NULL, 0, '2026-11-15 20:36:56.356724+08', 0, '2026-11-15 20:36:56.356724+08', NULL, 'ai.provider_models_append'),
	(198, 'ai:provider_models_candidates', 'ai:provider_models_candidates', 240, 3, '', '', '', '', 1, 0, 0, 1, 12, NULL, 0, '2026-11-15 20:36:56.356724+08', 0, '2026-11-15 20:36:56.356724+08', NULL, 'ai.provider_models_candidates'),
	(199, 'ai:session_send', 'ai:session_send', 240, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-11-15 20:36:56.356724+08', 0, '2026-11-15 20:36:56.356724+08', NULL, 'ai.session_send') ON CONFLICT DO NOTHING;
INSERT INTO public.sys_menus VALUES
	(201, 'product:seo_score', '商品 SEO 评分', 36, 3, '', '', '', '', 1, 0, 0, 1, 60, NULL, 0, '2026-11-15 20:36:56.662101+08', 0, '2026-11-15 20:36:56.662101+08', NULL, 'product.seo_score'),
	(202, 'product:brand_seo_score', '品牌 SEO 评分', 43, 3, '', '', '', '', 1, 0, 0, 1, 61, NULL, 0, '2026-11-15 20:36:56.662101+08', 0, '2026-11-15 20:36:56.662101+08', NULL, 'product.brand_seo_score'),
	(203, 'product:category_seo_score', '分类 SEO 评分', 42, 3, '', '', '', '', 1, 0, 0, 1, 62, NULL, 0, '2026-11-15 20:36:56.662101+08', 0, '2026-11-15 20:36:56.662101+08', NULL, 'product.category_seo_score'),
	(204, 'product:rating_add', '新增商品评分', 36, 3, '', '', '', '', 1, 0, 0, 1, 63, NULL, 0, '2026-11-15 20:36:56.662101+08', 0, '2026-11-15 20:36:56.662101+08', NULL, 'product.rating_add'),
	(205, 'product:rating_delete', '删除商品评分', 36, 3, '', '', '', '', 1, 0, 0, 1, 64, NULL, 0, '2026-11-15 20:36:56.662101+08', 0, '2026-11-15 20:36:56.662101+08', NULL, 'product.rating_delete'),
	(206, 'ai:toolcall_list', '工具调用审计', 120, 2, '/admin/ai/audit', '', '', 'list', 1, 0, 0, 1, 5, NULL, 0, '2026-11-16 11:00:00.000000+08', 0, '2026-11-16 11:00:00.000000+08', NULL, 'navAiAudit') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(207, 'page:form_inbox', '表单收件', 7, 3, '', '', '', '', 1, 0, 0, 1, 20, NULL, 0, '2026-11-20 00:00:00+00', 0, '2026-11-20 00:00:00+00', NULL, 'formInbox') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(208, NULL, '我的', 0, 1, '', '', '', 'circle-user', 1, 1, 0, 1, 11, '本人资料与自助页面（移入顶栏用户菜单，隐藏于左栏）', 0, '2026-11-20 00:00:00+00', 0, '2026-11-20 00:00:00+00', NULL, 'myNav'),
	(209, 'admin:my_profile', '我的资料', 208, 2, '/admin/my/profile', '', '', '', 1, 0, 0, 1, 1, NULL, 0, '2026-11-20 00:00:00+00', 0, '2026-11-20 00:00:00+00', NULL, 'myProfile'),
	(211, 'order:status', '订单状态流转', 89, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00', NULL, 'order.status'),
	(212, 'order:cancel', '取消订单', 89, 3, '', '', '', '', 1, 0, 0, 1, 14, NULL, 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00', NULL, 'order.cancel'),
	(213, 'order:refund', '订单退款', 89, 3, '', '', '', '', 1, 0, 0, 1, 15, NULL, 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00', NULL, 'order.refund'),
	(214, 'order:note', '订单备注', 89, 3, '', '', '', '', 1, 0, 0, 1, 16, NULL, 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00', NULL, 'order.note'),
	(215, 'order:return_approve', '同意退货', 108, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00', NULL, 'order.return_approve'),
	(216, 'order:return_reject', '拒绝退货', 108, 3, '', '', '', '', 1, 0, 0, 1, 14, NULL, 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00', NULL, 'order.return_reject'),
	(218, 'inventory:stock_change', '库存调整', 3, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00', NULL, 'inventory.stock_change'),
	(219, 'product:detail_template_create', '新建详情模板', 36, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00', NULL, 'product.detail_template_create'),
	(220, 'product:detail_template_apply', '切换详情模板', 36, 3, '', '', '', '', 1, 0, 0, 1, 14, NULL, 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00', NULL, 'product.detail_template_apply'),
	(221, 'product:detail_template_publish', '发布详情页', 36, 3, '', '', '', '', 1, 0, 0, 1, 15, NULL, 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00', NULL, 'product.detail_template_publish'),
	(223, 'ai:my_audit', '我的工具调用', 208, 2, '/admin/my/ai-audit', '', '', '', 1, 0, 0, 1, 2, NULL, 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00', NULL, 'myAiAudit'),
	(224, 'ai:my_sessions', '我的 AI 会话', 208, 2, '/admin/my/ai-sessions', '', '', '', 1, 0, 0, 1, 3, NULL, 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00', NULL, 'myAiSessions'),
	(226, 'order:my_list', '我的订单', 208, 2, '/admin/my/orders', '', '', '', 1, 0, 0, 1, 5, NULL, 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00', NULL, 'myOrdersTitle'),
	(228, 'product:my_list', '我的商品', 208, 2, '/admin/my/products', '', '', '', 1, 0, 0, 1, 6, NULL, 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00', NULL, 'myProductsTitle'),
	(230, 'order:my_coupons', '我的优惠码', 208, 2, '/admin/my/coupons', '', '', '', 1, 0, 0, 1, 7, NULL, 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00', NULL, 'myCouponsTitle'),
	(232, 'inventory:my_purchases', '我的采购', 208, 2, '/admin/my/purchases', '', '', '', 1, 0, 0, 1, 8, NULL, 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00', NULL, 'myPurchaseTitle'),
	(234, 'contenttemplate:my_list', '我的内容模板', 208, 2, '/admin/my/content-templates', '', '', '', 1, 0, 0, 1, 9, NULL, 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00', NULL, 'myTplsTitle'),
	(236, 'mail:my_campaigns', '我的邮件活动', 208, 2, '/admin/my/mail-campaigns', '', '', '', 1, 0, 0, 1, 10, NULL, 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00', NULL, 'myCampaigns'),
	(237, 'mail:campaign_assign', '分配邮件活动', 112, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00', NULL, 'mail.campaign_assign') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(238, NULL, '流量', 0, 1, '', '', '', 'chart-line', 1, 0, 0, 1, 7, '流量与搜索：GSC/GA4、访问统计、SEO 体检与重定向', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00', NULL, 'navTraffic') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(239, NULL, '系统配置', 94, 1, '', '', '', 'sliders-horizontal', 1, 1, 0, 1, 8, '全局配置与外部服务连接（已收拢到系统设置页签）', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00', NULL, 'navCfgGroup') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(240, 'ai:provider_list', '模型供应商', 120, 2, '/admin/ai/providers', '', '', 'sparkles', 1, 0, 0, 1, 1, NULL, 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00', NULL, 'navAiProviders'),
	(241, 'ai:session_list', 'AI 会话', 120, 2, '/admin/ai/sessions', '', '', 'chat', 1, 0, 0, 1, 2, NULL, 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00', NULL, 'navAiSessions'),
	(242, 'ai:session_list', 'AI 用量', 120, 2, '/admin/ai/overview', '', '', 'chart-line', 1, 0, 0, 1, 3, NULL, 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00', NULL, 'navAiOverview') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(243, 'sysconfig:get', 'Google 授权', 239, 2, '/admin/system/google', '', '', 'key-round', 1, 1, 0, 1, 2, NULL, 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00', NULL, 'navCfgGoogle'),
	(244, 'sysconfig:get', 'DataForSEO', 239, 2, '/admin/system/dataforseo', '', '', 'plug-zap', 1, 1, 0, 1, 3, NULL, 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00', NULL, 'navCfgDfs'),
	(245, 'sysconfig:get', '数据库扩展', 239, 2, '/admin/system/extensions', '', '', 'database', 1, 1, 0, 1, 4, NULL, 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00', NULL, 'navCfgDbExt') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(246, 'analytics:view', '总览', 238, 2, '/admin/traffic', '', '', 'chart-line', 1, 0, 0, 1, 0, NULL, 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00', NULL, 'navTrafficOv') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(247, 'analytics:view', '搜索表现', 238, 2, '/admin/traffic/search', '', '', 'search', 1, 0, 0, 1, 1, NULL, 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00', NULL, 'navSearchPerf') ON CONFLICT DO NOTHING;

UPDATE public.sys_menus SET sort_order = 4, update_time = '2026-11-23 00:00:00+00' WHERE id = 111 AND sort_order <> 4;
UPDATE public.sys_menus SET sort_order = 7, update_time = '2026-11-23 00:00:00+00' WHERE id = 93 AND sort_order <> 7;

INSERT INTO public.sys_menus VALUES
	(248, 'analytics:view', '索引与收录', 238, 2, '/admin/traffic/indexing', '', '', 'file-search', 1, 0, 0, 1, 2, NULL, 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00', NULL, 'navIndexing') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(249, 'analytics:view', '报告与机会', 238, 2, '/admin/traffic/reports', '', '', 'clipboard-list', 1, 0, 0, 1, 5, NULL, 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00', NULL, 'navTrafficRpt') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(250, 'ai:task_view', '任务', 120, 2, '/admin/ai/tasks', '', '', 'list-checks', 1, 0, 0, 1, 6, NULL, 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00', NULL, 'navAiTasks'),
	(251, 'ai:review', '审核', 120, 2, '/admin/ai/review', '', '', 'clipboard-check', 1, 0, 0, 1, 7, NULL, 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00', NULL, 'navAiReview') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(252, 'traffic:keywords', '关键词与机会', 238, 2, '/admin/traffic/keywords', '', '', 'search', 1, 0, 0, 1, 6, NULL, 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00', NULL, 'navKeywords') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(253, 'kb:read', '知识库', 5, 2, '/admin/knowledge', '', '', 'library', 1, 0, 0, 1, 7, NULL, 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00', NULL, 'navKnowledge') ON CONFLICT DO NOTHING;

UPDATE public.sys_menus SET sort_order = 7, update_time = '2026-11-23 00:00:00+00' WHERE id = 251 AND sort_order <> 7;
UPDATE public.sys_menus SET sort_order = 8, update_time = '2026-11-23 00:00:00+00' WHERE id = 250 AND sort_order <> 8;

INSERT INTO public.sys_menus VALUES
	(254, 'ai:skill_read', 'Skills', 120, 2, '/admin/ai/skills', '', '', 'library', 1, 0, 0, 1, 6, NULL, 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00', NULL, 'navAiSkills') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(255, 'admin:my_profile_update', '保存资料', 209, 3, '', '', '', '', 1, 0, 0, 1, 1, NULL, 0, '2026-11-29 00:00:00+00', 0, '2026-11-29 00:00:00+00', NULL, 'myProfileSave') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(256, 'order:return_receive', '退货入库', 108, 3, '', '', '', '', 1, 0, 0, 1, 15, NULL, 0, '2026-11-29 00:00:00+00', 0, '2026-11-29 00:00:00+00', NULL, 'order.return_receive') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(257, 'product:detail_template_update_url', '修改详情页 URL', 36, 3, '', '', '', '', 1, 0, 0, 1, 16, NULL, 0, '2026-11-29 00:00:00+00', 0, '2026-11-29 00:00:00+00', NULL, 'product.detail_template_update_url') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(258, 'ai:my_tokens', '我的访问令牌', 208, 2, '/admin/my/ai-tokens', '', '', '', 1, 0, 0, 1, 4, NULL, 0, '2026-11-29 00:00:00+00', 0, '2026-11-29 00:00:00+00', NULL, 'myAiTokens') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(259, 'order:assign', '分配订单', 89, 3, '', '', '', '', 1, 0, 0, 1, 17, NULL, 0, '2026-11-29 00:00:00+00', 0, '2026-11-29 00:00:00+00', NULL, 'ordAssignTitle') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(260, 'product:assign', '分配商品', 36, 3, '', '', '', '', 1, 0, 0, 1, 17, NULL, 0, '2026-11-29 00:00:00+00', 0, '2026-11-29 00:00:00+00', NULL, 'product.assign') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(261, 'order:coupon_assign', '分配优惠码', 90, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-11-29 00:00:00+00', 0, '2026-11-29 00:00:00+00', NULL, 'order.coupon_assign') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(262, 'inventory:purchase_assign', '分配采购单', 66, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-11-29 00:00:00+00', 0, '2026-11-29 00:00:00+00', NULL, 'inventory.purchase_assign') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(263, 'contenttemplate:assign', '分配内容模板', 105, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-11-29 00:00:00+00', 0, '2026-11-29 00:00:00+00', NULL, 'contenttemplate.assign') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(264, 'inventory:transfer_list', '库存调拨', 2, 2, '/admin/inventory/transfers', '', '', '', 1, 0, 0, 1, 5, '仓库间移库：发起 / 审批 / 出货 / 签收', 0, '2026-12-01 00:00:00+00', 0, '2026-12-01 00:00:00+00', NULL, 'invTrTitle')
	ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(267, 'inventory:transfer_create', '发起调拨', 191, 3, '', '', '', '', 1, 0, 0, 1, 72, '仓库 SKU 工作台的「发起调拨」按钮', 0, '2026-12-01 00:00:00+00', 0, '2026-12-01 00:00:00+00', NULL, 'inventory.transfer_create')
	ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(266, 'order:carrier_list', '承运商管理', 96, 2, '/admin/order-carriers', '', '', '', 1, 0, 0, 1, 5, '承运商：名称 / 编码 / 电话 / 状态', 0, '2026-12-01 00:00:00+00', 0, '2026-12-01 00:00:00+00', NULL, 'navCarriers')
	ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(268, 'fx:settings_view', '币种与汇率', 239, 2, '/admin/system/fx', '', '', 'coins', 1, 1, 0, 1, 5, '主币种 / 追加式汇率历史 / 每日自动同步与待确认', 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00', NULL, 'fxTitle')
	ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(269, 'inventory:overview', '仓库概览', 2, 2, '/admin/inventory/overview', '', '', 'chart-bar', 1, 0, 0, 1, 0, '库存货值 / 各仓出库对比 / SKU 排行 / 实时预警', 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00', NULL, 'ovWhTitle'),
	(271, 'inventory:alerts', '库存预警', 2, 2, '/admin/inventory/alerts', '', '', 'alert-triangle', 1, 0, 0, 1, 6, '缺货 / 低库存 / 积压三级预警', 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00', NULL, 'alertsTitle'),
	(272, 'inventory:settings', '仓库设置', 2, 2, '/admin/inventory/settings', '', '', 'settings', 1, 0, 0, 1, 9, '动态预警参数与凭证要求', 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00', NULL, 'invSetTitle'),
	(273, 'inventory:purchase_overview', '采购概览', 2, 2, '/admin/inventory/purchases/overview', '', '', 'chart-line', 1, 0, 0, 1, 10, '本期采购额 / 账龄 / 供应商占比 / 汇兑差异', 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00', NULL, 'poOvTitle'),
	(275, 'inventory:purchase_settings', '采购设置', 2, 2, '/admin/inventory/purchases/settings', '', '', 'settings', 1, 0, 0, 1, 13, '默认币种 / 账期 / 到岸分摊方法 / 三单容差', 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00', NULL, 'purSetTitle'),
	(292, 'product:settings', '商品设置', 95, 2, '/admin/products/settings', 'view.products.settings', '', '', 1, 0, 0, 1, 9, NULL, 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00', NULL, 'pSetTitle')
ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(293, 'order:overview', '订单概览', 96, 2, '/admin/orders/overview', '', '', 'chart-line', 1, 0, 0, 1, 0, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00', NULL, 'oeOvTitle'),
	(294, 'order:settings_view', '订单设置', 96, 2, '/admin/orders/settings', '', '', 'settings', 1, 0, 0, 1, 6, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00', NULL, 'oeSetTitle'),
	(325, 'order:abandoned_view', '弃购购物车', 122, 2, '/admin/cart/abandoned', '', '', 'shopping-cart', 1, 0, 0, 1, 9, NULL, 0, '2026-12-05 00:00:00+00', 0, '2026-12-05 00:00:00+00', NULL, 'crtAdvTitle'),
	(326, 'order:discount_list', '折扣规则', 122, 2, '/admin/discounts', '', '', 'tag', 1, 0, 0, 1, 8, NULL, 0, '2026-12-06 00:00:00+00', 0, '2026-12-06 00:00:00+00', NULL, 'discTitle'),
	(295, 'product:overview', '商品概览', 95, 2, '/admin/products/overview', '', '', 'chart-bar', 1, 0, 0, 1, 0, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00', NULL, 'prdOvTitle'),
	(296, 'inventory:outbound_list', '待出库', 2, 2, '/admin/inventory/outbound', '', '', '', 1, 0, 0, 1, 3, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00', NULL, 'odOutTitle'),
	(297, 'inventory:return_inbound_list', '退货入库', 2, 2, '/admin/inventory/return-inbound', '', '', '', 1, 0, 0, 1, 4, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00', NULL, 'odRetTitle')
ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(298, 'order:dispatch', '分包推单', 89, 3, '', '', '', '', 1, 0, 0, 1, 17, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00', NULL, 'oeBtnDispatch'),
	(299, 'order:refund_no_return', '退款不退货', 89, 3, '', '', '', '', 1, 0, 0, 1, 18, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00', NULL, 'oeBtnRefundNR'),
	(300, 'order:finish', '人工完结', 89, 3, '', '', '', '', 1, 0, 0, 1, 19, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00', NULL, 'oeBtnFinish'),
	(301, 'order:post_adjust', '完结后调整单', 89, 3, '', '', '', '', 1, 0, 0, 1, 20, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00', NULL, 'oeBtnAdjust'),
	(302, 'order:replace_item', '凭证换品', 89, 3, '', '', '', '', 1, 0, 0, 1, 21, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00', NULL, 'oeBtnReplace'),
	(303, 'order:reship', '补发', 89, 3, '', '', '', '', 1, 0, 0, 1, 22, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00', NULL, 'oeBtnReship')
ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(304, 'order:pending_list', '待处理订单', 96, 2, '/admin/orders/pending', '', '', '', 1, 0, 0, 1, 2, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00', NULL, 'owPending'),
	(305, 'order:completed_list', '已完结订单', 96, 2, '/admin/orders/completed', '', '', '', 1, 0, 0, 1, 3, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00', NULL, 'owCompleted'),
	(306, 'order:profit_view', '查看订单利润', 89, 3, '', '', '', '', 1, 0, 0, 1, 0, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00', NULL, 'owProfitView')
ON CONFLICT DO NOTHING;


INSERT INTO public.sys_menus VALUES
(307, 'payment:settings_view', '支付设置', 96, 2, '/admin/payments/settings', '', '', '', 1, 0, 0, 1, 7, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00', NULL, 'paySet'),
(308, 'payment:tx_list', '支付流水', 96, 2, '/admin/payments/transactions', '', '', '', 1, 0, 0, 1, 8, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00', NULL, 'payTx'),
(309, 'payment:webhook_list', '回调日志', 96, 2, '/admin/payments/webhooks', '', '', '', 1, 0, 0, 1, 9, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00', NULL, 'payLogs')
ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(310, 'l10n:view', '多语言内容', 5, 2, '/admin/translations', '', '', 'languages', 1, 0, 0, 1, 16, '统一翻译中心：按实体列出槽位完成度并就地编辑译文', 0, '2026-12-05 00:10:00+00', 0, '2026-12-05 00:10:00+00', NULL, 'l10nCenter'),
	(311, 'l10n:manage', '编辑译文', 310, 3, '', '', '', '', 1, 0, 0, 1, 1, NULL, 0, '2026-12-05 00:10:00+00', 0, '2026-12-05 00:10:00+00', NULL, 'l10n.manage'),
	(312, 'l10n:view', '导出译文', 310, 3, '', '', '', '', 1, 0, 0, 1, 2, NULL, 0, '2026-12-05 00:10:00+00', 0, '2026-12-05 00:10:00+00', NULL, 'l10n.export')
ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(313, 'content:list', '文章分类', 5, 2, '/admin/article-categories', 'view.article_categories', '', '', 1, 0, 0, 1, 2, '文章分类管理与分类归档/可视化落地页入口', 0, '2026-12-07 00:00:00+00', 0, '2026-12-07 00:00:00+00', NULL, 'artCatMenu')
ON CONFLICT DO NOTHING;


INSERT INTO public.sys_menus VALUES
	(314, 'page:form_inbox', '表单收件', 97, 2, '/admin/pages/form-inbox', '', '', 'inbox', 1, 0, 0, 1, 7, '访客表单收集收件箱', 0, '2026-12-08 00:00:00+00', 0, '2026-12-08 00:00:00+00', NULL, 'navFormInbox'),
	(315, 'mail:segment_list', '联系人分群', 122, 2, '/admin/mail/segments', '', '', 'users', 1, 0, 0, 1, 6, '营销联系人分群条件', 0, '2026-12-08 00:00:00+00', 0, '2026-12-08 00:00:00+00', NULL, 'navSegments'),
	(316, 'content:update', '内容更新', 92, 3, '', '', '', '', 1, 0, 0, 1, 12, NULL, 0, '2026-12-08 00:00:00+00', 0, '2026-12-08 00:00:00+00', NULL, 'content.update'),
	(317, 'content:delete', '内容删除', 92, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-12-08 00:00:00+00', 0, '2026-12-08 00:00:00+00', NULL, 'content.delete'),
	(318, 'inventory:reason_delete', '删除变动原因', 4, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-12-08 14:20:00+00', 0, '2026-12-08 14:20:00+00', NULL, 'inventory.reason_delete'),
	(319, 'user:customer_create', '新建客户', 130, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-12-09 00:00:00+00', 0, '2026-12-09 00:00:00+00', NULL, 'custCreate'),
	(320, 'mail:segment_save', '保存分群', 315, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-12-09 01:00:00+00', 0, '2026-12-09 01:00:00+00', NULL, 'mail.segment_save'),
	(321, 'mail:segment_delete', '删除分群', 315, 3, '', '', '', '', 1, 0, 0, 1, 14, NULL, 0, '2026-12-09 01:00:00+00', 0, '2026-12-09 01:00:00+00', NULL, 'mail.segment_delete'),
	(322, 'traffic:index_import', '导入收录快照', 248, 3, '', '', '', '', 1, 0, 0, 1, 13, NULL, 0, '2026-12-09 01:00:00+00', 0, '2026-12-09 01:00:00+00', NULL, 'traffic.index_import'),
	(323, 'traffic:crawl', '抓取诊断', 248, 3, '', '', '', '', 1, 0, 0, 1, 14, NULL, 0, '2026-12-09 01:00:00+00', 0, '2026-12-09 01:00:00+00', NULL, 'traffic.crawl')
ON CONFLICT DO NOTHING;


INSERT INTO public.sys_menus VALUES
	(324, 'user:customer_list', '活跃流失', 129, 2, '/admin/customers/activity', '', '', '', 1, 0, 0, 1, 5, '客户活跃度：活跃 / 流失分层与生命周期', 0, '2026-12-14 00:00:00+00', 0, '2026-12-14 00:00:00+00', NULL, 'navCustActivity'),
	(327, 'system:diagnostics', '运行诊断', 239, 2, '/admin/system/diagnostics', '', '', 'activity', 1, 1, 0, 1, 6, '运行时诊断与飞行记录', 0, '2026-12-15 00:00:00+00', 0, '2026-12-15 00:00:00+00', NULL, 'navSysDiag'),
	(328, 'content:list', '文章设置', 5, 2, '/admin/articles/settings', '', '', 'settings', 1, 0, 0, 1, 3, '文章模块设置与模板绑定', 0, '2026-12-15 00:00:00+00', 0, '2026-12-15 00:00:00+00', NULL, 'navArtSet')
ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(329, 'project:script_update', '修改站点脚本', 110, 3, '', '', '', '', 1, 0, 0, 1, 5, NULL, 0, '2026-12-15 00:00:00+00', 0, '2026-12-15 00:00:00+00', NULL, 'project.script_update'),
	(330, 'imbot:bot_list', 'IM 机器人', 120, 2, '/admin/imbot/bots', '', '', 'message-square', 1, 0, 0, 1, 8, '飞书 / 钉钉 / 企业微信智能机器人接入与长连接状态', 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00', NULL, 'navImBots'),
	(331, 'imbot:bot_save', '保存机器人', 330, 3, '', '', '', '', 1, 0, 0, 1, 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00', NULL, 'imbot.bot_save'),
	(332, 'imbot:bot_delete', '删除机器人', 330, 3, '', '', '', '', 1, 0, 0, 1, 2, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00', NULL, 'imbot.bot_delete'),
	(333, 'imbot:bot_test', '测试发送', 330, 3, '', '', '', '', 1, 0, 0, 1, 3, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00', NULL, 'imbot.bot_test'),
	(334, 'imbot:bot_status', '启停机器人', 330, 3, '', '', '', '', 1, 0, 0, 1, 4, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00', NULL, 'imbot.bot_status'),
	(335, 'imbot:report_list', '数据汇报', 120, 2, '/admin/imbot/reports', '', '', 'bell', 1, 0, 0, 1, 9, '定时数据汇报与投递记录', 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00', NULL, 'navImReports'),
	(336, 'imbot:report_save', '保存汇报任务', 335, 3, '', '', '', '', 1, 0, 0, 1, 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00', NULL, 'imbot.report_save'),
	(337, 'imbot:report_delete', '删除汇报任务', 335, 3, '', '', '', '', 1, 0, 0, 1, 2, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00', NULL, 'imbot.report_delete'),
	(338, 'imbot:report_run', '立即发送汇报', 335, 3, '', '', '', '', 1, 0, 0, 1, 3, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00', NULL, 'imbot.report_run'),
	(339, 'imbot:bind_code', '绑定我的 IM', 330, 3, '', '', '', '', 1, 0, 0, 1, 5, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00', NULL, 'imbot.bind_code'),
	(340, 'imbot:bind_delete', '解除 IM 绑定', 330, 3, '', '', '', '', 1, 0, 0, 1, 6, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00', NULL, 'imbot.bind_delete'),
	(341, 'livechat:conv_list', '在线客服', 122, 2, '/admin/livechat/conversations', '', '', 'message-circle', 1, 0, 0, 1, 10, '站点悬浮球咨询工作台与 IM 客服双端协同', 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00', NULL, 'navLivechat'),
	(342, 'livechat:reply', '回复访客消息', 341, 3, '', '', '', '', 1, 0, 0, 1, 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00', NULL, 'livechat.reply'),
	(343, 'livechat:takeover', '人工接管会话', 341, 3, '', '', '', '', 1, 0, 0, 1, 2, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00', NULL, 'livechat.takeover'),
	(344, 'livechat:release', '交回 AI 托管', 341, 3, '', '', '', '', 1, 0, 0, 1, 3, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00', NULL, 'livechat.release'),
	(345, 'livechat:close', '结束客服会话', 341, 3, '', '', '', '', 1, 0, 0, 1, 4, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00', NULL, 'livechat.close'),
	(346, 'livechat:presence', '切换客服状态', 341, 3, '', '', '', '', 1, 0, 0, 1, 5, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00', NULL, 'livechat.presence'),
	(347, 'livechat:settings_view', '客服设置', 122, 2, '/admin/livechat/settings', '', '', 'sliders', 1, 0, 0, 1, 11, '站点悬浮球开关、销售角色池与超时自动兜底设置', 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00', NULL, 'navLcSettings'),
	(348, 'livechat:settings_save', '保存客服设置', 347, 3, '', '', '', '', 1, 0, 0, 1, 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00', NULL, 'livechat.settings_save'),
	(349, 'imbot:bind_direct', '通讯录直接绑定', 330, 3, '', '', '', '', 1, 0, 0, 1, 7, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00', NULL, 'imbot.bind_direct'),
	(350, 'livechat:dissolve_room', '解散专属群', 341, 3, '', '', '', '', 1, 0, 0, 1, 6, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00', NULL, 'livechat.dissolve_room')
ON CONFLICT DO NOTHING;

INSERT INTO public.sys_menus VALUES
	(351, 'project:site_list', '站点管理', 97, 2, '/admin/sites', '', '', 'globe', 1, 0, 0, 1, 0, '多前台站点管理、域名绑定与外观分配', 0, '2026-12-20 00:00:00+00', 0, '2026-12-20 00:00:00+00', NULL, 'navSites'),
	(352, 'system:audit_view', '操作日志', 94, 2, '/admin/system/audit-logs', '', '', 'scroll-text', 1, 0, 0, 1, 9, '后台操作审计日志、设置变更与主数据变更记录', 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00', NULL, 'navAuditLog')
ON CONFLICT DO NOTHING;

-- 菜单收口（保留原路由与按钮权限树，仅隐藏被顶部路由标签收口后的重复入口）：
--   · 流量/SEO：252（关键词与机会）→ 249（报告与机会）顶部标签
--   · 审计/日志：70（变更记录）、309（回调日志）→ 352（操作日志）顶部标签（均为纯只读）
--   · 库存设置：4（变动原因字典）→ 272（仓库设置）顶部标签
--   · 206（工具调用审计）按需求保留在「大模型」子组内
UPDATE public.sys_menus SET is_hidden = 1, update_time = '2026-12-22 00:00:00+00' WHERE id IN (4, 70, 252, 309) AND is_hidden <> 1;
UPDATE public.sys_menus SET is_hidden = 0, update_time = '2026-12-22 00:00:00+00' WHERE id = 206 AND is_hidden <> 0;

-- 命名微调（与英文 AI Review / AI Tasks 对齐）
UPDATE public.sys_menus SET title = 'AI 审核', update_time = '2026-12-22 00:00:00+00' WHERE id = 251 AND title <> 'AI 审核';
UPDATE public.sys_menus SET title = 'AI 任务', update_time = '2026-12-22 00:00:00+00' WHERE id = 250 AND title <> 'AI 任务';

-- 二级菜单排序整理（高频业务 → 基础资料 → 分析报表 → 低频设置/日志；修复大模型子组 sort_order=8 重复）
UPDATE public.sys_menus AS m SET sort_order = v.sort_order, update_time = '2026-12-22 00:00:00+00'
FROM (VALUES
	-- 内容 (5)
	(92, 1), (313, 2), (9, 3), (310, 4), (118, 5), (253, 6), (328, 7),
	-- 商品 (95)
	(295, 0), (36, 1), (42, 2), (37, 3), (43, 4), (50, 5), (55, 6), (292, 7), (195, 8),
	-- 订单 (96)：保留 待处理订单 / 已完结订单 独立入口
	(293, 0), (89, 1), (304, 2), (305, 3), (108, 4), (266, 5), (308, 6), (294, 7), (307, 8),
	-- 客户 (129)：保留三个分析维度独立入口
	(131, 1), (130, 2), (116, 3), (117, 4), (132, 5), (133, 6), (324, 7),
	-- 营销 (122)：促销 → 邮件 → 客服
	(90, 1), (326, 2), (325, 3), (112, 4), (123, 5), (315, 6), (124, 7), (114, 8), (71, 9), (341, 10), (347, 11),
	-- 站点 (97)：高频搭建页前置，工程设置置底
	(7, 1), (8, 2), (105, 3), (106, 4), (314, 5), (109, 6), (351, 7), (110, 8),
	-- 流量 (238)
	(246, 0), (247, 1), (248, 2), (111, 3), (249, 4), (93, 5),
	-- 库存 (2)：仓库作业 → 仓库配置 → 采购
	(269, 0), (191, 1), (296, 2), (297, 3), (264, 4), (271, 5), (194, 6), (3, 7), (272, 8), (273, 9), (66, 10), (62, 11), (275, 12),
	-- 管理 (94)
	(99, 1), (100, 2), (101, 3), (102, 4), (104, 5), (1, 6), (119, 7), (352, 8), (120, 9),
	-- 大模型 (120)
	(242, 1), (241, 2), (240, 3), (254, 4), (128, 5), (251, 6), (250, 7), (206, 8), (330, 9), (335, 10)
) AS v(id, sort_order)
WHERE m.id = v.id AND m.sort_order <> v.sort_order;


SELECT pg_catalog.setval('public.sys_menus_id_seq', (SELECT COALESCE(MAX(id), 1) FROM public.sys_menus), true);
