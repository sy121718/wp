-- table: affiliate_settlement_items
-- @phase ddl
CREATE TABLE public.affiliate_settlement_items (id uuid PRIMARY KEY, project_id uuid NOT NULL, site_id uuid NOT NULL, settlement_id uuid NOT NULL, commission_id uuid NOT NULL, amount bigint NOT NULL, UNIQUE(settlement_id,commission_id), create_time timestamptz NOT NULL DEFAULT now(), update_time timestamptz NOT NULL DEFAULT now());
ALTER TABLE public.affiliate_settlement_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.affiliate_settlement_items FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.affiliate_settlement_items USING(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid) WITH CHECK(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid);
-- @phase idx
CREATE INDEX affiliate_settlement_items_scope ON public.affiliate_settlement_items(project_id,site_id);
-- @phase fk
ALTER TABLE public.affiliate_settlement_items ADD FOREIGN KEY(settlement_id,project_id,site_id) REFERENCES public.affiliate_settlements(id,project_id,site_id);
ALTER TABLE public.affiliate_settlement_items ADD FOREIGN KEY(commission_id,project_id,site_id) REFERENCES public.affiliate_commissions(id,project_id,site_id);
