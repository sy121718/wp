-- table: affiliate_programs
-- @phase ddl
CREATE TABLE public.affiliate_programs (site_id uuid PRIMARY KEY, project_id uuid NOT NULL, enabled boolean NOT NULL DEFAULT false, enabled_at timestamptz, rate_bp int NOT NULL DEFAULT 500 CHECK(rate_bp BETWEEN 0 AND 10000), hold_days int NOT NULL DEFAULT 30 CHECK(hold_days BETWEEN 0 AND 365), window_days int NOT NULL DEFAULT 30 CHECK(window_days BETWEEN 1 AND 365), create_time timestamptz NOT NULL DEFAULT now(), update_time timestamptz NOT NULL DEFAULT now());
ALTER TABLE public.affiliate_programs ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.affiliate_programs FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.affiliate_programs USING(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid) WITH CHECK(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid);
-- @phase idx
CREATE INDEX affiliate_programs_scope ON public.affiliate_programs(project_id,site_id);

-- @phase fk
ALTER TABLE public.affiliate_programs ADD FOREIGN KEY(site_id,project_id) REFERENCES public.sites(id,project_id);
