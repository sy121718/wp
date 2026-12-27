-- @phase ddl
CREATE TABLE public.coupon_batch_items (id uuid PRIMARY KEY,project_id uuid NOT NULL,batch_id uuid NOT NULL,coupon_id bigint NOT NULL,code varchar(64) NOT NULL,email varchar(254) DEFAULT '' NOT NULL,UNIQUE(batch_id,coupon_id));
ALTER TABLE public.coupon_batch_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.coupon_batch_items FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.coupon_batch_items USING (project_id = NULLIF(current_setting('app.project_id',true),'')::uuid) WITH CHECK (project_id = NULLIF(current_setting('app.project_id',true),'')::uuid);
-- @phase idx
CREATE INDEX idx_coupon_batch_items_project ON public.coupon_batch_items(project_id);
