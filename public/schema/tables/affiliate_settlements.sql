-- table: affiliate_settlements
-- @phase ddl
CREATE TABLE public.affiliate_settlements (id uuid PRIMARY KEY, project_id uuid NOT NULL, site_id uuid NOT NULL, affiliate_id uuid NOT NULL, currency text NOT NULL, amount bigint NOT NULL CHECK(amount>0), reference text NOT NULL, operator_id bigint NOT NULL CHECK(operator_id>0), UNIQUE(id,project_id,site_id), create_time timestamptz NOT NULL DEFAULT now(), update_time timestamptz NOT NULL DEFAULT now());
ALTER TABLE public.affiliate_settlements ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.affiliate_settlements FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.affiliate_settlements USING(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid) WITH CHECK(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid);
-- @phase idx
CREATE INDEX affiliate_settlements_scope ON public.affiliate_settlements(project_id,site_id);
-- @phase fk
ALTER TABLE public.affiliate_settlements ADD FOREIGN KEY(affiliate_id,project_id,site_id) REFERENCES public.affiliate_members(id,project_id,site_id);
