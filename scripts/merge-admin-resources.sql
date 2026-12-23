-- 仅供已装载旧三表的数据库离线执行。先备份并停写，使用 psql -X -f scripts/merge-admin-resources.sql。
-- 本脚本不改 sys_baseline。转换后按 scripts/schema-adopt.sh 核验结构和水位。
\set ON_ERROR_STOP on
BEGIN;
SET LOCAL search_path = public, pg_catalog;
LOCK sys_menus, sys_permission, sys_menu_permission, sys_casbin_rule IN ACCESS EXCLUSIVE MODE;

-- 直接使用新表定义，数据以当前库为准。种子仅用于识别已有系统页面的真实授权对象。
\ir ../public/schema/tables/sys_resource.sql
CREATE TEMP TABLE _resource_seed ON COMMIT DROP AS TABLE sys_resource;
TRUNCATE sys_resource;

-- 仅退役已移除的管理入口与未挂载过的导出操作。自定义操作不按 URL 前缀批量删除。
CREATE TEMP TABLE _retired ON COMMIT DROP AS
SELECT permission_code, api_path, api_method FROM sys_permission WHERE permission_code IN (
    'permission:list', 'permission:detail', 'permission:options', 'permission:create',
    'permission:update', 'permission:delete', 'product:category_export', 'product:brand_export',
    'product:tag_export', 'product:attribute_export', 'order:aftersale_export', 'order:coupon_export',
    'order:discount_export', 'order:abandoned_export', 'content:category_export', 'page:export',
    'block:export', 'contenttemplate:export', 'navigation:export', 'inventory:warehouse_export',
    'inventory:stock_export', 'inventory:movement_export', 'inventory:transfer_export', 'inventory:reason_export',
    'inventory:purchase_export', 'inventory:source_export', 'mail:campaign_export', 'mail:segment_export',
    'mail:template_export', 'mail:automation_export', 'masterdata:change_export', 'admin:export',
    'role:export', 'permission:export', 'menu:export', 'datarule:export'
);
-- 这五个别名共用同一个订单更新守卫，原有授权保留原对象与方法。
CREATE TEMP TABLE _order_alias ON COMMIT DROP AS
SELECT permission_code FROM sys_permission
WHERE api_path='/api/order/update' AND api_method='POST'
  AND permission_code IN ('order:dispatch','order:finish','order:refund_no_return','order:replace_item','order:reship');

-- 多个页面可借用同一授权对象。额外绑定的操作拆为隐藏资源，避免访问页面时附带授权。
CREATE TEMP TABLE _resource_links ON COMMIT DROP AS
SELECT m.*, CASE
    WHEN m.type = 2 AND btrim(m.path) = '' THEN NULL
    WHEN m.type = 2 AND m.path = '/admin' THEN 'page:list'
    WHEN m.type = 2 AND m.path = '/admin/i18n' THEN 'i18n:view'
    WHEN m.type = 2 AND m.path IN ('/admin/product-pricing', '/admin/products/settings') THEN 'product:list'
    WHEN m.type = 2 AND m.path IN ('/admin/inventory/purchases/overview', '/admin/inventory/purchases/settings') THEN 'inventory:purchase_list'
    WHEN m.type = 3 AND m.permission_code = 'l10n:manage' THEN 'l10n:save'
    WHEN m.type = 3 AND m.permission_code = 'l10n:view' AND m.title_key = 'l10n.export' THEN 'l10n:export'
    WHEN m.type IN (2,3) THEN COALESCE(NULLIF(m.permission_code,''), a.code)
END AS scope
FROM sys_menus m
LEFT JOIN LATERAL (
    SELECT min(permission_code) AS code FROM sys_menu_permission WHERE menu_id=m.id HAVING count(*)=1
) a ON true
WHERE NOT (m.is_system=1 AND (
    EXISTS (SELECT 1 FROM _retired t WHERE t.permission_code=m.permission_code)
    OR EXISTS (SELECT 1 FROM _order_alias t WHERE t.permission_code=m.permission_code)
    OR (m.type=3 AND ((m.id=207 AND m.permission_code='page:form_inbox') OR (m.id=218 AND m.permission_code='inventory:stock_change')))
));

-- 未知路由、没有明确授权目标的私有页面和旧 iframe 均不猜测授权关系。
DO $$
DECLARE bad_id bigint;
BEGIN
    SELECT m.id INTO bad_id FROM _resource_links m
      LEFT JOIN sys_permission p ON p.permission_code=m.scope
      WHERE m.type NOT IN (1,2,3,5)
         OR (m.type=3 AND p.id IS NULL)
         OR (m.type=2 AND btrim(m.path)<>'' AND p.id IS NULL)
         OR (m.parent_id<>0 AND NOT EXISTS (SELECT 1 FROM _resource_links parent WHERE parent.id=m.parent_id))
      LIMIT 1;
    IF FOUND THEN
        RAISE EXCEPTION '资源 % 的入口、上级或授权目标无法唯一转换，请在旧库中核对后重试', bad_id;
    END IF;
