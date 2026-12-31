-- table: sys_casbin_rule（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase pre
CREATE SEQUENCE public.sys_casbin_rule_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- @phase ddl
CREATE TABLE public.sys_casbin_rule (
    id bigint NOT NULL,
    ptype character varying(100),
    v0 character varying(100),
    v1 character varying(100),
    v2 character varying(100),
    v3 character varying(100),
    v4 character varying(100),
    v5 character varying(100)
);

ALTER SEQUENCE public.sys_casbin_rule_id_seq OWNED BY public.sys_casbin_rule.id;

ALTER TABLE ONLY public.sys_casbin_rule ALTER COLUMN id SET DEFAULT nextval('public.sys_casbin_rule_id_seq'::regclass);

CREATE UNIQUE INDEX idx_sys_casbin_rule ON public.sys_casbin_rule USING btree (ptype, v0, v1, v2, v3, v4, v5);

-- @phase constr
ALTER TABLE ONLY public.sys_casbin_rule
    ADD CONSTRAINT sys_casbin_rule_pkey PRIMARY KEY (id);

-- @phase data
INSERT INTO public.sys_casbin_rule VALUES
 (8601, 'p', '1', '/api/v1/overview', 'GET', 'ai:chat', NULL, NULL),
	(1, 'p', '1', '/api/page/list', 'GET', 'page:list', NULL, NULL),
	(2, 'p', '1', '/api/page/detail', 'GET', 'page:detail', NULL, NULL),
	(3, 'p', '1', '/api/page/create', 'POST', 'page:create', NULL, NULL),
	(4, 'p', '1', '/api/page/draft/save', 'POST', 'page:draft_save', NULL, NULL),
	(5, 'p', '1', '/api/page/revision/list', 'GET', 'page:revision_list', NULL, NULL),
	(6, 'p', '1', '/api/page/build', 'POST', 'page:build', NULL, NULL),
	(7, 'p', '1', '/api/page/publish', 'POST', 'page:publish', NULL, NULL),
	(8, 'p', '1', '/api/page/rollback', 'POST', 'page:rollback', NULL, NULL),
	(9, 'p', '1', '/api/page/url/update', 'POST', 'page:url_update', NULL, NULL),
	(10, 'p', '1', '/api/project/list', 'GET', 'project:list', NULL, NULL),
	(11, 'p', '1', '/api/project/detail', 'GET', 'project:detail', NULL, NULL),
	(12, 'p', '1', '/api/project/create', 'POST', 'project:create', NULL, NULL),
	(13, 'p', '1', '/api/project/update', 'POST', 'project:update', NULL, NULL),
	(14, 'p', '1', '/api/block/list', 'GET', 'block:list', NULL, NULL),
	(15, 'p', '1', '/api/block/detail', 'GET', 'block:detail', NULL, NULL),
	(16, 'p', '1', '/api/block/create', 'POST', 'block:create', NULL, NULL),
	(17, 'p', '1', '/api/block/update', 'POST', 'block:update', NULL, NULL),
	(18, 'p', '1', '/api/block/delete', 'POST', 'block:delete', NULL, NULL),
	(19, 'p', '1', '/api/media/list', 'GET', 'media:list', NULL, NULL),
	(20, 'p', '1', '/api/media/detail', 'GET', 'media:detail', NULL, NULL),
	(21, 'p', '1', '/api/media/upload', 'POST', 'media:upload', NULL, NULL),
	(22, 'p', '1', '/api/media/update', 'POST', 'media:update', NULL, NULL),
	(23, 'p', '1', '/api/media/delete', 'POST', 'media:delete', NULL, NULL),
	(24, 'p', '1', '/api/media/category/tree', 'GET', 'media:category_tree', NULL, NULL),
	(25, 'p', '1', '/api/media/category/create', 'POST', 'media:category_create', NULL, NULL),
	(26, 'p', '1', '/api/media/category/update', 'POST', 'media:category_update', NULL, NULL),
	(27, 'p', '1', '/api/media/category/delete', 'POST', 'media:category_delete', NULL, NULL),
	(28, 'p', '1', '/api/artifact/detail', 'GET', 'artifact:detail', NULL, NULL),
	(29, 'p', '1', '/api/publication/receipts/pending', 'GET', 'publication:receipts_pending', NULL, NULL),
	(35, 'p', '1', '/api/content/create', 'POST', 'content:create', NULL, NULL),
	(36, 'p', '1', '/api/content/update', 'POST', 'content:update', NULL, NULL),
	(37, 'p', '1', '/api/content/get', 'GET', 'content:get', NULL, NULL),
	(38, 'p', '1', '/api/content/list', 'GET', 'content:list', NULL, NULL),
	(39, 'p', '1', '/api/content/delete', 'POST', 'content:delete', NULL, NULL),
	(40, 'p', '1', '/api/contenttemplate/create', 'POST', 'contenttemplate:create', NULL, NULL),
	(41, 'p', '1', '/api/contenttemplate/update', 'POST', 'contenttemplate:update', NULL, NULL),
	(42, 'p', '1', '/api/contenttemplate/get', 'GET', 'contenttemplate:get', NULL, NULL),
	(43, 'p', '1', '/admin/content-templates', 'GET', 'contenttemplate:list', NULL, NULL),
	(44, 'p', '1', '/api/presentation/create', 'POST', 'presentation:create', NULL, NULL),
	(45, 'p', '1', '/api/presentation/rebuild', 'POST', 'presentation:rebuild', NULL, NULL),
	(46, 'p', '1', '/api/presentation/get', 'GET', 'presentation:get', NULL, NULL),
	(47, 'p', '1', '/api/presentation/list', 'GET', 'presentation:list', NULL, NULL),
	(48, 'p', '1', '/api/presentation/delete', 'POST', 'presentation:delete', NULL, NULL),
	(49, 'p', '1', '/api/theme/list', 'GET', 'project:theme_list', NULL, NULL),
	(51, 'p', '1', '/api/theme/create', 'POST', 'project:theme_create', NULL, NULL),
	(52, 'p', '1', '/api/theme/update', 'POST', 'project:theme_update', NULL, NULL),
	(54, 'p', '1', '/api/theme/delete', 'POST', 'project:theme_delete', NULL, NULL),
	(55, 'p', '1', '/api/blueprint/create', 'POST', 'blueprint:create', NULL, NULL),
	(56, 'p', '1', '/api/blueprint/update', 'POST', 'blueprint:update', NULL, NULL),
	(57, 'p', '1', '/api/blueprint/publish', 'POST', 'blueprint:publish', NULL, NULL),
	(58, 'p', '1', '/api/blueprint/get', 'GET', 'blueprint:get', NULL, NULL),
	(59, 'p', '1', '/api/blueprint/list', 'GET', 'blueprint:list', NULL, NULL),
	(60, 'p', '1', '/api/blueprint/delete', 'POST', 'blueprint:delete', NULL, NULL),
	(61, 'p', '1', '/api/blueprint/init', 'GET', 'blueprint:init', NULL, NULL),
	(62, 'p', '1', '/api/navigation/create', 'POST', 'navigation:create', NULL, NULL),
	(63, 'p', '1', '/api/navigation/update', 'POST', 'navigation:update', NULL, NULL),
	(64, 'p', '1', '/api/navigation/get', 'GET', 'navigation:get', NULL, NULL),
	(65, 'p', '1', '/api/navigation/list', 'GET', 'navigation:list', NULL, NULL),
	(66, 'p', '1', '/api/navigation/delete', 'POST', 'navigation:delete', NULL, NULL),
	(67, 'p', '1', '/admin/administrators', 'GET', 'admin:list', NULL, NULL),
	(68, 'p', '1', '/api/admin/detail', 'GET', 'admin:detail', NULL, NULL),
	(69, 'p', '1', '/admin/administrators/create', 'POST', 'admin:create', NULL, NULL),
	(70, 'p', '1', '/admin/administrators/update', 'POST', 'admin:edit', NULL, NULL),
	(71, 'p', '1', '/admin/administrators/delete', 'POST', 'admin:delete', NULL, NULL),
	(72, 'p', '1', '/admin/administrators/roles/drawer', 'GET', 'admin:role_list', NULL, NULL),
	(73, 'p', '1', '/api/admin/role/save', 'POST', 'admin:role_save', NULL, NULL),
	(74, 'p', '1', '/admin/administrators/menus/drawer', 'GET', 'admin:menu_list', NULL, NULL),
	(75, 'p', '1', '/api/admin/menu/save', 'POST', 'admin:menu_save', NULL, NULL),
	(76, 'p', '1', '/admin/roles', 'GET', 'role:list', NULL, NULL),
	(77, 'p', '1', '/api/role/detail', 'GET', 'role:detail', NULL, NULL),
	(78, 'p', '1', '/admin/roles/create', 'POST', 'role:create', NULL, NULL),
	(79, 'p', '1', '/admin/roles/update', 'POST', 'role:update', NULL, NULL),
	(80, 'p', '1', '/admin/roles/delete', 'POST', 'role:delete', NULL, NULL),
	(81, 'p', '1', '/admin/roles/permissions/drawer', 'GET', 'role:menu_list', NULL, NULL),
	(82, 'p', '1', '/api/role/menu/save', 'POST', 'role:menu_save', NULL, NULL),
	(83, 'p', '1', '/api/role/user/list', 'GET', 'role:user_list', NULL, NULL),
	(84, 'p', '1', '/api/role/user/save', 'POST', 'role:user_save', NULL, NULL),
	(91, 'p', '1', '/api/menu/tree', 'GET', 'menu:list', NULL, NULL),
	(92, 'p', '1', '/api/menu/detail', 'GET', 'menu:detail', NULL, NULL),
	(93, 'p', '1', '/admin/menus/create', 'POST', 'menu:create', NULL, NULL),
	(94, 'p', '1', '/admin/menus/update', 'POST', 'menu:update', NULL, NULL),
	(95, 'p', '1', '/admin/menus/delete', 'POST', 'menu:delete', NULL, NULL) ON CONFLICT DO NOTHING;
