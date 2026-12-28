-- 停写后在已有 sys_resource 的库执行。一个 DO 即一个原子操作，失败时十五项一起回滚。
-- 既不重建资源也不增删授权，同一目标下的自定义入口、角色与个人授权一起迁移。
DO $$
DECLARE
    m record;
BEGIN
    LOCK TABLE public.sys_resource, public.sys_casbin_rule IN SHARE ROW EXCLUSIVE MODE;
    FOR m IN SELECT * FROM (VALUES
        ('/api/admin/list',   'GET',  '/admin/administrators'),
        ('/api/admin/create', 'POST', '/admin/administrators/create'),
        ('/api/admin/edit',   'POST', '/admin/administrators/update'),
        ('/api/admin/delete', 'POST', '/admin/administrators/delete'),
        ('/api/role/list',    'GET',  '/admin/roles'),
        ('/api/role/create',  'POST', '/admin/roles/create'),
        ('/api/role/update',  'POST', '/admin/roles/update'),
        ('/api/role/delete',  'POST', '/admin/roles/delete'),
        ('/api/datarule/list',   'GET',  '/admin/datarules'),
        ('/api/datarule/create', 'POST', '/admin/datarules/create'),
        ('/api/datarule/update', 'POST', '/admin/datarules/update'),
        ('/api/datarule/delete', 'POST', '/admin/datarules/delete'),
        ('/api/menu/create', 'POST', '/admin/menus/create'),
        ('/api/menu/update', 'POST', '/admin/menus/update'),
        ('/api/menu/delete', 'POST', '/admin/menus/delete')
    ) AS routes(old_path, verb, new_path)
    LOOP
        -- 导航入口可能早已使用页面地址。只改指向退役地址的入口，不覆盖其他别名。
        IF EXISTS (
            SELECT FROM public.sys_resource
            WHERE deleted_at IS NULL AND path IN (m.old_path, m.new_path) AND method = m.verb
              AND (api_path NOT IN (m.old_path, m.new_path) OR api_method <> m.verb)
        ) THEN
            RAISE EXCEPTION '后台入口 % % 绑定其他授权目标，需先核对', m.verb, m.new_path;
        END IF;

        IF EXISTS (SELECT FROM public.sys_resource WHERE deleted_at IS NULL AND api_path = m.old_path AND api_method = m.verb)
           OR EXISTS (SELECT FROM public.sys_casbin_rule WHERE ptype = 'p' AND v1 = m.old_path AND v2 = m.verb)
        THEN
            -- Casbin 按路径和方法判定，权限码不同也会命中。禁止与已有目标合并授权。
            IF EXISTS (SELECT FROM public.sys_resource WHERE deleted_at IS NULL AND api_path = m.new_path AND api_method = m.verb)
               OR EXISTS (SELECT FROM public.sys_casbin_rule WHERE ptype = 'p' AND v1 = m.new_path AND v2 = m.verb)
            THEN
                RAISE EXCEPTION '后台授权目标冲突 % %，拒绝合并', m.verb, m.new_path;
            END IF;

            UPDATE public.sys_casbin_rule SET v1 = m.new_path
            WHERE ptype = 'p' AND v1 = m.old_path AND v2 = m.verb;
        END IF;

        UPDATE public.sys_resource
        SET api_path = CASE WHEN api_path = m.old_path AND api_method = m.verb THEN m.new_path ELSE api_path END,
            path = CASE WHEN path = m.old_path AND method = m.verb THEN m.new_path ELSE path END
        WHERE deleted_at IS NULL AND ((api_path = m.old_path AND api_method = m.verb)
            OR (path = m.old_path AND method = m.verb));
    END LOOP;
END $$;
