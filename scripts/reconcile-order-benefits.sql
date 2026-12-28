-- 存量库完成结构同步后、恢复写入前，用有权核验全部工程的管理连接执行一次。
-- 仅处理尚未标记的旧订单。不修改工程、站点开关，不创建任何订单、权益或资金流水。
-- 位值与 project/contract/features.go 的持久化定义一致。
DO $$
DECLARE
    gift_card constant bigint := 1;
    member_content constant bigint := 2;
    loyalty constant bigint := 16;
    affiliate constant bigint := 32;
BEGIN
    -- 管理连接若无法看见全部行，直接失败，避免把未读到的真实流水标记为不存在。
    SET LOCAL row_security = off;
    LOCK TABLE public.orders, public.order_benefit_facts IN SHARE ROW EXCLUSIVE MODE;
    IF EXISTS (
        SELECT FROM public.order_benefit_facts f JOIN public.orders o ON o.id=f.order_id
        WHERE o.has_benefit_fact IS NULL AND
            (o.project_id<>f.project_id OR o.source_site_id IS DISTINCT FROM f.source_site_id
             OR o.order_no<>f.order_no OR o.currency<>f.currency OR f.consumer_mask<>0)
    ) OR EXISTS (
        SELECT FROM public.orders o WHERE o.has_benefit_fact IS NULL AND o.payment_method LIKE 'gc:%'
        AND NOT EXISTS (SELECT FROM public.order_benefit_facts f WHERE f.order_id=o.id)
    ) THEN
        RAISE EXCEPTION '旧单所属工程、站点、币种、单号或礼品卡凭证不一致，请核对后重试';
    END IF;

    -- 只采信原始扣款记录、购买时认证身份及已存在的积分批次或佣金记录。
    -- 消费游标仅表明读过该订单，不能证明发过权益。
    UPDATE public.order_benefit_facts f SET consumer_mask =
        CASE WHEN EXISTS (
            SELECT FROM public.gift_card_entries e
            JOIN public.gift_cards g ON (g.id,g.project_id,g.site_id)=(e.card_id,e.project_id,e.site_id)
            WHERE e.project_id=f.project_id AND e.site_id=f.source_site_id AND e.order_id=f.order_id
                AND e.kind='charge' AND g.user_id=f.authenticated_user_id AND g.currency=f.currency
                AND o.payment_method='gc:'||g.id::text
        ) THEN gift_card ELSE 0 END
        | CASE WHEN o.user_id=f.authenticated_user_id AND f.authenticated_user_id>0 AND f.paid_at IS NOT NULL
            AND f.paid_at=o.paid_at AND f.refunded=0 AND o.refund_total=0 AND EXISTS (
                SELECT FROM public.order_items i JOIN public.membership_contents c ON c.product_id=i.product_id
                WHERE i.order_id=f.order_id AND i.parent_item_id IS NULL AND NOT i.is_reship
                    AND i.quantity>0 AND i.line_total>0 AND c.project_id=f.project_id AND c.site_id=f.source_site_id
        ) THEN member_content ELSE 0 END
        | CASE WHEN EXISTS (
            SELECT FROM public.loyalty_lots l WHERE l.project_id=f.project_id AND l.site_id=f.source_site_id
                AND l.order_id=f.order_id AND l.user_id=f.authenticated_user_id AND l.currency=f.currency
        ) THEN loyalty ELSE 0 END
        | CASE WHEN EXISTS (
            SELECT FROM public.affiliate_commissions c
            JOIN public.affiliate_attributions a ON (a.project_id,a.site_id,a.affiliate_id)=(c.project_id,c.site_id,c.affiliate_id)
            WHERE c.project_id=f.project_id AND c.site_id=f.source_site_id AND c.order_id=f.order_id
                AND c.order_no=f.order_no AND c.currency=f.currency AND a.id::text=f.acquisition_id AND a.actor_hash=f.actor_hash
        ) THEN affiliate ELSE 0 END
    FROM public.orders o WHERE o.id=f.order_id AND o.has_benefit_fact IS NULL;

    IF EXISTS (
        SELECT FROM public.order_benefit_facts f JOIN public.orders o ON o.id=f.order_id
        WHERE o.has_benefit_fact IS NULL AND o.payment_method LIKE 'gc:%' AND (f.consumer_mask & gift_card)=0
    ) THEN
        RAISE EXCEPTION '旧礼品卡订单缺少对应原卡扣款，请核对后重试';
    END IF;

    UPDATE public.orders o SET has_benefit_fact=EXISTS (
        SELECT FROM public.order_benefit_facts f WHERE f.order_id=o.id
    ) WHERE o.has_benefit_fact IS NULL;
END $$;
