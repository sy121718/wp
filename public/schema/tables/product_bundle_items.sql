-- table: product_bundle_items（套装明细项：套装商品引用已建好的非套装商品）

-- @phase ddl
CREATE TABLE public.product_bundle_items (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    bundle_product_id uuid NOT NULL,
    item_product_id uuid NOT NULL,
    sort integer DEFAULT 0 NOT NULL,
    min_qty integer DEFAULT 1 NOT NULL,
    max_qty integer,
    extra_price_cents bigint DEFAULT 0 NOT NULL CHECK (extra_price_cents >= 0),
    default_qty integer DEFAULT 1 NOT NULL,
    optional boolean DEFAULT false NOT NULL,
    allowed_variant_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    default_variant_id uuid,
    create_time timestamp with time zone DEFAULT now() CONSTRAINT product_bundle_items_created_at_not_null NOT NULL,
    update_time timestamp with time zone DEFAULT now() CONSTRAINT product_bundle_items_updated_at_not_null NOT NULL,
    CONSTRAINT product_bundle_items_no_self CHECK ((bundle_product_id <> item_product_id)),
    CONSTRAINT product_bundle_items_min_qty_check CHECK ((min_qty >= 0)),
    CONSTRAINT product_bundle_items_max_qty_check CHECK (((max_qty IS NULL) OR (max_qty >= min_qty))),
    CONSTRAINT product_bundle_items_default_qty_check CHECK ((default_qty >= min_qty))
);

ALTER TABLE ONLY public.product_bundle_items FORCE ROW LEVEL SECURITY;

ALTER TABLE public.product_bundle_items ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.product_bundle_items USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.product_bundle_items
    ADD CONSTRAINT product_bundle_items_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_product_bundle_items_bundle ON public.product_bundle_items USING btree (bundle_product_id, sort, id);

CREATE INDEX idx_product_bundle_items_item ON public.product_bundle_items USING btree (item_product_id);

-- @phase fk
ALTER TABLE ONLY public.product_bundle_items
    ADD CONSTRAINT product_bundle_items_bundle_product_id_fkey FOREIGN KEY (bundle_product_id) REFERENCES public.products(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.product_bundle_items
    ADD CONSTRAINT product_bundle_items_item_product_id_fkey FOREIGN KEY (item_product_id) REFERENCES public.products(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.product_bundle_items
    ADD CONSTRAINT product_bundle_items_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id);

-- @phase comment
COMMENT ON TABLE public.product_bundle_items IS '套装明细：套装商品引用已建好的非套装商品（禁自引、禁嵌套套装；被引用商品禁物理删除）';

COMMENT ON COLUMN public.product_bundle_items.min_qty IS '本项最少件数；0 表示可选';

COMMENT ON COLUMN public.product_bundle_items.allowed_variant_ids IS '变体品限定的可购变量 id 数组；空数组表示不限定';