END $$;

WITH matched AS (
    SELECT m.*, p.module, p.api_path, p.api_method, p.status AS permission_status,
           row_number() OVER (PARTITION BY m.scope ORDER BY m.deleted_at IS NOT NULL, m.type, m.is_hidden, m.id) AS position
    FROM _resource_links m LEFT JOIN sys_permission p ON p.permission_code=m.scope
)
INSERT INTO sys_resource (id,permission_code,title,module,api_path,api_method,parent_id,type,path,method,
    external_url,icon,status,is_hidden,is_public,is_system,sort_order,remark,create_by,create_time,update_by,update_time,deleted_at,title_key)
SELECT id,CASE WHEN position=1 AND deleted_at IS NULL AND api_path IS NOT NULL THEN scope END,
    CASE WHEN path='/admin/menus' AND title='菜单管理' THEN '资源管理' ELSE title END,
    coalesce(module,''),coalesce(api_path,''),coalesce(api_method,''),parent_id,CASE WHEN type=3 THEN 2 ELSE type END,
    CASE type WHEN 2 THEN btrim(path) WHEN 3 THEN api_path ELSE '' END,
    CASE WHEN type=2 AND btrim(path)<>'' THEN 'GET' WHEN type=3 THEN api_method ELSE '' END,
    CASE WHEN type=5 THEN btrim(external_url) ELSE '' END,icon,least(status,permission_status),
    CASE WHEN type=3 THEN 1 ELSE is_hidden END,CASE WHEN type=5 AND btrim(external_url)<>'' THEN is_public ELSE 0 END,is_system,sort_order,remark,create_by,create_time,update_by,update_time,deleted_at,
    CASE WHEN type<>3 THEN title_key END
FROM matched;

-- 保留每个有效权限标识，原本只有关联表绑定的操作挂在对应页面下。
INSERT INTO sys_resource (id,permission_code,title,module,api_path,api_method,parent_id,type,path,method,
    status,is_hidden,is_system,remark,create_by,create_time,update_by,update_time)
SELECT (SELECT coalesce(max(id),0) FROM sys_menus)+p.id,p.permission_code,p.permission_name,p.module,p.api_path,p.api_method,
    coalesce((SELECT min(r.id) FROM sys_menu_permission mp JOIN sys_resource r ON r.id=mp.menu_id
              WHERE mp.permission_code=p.permission_code AND r.deleted_at IS NULL),
             (SELECT min(m.id) FROM _resource_links m WHERE m.permission_code=p.permission_code
                  AND m.scope IS NULL AND m.deleted_at IS NULL),0),
    2,p.api_path,p.api_method,p.status,1,1,p.remark,p.create_by,p.create_time,p.update_by,p.update_time
FROM sys_permission p
WHERE NOT EXISTS (SELECT FROM _retired t WHERE t.permission_code=p.permission_code)
  AND NOT EXISTS (SELECT FROM _order_alias t WHERE t.permission_code=p.permission_code)
  AND NOT EXISTS (SELECT 1 FROM sys_resource r WHERE r.permission_code=p.permission_code);
-- 有些页面借用另一条路由的授权。隐藏操作可能只有后台表单入口，没有同名 API。
UPDATE sys_resource r SET path=s.path, method=s.method
FROM _resource_seed s
WHERE r.permission_code=s.permission_code AND r.api_path=s.api_path AND r.api_method=s.api_method
  AND r.path=r.api_path AND r.is_hidden=1 AND s.is_hidden=1;
UPDATE sys_resource r SET parent_id=s.parent_id
FROM _resource_seed s JOIN sys_resource parent ON parent.id=s.parent_id AND parent.is_system=1
WHERE r.permission_code=s.permission_code AND r.id>(SELECT coalesce(max(id),0) FROM sys_menus)
  AND r.parent_id=0;
UPDATE sys_resource SET title=replace(title,'菜单','资源')
WHERE module='menu' AND title IN ('新建菜单','删除菜单','更新菜单','菜单详情');
SELECT pg_catalog.setval('public.sys_resource_id_seq', coalesce(max(id),1)) FROM sys_resource;

-- 旧权限管理入口已下线。其授权不自动转授到其他写入口。
DELETE FROM sys_casbin_rule c USING _retired t
WHERE c.ptype='p' AND c.v1=t.api_path AND c.v2=t.api_method AND c.v3=t.permission_code;
UPDATE sys_casbin_rule c SET v3='order:update'
FROM _order_alias a WHERE c.ptype='p' AND c.v3=a.permission_code AND c.v1='/api/order/update' AND c.v2='POST';
DROP TABLE sys_menu_permission, sys_menus, sys_permission;
DROP FUNCTION public.sys_menus_sync_menu_permission();
COMMIT;
