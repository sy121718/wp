-- @phase ddl
CREATE TABLE public.order_tax_refunds (id uuid PRIMARY KEY,project_id uuid NOT NULL,order_id bigint NOT NULL,source_ref varchar(120) NOT NULL,refund_amount bigint NOT NULL CHECK(refund_amount>=0),tax_amount bigint NOT NULL CHECK(tax_amount>=0 AND tax_amount<=refund_amount),create_time timestamptz DEFAULT now() NOT NULL,UNIQUE(project_id,order_id,source_ref));
ALTER TABLE public.order_tax_refunds ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.order_tax_refunds FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.order_tax_refunds USING (project_id = NULLIF(current_setting('app.project_id',true),'')::uuid) WITH CHECK (project_id = NULLIF(current_setting('app.project_id',true),'')::uuid);
-- @phase idx
CREATE INDEX idx_order_tax_refunds_project ON public.order_tax_refunds(project_id);