INSERT INTO public.sys_casbin_rule VALUES
	(103, 'p', '1', '/admin/datarules', 'GET', 'datarule:list', NULL, NULL),
	(104, 'p', '1', '/api/datarule/detail', 'GET', 'datarule:detail', NULL, NULL),
	(105, 'p', '1', '/admin/datarules/create', 'POST', 'datarule:create', NULL, NULL),
	(106, 'p', '1', '/admin/datarules/update', 'POST', 'datarule:update', NULL, NULL),
	(107, 'p', '1', '/admin/datarules/delete', 'POST', 'datarule:delete', NULL, NULL),
	(108, 'p', '1', '/api/datarule/schema/list', 'GET', 'datarule:schema_list', NULL, NULL),
	(109, 'p', '1', '/api/datarule/schema/detail', 'GET', 'datarule:schema_detail', NULL, NULL),
	(110, 'p', '1', '/api/datarule/assignment/list', 'GET', 'datarule:assignment_list', NULL, NULL),
	(111, 'p', '1', '/api/datarule/assignment/save', 'POST', 'datarule:assignment_save', NULL, NULL),
	(112, 'p', '1', '/api/product/create', 'POST', 'product:create', NULL, NULL),
	(113, 'p', '1', '/api/product/update', 'POST', 'product:update', NULL, NULL),
	(114, 'p', '1', '/api/product/get', 'GET', 'product:get', NULL, NULL),
	(115, 'p', '1', '/admin/products', 'GET', 'product:list', NULL, NULL),
	(116, 'p', '1', '/api/product/delete', 'POST', 'product:delete', NULL, NULL),
	(117, 'p', '1', '/api/product/variant/create', 'POST', 'product:variant_create', NULL, NULL),
	(118, 'p', '1', '/api/product/variant/update', 'POST', 'product:variant_update', NULL, NULL),
	(119, 'p', '1', '/api/product/variant/delete', 'POST', 'product:variant_delete', NULL, NULL),
	(120, 'p', '1', '/admin/product-attributes', 'GET', 'product:attribute_list', NULL, NULL),
	(121, 'p', '1', '/api/product/attribute/get', 'GET', 'product:attribute_get', NULL, NULL),
	(122, 'p', '1', '/api/product/attribute/create', 'POST', 'product:attribute_create', NULL, NULL),
	(123, 'p', '1', '/api/product/attribute/update', 'POST', 'product:attribute_update', NULL, NULL),
	(124, 'p', '1', '/api/product/attribute/delete', 'POST', 'product:attribute_delete', NULL, NULL),
	(125, 'p', '1', '/api/product/attribute/set-values', 'POST', 'product:attribute_set_values', NULL, NULL),
	(126, 'p', '1', '/api/product/variant/generate', 'POST', 'product:variant_generate', NULL, NULL),
	(127, 'p', '1', '/admin/product-categories', 'GET', 'product:category_list', NULL, NULL),
	(128, 'p', '1', '/api/product/category/get', 'GET', 'product:category_get', NULL, NULL),
	(129, 'p', '1', '/api/product/category/create', 'POST', 'product:category_create', NULL, NULL),
	(130, 'p', '1', '/api/product/category/update', 'POST', 'product:category_update', NULL, NULL),
	(131, 'p', '1', '/api/product/category/delete', 'POST', 'product:category_delete', NULL, NULL),
	(132, 'p', '1', '/admin/product-brands', 'GET', 'product:brand_list', NULL, NULL),
	(133, 'p', '1', '/api/product/brand/get', 'GET', 'product:brand_get', NULL, NULL),
	(134, 'p', '1', '/api/product/brand/create', 'POST', 'product:brand_create', NULL, NULL),
	(135, 'p', '1', '/api/product/brand/update', 'POST', 'product:brand_update', NULL, NULL),
	(136, 'p', '1', '/api/product/brand/delete', 'POST', 'product:brand_delete', NULL, NULL),
	(137, 'p', '1', '/api/product/tag/list', 'GET', 'product:tag_list', NULL, NULL),
	(138, 'p', '1', '/api/product/tag/get', 'GET', 'product:tag_get', NULL, NULL),
	(139, 'p', '1', '/api/product/tag/products', 'GET', 'product:tag_products', NULL, NULL),
	(140, 'p', '1', '/api/product/tag/rule-types', 'GET', 'product:tag_rule_types', NULL, NULL),
	(141, 'p', '1', '/api/product/tag/create', 'POST', 'product:tag_create', NULL, NULL),
	(142, 'p', '1', '/api/product/tag/update', 'POST', 'product:tag_update', NULL, NULL),
	(143, 'p', '1', '/api/product/tag/delete', 'POST', 'product:tag_delete', NULL, NULL),
	(144, 'p', '1', '/api/product/tag/recalc', 'POST', 'product:tag_recalc', NULL, NULL),
	(145, 'p', '1', '/api/product/pricing/rules', 'GET', 'product:pricing_rules', NULL, NULL),
	(146, 'p', '1', '/api/product/pricing/roundings', 'GET', 'product:pricing_roundings', NULL, NULL),
	(147, 'p', '1', '/api/product/pricing/preview', 'POST', 'product:pricing_preview', NULL, NULL),
	(148, 'p', '1', '/api/product/pricing/apply', 'POST', 'product:pricing_apply', NULL, NULL),
	(149, 'p', '1', '/api/product/pricing/history', 'GET', 'product:pricing_history', NULL, NULL),
	(150, 'p', '1', '/api/product/pricing/adjustment', 'GET', 'product:pricing_adjustment', NULL, NULL),
	(151, 'p', '1', '/api/presentation/preview', 'POST', 'presentation:preview', NULL, NULL),
	(152, 'p', '1', '/api/presentation/get-by-entity', 'GET', 'presentation:get_by_entity', NULL, NULL),
	(153, 'p', '1', '/admin/inventory/warehouses', 'GET', 'inventory:warehouse_list', NULL, NULL),
	(154, 'p', '1', '/api/inventory/warehouse/get', 'GET', 'inventory:warehouse_get', NULL, NULL),
	(155, 'p', '1', '/api/inventory/warehouse/create', 'POST', 'inventory:warehouse_create', NULL, NULL),
	(156, 'p', '1', '/api/inventory/warehouse/update', 'POST', 'inventory:warehouse_update', NULL, NULL),
	(157, 'p', '1', '/admin/inventory/warehouse/delete', 'POST', 'inventory:warehouse_delete', NULL, NULL),
	(158, 'p', '1', '/api/inventory/stock/list', 'GET', 'inventory:stock_list', NULL, NULL),
	(159, 'p', '1', '/api/inventory/stock/sku', 'GET', 'inventory:stock_sku', NULL, NULL),
	(160, 'p', '1', '/api/inventory/stock/get', 'GET', 'inventory:stock_get', NULL, NULL),
	(161, 'p', '1', '/api/inventory/stock/ensure', 'POST', 'inventory:stock_ensure', NULL, NULL),
	(162, 'p', '1', '/api/inventory/stock/change', 'POST', 'inventory:stock_change', NULL, NULL),
	(163, 'p', '1', '/api/inventory/stock/deduct', 'POST', 'inventory:stock_deduct', NULL, NULL),
	(164, 'p', '1', '/api/inventory/movement/list', 'GET', 'inventory:movement_list', NULL, NULL),
	(165, 'p', '1', '/api/inventory/reason/list', 'GET', 'inventory:reason_list', NULL, NULL),
	(166, 'p', '1', '/admin/inventory/reason/create', 'POST', 'inventory:reason_create', NULL, NULL),
	(167, 'p', '1', '/admin/inventory/reason/update', 'POST', 'inventory:reason_update', NULL, NULL),
	(168, 'p', '1', '/api/inventory/source/list', 'GET', 'inventory:source_list', NULL, NULL),
	(169, 'p', '1', '/api/inventory/source/get', 'GET', 'inventory:source_get', NULL, NULL),
	(170, 'p', '1', '/api/inventory/source/create', 'POST', 'inventory:source_create', NULL, NULL),
	(171, 'p', '1', '/api/inventory/source/update', 'POST', 'inventory:source_update', NULL, NULL),
	(172, 'p', '1', '/admin/inventory/sources/delete', 'POST', 'inventory:source_delete', NULL, NULL),
	(173, 'p', '1', '/api/inventory/source/summary', 'GET', 'inventory:source_summary', NULL, NULL),
	(174, 'p', '1', '/admin/inventory/purchases', 'GET', 'inventory:purchase_list', NULL, NULL),
	(175, 'p', '1', '/admin/inventory/purchases/detail', 'GET', 'inventory:purchase_get', NULL, NULL),
	(176, 'p', '1', '/api/inventory/purchase/create', 'POST', 'inventory:purchase_create', NULL, NULL),
	(177, 'p', '1', '/api/inventory/purchase/update', 'POST', 'inventory:purchase_update', NULL, NULL),
	(178, 'p', '1', '/api/inventory/purchase/receipt', 'POST', 'inventory:purchase_receipt', NULL, NULL),
	(179, 'p', '1', '/api/inventory/purchase/production', 'POST', 'inventory:purchase_production', NULL, NULL),
	(180, 'p', '1', '/api/inventory/purchase/history', 'GET', 'inventory:purchase_history', NULL, NULL),
	(181, 'p', '1', '/api/masterdata/change/list', 'GET', 'masterdata:change_list', NULL, NULL),
	(182, 'p', '1', '/api/masterdata/change/count', 'GET', 'masterdata:change_count', NULL, NULL),
	(183, 'p', '1', '/api/masterdata/change/entities', 'GET', 'masterdata:change_entities', NULL, NULL),
	(184, 'p', '1', '/api/masterdata/change/entity', 'GET', 'masterdata:change_entity', NULL, NULL),
	(185, 'p', '1', '/api/mail/automation/layout', 'POST', 'mail:automation_layout', NULL, NULL),
	(186, 'p', '1', '/api/order/list', 'GET', 'order:list', NULL, NULL),
	(187, 'p', '1', '/api/order/get', 'GET', 'order:get', NULL, NULL),
	(188, 'p', '1', '/api/order/create', 'POST', 'order:create', NULL, NULL),
	(189, 'p', '1', '/api/order/status', 'POST', 'order:status', NULL, NULL),
	(190, 'p', '1', '/api/order/cancel', 'POST', 'order:cancel', NULL, NULL),
	(191, 'p', '1', '/api/order/refund', 'POST', 'order:refund', NULL, NULL),
	(192, 'p', '1', '/api/order/item/list', 'GET', 'order:item_list', NULL, NULL),
	(193, 'p', '1', '/api/order/log/list', 'GET', 'order:log_list', NULL, NULL),
	(197, 'p', '1', '/admin/coupons', 'GET', 'order:coupon_list', NULL, NULL),
	(198, 'p', '1', '/api/order/coupon/get', 'GET', 'order:coupon_get', NULL, NULL),
	(199, 'p', '1', '/api/order/coupon/create', 'POST', 'order:coupon_create', NULL, NULL),
	(200, 'p', '1', '/api/order/coupon/update', 'POST', 'order:coupon_update', NULL, NULL),
	(201, 'p', '1', '/api/order/coupon/delete', 'POST', 'order:coupon_delete', NULL, NULL),
	(202, 'p', '1', '/api/order/coupon/validate', 'GET', 'order:coupon_validate', NULL, NULL),
	(203, 'p', '1', '/api/order/coupon/redemption/list', 'GET', 'order:coupon_redemption', NULL, NULL) ON CONFLICT DO NOTHING;
