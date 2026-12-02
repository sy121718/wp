-- table: inventory_return_inbounds（退货入库单：source_ref 不透明关联订单）

-- @phase ddl
CREATE TABLE public.inventory_return_inbounds (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    code text DEFAULT ''::text NOT NULL,
    source_ref text DEFAULT ''::text NOT NULL,
    status text DEFAULT 'pending'::text NOT NULL,
    voucher_attachment_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    operator_id text DEFAULT ''::text NOT NULL,
    operator_name text DEFAULT ''::text NOT NULL,
    frozen_at timestamp with time zone,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT inventory_return_inbounds_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'received'::text, 'cancelled'::text])))
);

ALTER TABLE ONLY public.inventory_return_inbounds FORCE ROW LEVEL SECURITY;

ALTER TABLE public.inventory_return_inbounds ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.inventory_return_inbounds USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.inventory_return_inbounds
    ADD CONSTRAINT inventory_return_inbounds_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_inventory_return_inbounds_source ON public.inventory_return_inbounds USING btree (project_id, source_ref);

-- @phase fk
ALTER TABLE ONLY public.inventory_return_inbounds
    ADD CONSTRAINT inventory_return_inbounds_project_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id);

-- @phase comment
COMMENT ON TABLE public.inventory_return_inbounds IS '退货入库单：验货完成即冻结；良品按原出库成本回库，报废记损耗';

-- @phase fk
CREATE TRIGGER trg_inventory_return_inbounds_freeze_guard
    BEFORE UPDATE OR DELETE ON public.inventory_return_inbounds
    FOR EACH ROW EXECUTE FUNCTION public.doc_freeze_guard('return_inbound');
