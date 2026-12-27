-- table: order_items（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase pre
CREATE SEQUENCE public.order_items_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- @phase ddl
CREATE TABLE public.order_items (
    id bigint NOT NULL,
    order_id bigint NOT NULL,
    product_id uuid NOT NULL,
    variant_id uuid NOT NULL,
    product_name character varying(200) DEFAULT ''::character varying NOT NULL,
    variant_label character varying(200) DEFAULT ''::character varying NOT NULL,
    sku character varying(80) DEFAULT ''::character varying NOT NULL,
    unit_price bigint DEFAULT 0 NOT NULL,
    quantity integer DEFAULT 0 NOT NULL,
    line_subtotal bigint DEFAULT 0 NOT NULL,
    line_discount bigint DEFAULT 0 NOT NULL,
    line_tax bigint DEFAULT 0 NOT NULL,
    line_total bigint DEFAULT 0 NOT NULL,
    category_snapshot jsonb DEFAULT '[]'::jsonb NOT NULL,
    brand_snapshot text DEFAULT ''::text NOT NULL,
    image_url text DEFAULT ''::text NOT NULL,
    parent_item_id bigint,
    is_bundle boolean DEFAULT false NOT NULL,
    sku_lines jsonb DEFAULT '[]'::jsonb NOT NULL,
    is_reship boolean DEFAULT false NOT NULL,
    reship_source_item_id bigint,
    create_time timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
 tax_snapshot jsonb DEFAULT '{}' NOT NULL,
    coupon_discount bigint DEFAULT 0 NOT NULL CHECK (coupon_discount>=0),
    membership_discount bigint DEFAULT 0 NOT NULL CHECK (membership_discount>=0),
    rule_discount bigint DEFAULT 0 NOT NULL CHECK (rule_discount>=0),
    discount_snapshot jsonb DEFAULT '{}'::jsonb NOT NULL CHECK (jsonb_typeof(discount_snapshot)='object'),
    coupon_snapshot jsonb DEFAULT '{}'::jsonb NOT NULL CHECK (jsonb_typeof(coupon_snapshot)='object'),
    purchase_snapshot jsonb DEFAULT '{}'::jsonb NOT NULL CHECK (jsonb_typeof(purchase_snapshot)='object')
);

ALTER SEQUENCE public.order_items_id_seq OWNED BY public.order_items.id;

ALTER TABLE ONLY public.order_items ALTER COLUMN id SET DEFAULT nextval('public.order_items_id_seq'::regclass);

-- @phase constr
ALTER TABLE ONLY public.order_items
    ADD CONSTRAINT order_items_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_order_items_order ON public.order_items USING btree (order_id);

CREATE INDEX idx_order_items_variant ON public.order_items USING btree (variant_id);

CREATE INDEX idx_order_items_parent ON public.order_items USING btree (parent_item_id) WHERE (parent_item_id IS NOT NULL);

CREATE INDEX idx_order_items_reship_source ON public.order_items USING btree (reship_source_item_id) WHERE (reship_source_item_id IS NOT NULL);

-- @phase comment
COMMENT ON COLUMN public.order_items.create_time IS '审计 DB-018：由 timestamp 统一为 timestamptz；历史值按会话时区解释';

COMMENT ON COLUMN public.order_items.sku_lines IS '下单冻结的 SKU 构成（sku_code × qty）；订单域只认 SKU 编码，仓库维度经出库单 source_ref 交互';

COMMENT ON COLUMN public.order_items.is_reship IS '是否售后补发追加行（用于统计商品销量与利润核算）';

COMMENT ON COLUMN public.order_items.reship_source_item_id IS '补发关联的原订单行 ID（为空表示无指定原行）';