INSERT INTO public.sys_casbin_rule VALUES
	(204, 'p', '1', '/api/order/return/list', 'GET', 'order:return_list', NULL, NULL),
	(205, 'p', '1', '/api/order/return/get', 'GET', 'order:return_get', NULL, NULL),
	(206, 'p', '1', '/api/order/return/approve', 'POST', 'order:return_approve', NULL, NULL),
	(207, 'p', '1', '/api/order/return/reject', 'POST', 'order:return_reject', NULL, NULL),
	(208, 'p', '1', '/api/order/return/receive', 'POST', 'order:return_receive', NULL, NULL),
	(209, 'p', '1', '/api/order/note', 'POST', 'order:note', NULL, NULL),
	(210, 'p', '1', '/api/analytics/summary', 'GET', 'analytics:view', NULL, NULL),
	(211, 'p', '1', '/api/page/delete', 'POST', 'page:delete', NULL, NULL),
	(212, 'p', '1', '/api/block/clone', 'POST', 'block:clone', NULL, NULL),
	(213, 'p', '1', '/api/customer/list', 'GET', 'user:customer_list', NULL, NULL),
	(214, 'p', '1', '/api/customer/get', 'GET', 'user:customer_detail', NULL, NULL),
	(215, 'p', '1', '/api/customer/status', 'POST', 'user:customer_status', NULL, NULL),
	(216, 'p', '1', '/api/customer/unlock', 'POST', 'user:customer_unlock', NULL, NULL),
	(217, 'p', '1', '/api/presentation/update-url', 'POST', 'presentation:update_url', NULL, NULL),
	(218, 'p', '1', '/api/webhook/endpoint/save', 'POST', 'webhook:endpoint_save', NULL, NULL),
	(219, 'p', '1', '/api/webhook/endpoint/list', 'GET', 'webhook:endpoint_list', NULL, NULL),
	(220, 'p', '1', '/api/webhook/endpoint/delete', 'POST', 'webhook:endpoint_delete', NULL, NULL),
	(221, 'p', '1', '/api/webhook/delivery/list', 'GET', 'webhook:delivery_list', NULL, NULL),
	(222, 'p', '1', '/api/webhook/delivery/retry', 'POST', 'webhook:delivery_retry', NULL, NULL),
	(223, 'p', '1', '/api/webhook/endpoint/status', 'POST', 'webhook:endpoint_status', NULL, NULL),
	(224, 'p', '1', '/api/build/jobs', 'GET', 'build:jobs', NULL, NULL),
	(225, 'p', '1', '/api/publication/seo-audit', 'POST', 'publication:seo_audit', NULL, NULL),
	(226, 'p', '1', '/api/build/queue', 'GET', 'build:queue', NULL, NULL),
	(227, 'p', '1', '/api/order/coupon/count-audit', 'GET', 'order:coupon_count_audit', NULL, NULL),
	(228, 'p', '1', '/api/build/retry', 'POST', 'build:retry', NULL, NULL),
	(229, 'p', '1', '/api/page/redirect', 'GET', 'page:redirect_view', NULL, NULL),
	(230, 'p', '1', '/api/page/redirect/create', 'POST', 'page:redirect_create', NULL, NULL),
	(231, 'p', '1', '/api/page/redirect/merge', 'POST', 'page:redirect_merge', NULL, NULL),
	(232, 'p', '1', '/api/page/redirect/delete', 'POST', 'page:redirect_delete', NULL, NULL),
	(233, 'p', '1', '/api/contenttemplate/delete', 'POST', 'contenttemplate:delete', NULL, NULL),
	(234, 'p', '1', '/api/contenttemplate/activate', 'POST', 'contenttemplate:activate', NULL, NULL),
	(235, 'p', '1', '/api/block/bulk-delete', 'POST', 'block:bulk_delete', NULL, NULL),
	(236, 'p', '1', '/api/navigation/move', 'POST', 'navigation:move', NULL, NULL),
	(238, 'p', '1', '/api/navigation/sources', 'POST', 'navigation:sourceAdd', NULL, NULL),
	(239, 'p', '1', '/api/navigation/delete-bulk', 'POST', 'navigation:deleteBulk', NULL, NULL),
	(240, 'p', '1', '/api/media/download/batch', 'GET', 'media:download_batch', NULL, NULL),
	(241, 'p', '1', '/api/media/download', 'GET', 'media:download', NULL, NULL),
	(242, 'p', '1', '/api/media/variants/generate', 'POST', 'media:variants_generate', NULL, NULL),
	(243, 'p', '1', '/api/i18n/save', 'POST', 'i18n:manage', NULL, NULL),
	(244, 'p', '1', '/api/seo/audit', 'POST', 'seo:audit', NULL, NULL),
	(245, 'p', '1', '/api/i18n/list', 'GET', 'i18n:view', NULL, NULL),
	(246, 'p', '1', '/api/media/references', 'GET', 'media:references', NULL, NULL),
	(247, 'p', '1', '/api/media/replace', 'POST', 'media:replace', NULL, NULL),
	(248, 'p', '1', '/api/page/publication/audit', 'GET', 'page:publication_audit', NULL, NULL),
	(249, 'p', '1', '/api/page/artifact/rebuild', 'POST', 'page:artifact_rebuild', NULL, NULL),
	(250, 'p', '1', '/api/page/artifact/gc', 'POST', 'page:artifact_gc', NULL, NULL),
	(251, 'p', '1', '/api/content/collections', 'GET', 'content:collections', NULL, NULL),
	(252, 'p', '1', '/api/mail/account/list', 'GET', 'mail:account_list', NULL, NULL),
	(253, 'p', '1', '/admin/mail/account/save', 'POST', 'mail:account_save', NULL, NULL),
	(254, 'p', '1', '/admin/mail/account/delete', 'POST', 'mail:account_delete', NULL, NULL),
	(255, 'p', '1', '/admin/mail/account/default', 'POST', 'mail:account_default', NULL, NULL),
	(256, 'p', '1', '/api/mail/account/test', 'POST', 'mail:account_test', NULL, NULL),
	(257, 'p', '1', '/admin/mail/templates', 'GET', 'mail:template_list', NULL, NULL),
	(258, 'p', '1', '/api/mail/template/save', 'POST', 'mail:template_save', NULL, NULL),
	(259, 'p', '1', '/admin/mail/template/delete', 'POST', 'mail:template_delete', NULL, NULL),
	(260, 'p', '1', '/admin/mail/contacts', 'GET', 'mail:contact_list', NULL, NULL),
	(261, 'p', '1', '/api/mail/contact/import', 'POST', 'mail:contact_import', NULL, NULL),
	(262, 'p', '1', '/admin/mail/contact/status', 'POST', 'mail:contact_status', NULL, NULL),
	(263, 'p', '1', '/admin/mail/campaign/delete', 'POST', 'mail:campaign_delete', NULL, NULL),
	(264, 'p', '1', '/api/mail/campaign/get', 'GET', 'mail:campaign_get', NULL, NULL),
	(265, 'p', '1', '/api/mail/campaign/start', 'POST', 'mail:campaign_start', NULL, NULL),
	(266, 'p', '1', '/api/mail/campaign/save', 'POST', 'mail:campaign_save', NULL, NULL),
	(267, 'p', '1', '/admin/mail/campaigns', 'GET', 'mail:campaign_list', NULL, NULL),
	(268, 'p', '1', '/api/mail/automation/list', 'GET', 'mail:automation_list', NULL, NULL),
	(269, 'p', '1', '/api/mail/automation/get', 'GET', 'mail:automation_get', NULL, NULL),
	(270, 'p', '1', '/api/mail/automation/save', 'POST', 'mail:automation_save', NULL, NULL),
	(271, 'p', '1', '/admin/mail/automation/status', 'POST', 'mail:automation_status', NULL, NULL),
	(272, 'p', '1', '/admin/mail/automation/delete', 'POST', 'mail:automation_delete', NULL, NULL),
	(273, 'p', '1', '/api/mail/automation/start', 'POST', 'mail:automation_start', NULL, NULL),
	(274, 'p', '1', '/api/mail/automation/run/list', 'GET', 'mail:automation_run_list', NULL, NULL),
	(275, 'p', '1', '/api/mail/automation/run/detail', 'GET', 'mail:automation_run_detail', NULL, NULL),
	(276, 'p', '1', '/api/mail/automation/tick', 'POST', 'mail:automation_tick', NULL, NULL),
	(277, 'p', '1', '/api/mail/contact/delete', 'POST', 'mail:contact_delete', NULL, NULL),
	(278, 'p', '1', '/api/mail/contact/tag', 'POST', 'mail:contact_tag', NULL, NULL),
	(279, 'p', '1', '/api/mail/contact/save', 'POST', 'mail:contact_save', NULL, NULL),
	(280, 'p', '1', '/api/ai/chat', 'POST', 'ai:chat', NULL, NULL),
	(281, 'p', '1', '/api/ai/provider/delete', 'POST', 'ai:provider_delete', NULL, NULL),
	(282, 'p', '1', '/api/ai/provider/get', 'GET', 'ai:provider_get', NULL, NULL),
	(283, 'p', '1', '/admin/ai/providers', 'GET', 'ai:provider_list', NULL, NULL),
	(284, 'p', '1', '/api/ai/provider/models/append', 'POST', 'ai:provider_models_append', NULL, NULL),
	(285, 'p', '1', '/api/ai/provider/models/candidates', 'POST', 'ai:provider_models_candidates', NULL, NULL),
	(286, 'p', '1', '/api/ai/provider/models/fetch', 'POST', 'ai:provider_models_fetch', NULL, NULL),
	(287, 'p', '1', '/api/ai/provider/models/list', 'GET', 'ai:provider_models_list', NULL, NULL),
	(288, 'p', '1', '/api/ai/provider/models/restore', 'POST', 'ai:provider_models_restore', NULL, NULL),
	(289, 'p', '1', '/api/ai/provider/models/save', 'POST', 'ai:provider_models_save', NULL, NULL),
	(290, 'p', '1', '/api/ai/provider/save', 'POST', 'ai:provider_save', NULL, NULL),
	(291, 'p', '1', '/api/ai/provider/status', 'POST', 'ai:provider_status', NULL, NULL),
	(292, 'p', '1', '/api/ai/session/append', 'POST', 'ai:session_append', NULL, NULL),
	(293, 'p', '1', '/api/ai/session/archive', 'POST', 'ai:session_archive', NULL, NULL),
	(294, 'p', '1', '/api/ai/session/events', 'GET', 'ai:session_events', NULL, NULL),
	(295, 'p', '1', '/api/ai/session/fold', 'POST', 'ai:session_fold', NULL, NULL),
	(296, 'p', '1', '/api/ai/session/fold/plan', 'POST', 'ai:session_fold_plan', NULL, NULL),
	(297, 'p', '1', '/api/ai/session/get', 'GET', 'ai:session_get', NULL, NULL),
	(298, 'p', '1', '/admin/ai/sessions', 'GET', 'ai:session_list', NULL, NULL),
	(299, 'p', '1', '/api/ai/session/rename', 'POST', 'ai:session_rename', NULL, NULL),
	(300, 'p', '1', '/api/ai/session/send', 'POST', 'ai:session_send', NULL, NULL),
	(301, 'p', '1', '/api/ai/token/create', 'POST', 'ai:token_create', NULL, NULL),
	(302, 'p', '1', '/api/ai/token/list', 'GET', 'ai:token_list', NULL, NULL),
	(303, 'p', '1', '/api/ai/token/revoke', 'POST', 'ai:token_revoke', NULL, NULL),
	(8439, 'p', '1', '/api/ai/token/purge-revoked', 'POST', 'ai:token_revoke', NULL, NULL) ON CONFLICT DO NOTHING;
