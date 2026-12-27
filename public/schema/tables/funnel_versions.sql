-- @phase ddl
CREATE TABLE public.funnel_versions (id uuid PRIMARY KEY,project_id uuid NOT NULL,campaign_id uuid NOT NULL,version integer NOT NULL,name text NOT NULL,main_variant_id uuid NOT NULL,main_name text NOT NULL,bump_variant_id uuid,bump_name text NOT NULL DEFAULT '',post_variant_id uuid,post_name text NOT NULL DEFAULT '',create_time timestamptz NOT NULL DEFAULT now(),UNIQUE(campaign_id,version));
ALTER TABLE public.funnel_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.funnel_versions FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.funnel_versions USING (project_id = nullif(current_setting('app.project_id',true),'')::uuid) WITH CHECK (project_id = nullif(current_setting('app.project_id',true),'')::uuid);
-- @phase idx

-- @phase fk
ALTER TABLE public.funnel_versions ADD FOREIGN KEY(campaign_id) REFERENCES public.funnel_campaigns(id);
ALTER TABLE public.funnel_versions ADD FOREIGN KEY(project_id) REFERENCES public.projects(id);
ALTER TABLE public.funnel_versions ADD FOREIGN KEY(main_variant_id) REFERENCES public.product_variants(id);
