-- table: order_package_plan_items（分包方案内每包引用的订单行与件数）

-- @phase ddl
CREATE TABLE public.order_package_plan_items (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    package_plan_id uuid NOT NULL,
    order_item_id bigint NOT NULL,
    quantity integer DEFAULT 0 NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE ONLY public.order_package_plan_items FORCE ROW LEVEL SECURITY;

ALTER TABLE public.order_package_plan_items ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.order_package_plan_items USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.order_package_plan_items
    ADD CONSTRAINT order_package_plan_items_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.order_package_plan_items
    ADD CONSTRAINT order_package_plan_items_qty_check CHECK ((quantity >= 0));

-- @phase idx
CREATE INDEX idx_order_package_plan_items_plan ON public.order_package_plan_items USING btree (package_plan_id, id);

-- @phase fk
ALTER TABLE ONLY public.order_package_plan_items
    ADD CONSTRAINT order_package_plan_items_plan_fkey FOREIGN KEY (package_plan_id) REFERENCES public.order_package_plans(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.order_package_plan_items
    ADD CONSTRAINT order_package_plan_items_item_fkey FOREIGN KEY (order_item_id) REFERENCES public.order_items(id);

ALTER TABLE ONLY public.order_package_plan_items
    ADD CONSTRAINT order_package_plan_items_project_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id);

-- @phase comment
COMMENT ON TABLE public.order_package_plan_items IS '分包方案明细：每个包裹引用的订单行 × 件数；各包合计须等于剩余待发件数';
