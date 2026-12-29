# 会员规则与客户管理升级

会员调整入口已经并入客户详情。独立的“会员归属”页面、菜单与姓名回查回调已删除；客户列表按生效等级筛选时，默认等级包含没有归属记录的客户。会员关系、手工指定与读取权限仍保留。

## 使用口径

- 每个等级可分别配置消费净额、有效订单数。`0` 禁用单项条件，自动等级至少启用一项；`all` 满足全部启用条件，`any` 满足任一启用条件。关闭自动定级后只能手工指定。
- `window_days=0` 表示累计，正数表示最近若干个 24 小时，最大 36,500 天。一次评估只使用一个 `asOf`，按原订单付款时间计算 `[asOf-days*24h, asOf)`；退款回扣原订单所属付款窗口，不按退款发生时间另造负订单。
- 金额使用订单域的主币净额口径。未冻结订单扣已生效退款费用，已冻结订单扣退款快照，冻结后退款再扣追加调整；退货申请金额不重复叠加。部分退款且净额仍大于零的订单计一单，全额退款、净额零（含免费单）、未支付与取消订单不计。金额始终为整数分。
- 缺付款时间或必要主币/汇率快照的已成交记录会使相关统计整批失败，会员关系保持原值，不猜时间或汇率、不把读取失败当零消费。升级前须根据实际支付与汇率凭证修复；不可用创建时间代替付款时间。
- 自动定级按 `sort_order` 越大越高；相同值时较小 ID（较早创建）优先。默认等级只作兜底，不参与门槛竞争。
- `validity_days=0` 永久；正数从获得或到期评估续期时起算。日常评估不滑动延长既有有效期。到期仍达标才续期；不达标按当前规则降级。
- `immediate` 在条件不足时重新定级；`expiry` 期内保级但允许升级，到期重新评估，必须配置正数有效天数。
- 规则修改在下一次评估使用新条件与降级策略。已取得的有限有效期保留至到期；将永久改为有限时，下次评估首次建立截止时间。有限改永久或修改天数，在既有有效期到期后按新配置续期。
- 手工指定的有效期留空为永久，填写时间按站点时区解释（也接受带时区的 RFC3339）。未到期前不被自动覆盖；到期恢复自动。点击恢复自动时在同一事务立即评估，统计失败则保留原手工身份。
- 客户详情和下单权益读取都会核验当前自动身份与有效期，后台日结负责批量刷新。当前没有自动等级时无需订单统计源，纯手工身份到期仍可回默认。

## 已有数据库