INSERT INTO public.sys_casbin_rule VALUES
	(305, 'p', '1', '/admin/comments', 'GET', 'comment:list', NULL, NULL),
	(306, 'p', '1', '/api/comment/review', 'POST', 'comment:review', NULL, NULL),
	(307, 'p', '1', '/api/inventory/stock/alert', 'GET', 'inventory:stock_alert', NULL, NULL),
	(308, 'p', '1', '/api/inventory/transfer/approve', 'POST', 'inventory:transfer_approve', NULL, NULL),
	(309, 'p', '1', '/api/inventory/transfer/cancel', 'POST', 'inventory:transfer_cancel', NULL, NULL),
	(310, 'p', '1', '/api/inventory/transfer/create', 'POST', 'inventory:transfer_create', NULL, NULL),
	(311, 'p', '1', '/admin/inventory/transfers/detail', 'GET', 'inventory:transfer_get', NULL, NULL),
	(312, 'p', '1', '/admin/inventory/transfers', 'GET', 'inventory:transfer_list', NULL, NULL),
	(313, 'p', '1', '/api/inventory/transfer/stock-options', 'GET', 'inventory:transfer_options', NULL, NULL),
	(314, 'p', '1', '/api/inventory/transfer/receive', 'POST', 'inventory:transfer_receive', NULL, NULL),
	(315, 'p', '1', '/api/inventory/transfer/reject', 'POST', 'inventory:transfer_reject', NULL, NULL),
	(316, 'p', '1', '/api/inventory/transfer/ship', 'POST', 'inventory:transfer_ship', NULL, NULL),
	(317, 'p', '1', '/api/membership/assign/list', 'GET', 'membership:assign_list', NULL, NULL),
	(318, 'p', '1', '/api/membership/assign/set', 'POST', 'membership:assign_set', NULL, NULL),
	(319, 'p', '1', '/api/membership/assign/unlock', 'POST', 'membership:assign_unlock', NULL, NULL),
	(320, 'p', '1', '/api/membership/entitlement/save', 'POST', 'membership:entitlement_save', NULL, NULL),
	(321, 'p', '1', '/api/membership/recalc', 'POST', 'membership:recalc', NULL, NULL),
	(322, 'p', '1', '/api/membership/resolve', 'GET', 'membership:resolve', NULL, NULL),
	(323, 'p', '1', '/api/membership/tier/create', 'POST', 'membership:tier_create', NULL, NULL),
	(324, 'p', '1', '/api/membership/tier/delete', 'POST', 'membership:tier_delete', NULL, NULL),
	(325, 'p', '1', '/api/membership/tier/get', 'GET', 'membership:tier_get', NULL, NULL),
	(326, 'p', '1', '/admin/membership', 'GET', 'membership:tier_list', NULL, NULL),
	(327, 'p', '1', '/api/membership/tier/update', 'POST', 'membership:tier_update', NULL, NULL),
	(328, 'p', '1', '/api/order/carrier/create', 'POST', 'order:carrier_create', NULL, NULL),
	(329, 'p', '1', '/api/order/carrier/list', 'GET', 'order:carrier_list', NULL, NULL),
	(330, 'p', '1', '/api/order/carrier/update', 'POST', 'order:carrier_manage', NULL, NULL),
	(331, 'p', '1', '/api/order/currency/rate', 'GET', 'order:currency_rate_get', NULL, NULL),
	(332, 'p', '1', '/api/order/currency/rate', 'POST', 'order:currency_rate_set', NULL, NULL),
	(334, 'p', '1', '/api/order/shipment/pending', 'GET', 'order:pending_ship', NULL, NULL),
	(335, 'p', '1', '/api/order/shipment/create', 'POST', 'order:ship', NULL, NULL),
	(336, 'p', '1', '/api/order/shipment/form', 'GET', 'order:ship_form', NULL, NULL),
	(337, 'p', '1', '/api/order/shipment/list', 'GET', 'order:shipment_list', NULL, NULL),
	(338, 'p', '1', '/api/page/seo/patrol', 'GET', 'page:seo_patrol', NULL, NULL),
	(340, 'p', '1', '/api/product/attribute/bulk-delete', 'POST', 'product:attribute_bulk_delete', NULL, NULL),
	(341, 'p', '1', '/api/product/brand/bulk-delete', 'POST', 'product:brand_bulk_delete', NULL, NULL),
	(342, 'p', '1', '/api/product/brand/seo-score', 'POST', 'product:brand_seo_score', NULL, NULL),
	(343, 'p', '1', '/api/product/bulk-delete', 'POST', 'product:bulk_delete', NULL, NULL),
	(344, 'p', '1', '/api/product/bulk-pricing', 'POST', 'product:bulk_pricing', NULL, NULL),
	(345, 'p', '1', '/api/product/category/bulk-delete', 'POST', 'product:category_bulk_delete', NULL, NULL),
	(346, 'p', '1', '/api/product/category/parents', 'GET', 'product:category_parents', NULL, NULL),
	(347, 'p', '1', '/api/product/category/seo-score', 'POST', 'product:category_seo_score', NULL, NULL),
	(348, 'p', '1', '/api/product/detail-template/apply', 'POST', 'product:detail_template_apply', NULL, NULL),
	(349, 'p', '1', '/api/product/detail-template/create', 'POST', 'product:detail_template_create', NULL, NULL),
	(350, 'p', '1', '/api/product/detail-template/publish', 'POST', 'product:detail_template_publish', NULL, NULL),
	(351, 'p', '1', '/api/product/detail-template/reapply-preset', 'POST', 'product:detail_template_reapply', NULL, NULL),
	(352, 'p', '1', '/api/product/detail-template/rollback-document', 'POST', 'product:detail_template_rollback', NULL, NULL),
	(353, 'p', '1', '/api/product/detail-template/update-url', 'POST', 'product:detail_template_update_url', NULL, NULL),
	(354, 'p', '1', '/api/product/publish-attempts', 'GET', 'product:publish_attempts', NULL, NULL),
	(355, 'p', '1', '/api/product/rating/add', 'POST', 'product:rating_add', NULL, NULL),
	(356, 'p', '1', '/api/product/rating/delete', 'POST', 'product:rating_delete', NULL, NULL),
	(357, 'p', '1', '/api/product/seo-score', 'POST', 'product:seo_score', NULL, NULL),
	(358, 'p', '1', '/api/product/tag/bulk-delete', 'POST', 'product:tag_bulk_delete', NULL, NULL),
	(360, 'p', '1', '/api/product/variant/preview', 'POST', 'product:variant_preview', NULL, NULL),
	(361, 'p', '1', '/api/product/variant/save', 'POST', 'product:variant_save', NULL, NULL),
	(362, 'p', '1', '/api/sysconfig/get', 'GET', 'sysconfig:get', NULL, NULL),
	(363, 'p', '1', '/api/sysconfig/save', 'POST', 'sysconfig:save', NULL, NULL),
	(364, 'p', '1', '/api/sysconfig/system/save', 'POST', 'sysconfig:system_save', NULL, NULL),
	(365, 'p', '1', '/api/customer/bulk-status', 'POST', 'user:customer_bulk_status', NULL, NULL),
	(366, 'p', '1', '/api/customer/bulk-unlock', 'POST', 'user:customer_bulk_unlock', NULL, NULL),
	(367, 'p', '1', '/admin/ai/audit', 'GET', 'ai:toolcall_list', NULL, NULL) ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(368, 'p', '1', '/admin/pages/form-inbox', 'GET', 'page:form_inbox', NULL, NULL) ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(369, 'p', '1', '/admin/my/profile', 'GET', 'admin:my_profile', NULL, NULL),
	(371, 'p', '1', '/admin/my/ai-audit', 'GET', 'ai:my_audit', NULL, NULL),
	(372, 'p', '1', '/admin/my/ai-sessions', 'GET', 'ai:my_sessions', NULL, NULL),
	(374, 'p', '1', '/admin/orders/assign', 'POST', 'order:assign', NULL, NULL),
	(376, 'p', '1', '/admin/products/assign', 'POST', 'product:assign', NULL, NULL),
	(378, 'p', '1', '/admin/coupons/assign', 'POST', 'order:coupon_assign', NULL, NULL),
	(380, 'p', '1', '/admin/inventory/purchases/assign', 'POST', 'inventory:purchase_assign', NULL, NULL),
	(382, 'p', '1', '/admin/content-templates/assign', 'POST', 'contenttemplate:assign', NULL, NULL),
	(384, 'p', '1', '/admin/mail-campaigns/assign', 'POST', 'mail:campaign_assign', NULL, NULL),
	(385, 'p', '1', '/admin/my/mail-campaigns', 'GET', 'mail:my_campaigns', NULL, NULL) ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(386, 'p', '1', '/admin/my/password', 'GET', 'admin:my_password', NULL, NULL),
	(387, 'p', '1', '/admin/my/password/update', 'POST', 'admin:my_password_update', NULL, NULL) ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(388, 'p', '1', '/admin/traffic/sync', 'POST', 'traffic:sync', NULL, NULL) ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(389, 'p', '1', '/admin/traffic/index/snapshots', 'POST', 'traffic:index_import', NULL, NULL),
	(390, 'p', '1', '/admin/traffic/index/sitemap/sync', 'POST', 'traffic:sitemap_sync', NULL, NULL),
	(391, 'p', '1', '/admin/traffic/index/crawl', 'POST', 'traffic:crawl', NULL, NULL),
	(392, 'p', '1', '/admin/traffic/index/crawl/cancel', 'POST', 'traffic:crawl_cancel', NULL, NULL) ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(393, 'p', '1', '/admin/traffic/reports/run', 'POST', 'traffic:report_run', NULL, NULL),
	(394, 'p', '1', '/admin/traffic/report-runs/cancel', 'POST', 'traffic:report_cancel', NULL, NULL) ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(395, 'p', '1', '/admin/ai/tasks', 'GET', 'ai:task_view', NULL, NULL),
	(396, 'p', '1', '/admin/ai/tasks/from-report', 'POST', 'ai:task_manage', NULL, NULL),
	(397, 'p', '1', '/admin/ai/tasks/done', 'POST', 'ai:task_done', NULL, NULL),
	(398, 'p', '1', '/admin/ai/review', 'GET', 'ai:review', NULL, NULL),
	(399, 'p', '1', '/admin/ai/review/verdict', 'POST', 'ai:review_verdict', NULL, NULL) ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(400, 'p', '1', '/admin/traffic/keywords', 'GET', 'traffic:keywords', NULL, NULL),
	(401, 'p', '1', '/admin/traffic/keywords/run', 'POST', 'traffic:keywords_run', NULL, NULL) ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(402, 'p', '1', '/admin/knowledge', 'GET', 'kb:read', NULL, NULL),
	(19156, 'p', '1', '/admin/knowledge/platform/save', 'POST', 'kb:platform', NULL, NULL),
	(403, 'p', '1', '/admin/knowledge/documents/save', 'POST', 'kb:write', NULL, NULL),
	(404, 'p', '1', '/admin/knowledge/documents/delete', 'POST', 'kb:delete', NULL, NULL) ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(405, 'p', '1', '/admin/ai/skills', 'GET', 'ai:skill_read', NULL, NULL),
	(406, 'p', '1', '/admin/ai/skills/toggle', 'POST', 'ai:skill_manage', NULL, NULL),
	(407, 'p', '1', '/admin/ai/skills/run', 'POST', 'ai:skill_run', NULL, NULL) ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(408, 'p', '1', '/admin/knowledge/spaces/save', 'POST', 'kb:embedding_manage', NULL, NULL),
	(409, 'p', '1', '/admin/knowledge/spaces/build', 'POST', 'kb:embedding_build', NULL, NULL) ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(410, 'p', '1', '/admin/ai/tasks/create', 'POST', 'ai:job_create', NULL, NULL),
	(411, 'p', '1', '/admin/ai/tasks/control', 'POST', 'ai:job_control', NULL, NULL),
	(412, 'p', '1', '/admin/ai/tasks/budget', 'POST', 'ai:job_budget', NULL, NULL),
	(413, 'p', '1', '/admin/ai/review/approval', 'POST', 'ai:review_approval', NULL, NULL) ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(414, 'p', '1', '/admin/my/profile/update', 'POST', 'admin:my_profile_update', NULL, NULL),
	(415, 'p', '1', '/admin/my/ai-tokens', 'GET', 'ai:my_tokens', NULL, NULL),
	(416, 'p', '1', '/admin/my/orders', 'GET', 'order:my_list', NULL, NULL),
	(417, 'p', '1', '/admin/my/products', 'GET', 'product:my_list', NULL, NULL),
	(418, 'p', '1', '/admin/my/coupons', 'GET', 'order:my_coupons', NULL, NULL),
	(419, 'p', '1', '/admin/my/purchases', 'GET', 'inventory:my_purchases', NULL, NULL),
	(420, 'p', '1', '/admin/my/content-templates', 'GET', 'contenttemplate:my_list', NULL, NULL) ON CONFLICT DO NOTHING;


