-- table: order_package_plans（运营分包方案：一单拆 1..N 个包裹；每包经 source_ref 关联仓库出库单）

-- @phase ddl
CREATE TABLE public.order_package_plans (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    order_id bigint NOT NULL,
    package_no integer DEFAULT 1 NOT NULL,
    sort integer DEFAULT 0 NOT NULL,
    status text DEFAULT 'planned'::text NOT NULL,
    outbound_source_ref text DEFAULT ''::text NOT NULL,
    carrier_name text DEFAULT ''::text NOT NULL,
    tracking_no text DEFAULT ''::text NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT order_package_plans_status_check CHECK ((status = ANY (ARRAY['planned'::text, 'requested'::text, 'packed'::text, 'cancelled'::text])))
);

ALTER TABLE ONLY public.order_package_plans FORCE ROW LEVEL SECURITY;

ALTER TABLE public.order_package_plans ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.order_package_plans USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.order_package_plans
    ADD CONSTRAINT order_package_plans_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_order_package_plans_order ON public.order_package_plans USING btree (order_id, package_no, id);

-- @phase fk
ALTER TABLE ONLY public.order_package_plans
    ADD CONSTRAINT order_package_plans_order_id_fkey FOREIGN KEY (order_id) REFERENCES public.orders(id);

ALTER TABLE ONLY public.order_package_plans
    ADD CONSTRAINT order_package_plans_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id);

-- @phase comment
COMMENT ON TABLE public.order_package_plans IS '运营分包方案：把订单剩余待发件数拆成若干包裹；每包经 outbound_source_ref 关联一张仓库出库单（不存仓库 ID）';