应用不会自动重放已有库的终态 DDL；已有库需按下述流程受控升级。先停止旧版本写入，在隔离副本核对实际差异并演练。使用具备表结构变更权限且能绕过 RLS（超级用户或 BYPASSRLS）的管理连接；会员表启用了 FORCE RLS，普通应用连接不可用于跨工程回填。完整流程使用[已有库受控升级](quickstart.md#配方-4已有库受控升级不重放终态-ddl)与[词条升级](i18n-l10n-upgrade.md)。下面是本功能的受控变更 SQL，不是版本迁移链；若目标已有其它结构差异，必须分别核对并补齐，不能只刷新摘要。

旧的正金额门槛等级回填为累计、仅金额、永久、立即重算。旧非默认零金额档改为仅手工，避免把“未启用条件”当成全体达标。旧默认档（含已软删除记录）的金额门槛统一归零，以符合默认兜底不设门槛的业务语义；执行前须用完整备份及受限记录保留这些默认档原始行，不改订单金额、权益或会员归属。既有手工身份继续永久；运维应列出这些零门槛档供运营设置新规则。自动开关回填只在首次新增 `auto_upgrade` 列时执行，重复运行不会重置之后的运营配置。

```sql
BEGIN;
SELECT pg_advisory_xact_lock(hashtextextended(current_database() || ':go_wp_schema', 0));
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname=current_user AND (rolsuper OR rolbypassrls)) THEN
    RAISE EXCEPTION '会员升级需要具备 DDL 权限且可绕过 RLS 的管理连接';
  END IF;
END $$;

ALTER TABLE public.membership_tiers ADD COLUMN IF NOT EXISTS threshold_orders bigint DEFAULT 0 NOT NULL;
ALTER TABLE public.membership_tiers ADD COLUMN IF NOT EXISTS window_days integer DEFAULT 0 NOT NULL;
ALTER TABLE public.membership_tiers ADD COLUMN IF NOT EXISTS rule_mode character varying(8) DEFAULT 'all' NOT NULL;
-- 保持与终态结构一致的追加列顺序，同时只做一次旧规则回填。
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                 WHERE table_schema='public' AND table_name='membership_tiers' AND column_name='auto_upgrade') THEN
    ALTER TABLE public.membership_tiers ADD COLUMN auto_upgrade boolean DEFAULT false NOT NULL;
    UPDATE public.membership_tiers SET auto_upgrade=(NOT is_default AND threshold_amount>0);
  END IF;
END $$;
ALTER TABLE public.membership_tiers ADD COLUMN IF NOT EXISTS validity_days integer DEFAULT 0 NOT NULL;
ALTER TABLE public.membership_tiers ADD COLUMN IF NOT EXISTS downgrade_policy character varying(16) DEFAULT 'immediate' NOT NULL;
ALTER TABLE public.membership_assignments ADD COLUMN IF NOT EXISTS expires_at timestamp with time zone;
DROP INDEX IF EXISTS public.uq_membership_tiers_threshold;

-- 默认等级始终兜底，历史非零门槛不再参与定级；保留其余配置及归属。
UPDATE public.membership_tiers SET threshold_amount=0
  WHERE is_default AND threshold_amount<>0;

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='public.membership_tiers'::regclass AND conname='ck_membership_tiers_rules') THEN
    ALTER TABLE public.membership_tiers ADD CONSTRAINT ck_membership_tiers_rules CHECK
      (threshold_amount >= 0 AND threshold_orders >= 0 AND window_days BETWEEN 0 AND 36500
       AND validity_days BETWEEN 0 AND 36500 AND rule_mode IN ('all','any')
       AND downgrade_policy IN ('immediate','expiry')
       AND (downgrade_policy <> 'expiry' OR validity_days > 0)
       AND (is_default OR NOT auto_upgrade OR threshold_amount > 0 OR threshold_orders > 0));
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='public.membership_tiers'::regclass AND conname='ck_membership_tiers_default') THEN
    ALTER TABLE public.membership_tiers ADD CONSTRAINT ck_membership_tiers_default CHECK
      (NOT is_default OR (threshold_amount=0 AND threshold_orders=0 AND window_days=0
       AND NOT auto_upgrade AND validity_days=0 AND downgrade_policy='immediate'));
  END IF;
END $$;

UPDATE public.sys_resource SET title='查询客户会员等级',parent_id=130,
  path='/api/membership/assign/list',method='GET',is_hidden=1,title_key=NULL,update_time=now()
  WHERE permission_code='membership:assign_list';
UPDATE public.sys_resource SET parent_id=130,update_time=now()
  WHERE permission_code IN ('membership:assign_set','membership:assign_unlock');

-- 同步注释，使结构转储与终态真源一致。
COMMENT ON TABLE public.membership_tiers IS '会员等级定义（BIZ-3）：按工程建键，threshold_amount 单位分（与 orders 同口径），sort_order 越大越高，同值较小 id 优先，每工程恰一个 is_default 等级';
COMMENT ON COLUMN public.membership_tiers.project_id IS '工程归属：等级按工程定义，同一访客在不同工程可有不同等级（消费额口径本身也按工程）';
COMMENT ON COLUMN public.membership_tiers.sort_order IS '等级高低，越大越高；解析时按它降序取第一个满足门槛的档（排序真源，不是 threshold_amount）';
COMMENT ON COLUMN public.membership_tiers.threshold_amount IS '消费净额门槛（分）：按配置周期统计；0 表示不启用金额条件，与订单数及组合条件共同判断；默认等级恒为0';
COMMENT ON COLUMN public.membership_tiers.is_default IS '每工程恰一个默认等级（部分唯一索引承载）：无归属行与无门槛满足两种情况都回退到它';
COMMENT ON COLUMN public.membership_tiers.threshold_orders IS '有效订单数门槛，0 表示不启用；部分退款计一单，全额退款不计';
COMMENT ON COLUMN public.membership_tiers.window_days IS '统计周期：0 累计，正数为最近若干个24小时；区间按付款时间左闭右开';
COMMENT ON COLUMN public.membership_tiers.rule_mode IS 'all 满足全部启用条件，any 满足任一启用条件';
COMMENT ON COLUMN public.membership_tiers.auto_upgrade IS '允许自动定级；false 为仅手工等级，默认档始终兜底';
COMMENT ON COLUMN public.membership_tiers.validity_days IS '从获得或到期续期时起的有效天数，0 永久；每日评估不滚动延长';
COMMENT ON COLUMN public.membership_tiers.downgrade_policy IS 'immediate 条件不足立即重算；expiry 到期评估，期内保级但允许升级';
COMMENT ON TABLE public.membership_assignments IS '会员归属（BIZ-3）：(project_id, user_id) 唯一 —— 一个访客在一个工程只能有一个当前等级';
COMMENT ON COLUMN public.membership_assignments.user_id IS '访客账号 id（users.id）；刻意不建外键（全库形态是应用层维护，且归属不该因账号注销而消失）';
COMMENT ON COLUMN public.membership_assignments.source IS 'auto=按消费净额、有效订单数与周期规则重算；manual=后台手工指定，未到期保留，到期恢复自动；读取、解锁和日结共用定级规则';
COMMENT ON COLUMN public.membership_assignments.assigned_at IS '归属生效时刻（业务时刻，与 orders.paid_at 同族的 *_at 命名）；管理时间列另有 create_time / update_time';
COMMENT ON COLUMN public.membership_assignments.expires_at IS '当前等级有效期截止，NULL 永久；手工指定到期后自动定级，自动等级到期重新评估';
COMMIT;
```

将上述完整 SQL 作为同一事务执行。校验约束若因历史坏数据失败，整批回滚，先定位修复，不放宽约束。

升级后先核对 `public/schema` 结构与必需系统键，再运行 `bash scripts/schema-adopt.sh --db <DB> --refresh --apply`。按词条升级流程接受新种子摘要、同步默认词条；自定义译文与额外语言沿用已有保护机制。重启前对账旧菜单不再出现、客户详情有会员操作且受复合权限保护、默认客户筛选完整、退款与到期身份一致。应用只读校验结构与种子摘要通过后才恢复写入。