INSERT INTO public.sys_casbin_rule VALUES
	(8374, 'p', '1', '/api/fx/settings/get', 'GET', 'fx:settings_view', NULL, NULL),
	(8375, 'p', '1', '/api/fx/settings/save', 'POST', 'fx:settings_save', NULL, NULL),
	(8376, 'p', '1', '/api/fx/rate/add', 'POST', 'fx:rate_add', NULL, NULL),
	(8377, 'p', '1', '/api/fx/pending/resolve', 'POST', 'fx:pending_resolve', NULL, NULL) ON CONFLICT DO NOTHING;


INSERT INTO public.sys_casbin_rule VALUES
	(8378, 'p', '1', '/admin/corrections/apply', 'POST', 'correction:apply', NULL, NULL) ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(8379, 'p', '1', '/admin/mail/segments', 'GET', 'mail:segment_list', NULL, NULL),
	(8380, 'p', '1', '/admin/mail/segment/save', 'POST', 'mail:segment_save', NULL, NULL),
	(8381, 'p', '1', '/admin/mail/segment/delete', 'POST', 'mail:segment_delete', NULL, NULL),
	(8382, 'p', '1', '/api/mail/list/list', 'GET', 'mail:list_list', NULL, NULL),
	(8383, 'p', '1', '/api/mail/list/save', 'POST', 'mail:list_save', NULL, NULL),
	(8384, 'p', '1', '/api/mail/list/delete', 'POST', 'mail:list_delete', NULL, NULL),
	(8385, 'p', '1', '/api/mail/contact/export', 'GET', 'mail:contact_export', NULL, NULL),
	(8386, 'p', '1', '/api/mail/contact/erase', 'POST', 'mail:contact_erase', NULL, NULL),
	(8387, 'p', '1', '/api/mail/segment/preview', 'POST', 'mail:segment_preview', NULL, NULL) ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(8388, 'p', '1', '/api/mail/dashboard', 'GET', 'mail:dashboard', NULL, NULL),
	(8389, 'p', '1', '/api/mail/account/health', 'GET', 'mail:account_health', NULL, NULL),
	(8390, 'p', '1', '/api/mail/account/domain-auth', 'GET', 'mail:domain_auth', NULL, NULL) ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(8391, 'p', '1', '/api/mail/template/presets', 'GET', 'mail:template_presets', NULL, NULL) ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(8392, 'p', '1', '/api/inventory/overview', 'GET', 'inventory:overview', NULL, NULL) ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(8393, 'p', '1', '/api/mail/template/versions', 'GET', 'mail:template_versions', NULL, NULL),
	(8394, 'p', '1', '/api/mail/template/rollback', 'POST', 'mail:template_rollback', NULL, NULL),
	(8395, 'p', '1', '/api/mail/template/variables', 'GET', 'mail:template_variables', NULL, NULL) ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(8396, 'p', '1', '/api/order/update', 'POST', 'order:update', NULL, NULL),
	(8397, 'p', '1', '/api/inventory/outbound/ship', 'POST', 'inventory:outbound_ship', NULL, NULL),
	(8398, 'p', '1', '/api/inventory/return-inbound/receive', 'POST', 'inventory:return_receive', NULL, NULL),
	(8399, 'p', '1', '/admin/orders/overview', 'GET', 'order:overview', NULL, NULL),
	(8400, 'p', '1', '/admin/orders/settings', 'GET', 'order:settings_view', NULL, NULL),
	(8454, 'p', '1', '/admin/cart/abandoned', 'GET', 'order:abandoned_view', NULL, NULL),
	(8444, 'p', '1', '/admin/cart/abandoned/settings/save', 'POST', 'order:abandoned_save', NULL, NULL),
	(8445, 'p', '1', '/admin/cart/abandoned/coupon', 'POST', 'order:abandoned_coupon', NULL, NULL),
	(8446, 'p', '1', '/admin/cart/abandoned/email', 'POST', 'order:abandoned_email', NULL, NULL),
	(8447, 'p', '1', '/admin/orders/settings/notify/save', 'POST', 'order:notify_save', NULL, NULL),
	(8448, 'p', '1', '/admin/discounts', 'GET', 'order:discount_list', NULL, NULL),
	(8449, 'p', '1', '/admin/discounts/save', 'POST', 'order:discount_save', NULL, NULL),
	(8450, 'p', '1', '/admin/discounts/delete', 'POST', 'order:discount_delete', NULL, NULL),
	(8401, 'p', '1', '/admin/products/overview', 'GET', 'product:overview', NULL, NULL),
	(8402, 'p', '1', '/admin/inventory/outbound', 'GET', 'inventory:outbound_list', NULL, NULL),
	(8403, 'p', '1', '/admin/inventory/return-inbound', 'GET', 'inventory:return_inbound_list', NULL, NULL) ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(8404, 'p', '1', '/admin/orders/pending', 'GET', 'order:pending_list', NULL, NULL),
	(8405, 'p', '1', '/admin/orders/completed', 'GET', 'order:completed_list', NULL, NULL),
	(8406, 'p', '1', '/admin/returns', 'GET', 'order:aftersale_list', NULL, NULL),
	(8407, 'p', '1', '/admin/orders/profit', 'GET', 'order:profit_view', NULL, NULL),
	(8408, 'p', '1', '/admin/orders/bulk-finish', 'POST', 'order:bulk_finish', NULL, NULL),
	(8409, 'p', '1', '/admin/returns/order-lookup', 'GET', 'order:aftersale_list', NULL, NULL)
ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(8410, 'p', '1', '/admin/orders', 'GET', 'order:list', NULL, NULL),
	(8411, 'p', '1', '/admin/returns/new', 'GET', 'order:return_new', NULL, NULL),
	(8412, 'p', '1', '/admin/returns/create', 'POST', 'order:aftersale_list', NULL, NULL),
	(8413, 'p', '1', '/admin/returns/refund', 'POST', 'order:aftersale_list', NULL, NULL),
	(8414, 'p', '1', '/admin/returns/cancel', 'POST', 'order:aftersale_list', NULL, NULL)
ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(8415, 'p', '1', '/admin/orders/shipping-address', 'POST', 'order:shipping_address', NULL, NULL)
ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(8416, 'p', '1', '/admin/orders/post-adjustment', 'POST', 'order:post_adjust', NULL, NULL)
ON CONFLICT DO NOTHING;


