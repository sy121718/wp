-- @phase ddl
CREATE TABLE public.coupon_batches (id uuid PRIMARY KEY, project_id uuid NOT NULL, request_id varchar(64) NOT NULL, fingerprint varchar(64) NOT NULL, template_id bigint NOT NULL, quantity integer NOT NULL CHECK(quantity BETWEEN 1 AND 500), prefix varchar(20) NOT NULL, operator_id bigint NOT NULL, create_time timestamptz DEFAULT now() NOT NULL,UNIQUE(project_id,request_id));
ALTER TABLE public.coupon_batches ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.coupon_batches FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.coupon_batches USING (project_id = NULLIF(current_setting('app.project_id',true),'')::uuid) WITH CHECK (project_id = NULLIF(current_setting('app.project_id',true),'')::uuid);
-- @phase idx
CREATE INDEX idx_coupon_batches_project ON public.coupon_batches(project_id);
