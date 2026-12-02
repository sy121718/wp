-- table: order_item_replacements（凭证换品永久留痕，追加防改删）

-- @phase ddl
CREATE TABLE public.order_item_replacements (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    order_id bigint NOT NULL,
    order_item_id bigint,
    old_product_id uuid,
    old_variant_id uuid,
    old_sku_code text DEFAULT ''::text NOT NULL,
    new_product_id uuid,
    new_variant_id uuid,
    new_sku_code text DEFAULT ''::text NOT NULL,
    quantity integer DEFAULT 0 NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    voucher_attachment_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    operator_id text DEFAULT ''::text NOT NULL,
    operator_name text DEFAULT ''::text NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE ONLY public.order_item_replacements FORCE ROW LEVEL SECURITY;

ALTER TABLE public.order_item_replacements ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.order_item_replacements USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

CREATE TRIGGER trg_order_item_replacements_append_only
    BEFORE UPDATE OR DELETE ON public.order_item_replacements
    FOR EACH ROW EXECUTE FUNCTION public.master_data_changes_append_only();

-- @phase constr
ALTER TABLE ONLY public.order_item_replacements
    ADD CONSTRAINT order_item_replacements_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_order_item_replacements_order ON public.order_item_replacements USING btree (order_id, create_time DESC);

-- @phase fk
ALTER TABLE ONLY public.order_item_replacements
    ADD CONSTRAINT order_item_replacements_order_fkey FOREIGN KEY (order_id) REFERENCES public.orders(id);

ALTER TABLE ONLY public.order_item_replacements
    ADD CONSTRAINT order_item_replacements_project_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id);

-- @phase comment
COMMENT ON TABLE public.order_item_replacements IS '凭证换品留痕（追加式）：记录原购与换后的商品/SKU/数量、凭证、原因、操作人';