INSERT INTO public.sys_casbin_rule VALUES
(8417, 'p', '1', '/admin/payments/settings', 'GET', 'payment:settings_view', NULL, NULL),
(8418, 'p', '1', '/admin/payments/transactions', 'GET', 'payment:tx_list', NULL, NULL),
(8419, 'p', '1', '/admin/payments/webhooks', 'GET', 'payment:webhook_list', NULL, NULL),
(8420, 'p', '1', '/admin/payments/settings/save', 'POST', 'payment:settings_save', NULL, NULL),
(8421, 'p', '1', '/admin/payments/settings/test', 'POST', 'payment:settings_test', NULL, NULL)
ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(8422, 'p', '1', '/admin/translations', 'GET', 'l10n:view', NULL, NULL),
	(8423, 'p', '1', '/api/translations/export', 'GET', 'l10n:export', NULL, NULL),
	(8424, 'p', '1', '/api/translations/save', 'POST', 'l10n:save', NULL, NULL),
	(8425, 'p', '1', '/api/translations/import', 'POST', 'l10n:import', NULL, NULL),
	(8426, 'p', '1', '/api/translations/ai', 'POST', 'l10n:ai', NULL, NULL),
	(8427, 'p', '1', '/api/translations/settings', 'POST', 'l10n:settings', NULL, NULL),
	(8428, 'p', '1', '/admin/system/diagnostics', 'GET', 'system:diagnostics', NULL, NULL)
ON CONFLICT DO NOTHING;


