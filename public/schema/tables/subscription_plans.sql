-- @phase ddl
CREATE TABLE public.subscription_plans (id uuid PRIMARY KEY,project_id uuid NOT NULL,site_id uuid NOT NULL,name text NOT NULL,variant_id uuid NOT NULL,interval_unit text NOT NULL CHECK(interval_unit IN ('day','week','month')),interval_count integer NOT NULL CHECK(interval_count BETWEEN 1 AND 36),enabled boolean NOT NULL DEFAULT true,version integer NOT NULL DEFAULT 1,create_time timestamptz NOT NULL DEFAULT now(),update_time timestamptz NOT NULL DEFAULT now());
ALTER TABLE public.subscription_plans ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.subscription_plans FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.subscription_plans USING (project_id = nullif(current_setting('app.project_id',true),'')::uuid) WITH CHECK (project_id = nullif(current_setting('app.project_id',true),'')::uuid);
-- @phase idx

-- @phase fk
ALTER TABLE public.subscription_plans ADD FOREIGN KEY (project_id) REFERENCES public.projects(id);
ALTER TABLE public.subscription_plans ADD FOREIGN KEY (site_id) REFERENCES public.sites(id);
ALTER TABLE public.subscription_plans ADD FOREIGN KEY (variant_id) REFERENCES public.product_variants(id);
