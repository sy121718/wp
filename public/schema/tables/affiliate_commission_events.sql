-- table: affiliate_commission_events
-- @phase ddl
CREATE TABLE public.affiliate_commission_events(id uuid PRIMARY KEY,project_id uuid NOT NULL,site_id uuid NOT NULL,commission_id uuid NOT NULL,order_id bigint NOT NULL,revision bigint NOT NULL,amount_before bigint NOT NULL,amount_after bigint NOT NULL,reason text NOT NULL,create_time timestamptz NOT NULL DEFAULT now(),update_time timestamptz NOT NULL DEFAULT now(),UNIQUE(commission_id,revision));
ALTER TABLE public.affiliate_commission_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.affiliate_commission_events FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.affiliate_commission_events USING(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid) WITH CHECK(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid);
-- @phase fk
ALTER TABLE public.affiliate_commission_events ADD FOREIGN KEY(commission_id,project_id,site_id) REFERENCES public.affiliate_commissions(id,project_id,site_id);