INSERT INTO public.sys_casbin_rule VALUES
	(8431, 'p', '1', '/api/inventory/stock/list', 'GET', 'inventory:sku_catalog', NULL, NULL),
	(8432, 'p', '1', '/api/inventory/stock/list', 'GET', 'inventory:alerts', NULL, NULL),
	(8433, 'p', '1', '/admin/inventory/warehouses', 'GET', 'inventory:settings', NULL, NULL),
	(8434, 'p', '1', '/api/translations/ai/progress', 'GET', 'l10n:view', NULL, NULL),
	(8435, 'p', '1', '/api/translations/ai/progress/stream', 'GET', 'l10n:view', NULL, NULL),
	(8436, 'p', '1', '/api/translations/save-batch', 'POST', 'l10n:batch', NULL, NULL),
	(8437, 'p', '1', '/admin/inventory/reason/delete', 'POST', 'inventory:reason_delete', NULL, NULL),
	(8438, 'p', '1', '/api/customer/create', 'POST', 'user:customer_create', NULL, NULL)
ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(8558, 'p', '1', '/admin/settings/scripts/save', 'POST', 'project:script_update', NULL, NULL)
ON CONFLICT DO NOTHING;
INSERT INTO public.sys_casbin_rule VALUES
	(8455, 'p', '1', '/api/v1/capabilities.json', 'GET', 'openapi:read', NULL, NULL),
	(8456, 'p', '1', '/api/v1/openapi/{file...}', 'GET', 'openapi:read', NULL, NULL),
	(8457, 'p', '1', '/api/v1/projects', 'GET', 'project:list', NULL, NULL),
	(8458, 'p', '1', '/api/v1/projects/{id}', 'GET', 'project:detail', NULL, NULL),
	(8460, 'p', '1', '/api/v1/themes/preset', 'POST', 'project:theme_preset', NULL, NULL),
	(8461, 'p', '1', '/api/v1/themes/update', 'POST', 'project:theme_update', NULL, NULL),
	(8463, 'p', '1', '/api/v1/themes/export', 'GET', 'project:theme_export', NULL, NULL),
	(8464, 'p', '1', '/api/v1/themes/import', 'POST', 'project:theme_import', NULL, NULL),
	(8465, 'p', '1', '/api/v1/articles', 'GET', 'content:list', NULL, NULL),
	(8466, 'p', '1', '/api/v1/articles/{id}', 'GET', 'content:get', NULL, NULL),
	(8467, 'p', '1', '/api/v1/articles', 'POST', 'content:create', NULL, NULL),
	(8468, 'p', '1', '/api/v1/articles/{id}', 'PATCH', 'content:update', NULL, NULL),
	(8469, 'p', '1', '/api/v1/articles/{id}', 'DELETE', 'content:delete', NULL, NULL),
	(8470, 'p', '1', '/api/v1/article-categories', 'GET', 'content:list', NULL, NULL),
	(8471, 'p', '1', '/api/v1/media', 'GET', 'media:list', NULL, NULL),
	(8472, 'p', '1', '/api/v1/media/{id}', 'GET', 'media:detail', NULL, NULL),
	(8473, 'p', '1', '/api/v1/media/upload', 'POST', 'media:upload', NULL, NULL),
	(8474, 'p', '1', '/api/v1/media/{id}', 'PATCH', 'media:update', NULL, NULL),
	(8475, 'p', '1', '/api/v1/media/{id}', 'DELETE', 'media:delete', NULL, NULL),
	(8476, 'p', '1', '/api/v1/media/{id}/references', 'GET', 'media:references', NULL, NULL),
	(8477, 'p', '1', '/api/v1/blocks', 'GET', 'block:list', NULL, NULL),
	(8478, 'p', '1', '/api/v1/blocks/{id}', 'GET', 'block:detail', NULL, NULL),
	(8479, 'p', '1', '/api/v1/blocks/{id}', 'PATCH', 'block:update', NULL, NULL),
	(8480, 'p', '1', '/api/v1/navigations', 'GET', 'navigation:list', NULL, NULL),
	(8481, 'p', '1', '/api/v1/navigations', 'POST', 'navigation:create', NULL, NULL),
	(8482, 'p', '1', '/api/v1/analytics/summary', 'GET', 'analytics:view', NULL, NULL),
	(8483, 'p', '1', '/api/v1/seo/audit', 'GET', 'seo:audit', NULL, NULL),
	(8484, 'p', '1', '/api/v1/seo/sitemap/sync', 'POST', 'traffic:sitemap_sync', NULL, NULL),
	(8485, 'p', '1', '/api/v1/products', 'GET', 'product:list', NULL, NULL),
	(8486, 'p', '1', '/api/v1/products/{id}', 'GET', 'product:get', NULL, NULL),
	(8487, 'p', '1', '/api/v1/products', 'POST', 'product:create', NULL, NULL),
	(8999, 'p', '1', '/api/v1/products/import-drafts', 'POST', 'product:create', NULL, NULL),
	(8488, 'p', '1', '/api/v1/products/{id}', 'PATCH', 'product:update', NULL, NULL),
	(8489, 'p', '1', '/api/v1/products/{id}', 'DELETE', 'product:delete', NULL, NULL),
	(8490, 'p', '1', '/api/v1/products/variants/bulk-price', 'POST', 'product:pricing_apply', NULL, NULL),
	(8491, 'p', '1', '/api/v1/product-categories', 'GET', 'product:category_list', NULL, NULL),
	(8492, 'p', '1', '/api/v1/product-brands', 'GET', 'product:brand_list', NULL, NULL),
	(8493, 'p', '1', '/api/v1/product-tags', 'GET', 'product:tag_list', NULL, NULL),
	(8494, 'p', '1', '/api/v1/orders', 'GET', 'order:list', NULL, NULL),
	(8495, 'p', '1', '/api/v1/orders/{id}', 'GET', 'order:get', NULL, NULL),
	(8496, 'p', '1', '/api/v1/orders/{id}/ship', 'POST', 'order:ship', NULL, NULL),
	(8497, 'p', '1', '/api/v1/orders/{id}/cancel', 'POST', 'order:cancel', NULL, NULL),
	(8498, 'p', '1', '/api/v1/orders/{id}/refund', 'POST', 'order:refund', NULL, NULL),
	(8499, 'p', '1', '/api/v1/aftersales', 'GET', 'order:return_list', NULL, NULL),
	(8500, 'p', '1', '/api/v1/aftersales/{id}/resolve', 'POST', 'order:return_approve', NULL, NULL),
	(8501, 'p', '1', '/api/v1/pages', 'GET', 'page:list', NULL, NULL),
	(8502, 'p', '1', '/api/v1/pages/{id}', 'GET', 'page:detail', NULL, NULL),
	(8503, 'p', '1', '/api/v1/pages', 'POST', 'page:create', NULL, NULL),
	(8504, 'p', '1', '/api/v1/pages/{id}', 'PATCH', 'page:draft_save', NULL, NULL),
	(8505, 'p', '1', '/api/v1/pages/{id}', 'DELETE', 'page:delete', NULL, NULL),
	(8506, 'p', '1', '/api/v1/pages/{id}/build', 'POST', 'page:build', NULL, NULL),
	(8507, 'p', '1', '/api/v1/pages/{id}/publish', 'POST', 'page:publish', NULL, NULL),
	(8508, 'p', '1', '/api/v1/pages/{id}/rollback', 'POST', 'page:rollback', NULL, NULL),
	(8509, 'p', '1', '/api/v1/pages/{id}/seo-patrol', 'GET', 'page:seo_patrol', NULL, NULL),
	(8510, 'p', '1', '/api/v1/pages/{id}/nodes/insert', 'POST', 'page:draft_save', NULL, NULL),
	(8511, 'p', '1', '/api/v1/pages/{id}/nodes/patch', 'POST', 'page:draft_save', NULL, NULL),
	(8512, 'p', '1', '/api/v1/pages/{id}/nodes/move', 'POST', 'page:draft_save', NULL, NULL),
	(8513, 'p', '1', '/api/v1/pages/{id}/nodes/delete', 'POST', 'page:draft_save', NULL, NULL),
	(8602, 'p', '1', '/api/v1/pages/validate-candidate', 'POST', 'page:draft_save', NULL, NULL),
	(8603, 'p', '1', '/api/v1/pages/selection-candidate', 'POST', 'page:draft_save', NULL, NULL)
ON CONFLICT DO NOTHING;
INSERT INTO public.sys_casbin_rule VALUES
	(8451, 'p', '1', '/admin/themes/preset', 'POST', 'project:theme_preset', NULL, NULL),
	(8452, 'p', '1', '/admin/themes/export', 'GET', 'project:theme_export', NULL, NULL),
	(8453, 'p', '1', '/admin/themes/import', 'POST', 'project:theme_import', NULL, NULL),
	(8559, 'p', '1', '/admin/themes/copy', 'POST', 'project:theme_copy', NULL, NULL)
ON CONFLICT DO NOTHING;

INSERT INTO public.sys_casbin_rule VALUES
	(8514, 'p', '1', '/admin/imbot/bots', 'GET', 'imbot:bot_list', NULL, NULL),
	(8515, 'p', '1', '/api/imbot/bot/save', 'POST', 'imbot:bot_save', NULL, NULL),
	(8516, 'p', '1', '/api/imbot/bot/delete', 'POST', 'imbot:bot_delete', NULL, NULL),
	(8517, 'p', '1', '/api/imbot/bot/status', 'POST', 'imbot:bot_status', NULL, NULL),
	(8518, 'p', '1', '/api/imbot/bot/test', 'POST', 'imbot:bot_test', NULL, NULL),
	(8519, 'p', '1', '/admin/imbot/reports', 'GET', 'imbot:report_list', NULL, NULL),
	(8520, 'p', '1', '/api/imbot/report/save', 'POST', 'imbot:report_save', NULL, NULL),
	(8521, 'p', '1', '/api/imbot/report/delete', 'POST', 'imbot:report_delete', NULL, NULL),
	(8522, 'p', '1', '/api/imbot/report/run', 'POST', 'imbot:report_run', NULL, NULL),
	(8523, 'p', '1', '/api/imbot/delivery/list', 'GET', 'imbot:delivery_list', NULL, NULL),
	(8524, 'p', '1', '/api/imbot/binding/list', 'GET', 'imbot:bind_list', NULL, NULL),
	(8525, 'p', '1', '/api/imbot/binding/code', 'POST', 'imbot:bind_code', NULL, NULL),
	(8526, 'p', '1', '/api/imbot/binding/delete', 'POST', 'imbot:bind_delete', NULL, NULL),
	(8527, 'p', '1', '/admin/livechat/conversations', 'GET', 'livechat:conv_list', NULL, NULL),
	(8528, 'p', '1', '/api/livechat/reply', 'POST', 'livechat:reply', NULL, NULL),
	(8529, 'p', '1', '/api/livechat/takeover', 'POST', 'livechat:takeover', NULL, NULL),
	(8530, 'p', '1', '/api/livechat/release', 'POST', 'livechat:release', NULL, NULL),
	(8531, 'p', '1', '/api/livechat/close', 'POST', 'livechat:close', NULL, NULL),
	(8532, 'p', '1', '/api/livechat/presence', 'POST', 'livechat:presence', NULL, NULL),
	(8533, 'p', '1', '/api/livechat/settings', 'GET', 'livechat:settings_view', NULL, NULL),
	(8534, 'p', '1', '/api/livechat/settings', 'POST', 'livechat:settings_save', NULL, NULL),
	(8535, 'p', '1', '/api/livechat/conversations/detail', 'GET', 'livechat:conv_detail', NULL, NULL),
	(8536, 'p', '1', '/api/livechat/stream', 'GET', 'livechat:stream', NULL, NULL),
	(8537, 'p', '1', '/api/imbot/binding/direct', 'POST', 'imbot:bind_direct', NULL, NULL),
	(8538, 'p', '1', '/api/livechat/dissolve-room', 'POST', 'livechat:dissolve_room', NULL, NULL)
ON CONFLICT DO NOTHING;

