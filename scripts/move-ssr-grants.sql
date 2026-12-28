-- 停写后在已有 sys_resource 的库执行。一个 DO 即一个原子操作，失败时本批次一起回滚。
-- 既不重建资源也不增删授权，同一目标下的自定义入口、角色与个人授权一起迁移。
DO $$
DECLARE
    m record;
BEGIN
    LOCK TABLE public.sys_resource, public.sys_casbin_rule IN SHARE ROW EXCLUSIVE MODE;
    FOR m IN SELECT * FROM (VALUES
        ('DELETE', '/api/sites/{id}', 'POST', '/admin/sites/delete'),
        ('DELETE', '/api/sites/{id}/domains/{domain}', 'POST', '/admin/sites/domains/unbind'),
        ('GET', '/api/admin/menu/list', 'GET', '/admin/administrators/menus/drawer'),
        ('GET', '/api/admin/role/list', 'GET', '/admin/administrators/roles/drawer'),
        ('GET', '/api/ai/provider/list', 'GET', '/admin/ai/providers'),
        ('GET', '/api/ai/session/list', 'GET', '/admin/ai/sessions'),
        ('GET', '/api/ai/toolcall/list', 'GET', '/admin/ai/audit'),
        ('GET', '/api/comment/list', 'GET', '/admin/comments'),
        ('GET', '/api/contenttemplate/list', 'GET', '/admin/content-templates'),
        ('GET', '/api/imbot/bot/list', 'GET', '/admin/imbot/bots'),
        ('GET', '/api/imbot/report/list', 'GET', '/admin/imbot/reports'),
        ('GET', '/api/inventory/purchase/get', 'GET', '/admin/inventory/purchases/detail'),
        ('GET', '/api/inventory/purchase/list', 'GET', '/admin/inventory/purchases'),
        ('GET', '/api/inventory/transfer/get', 'GET', '/admin/inventory/transfers/detail'),
        ('GET', '/api/inventory/transfer/list', 'GET', '/admin/inventory/transfers'),
        ('GET', '/api/inventory/warehouse/list', 'GET', '/admin/inventory/warehouses'),
        ('GET', '/api/livechat/conversations', 'GET', '/admin/livechat/conversations'),
        ('GET', '/api/mail/campaign/list', 'GET', '/admin/mail/campaigns'),
        ('GET', '/api/mail/contact/list', 'GET', '/admin/mail/contacts'),
        ('GET', '/api/mail/segment/list', 'GET', '/admin/mail/segments'),
        ('GET', '/api/mail/template/list', 'GET', '/admin/mail/templates'),
        ('GET', '/api/membership/tier/list', 'GET', '/admin/membership'),
        ('GET', '/api/order/coupon/list', 'GET', '/admin/coupons'),
        ('GET', '/api/product/attribute/list', 'GET', '/admin/product-attributes'),
        ('GET', '/api/product/brand/list', 'GET', '/admin/product-brands'),
        ('GET', '/api/product/category/list', 'GET', '/admin/product-categories'),
        ('GET', '/api/product/list', 'GET', '/admin/products'),
        ('GET', '/api/role/menu/list', 'GET', '/admin/roles/permissions/drawer'),
        ('GET', '/api/sites/list', 'GET', '/admin/sites'),
        ('GET', '/api/theme/export', 'GET', '/admin/themes/export'),
        ('GET', '/api/translations/list', 'GET', '/admin/translations'),
        ('POST', '/api/inventory/reason/create', 'POST', '/admin/inventory/reason/create'),
        ('POST', '/api/inventory/reason/delete', 'POST', '/admin/inventory/reason/delete'),
        ('POST', '/api/inventory/reason/update', 'POST', '/admin/inventory/reason/update'),
        ('POST', '/api/inventory/source/delete', 'POST', '/admin/inventory/sources/delete'),
        ('POST', '/api/inventory/warehouse/delete', 'POST', '/admin/inventory/warehouse/delete'),
        ('POST', '/api/mail/account/default', 'POST', '/admin/mail/account/default'),
        ('POST', '/api/mail/account/delete', 'POST', '/admin/mail/account/delete'),
        ('POST', '/api/mail/account/save', 'POST', '/admin/mail/account/save'),
        ('POST', '/api/mail/automation/delete', 'POST', '/admin/mail/automation/delete'),
        ('POST', '/api/mail/automation/status', 'POST', '/admin/mail/automation/status'),
        ('POST', '/api/mail/campaign/delete', 'POST', '/admin/mail/campaign/delete'),
        ('POST', '/api/mail/contact/status', 'POST', '/admin/mail/contact/status'),
        ('POST', '/api/mail/segment/delete', 'POST', '/admin/mail/segment/delete'),
        ('POST', '/api/mail/segment/save', 'POST', '/admin/mail/segment/save'),
        ('POST', '/api/mail/template/delete', 'POST', '/admin/mail/template/delete'),
        ('POST', '/api/sites/domains', 'POST', '/admin/sites/domains/bind'),
        ('POST', '/api/sites/{id}/activate', 'POST', '/admin/sites/activate'),
        ('POST', '/api/sites/{id}/default', 'POST', '/admin/sites/default'),
        ('POST', '/api/sites/{id}/disable', 'POST', '/admin/sites/disable'),
        ('POST', '/api/sites/{id}/domains/{domain}/verify', 'POST', '/admin/sites/domains/verify'),
        ('POST', '/api/theme/copy', 'POST', '/admin/themes/copy'),
        ('POST', '/api/theme/import', 'POST', '/admin/themes/import'),
        ('POST', '/api/theme/preset', 'POST', '/admin/themes/preset')
    ) AS routes(old_method, old_path, new_method, new_path)
    LOOP
        -- 同一路径的其他方法可能是独立权限，例如 GET 与 DELETE /api/sites/{id}。
        IF EXISTS (
            SELECT FROM public.sys_resource WHERE deleted_at IS NULL
            AND (method, path) IN ((m.old_method, m.old_path), (m.new_method, m.new_path))
            AND (api_method, api_path) NOT IN ((m.old_method, m.old_path), (m.new_method, m.new_path))
        ) THEN
            RAISE EXCEPTION '后台入口 % % 绑定其他授权目标，需先核对', m.new_method, m.new_path;
        END IF;

        IF EXISTS (SELECT FROM public.sys_resource WHERE deleted_at IS NULL AND (api_method, api_path) = (m.old_method, m.old_path))
           OR EXISTS (SELECT FROM public.sys_casbin_rule WHERE ptype = 'p' AND (v2, v1) = (m.old_method, m.old_path))
        THEN
            -- Casbin 按方法和路径授权。即使主体或权限码不同，也不能将两个已有目标合并。
            IF EXISTS (SELECT FROM public.sys_resource WHERE deleted_at IS NULL AND (api_method, api_path) = (m.new_method, m.new_path))
               OR EXISTS (SELECT FROM public.sys_casbin_rule WHERE ptype = 'p' AND (v2, v1) = (m.new_method, m.new_path))
            THEN
                RAISE EXCEPTION '后台授权目标冲突 % %，拒绝合并', m.new_method, m.new_path;
            END IF;

            UPDATE public.sys_casbin_rule SET v1 = m.new_path, v2 = m.new_method
            WHERE ptype = 'p' AND (v2, v1) = (m.old_method, m.old_path);

            UPDATE public.sys_resource SET api_method = m.new_method, api_path = m.new_path
            WHERE deleted_at IS NULL AND (api_method, api_path) = (m.old_method, m.old_path);
        END IF;

        -- 只迁移原 API 入口，保持菜单、抽屉和其他授权别名的导航地址。
        UPDATE public.sys_resource SET method = m.new_method, path = m.new_path
        WHERE deleted_at IS NULL AND (method, path) = (m.old_method, m.old_path);
    END LOOP;
END $$;
