-- 商品/变体销售规则：变体行完整覆盖商品默认规则，金额一律整数分。
-- @phase ddl
CREATE TABLE public.product_purchase_rules (
    id uuid NOT NULL,
    project_id uuid NOT NULL,
    product_id uuid NOT NULL,
    variant_id uuid,
    minimum_quantity integer DEFAULT 1 NOT NULL CHECK (minimum_quantity BETWEEN 1 AND 100000),
    kind text DEFAULT 'fixed' NOT NULL CHECK (kind IN ('fixed','percent')),
    tiers jsonb DEFAULT '[]'::jsonb NOT NULL CHECK (jsonb_typeof(tiers) = 'array'),
    create_time timestamptz DEFAULT now() NOT NULL,
    update_time timestamptz DEFAULT now() NOT NULL
);
ALTER TABLE public.product_purchase_rules ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.product_purchase_rules FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.product_purchase_rules USING (project_id = NULLIF(current_setting('app.project_id',true),'')::uuid) WITH CHECK (project_id = NULLIF(current_setting('app.project_id',true),'')::uuid);
-- @phase constr
ALTER TABLE ONLY public.product_purchase_rules ADD CONSTRAINT product_purchase_rules_pkey PRIMARY KEY (id);
-- @phase idx
CREATE UNIQUE INDEX uq_product_purchase_rules_default ON public.product_purchase_rules (project_id,product_id) WHERE variant_id IS NULL;
CREATE UNIQUE INDEX uq_product_purchase_rules_variant ON public.product_purchase_rules (project_id,variant_id) WHERE variant_id IS NOT NULL;
-- @phase fk
ALTER TABLE ONLY public.product_purchase_rules ADD CONSTRAINT product_purchase_rules_project_fk FOREIGN KEY (project_id) REFERENCES public.projects(id);
ALTER TABLE ONLY public.product_purchase_rules ADD CONSTRAINT product_purchase_rules_product_fk FOREIGN KEY (product_id) REFERENCES public.products(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.product_purchase_rules ADD CONSTRAINT product_purchase_rules_variant_fk FOREIGN KEY (variant_id) REFERENCES public.product_variants(id) ON DELETE CASCADE;
-- @phase comment
COMMENT ON TABLE public.product_purchase_rules IS '商品默认及变体覆盖的起订量与数量阶梯规则；由商品域统一报价';