-- 多前台站点、发布目标、站点默认内容模板与蓝图可见性 API 策略
INSERT INTO public.sys_casbin_rule VALUES
	(8539, 'p', '1', '/admin/sites', 'GET', 'project:site_list', NULL, NULL),
	(8540, 'p', '1', '/api/sites/{id}', 'GET', 'project:site_get', NULL, NULL),
	(8541, 'p', '1', '/api/sites/create', 'POST', 'project:site_create', NULL, NULL),
	(8542, 'p', '1', '/api/sites/appearance', 'POST', 'project:site_appearance', NULL, NULL),
	(8543, 'p', '1', '/admin/sites/activate', 'POST', 'project:site_activate', NULL, NULL),
	(8544, 'p', '1', '/admin/sites/disable', 'POST', 'project:site_disable', NULL, NULL),
	(8545, 'p', '1', '/admin/sites/default', 'POST', 'project:site_default', NULL, NULL),
	(8546, 'p', '1', '/admin/sites/delete', 'POST', 'project:site_delete', NULL, NULL),
	(8547, 'p', '1', '/admin/sites/domains/bind', 'POST', 'project:site_domain_bind', NULL, NULL),
	(8548, 'p', '1', '/admin/sites/domains/verify', 'POST', 'project:site_domain_verify', NULL, NULL),
	(8549, 'p', '1', '/admin/sites/domains/unbind', 'POST', 'project:site_domain_unbind', NULL, NULL),
	(8550, 'p', '1', '/api/presentation/targets/set', 'POST', 'presentation:target_set', NULL, NULL),
	(8551, 'p', '1', '/api/presentation/targets/replace', 'POST', 'presentation:target_replace', NULL, NULL),
	(8552, 'p', '1', '/api/presentation/targets/list', 'GET', 'presentation:target_list', NULL, NULL),
	(8553, 'p', '1', '/api/content-template/site-bindings/list', 'GET', 'contenttemplate:site_binding_list', NULL, NULL),
	(8554, 'p', '1', '/api/content-template/site-bindings/set', 'POST', 'contenttemplate:site_binding_set', NULL, NULL),
	(8555, 'p', '1', '/api/blueprint/visible', 'GET', 'blueprint:visible', NULL, NULL),
	(8556, 'p', '1', '/api/blueprint/save-from-page', 'POST', 'blueprint:save_from_page', NULL, NULL),
	(8557, 'p', '1', '/api/blueprint/init-for-project', 'GET', 'blueprint:init_for_project', NULL, NULL)
ON CONFLICT DO NOTHING;

-- 后台列表通用导出 API 策略
INSERT INTO public.sys_casbin_rule VALUES
	(8563, 'p', '1', '/api/product/export', 'GET', 'product:export', NULL, NULL),
	(8568, 'p', '1', '/api/order/export', 'GET', 'order:export', NULL, NULL),
	(8573, 'p', '1', '/api/user/customer/export', 'GET', 'user:customer_export', NULL, NULL),
	(8574, 'p', '1', '/api/content/export', 'GET', 'content:export', NULL, NULL),
	(8577, 'p', '1', '/api/page/form-inbox/export', 'GET', 'page:form_inbox_export', NULL, NULL),
	(8600, 'p', '1', '/admin/pages/form-inbox/status', 'POST', 'page:form_inbox_status', NULL, NULL),
	(19001, 'p', '1', '/admin/pages/form-inbox/notification-retry', 'POST', 'page:form_notify', NULL, NULL),
	(8581, 'p', '1', '/api/comment/export', 'GET', 'comment:export', NULL, NULL),
	(8599, 'p', '1', '/admin/system/audit-logs', 'GET', 'system:audit_view', NULL, NULL),
	(8604, 'p', '1', '/admin/customers/churn', 'GET', 'user:customer_churn', NULL, NULL),
	(8605, 'p', '1', '/api/inventory/transfer/return', 'POST', 'inventory:transfer_return', NULL, NULL)
ON CONFLICT DO NOTHING;


-- 平台安全管理仅默认授予超级管理员角色。
INSERT INTO public.sys_casbin_rule VALUES
	(8606, 'p', '1', '/admin/security', 'GET', 'security:view', NULL, NULL),
	(8607, 'p', '1', '/admin/security/settings', 'POST', 'security:settings_save', NULL, NULL)
ON CONFLICT DO NOTHING;


INSERT INTO public.sys_casbin_rule VALUES
(19002,'p','1','/admin/orders/replace-item/custom','POST','order:replace_custom',NULL,NULL),
(19003,'p','1','/admin/returns/create/custom','POST','order:return_custom',NULL,NULL),
(19004,'p','1','/admin/orders/items/adjust/custom','POST','order:items_custom',NULL,NULL),
(19005,'p','1','/admin/media/optimization/start','POST','media:optimize_start',NULL,NULL),
(19006,'p','1','/admin/media/optimization/pause','POST','media:optimize_pause',NULL,NULL),
(19007,'p','1','/admin/media/optimization/resume','POST','media:optimize_resume',NULL,NULL),
(19008,'p','1','/admin/media/optimization/cancel','POST','media:optimize_cancel',NULL,NULL)
ON CONFLICT DO NOTHING;
SELECT pg_catalog.setval('public.sys_casbin_rule_id_seq', (SELECT MAX(id) FROM public.sys_casbin_rule), true);

-- 交易税区与优惠券批次的独立权限增量
INSERT INTO public.sys_casbin_rule VALUES
(4100,'p','1','/admin/order-taxes','GET','order:tax_read',NULL,NULL),
(4101,'p','1','/admin/order-taxes/save','POST','order:tax_save',NULL,NULL),
(4102,'p','1','/admin/order-taxes/delete','POST','order:tax_delete',NULL,NULL),
(4103,'p','1','/admin/coupons/batches','GET','coupon:batch_read',NULL,NULL),
(4104,'p','1','/admin/coupons/batches/create','POST','coupon:batch_create',NULL,NULL),
(4105,'p','1','/admin/coupons/batches/export','GET','coupon:batch_export',NULL,NULL)
ON CONFLICT DO NOTHING;
SELECT pg_catalog.setval('public.sys_casbin_rule_id_seq', (SELECT max(id) FROM public.sys_casbin_rule), true);

-- 订阅与漏斗后台默认仅授予超级管理员。
INSERT INTO public.sys_casbin_rule VALUES
(4300,'p','1','/admin/subscriptions','GET','subscription:view',NULL,NULL),
(4301,'p','1','/admin/subscriptions/plans/save','POST','subscription:plan_save',NULL,NULL),
(4310,'p','1','/admin/funnels','GET','funnel:view',NULL,NULL),
(4311,'p','1','/admin/funnels/save','POST','funnel:save',NULL,NULL)
ON CONFLICT DO NOTHING;
SELECT pg_catalog.setval('public.sys_casbin_rule_id_seq', (SELECT MAX(id) FROM public.sys_casbin_rule), true);

INSERT INTO public.sys_casbin_rule VALUES
(4550,'p','1','/admin/membership/content','GET','membership:content',NULL,NULL),
(4551,'p','1','/admin/membership/content/save','POST','membership:content_save',NULL,NULL),
(4500,'p','1','/admin/giftcards','GET','giftcard:view',NULL,NULL),
(4501,'p','1','/admin/giftcards/issue','POST','giftcard:issue',NULL,NULL),
(4502,'p','1','/admin/giftcards/change','POST','giftcard:change',NULL,NULL),
(4200,'p','1','/admin/loyalty','GET','loyalty:view',NULL,NULL),
(4201,'p','1','/admin/loyalty/settings','POST','loyalty:settings',NULL,NULL),
(4210,'p','1','/admin/affiliate','GET','affiliate:view',NULL,NULL),
(4211,'p','1','/admin/affiliate/settings','POST','affiliate:settings',NULL,NULL),
(4212,'p','1','/admin/affiliate/member','POST','affiliate:member',NULL,NULL),
(4213,'p','1','/admin/affiliate/settle','POST','affiliate:settle',NULL,NULL);
SELECT pg_catalog.setval('public.sys_casbin_rule_id_seq',(SELECT max(id) FROM public.sys_casbin_rule),true);

-- 商品草稿复制（OpenAPI）与多语言角色预览：补登记鉴权对象。
INSERT INTO public.sys_casbin_rule VALUES
	(19009, 'p', '1', '/api/v1/products/draft-copy', 'POST', 'product:update', NULL, NULL),
	(19010, 'p', '1', '/api/translations/ai/role-preview', 'POST', 'l10n:ai', NULL, NULL)
ON CONFLICT DO NOTHING;
SELECT pg_catalog.setval('public.sys_casbin_rule_id_seq', (SELECT MAX(id) FROM public.sys_casbin_rule), true);

INSERT INTO public.sys_casbin_rule VALUES
    (19140,'p','1','/admin/project/features','GET','project:features',NULL,NULL),
    (19141,'p','1','/admin/project/features/save','POST','project:features_save',NULL,NULL)
ON CONFLICT DO NOTHING;
SELECT pg_catalog.setval('public.sys_casbin_rule_id_seq',(SELECT max(id) FROM public.sys_casbin_rule),true);

-- 仅内置超级管理员角色拥有主体治理目标；不向普通角色授予。
INSERT INTO public.sys_casbin_rule VALUES
    (19200,'p','1','/admin/business-entities','GET','businessentity:list',NULL,NULL),
    (19201,'p','1','/admin/business-entities/detail','GET','businessentity:detail',NULL,NULL),
    (19202,'p','1','/admin/business-entities/create','POST','businessentity:create',NULL,NULL),
    (19203,'p','1','/admin/business-entities/bind-project','POST','businessentity:bind',NULL,NULL),
    (19204,'p','1','/admin/business-entities/members/save','POST','businessentity:member',NULL,NULL),
    (19205,'p','1','/admin/business-entities/site-grants/save','POST','businessentity:site',NULL,NULL),
    (19206,'p','1','/admin/business-entities/status','POST','businessentity:status',NULL,NULL)
ON CONFLICT DO NOTHING;
SELECT pg_catalog.setval('public.sys_casbin_rule_id_seq',(SELECT max(id) FROM public.sys_casbin_rule),true);
