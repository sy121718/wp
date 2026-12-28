-- 旧 GET 只提供抽屉标签，四种实际动作一直分别要求写权限。不得从标签派生新授权。
DO $$
DECLARE
    old_path CONSTANT text := '/admin/orders/quick-action';
    old_code CONSTANT text := 'order:quick_action';
BEGIN
    LOCK TABLE public.sys_resource, public.sys_casbin_rule IN SHARE ROW EXCLUSIVE MODE;

    IF EXISTS (
        SELECT FROM public.sys_resource r
        WHERE r.deleted_at IS NULL
          AND (r.permission_code = old_code OR (r.path, r.method) = (old_path, 'GET')
               OR (r.api_path, r.api_method) = (old_path, 'GET'))
          AND ((r.permission_code, r.path, r.method, r.api_path, r.api_method, r.is_system)
               IS DISTINCT FROM (old_code, old_path, 'GET', old_path, 'GET', 1)
               OR EXISTS (SELECT FROM public.sys_resource child
                          WHERE child.parent_id = r.id AND child.deleted_at IS NULL))
    ) THEN
        RAISE EXCEPTION '订单快捷操作资源冲突，请核对自定义绑定和子资源';
    END IF;

    IF EXISTS (
        SELECT FROM public.sys_casbin_rule
        WHERE ptype = 'p' AND (v3 = old_code OR (v1, v2) = (old_path, 'GET'))
          AND (v1, v2, v3) IS DISTINCT FROM (old_path, 'GET', old_code)
    ) THEN
        RAISE EXCEPTION '订单快捷操作策略冲突，请核对自定义权限';
    END IF;

    DELETE FROM public.sys_casbin_rule
    WHERE ptype = 'p' AND (v1, v2, v3) = (old_path, 'GET', old_code);

    UPDATE public.sys_resource SET deleted_at = now()
    WHERE deleted_at IS NULL AND permission_code = old_code
      AND (api_path, api_method) = (old_path, 'GET');
END $$;
