-- table: affiliate_commissions
-- @phase ddl
CREATE TABLE public.affiliate_commissions (id uuid PRIMARY KEY, project_id uuid NOT NULL, site_id uuid NOT NULL, affiliate_id uuid NOT NULL, order_id bigint NOT NULL, order_no text NOT NULL, currency text NOT NULL, original_total bigint NOT NULL CHECK(original_total>=0), basis bigint NOT NULL CHECK(basis>=0), gross bigint NOT NULL CHECK(gross>=0), amount bigint NOT NULL CHECK(amount>=0), settled bigint NOT NULL DEFAULT 0, rate_bp int NOT NULL CHECK(rate_bp BETWEEN 0 AND 10000), fact_revision bigint NOT NULL, mature_at timestamptz NOT NULL, UNIQUE(project_id,site_id,order_id), UNIQUE(id,project_id,site_id), create_time timestamptz NOT NULL DEFAULT now(), update_time timestamptz NOT NULL DEFAULT now());
ALTER TABLE public.affiliate_commissions ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.affiliate_commissions FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.affiliate_commissions USING(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid) WITH CHECK(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid);
-- @phase idx
CREATE INDEX affiliate_commissions_scope ON public.affiliate_commissions(project_id,site_id);
-- @phase fk
ALTER TABLE public.affiliate_commissions ADD FOREIGN KEY(affiliate_id,project_id,site_id) REFERENCES public.affiliate_members(id,project_id,site_id);
