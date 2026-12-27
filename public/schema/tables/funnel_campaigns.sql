-- @phase ddl
CREATE TABLE public.funnel_campaigns (id uuid PRIMARY KEY,project_id uuid NOT NULL,site_id uuid NOT NULL,name text NOT NULL,enabled boolean NOT NULL DEFAULT true,version integer NOT NULL DEFAULT 1,create_time timestamptz NOT NULL DEFAULT now(),update_time timestamptz NOT NULL DEFAULT now());
ALTER TABLE public.funnel_campaigns ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.funnel_campaigns FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.funnel_campaigns USING (project_id = nullif(current_setting('app.project_id',true),'')::uuid) WITH CHECK (project_id = nullif(current_setting('app.project_id',true),'')::uuid);
-- @phase idx

-- @phase fk
ALTER TABLE public.funnel_campaigns ADD FOREIGN KEY(project_id) REFERENCES public.projects(id);
ALTER TABLE public.funnel_campaigns ADD FOREIGN KEY(site_id) REFERENCES public.sites(id);
