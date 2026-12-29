-- table: membership_tiers（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase pre
CREATE SEQUENCE public.membership_tiers_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- @phase ddl
CREATE TABLE public.membership_tiers (
    id bigint NOT NULL,
    project_id uuid NOT NULL,
    name character varying(60) NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    threshold_amount bigint DEFAULT 0 NOT NULL,
    is_default boolean DEFAULT false NOT NULL,
    remark character varying(200) DEFAULT ''::character varying NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    threshold_orders bigint DEFAULT 0 NOT NULL,
    window_days integer DEFAULT 0 NOT NULL,
    rule_mode character varying(8) DEFAULT 'all' NOT NULL,
    auto_upgrade boolean DEFAULT false NOT NULL,
    validity_days integer DEFAULT 0 NOT NULL,
    downgrade_policy character varying(16) DEFAULT 'immediate' NOT NULL,
    free_shipping boolean,
    discount_percent smallint,
    CONSTRAINT ck_membership_tiers_discount_percent CHECK (discount_percent BETWEEN 1 AND 100),
    CONSTRAINT ck_membership_tiers_rules CHECK (threshold_amount >= 0 AND threshold_orders >= 0 AND window_days BETWEEN 0 AND 36500 AND validity_days BETWEEN 0 AND 36500 AND rule_mode IN ('all', 'any') AND downgrade_policy IN ('immediate', 'expiry') AND (downgrade_policy <> 'expiry' OR validity_days > 0) AND (is_default OR NOT auto_upgrade OR threshold_amount > 0 OR threshold_orders > 0)),
    CONSTRAINT ck_membership_tiers_default CHECK (NOT is_default OR (threshold_amount = 0 AND threshold_orders = 0 AND window_days = 0 AND NOT auto_upgrade AND validity_days = 0 AND downgrade_policy = 'immediate'))
);

ALTER TABLE ONLY public.membership_tiers FORCE ROW LEVEL SECURITY;

ALTER SEQUENCE public.membership_tiers_id_seq OWNED BY public.membership_tiers.id;

ALTER TABLE ONLY public.membership_tiers ALTER COLUMN id SET DEFAULT nextval('public.membership_tiers_id_seq'::regclass);

CREATE UNIQUE INDEX uq_membership_tiers_default ON public.membership_tiers USING btree (project_id) WHERE (is_default AND (deleted_at IS NULL));

CREATE UNIQUE INDEX uq_membership_tiers_name ON public.membership_tiers USING btree (project_id, name) WHERE (deleted_at IS NULL);


ALTER TABLE public.membership_tiers ENABLE ROW LEVEL SECURITY;

CREATE POLICY p_membership_tiers_project ON public.membership_tiers USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.membership_tiers
    ADD CONSTRAINT membership_tiers_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_membership_tiers_project_sort ON public.membership_tiers USING btree (project_id, sort_order DESC) WHERE (deleted_at IS NULL);

-- @phase comment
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

COMMENT ON COLUMN public.membership_tiers.free_shipping IS '免运费。NULL 表示未配置，false 表示显式关闭';

COMMENT ON COLUMN public.membership_tiers.discount_percent IS '扣减百分比（1 至 100）。20 表示打八折，NULL 表示未配置';
