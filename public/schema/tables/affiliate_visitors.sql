-- table: affiliate_visitors
-- @phase ddl
CREATE TABLE public.affiliate_visitors (project_id uuid NOT NULL, site_id uuid NOT NULL, actor_hash text NOT NULL, attribution_id uuid, PRIMARY KEY(project_id,site_id,actor_hash), create_time timestamptz NOT NULL DEFAULT now(), update_time timestamptz NOT NULL DEFAULT now());
ALTER TABLE public.affiliate_visitors ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.affiliate_visitors FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.affiliate_visitors USING(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid) WITH CHECK(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid);
-- @phase idx
CREATE INDEX affiliate_visitors_scope ON public.affiliate_visitors(project_id,site_id);
